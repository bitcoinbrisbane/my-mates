// Package passkey signs people up and in with passkeys (WebAuthn), and keeps
// them signed in with a session cookie.
package passkey

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/bitcoinbrisbane/my-mates/api/internal/auth"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
	"github.com/bitcoinbrisbane/my-mates/api/internal/usererr"
)

const (
	cookieName  = "session"
	sessionTTL  = 30 * 24 * time.Hour
	ceremonyTTL = 5 * time.Minute

	errExpired = usererr.Error("that took too long, so try again")
	errRefused = usererr.Error("that passkey wasn't accepted")
)

type Handler struct {
	wa     *webauthn.WebAuthn
	st     *store.Store
	secure bool // send the cookie over HTTPS only
}

// New takes the site's domain, as "matesparking.example", and every origin
// that may use passkeys, as "https://matesparking.example". A passkey belongs
// to the domain for good: change it and nobody can sign in.
func New(st *store.Store, domain string, origins []string) (*Handler, error) {
	wa, err := webauthn.New(&webauthn.Config{RPID: domain, RPDisplayName: "Mates Parking", RPOrigins: origins})
	if err != nil {
		return nil, err
	}
	secure := true
	for _, o := range origins {
		secure = secure && strings.HasPrefix(o, "https://")
	}
	return &Handler{wa: wa, st: st, secure: secure}, nil
}

// Routes adds the sign-up and sign-in endpoints, all under /auth/. Wrap them
// in Middleware, which "GET /auth/me" relies on.
func (h *Handler) Routes(mux *http.ServeMux) {
	for path, fn := range map[string]func(http.ResponseWriter, *http.Request) (any, error){
		"POST /auth/register/begin":  h.registerBegin,
		"POST /auth/register/finish": h.registerFinish,
		"POST /auth/signin/begin":    h.signInBegin,
		"POST /auth/signin/finish":   h.signInFinish,
		"POST /auth/signout":         h.signOut,
		"GET /auth/me":               h.me,
	} {
		mux.Handle(path, http.MaxBytesHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			out, err := fn(w, r)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			if err != nil {
				// Like the GraphQL errors: say what the person can act on, log the rest.
				status, msg := http.StatusBadRequest, err.Error()
				var safe usererr.Error
				if !errors.As(err, &safe) {
					log.Printf("%s: %v", r.URL.Path, err)
					status, msg = http.StatusInternalServerError, "something went wrong"
				} else if errors.Is(err, auth.ErrSignedOut) {
					status = http.StatusUnauthorized
				}
				w.WriteHeader(status)
				out = map[string]string{"error": msg}
			}
			json.NewEncoder(w).Encode(out)
		}), 64<<10))
	}
}

// Middleware signs the request in as whoever its session cookie belongs to.
func (h *Handler) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil {
			u, err := h.st.SessionUser(r.Context(), c.Value)
			if err == nil {
				r = r.WithContext(auth.With(r.Context(), auth.User{ID: u.ID, Admin: u.Admin}))
			} else if !errors.Is(err, store.ErrNotFound) {
				log.Printf("session: %v", err)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// person is a user as the WebAuthn library wants one. Their rego is the name
// their phone shows beside the passkey.
type person struct {
	ID, Rego string
	State    store.State
	keys     []webauthn.Credential
}

func (p person) WebAuthnID() []byte                         { return []byte(p.ID) }
func (p person) WebAuthnName() string                       { return p.Rego }
func (p person) WebAuthnDisplayName() string                { return p.Rego }
func (p person) WebAuthnCredentials() []webauthn.Credential { return p.keys }

type registration struct {
	Person  person
	Session webauthn.SessionData
}

type begun struct {
	ID      string `json:"id"` // send back to finish
	Options any    `json:"options"`
}

type signedIn struct {
	ID    string      `json:"id"`
	Rego  string      `json:"rego"`
	State store.State `json:"state"` // "" for people from before regos
	Admin bool        `json:"admin"`
	// Member is false until they have signed up for cover.
	Member bool `json:"member"`
}

func (h *Handler) describe(r *http.Request, u store.User) (any, error) {
	_, err := h.st.Member(r.Context(), u.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return signedIn{u.ID, u.Rego, u.State, u.Admin, err == nil}, nil
}

func (h *Handler) registerBegin(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Rego  string
		State store.State
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, store.ErrBadPlate
	}
	rego, err := store.CleanPlate(in.Rego, in.State)
	if err != nil {
		return nil, err
	}
	p := person{ID: rand.Text(), Rego: rego, State: in.State}
	// A passkey that the phone can offer without being told who is signing in,
	// and that is unlocked with a face, finger or PIN.
	options, session, err := h.wa.BeginRegistration(p, webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
		ResidentKey:      protocol.ResidentKeyRequirementRequired,
		UserVerification: protocol.VerificationRequired,
	}))
	if err != nil {
		return nil, err
	}
	id, err := h.st.SaveCeremony(r.Context(), registration{p, *session}, ceremonyTTL)
	return begun{id, options}, err
}

