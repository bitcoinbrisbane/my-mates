package passkey

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"

	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store/storetest"
)

var (
	ctx  = context.Background()
	site = virtualwebauthn.RelyingParty{ID: "mates.test", Name: "Mates Parking", Origin: "https://mates.test"}
)

// phone is a pretend device holding one passkey.
type phone struct {
	auth virtualwebauthn.Authenticator
	key  virtualwebauthn.Credential
}

func newPhone() *phone {
	return &phone{virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)}
}

func (p *phone) create(t *testing.T, at virtualwebauthn.RelyingParty, c Challenge) string {
	t.Helper()
	o, err := virtualwebauthn.ParseAttestationOptions(c.Options)
	if err != nil {
		t.Fatal(err)
	}
	return virtualwebauthn.CreateAttestationResponse(at, p.auth, p.key, *o)
}

func (p *phone) sign(t *testing.T, at virtualwebauthn.RelyingParty, c Challenge) string {
	t.Helper()
	o, err := virtualwebauthn.ParseAssertionOptions(c.Options)
	if err != nil {
		t.Fatal(err)
	}
	return virtualwebauthn.CreateAssertionResponse(at, p.auth, p.key, *o)
}

func setup(t *testing.T) (*Service, *store.Store, *time.Time) {
	now := time.Now()
	st := storetest.Open(t, func() time.Time { return now })
	s, err := New(st, site.ID, []string{site.Origin})
	if err != nil {
		t.Fatal(err)
	}
	return s, st, &now
}

func want(t *testing.T, got, err error) {
	t.Helper()
	if !errors.Is(got, err) {
		t.Fatalf("got %v, want %v", got, err)
	}
}

func (p *phone) newAccount(t *testing.T, s *Service, name string) Session {
	t.Helper()
	c, err := s.BeginCreate(ctx, name)
	want(t, err, nil)
	in, err := s.FinishCreate(ctx, c.ID, p.create(t, site, c))
	want(t, err, nil)
	p.auth.Options.UserHandle = []byte(in.Account.ID)
	return in
}

func signInWith(t *testing.T, s *Service, p *phone, at virtualwebauthn.RelyingParty) (Session, error) {
	t.Helper()
	c, err := s.BeginSignIn(ctx)
	want(t, err, nil)
	return s.FinishSignIn(ctx, c.ID, p.sign(t, at, c))
}

func TestCreateSignInAndOut(t *testing.T) {
	s, st, now := setup(t)
	p := newPhone()
	up := p.newAccount(t, s, "  Sam ")
	if up.Account.Name != "Sam" || up.Account.Admin {
		t.Fatalf("got %+v", up.Account)
	}
	in, err := signInWith(t, s, p, site)
	want(t, err, nil)
	if in.Account.ID != up.Account.ID || in.Token == up.Token {
		t.Fatal("signing in should start a new sign-in for the same account")
	}
	a, err := st.SignedIn(ctx, in.Token)
	want(t, err, nil)
	if a.ID != up.Account.ID {
		t.Fatalf("token belongs to %s", a.ID)
	}
	want(t, st.SignOut(ctx, in.Token), nil)
	_, err = st.SignedIn(ctx, in.Token)
	want(t, err, store.ErrNotFound)
	_, err = st.SignedIn(ctx, up.Token)
	want(t, err, nil) // the other device stays signed in
	*now = now.Add(store.SignInLasts)
	_, err = st.SignedIn(ctx, up.Token)
	want(t, err, store.ErrNotFound)
}

func TestRefusals(t *testing.T) {
	s, _, now := setup(t)
	p := newPhone()
	account := p.newAccount(t, s, "Sam").Account

	_, err := s.BeginCreate(ctx, " ")
	want(t, err, ErrName)

	// A copied response can't be sent twice.
	c, err := s.BeginSignIn(ctx)
	want(t, err, nil)
	answer := p.sign(t, site, c)
	_, err = s.FinishSignIn(ctx, c.ID, answer)
	want(t, err, nil)
	_, err = s.FinishSignIn(ctx, c.ID, answer)
	want(t, err, ErrExpired)

	// Nor used for another challenge.
	c, err = s.BeginSignIn(ctx)
	want(t, err, nil)
	_, err = s.FinishSignIn(ctx, c.ID, answer)
	want(t, err, ErrFailed)

	// A look-alike site.
	fake := site
	fake.Origin = "https://mates.example"
	_, err = signInWith(t, s, p, fake)
	want(t, err, ErrFailed)

	// Someone else's phone claiming to be Sam's.
	other := newPhone()
	other.auth.Options.UserHandle = []byte(account.ID)
	_, err = signInWith(t, s, other, site)
	want(t, err, ErrFailed)
	other.key.ID = p.key.ID
	_, err = signInWith(t, s, other, site)
	want(t, err, ErrFailed)

	// Without Face ID.
	p.auth.Options.UserNotVerified = true
	_, err = signInWith(t, s, p, site)
	want(t, err, ErrFailed)
	p.auth.Options.UserNotVerified = false

	// Too slow, and the wrong kind of challenge.
	c, err = s.BeginSignIn(ctx)
	want(t, err, nil)
	answer = p.sign(t, site, c)
	_, err = s.FinishCreate(ctx, c.ID, answer)
	want(t, err, ErrExpired)
	*now = now.Add(store.ChallengeLasts)
	_, err = s.FinishSignIn(ctx, c.ID, answer)
	want(t, err, ErrExpired)
}
