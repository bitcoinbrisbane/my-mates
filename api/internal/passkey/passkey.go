// Package passkey makes accounts and signs people in with passkeys. There are no passwords.
package passkey

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
	"github.com/bitcoinbrisbane/my-mates/api/internal/usererr"
)

const (
	ErrFailed  = usererr.Error("that passkey didn't work, try again")
	ErrExpired = usererr.Error("that took too long, try again")
	ErrOff     = usererr.Error("signing in isn't set up yet")
	ErrName    = usererr.Error("enter a name of up to 100 characters")
)

type Service struct {
	wa *webauthn.WebAuthn
	st *store.Store
}

// New needs the domain that passkeys belong to. Changing it later stops every
// existing passkey working. The iPhone app's origin is https:// and the domain.
func New(st *store.Store, domain string, origins []string) (*Service, error) {
	wa, err := webauthn.New(&webauthn.Config{RPID: domain, RPDisplayName: "Mates Parking", RPOrigins: origins})
	if err != nil {
		return nil, err
	}
	return &Service{wa: wa, st: st}, nil
}

// Challenge is what the device needs to make or use a passkey. Options is the
// standard WebAuthn JSON.
type Challenge struct {
	ID      string
	Options string
}

type Session struct {
	Token   string
	Expires time.Time
	Account store.Account
}

// user is an account in the form the webauthn library wants.
type user struct {
	store.Account
	keys []webauthn.Credential
}

func (u user) WebAuthnID() []byte                         { return []byte(u.ID) }
func (u user) WebAuthnName() string                       { return u.Name }
func (u user) WebAuthnDisplayName() string                { return u.Name }
func (u user) WebAuthnCredentials() []webauthn.Credential { return u.keys }

// pending is a passkey being made or used, waiting for the device.
type pending struct {
	ID, Name string
	Session  webauthn.SessionData
}

func (s *Service) begin(ctx context.Context, kind store.ChallengeKind, p pending, options any) (Challenge, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return Challenge{}, err
	}
	out, err := json.Marshal(options)
	if err != nil {
		return Challenge{}, err
	}
	id, err := s.st.SaveChallenge(ctx, kind, data)
	return Challenge{ID: id, Options: string(out)}, err
}

func (s *Service) take(ctx context.Context, kind store.ChallengeKind, id string) (p pending, err error) {
	data, err := s.st.TakeChallenge(ctx, kind, id)
	if errors.Is(err, store.ErrNotFound) {
		return p, ErrExpired
	}
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(data, &p)
}

func (s *Service) BeginCreate(ctx context.Context, name string) (Challenge, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return Challenge{}, ErrName
	}
	u := user{Account: store.Account{ID: rand.Text(), Name: name}}
	options, session, err := s.wa.BeginRegistration(u, webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
		RequireResidentKey: protocol.ResidentKeyRequired(),
		ResidentKey:        protocol.ResidentKeyRequirementRequired,
		UserVerification:   protocol.VerificationRequired, // Face ID, not just a tap
	}))
	if err != nil {
		return Challenge{}, err
	}
	return s.begin(ctx, store.CreatePasskey, pending{ID: u.ID, Name: name, Session: *session}, options)
}

func (s *Service) FinishCreate(ctx context.Context, challengeID, response string) (Session, error) {
	p, err := s.take(ctx, store.CreatePasskey, challengeID)
	if err != nil {
		return Session{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes([]byte(response))
	if err != nil {
		return Session{}, refuse(err)
	}
	u := user{Account: store.Account{ID: p.ID, Name: p.Name}}
	key, err := s.wa.CreateCredential(u, p.Session, parsed)
	if err != nil {
		return Session{}, refuse(err)
	}
	data, err := json.Marshal(key)
	if err != nil {
		return Session{}, err
	}
	token, expires, err := s.st.CreateAccount(ctx, u.Account, key.ID, data)
	return Session{Token: token, Expires: expires, Account: u.Account}, err
}

func (s *Service) BeginSignIn(ctx context.Context) (Challenge, error) {
	options, session, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return Challenge{}, err
	}
	return s.begin(ctx, store.SignIn, pending{Session: *session}, options)
}

func (s *Service) FinishSignIn(ctx context.Context, challengeID, response string) (Session, error) {
	p, err := s.take(ctx, store.SignIn, challengeID)
	if err != nil {
		return Session{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes([]byte(response))
	if err != nil {
		return Session{}, refuse(err)
	}
	a, data, err := s.st.Passkey(ctx, parsed.RawID)
	if errors.Is(err, store.ErrNotFound) {
		return Session{}, ErrFailed
	}
	if err != nil {
		return Session{}, err
	}
	u := user{Account: a, keys: make([]webauthn.Credential, 1)}
	if err := json.Unmarshal(data, &u.keys[0]); err != nil {
		return Session{}, err
	}
	_, key, err := s.wa.ValidatePasskeyLogin(func(_, handle []byte) (webauthn.User, error) {
		if !bytes.Equal(handle, u.WebAuthnID()) {
			return nil, ErrFailed
		}
		return u, nil
	}, p.Session, parsed)
	if err != nil {
		return Session{}, refuse(err)
	}
	if key.Authenticator.CloneWarning {
		return Session{}, refuse(errors.New("the passkey's counter went backwards, so it may have been copied"))
	}
	if data, err = json.Marshal(key); err != nil {
		return Session{}, err
	}
	token, expires, err := s.st.UsePasskey(ctx, a.ID, key.ID, data)
	return Session{Token: token, Expires: expires, Account: a}, err
}

// refuse logs why a passkey was turned down and tells the caller only that it was.
func refuse(err error) error {
	var detail *protocol.Error
	if errors.As(err, &detail) {
		log.Printf("passkey refused: %s: %s", detail.Details, detail.DevInfo)
	} else {
		log.Printf("passkey refused: %v", err)
	}
	return ErrFailed
}