func (h *Handler) registerFinish(w http.ResponseWriter, r *http.Request) (any, error) {
	var reg registration
	if err := h.st.TakeCeremony(r.Context(), r.URL.Query().Get("id"), &reg); err != nil {
		return nil, expired(err)
	}
	key, err := h.wa.FinishRegistration(reg.Person, reg.Session, r)
	if err != nil {
		log.Printf("register: %v", detail(err))
		return nil, errRefused
	}
	if err := h.st.AddUser(r.Context(), reg.Person.ID, reg.Person.Rego, reg.Person.State, key.ID, key); err != nil {
		return nil, err
	}
	return h.signIn(w, r, store.User{ID: reg.Person.ID, Rego: reg.Person.Rego, State: reg.Person.State})
}

func (h *Handler) signInBegin(_ http.ResponseWriter, r *http.Request) (any, error) {
	options, session, err := h.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, err
	}
	id, err := h.st.SaveCeremony(r.Context(), session, ceremonyTTL)
	return begun{id, options}, err
}

func (h *Handler) signInFinish(w http.ResponseWriter, r *http.Request) (any, error) {
	var session webauthn.SessionData
	if err := h.st.TakeCeremony(r.Context(), r.URL.Query().Get("id"), &session); err != nil {
		return nil, expired(err)
	}
	var who store.User
	_, key, err := h.wa.FinishPasskeyLogin(func(_, userHandle []byte) (webauthn.User, error) {
		u, raw, err := h.st.UserPasskeys(r.Context(), string(userHandle))
		if err != nil {
			return nil, err
		}
		p := person{ID: u.ID, Rego: u.Rego, keys: make([]webauthn.Credential, len(raw))}
		for i, k := range raw {
			if err := json.Unmarshal(k, &p.keys[i]); err != nil {
				return nil, err
			}
		}
		who = u
		return p, nil
	}, session, r)
	if err != nil {
		log.Printf("sign in: %v", detail(err))
		return nil, errRefused
	}
	// A counter that went backwards means the passkey may have been copied.
	if key.Authenticator.CloneWarning {
		log.Printf("sign in: passkey of %s may be cloned", who.ID)
		return nil, errRefused
	}
	if err := h.st.UsedPasskey(r.Context(), key.ID, key); err != nil {
		return nil, err
	}
	return h.signIn(w, r, who)
}

func (h *Handler) signIn(w http.ResponseWriter, r *http.Request, u store.User) (any, error) {
	token, expires, err := h.st.NewSession(r.Context(), u.ID, sessionTTL)
	if err != nil {
		return nil, err
	}
	h.setCookie(w, token, expires)
	return h.describe(r, u)
}

func (h *Handler) signOut(w http.ResponseWriter, r *http.Request) (any, error) {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := h.st.EndSession(r.Context(), c.Value); err != nil {
			return nil, err
		}
	}
	h.setCookie(w, "", time.Unix(1, 0))
	return struct{}{}, nil
}

// me says who the request is signed in as. It reads what the middleware
// found, so in development it also answers for the development headers.
func (h *Handler) me(_ http.ResponseWriter, r *http.Request) (any, error) {
	who, err := auth.Current(r.Context())
	if err != nil {
		return nil, err
	}
	u, err := h.st.User(r.Context(), who.ID)
	if errors.Is(err, store.ErrNotFound) {
		u, err = store.User{ID: who.ID}, nil // a development user, who never registered
	}
	if err != nil {
		return nil, err
	}
	u.Admin = who.Admin
	return h.describe(r, u)
}

// The cookie can't be read by scripts and is never sent from another site, so
// another site can't act as the person who is signed in.
func (h *Handler) setCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode})
}

func expired(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return errExpired
	}
	return err
}

// detail adds the library's reason, which its Error() leaves out.
func detail(err error) string {
	var p *protocol.Error
	if errors.As(err, &p) && p.DevInfo != "" {
		return p.Details + ": " + p.DevInfo
	}
	return err.Error()
}
