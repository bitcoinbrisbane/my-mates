package passkey_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"

	"github.com/bitcoinbrisbane/my-mates/api/internal/auth"
	"github.com/bitcoinbrisbane/my-mates/api/internal/passkey"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store/storetest"
)

const origin = "http://localhost:5173"

var rp = virtualwebauthn.RelyingParty{ID: "localhost", Name: "Mates Parking", Origin: origin}

// site is the sign-in endpoints, and /whoami for what the rest of the API sees.
type site struct {
	t *testing.T
	h http.Handler
}

func open(t *testing.T, now func() time.Time) (site, *store.Store) {
	st := storetest.Open(t, now)
	pk, err := passkey.New(st, "localhost", []string{origin})
	if err != nil {
		t.Fatal(err)
	}
	mux, sub := http.NewServeMux(), http.NewServeMux()
	pk.Routes(sub)
	mux.Handle("/auth/", pk.Middleware(sub))
	mux.Handle("GET /whoami", pk.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.Current(r.Context())
		json.NewEncoder(w).Encode(u)
	})))
	return site{t, mux}, st
}

// call returns the status, the body and the session cookie that was set, if any.
func (s site) call(method, path, body, cookie string) (int, string, string) {
	s.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	}
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	b, _ := io.ReadAll(w.Body)
	set := ""
	for _, c := range w.Result().Cookies() {
		if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
			s.t.Errorf("cookie %v can be read by scripts or sent from other sites", c)
		}
		set = c.Value
	}
	return w.Code, string(b), set
}

// begin starts a ceremony and returns its id and the options for the passkey.
func (s site) begin(path, body string) (id, options string) {
	s.t.Helper()
	code, got, _ := s.call("POST", path, body, "")
	var out struct {
		ID      string
		Options json.RawMessage
	}
	if err := json.Unmarshal([]byte(got), &out); code != 200 || err != nil {
		s.t.Fatalf("%s: %d %s", path, code, got)
	}
	return out.ID, string(out.Options)
}

// phone is someone's device with one passkey on it.
type phone struct {
	auth virtualwebauthn.Authenticator
	key  virtualwebauthn.Credential
}

// register signs up with a Queensland rego.
func (s site) register(rego string) (p phone, cookie string) {
	s.t.Helper()
	id, options := s.begin("/auth/register/begin", `{"rego":"`+rego+`","state":"QLD"}`)
	opts, err := virtualwebauthn.ParseAttestationOptions(options)
	if err != nil {
		s.t.Fatal(err)
	}
	p = phone{virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(opts.UserID)}),
		virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)}
	code, got, cookie := s.call("POST", "/auth/register/finish?id="+id, virtualwebauthn.CreateAttestationResponse(rp, p.auth, p.key, *opts), "")
	if code != 200 || cookie == "" || !strings.Contains(got, `"rego":"`+strings.ToUpper(rego)+`","state":"QLD"`) {
		s.t.Fatalf("register: %d %s", code, got)
	}
	p.auth.AddCredential(p.key)
	return p, cookie
}

func (s site) signIn(p phone, from virtualwebauthn.RelyingParty) (code int, body, cookie string) {
	s.t.Helper()
	id, options := s.begin("/auth/signin/begin", "")
	opts, err := virtualwebauthn.ParseAssertionOptions(options)
	if err != nil {
		s.t.Fatal(err)
	}
	return s.call("POST", "/auth/signin/finish?id="+id, virtualwebauthn.CreateAssertionResponse(from, p.auth, p.key, *opts), "")
}

func (s site) want(what string, code int, body, wantBody string, wantCode int) {
	s.t.Helper()
	if code != wantCode || !strings.Contains(body, wantBody) {
		s.t.Errorf("%s: got %d %s, want %d with %s", what, code, body, wantCode, wantBody)
	}
}

