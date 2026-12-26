package graph

import (
	"context"

	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
	"github.com/bitcoinbrisbane/my-mates/api/internal/passkey"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
)

// Resolver is the root of the GraphQL API.
type Resolver struct {
	Store *store.Store
	// Passkeys is nil until the domain they belong to is set.
	Passkeys *passkey.Service
}

func (r *Resolver) passkeys() (*passkey.Service, error) {
	if r.Passkeys == nil {
		return nil, passkey.ErrOff
	}
	return r.Passkeys, nil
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
	return &ParkingSession{ID: s.ID, Location: s.Location, StartedAt: s.StartedAt, MoveBy: s.MoveBy, EndedAt: s.EndedAt,
		Plate: s.Plate, State: State(s.State), Size: CoverSize(s.Size)}
}

func (r *Resolver) toClaim(c store.Claim) *Claim {
	out := &Claim{ID: c.ID, MemberID: c.MemberID, SessionID: c.SessionID, Kind: ClaimKind(c.Kind),
		AmountCents: c.AmountCents, PayableCents: c.PayableCents, HappenedAt: c.HappenedAt,
		CreatedAt: c.CreatedAt, Status: ClaimStatus(c.Status), DecidedAt: c.DecidedAt, Plate: c.Plate, State: State(c.State),
		Reference: c.Reference, DeclineReason: c.DeclineReason, Issuer: c.Issuer, DueOn: c.DueOn, DaysUntilDue: r.Store.DaysUntilDue(c)}
	if c.PaidAt != nil {
		out.Payment = &Payment{PaidOn: *c.PaidOn, AmountCents: *c.PaidCents, ReceiptNumber: *c.ReceiptNumber, RecordedAt: *c.PaidAt}
	}
	return out
}

func (r *Resolver) toClaims(cs []store.Claim) []*Claim {
	out := make([]*Claim, len(cs))
	for i, c := range cs {
		out[i] = r.toClaim(c)
	}
	return out
}

// member adds what the member has used, their running session and their claims.
func (r *Resolver) member(ctx context.Context, m store.Member, err error) (*Member, error) {
	if err != nil {
		return nil, err
	}
	parks, err := r.Store.ParksUsed(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	used, err := r.Store.ClaimsUsed(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	parked, err := r.Store.Active(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	claims, err := r.Store.Claims(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	return &Member{ID: m.ID, Name: m.Name, Plate: m.Plate, State: State(m.State), Size: CoverSize(m.Size), ParksPerMonth: m.ParksPerMonth,
		ParksUsed: parks, ClaimsUsed: used, ActiveParking: toSession(parked), Claims: r.toClaims(claims)}, nil
}
