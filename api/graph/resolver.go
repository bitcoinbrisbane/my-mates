package graph

import (
	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
	"github.com/bitcoinbrisbane/my-mates/api/internal/passkey"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
)

// Resolver is the root of the GraphQL API.
type Resolver struct {
	Store    *store.Store
	Passkeys *passkey.Service
}

func toKinds(ks []cover.Kind) []ClaimKind {
	out := make([]ClaimKind, len(ks))
	for i, k := range ks {
		out[i] = ClaimKind(k)
	}
	return out
}

func toSession(s *store.Session) *ParkingSession {
	if s == nil {
		return nil
	}
	return &ParkingSession{ID: s.ID, Location: s.Location, StartedAt: s.StartedAt, MoveBy: s.MoveBy, EndedAt: s.EndedAt}
}

func toClaim(c store.Claim) *Claim {
	return &Claim{ID: c.ID, MemberID: c.MemberID, SessionID: c.SessionID, Kind: ClaimKind(c.Kind),
		AmountCents: c.AmountCents, PayableCents: c.PayableCents, HappenedAt: c.HappenedAt,
		CreatedAt: c.CreatedAt, Status: ClaimStatus(c.Status), DecidedAt: c.DecidedAt}
}

func toClaims(cs []store.Claim) []*Claim {
	out := make([]*Claim, len(cs))
	for i, c := range cs {
		out[i] = toClaim(c)
	}
	return out
}

func toChallenge(c passkey.Challenge, err error) (*PasskeyChallenge, error) {
	if err != nil {
		return nil, err
	}
	return &PasskeyChallenge{ID: c.ID, Options: c.Options}, nil
}

func toSignIn(s passkey.Session, err error) (*SignIn, error) {
	if err != nil {
		return nil, err
	}
	return &SignIn{Token: s.Token, ExpiresAt: s.Expires, Account: &Account{ID: s.Account.ID, Name: s.Account.Name, Admin: s.Account.Admin}}, nil
}