func TestRegisterSignInAndOut(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	s, st := open(t, func() time.Time { return now })

	code, body, _ := s.call("POST", "/auth/register/begin", `{"rego":"482-MTE","state":"QLD"}`, "")
	s.want("bad rego", code, body, "a number plate has 1 to 9 letters and numbers", 400)
	code, body, _ = s.call("POST", "/auth/register/begin", `{"rego":"482 MTE","state":"QUEENSLAND"}`, "")
	s.want("bad state", code, body, "no state or territory", 400)
	code, body, _ = s.call("GET", "/auth/me", "", "")
	s.want("signed out", code, body, "sign in first", 401)

	kim, cookie := s.register("482 mte")
	code, body, _ = s.call("GET", "/auth/me", "", cookie)
	s.want("after registering", code, body, `"rego":"482 MTE","state":"QLD","admin":false`, 200)
	_, who, _ := s.call("GET", "/whoami", "", cookie)
	if !strings.Contains(who, `"Admin":false`) || strings.Contains(who, `"ID":""`) {
		t.Errorf("the API sees %s", who)
	}

	// Signing out ends that session for good, even for someone who kept the cookie.
	s.call("POST", "/auth/signout", "", cookie)
	code, body, _ = s.call("GET", "/auth/me", "", cookie)
	s.want("after signing out", code, body, "sign in first", 401)
	if _, who, _ = s.call("GET", "/whoami", "", cookie); !strings.Contains(who, `"ID":""`) {
		t.Errorf("a signed-out cookie is still %s", who)
	}

	code, body, cookie = s.signIn(kim, rp)
	s.want("sign in", code, body, `"rego":"482 MTE"`, 200)
	if cookie == "" {
		t.Fatal("signing in set no cookie")
	}

	// Admins are made by hand, and it shows from the next request.
	var me struct{ ID string }
	json.Unmarshal([]byte(body), &me)
	if err := st.MakeAdmin(context.Background(), me.ID); err != nil {
		t.Fatal(err)
	}
	if _, who, _ = s.call("GET", "/whoami", "", cookie); !strings.Contains(who, `"Admin":true`) {
		t.Errorf("the API sees %s", who)
	}

	// Sessions run out.
	now = now.Add(31 * 24 * time.Hour)
	code, body, _ = s.call("GET", "/auth/me", "", cookie)
	s.want("a month later", code, body, "sign in first", 401)
}

func TestRefusals(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	s, st := open(t, func() time.Time { return now })
	kim, _ := s.register("482 mte")

	// A page on another site that talked the phone into signing.
	code, body, cookie := s.signIn(kim, virtualwebauthn.RelyingParty{ID: "localhost", Name: "Mates Parking", Origin: "https://evil.example"})
	s.want("another origin", code, body, "wasn't accepted", 400)
	if cookie != "" {
		t.Error("a refused sign-in set a cookie")
	}

	// A passkey this site has never seen.
	stranger := phone{virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: kim.auth.Options.UserHandle}),
		virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)}
	code, body, _ = s.signIn(stranger, rp)
	s.want("unknown passkey", code, body, "wasn't accepted", 400)

	// A phone that didn't check a face, finger or PIN.
	lazy := kim
	lazy.auth.Options.UserNotVerified = true
	code, body, _ = s.signIn(lazy, rp)
	s.want("no user verification", code, body, "wasn't accepted", 400)

	// An answer can be used once, and not after five minutes.
	id, options := s.begin("/auth/signin/begin", "")
	opts, _ := virtualwebauthn.ParseAssertionOptions(options)
	answer := virtualwebauthn.CreateAssertionResponse(rp, kim.auth, kim.key, *opts)
	code, body, _ = s.call("POST", "/auth/signin/finish?id="+id, answer, "")
	s.want("first use", code, body, "482 MTE", 200)
	code, body, _ = s.call("POST", "/auth/signin/finish?id="+id, answer, "")
	s.want("replay", code, body, "took too long", 400)
	id, options = s.begin("/auth/signin/begin", "")
	opts, _ = virtualwebauthn.ParseAssertionOptions(options)
	now = now.Add(6 * time.Minute)
	code, body, _ = s.call("POST", "/auth/signin/finish?id="+id, virtualwebauthn.CreateAssertionResponse(rp, kim.auth, kim.key, *opts), "")
	s.want("too slow", code, body, "took too long", 400)

	// Signing out everywhere.
	_, body, a := s.signIn(kim, rp)
	_, _, b := s.signIn(kim, rp)
	var me struct{ ID string }
	json.Unmarshal([]byte(body), &me)
	if err := st.EndSessions(context.Background(), me.ID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{a, b} {
		code, body, _ = s.call("GET", "/auth/me", "", c)
		s.want("after ending every session", code, body, "sign in first", 401)
	}
}
