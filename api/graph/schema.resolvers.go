package graph

import (
	"context"
	"time"

	"github.com/bitcoinbrisbane/my-mates/api/internal/auth"
	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
)

// StartParking is the resolver for the startParking field.
func (r *mutationResolver) StartParking(ctx context.Context, location string, moveBy time.Time) (*ParkingSession, error) {
	u, err := auth.Current(ctx)
	if err != nil {
		return nil, err
	}
	s, err := r.Store.StartParking(ctx, u.ID, location, moveBy)
	if err != nil {
		return nil, err
	}
	return toSession(&s), nil
}

// EndParking is the resolver for the endParking field.
func (r *mutationResolver) EndParking(ctx context.Context) (*ParkingSession, error) {
	u, err := auth.Current(ctx)
	if err != nil {
		return nil, err
	}
	s, err := r.Store.EndParking(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return toSession(&s), nil
}

// SubmitClaim is the resolver for the submitClaim field.
func (r *mutationResolver) SubmitClaim(ctx context.Context, input ClaimInput) (*Claim, error) {
	u, err := auth.Current(ctx)
	if err != nil {
		return nil, err
	}
	c, err := r.Store.SubmitClaim(ctx, u.ID, input.SessionID, cover.Kind(input.Kind), input.AmountCents, input.HappenedAt)
	if err != nil {
		return nil, err
	}
	return toClaim(c), nil
}

// DecideClaim is the resolver for the decideClaim field.
func (r *mutationResolver) DecideClaim(ctx context.Context, id string, approve bool) (*Claim, error) {
	u, err := auth.Admin(ctx)
	if err != nil {
		return nil, err
	}
	c, err := r.Store.DecideClaim(ctx, u.ID, id, approve)
	if err != nil {
		return nil, err
	}
	return toClaim(c), nil
}

// Plans is the resolver for the plans field.
func (r *queryResolver) Plans(ctx context.Context) ([]*Plan, error) {
	out := []*Plan{}
	for _, p := range cover.Plans {
		plan := &Plan{Size: CoverSize(p.Size), LimitCents: p.LimitCents, Covers: toKinds(p.Covers), ClaimsPerYear: cover.ClaimsPerYear}
		for _, n := range cover.ParksOptions {
			cents, err := p.Price(n)
			if err != nil {
				return nil, err
			}
			plan.Prices = append(plan.Prices, &Price{ParksPerMonth: n, PriceCents: cents})
		}
		out = append(out, plan)
	}
	return out, nil
}

// Me is the resolver for the me field.
func (r *queryResolver) Me(ctx context.Context) (*Member, error) {
	u, err := auth.Current(ctx)
	if err != nil {
		return nil, err
	}
	m, err := r.Store.Member(ctx, u.ID)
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
	claims, err := r.Store.Claims(ctx, m.ID, "")
	if err != nil {
		return nil, err
	}
	return &Member{ID: m.ID, Name: m.Name, Plate: m.Plate, Size: CoverSize(m.Size), ParksPerMonth: m.ParksPerMonth,
		ParksUsed: parks, ClaimsUsed: used, ActiveParking: toSession(parked), Claims: toClaims(claims)}, nil
}

// Claims is the resolver for the claims field.
func (r *queryResolver) Claims(ctx context.Context, status *ClaimStatus) ([]*Claim, error) {
	if _, err := auth.Admin(ctx); err != nil {
		return nil, err
	}
	var want store.ClaimStatus
	if status != nil {
		want = store.ClaimStatus(*status)
	}
	claims, err := r.Store.Claims(ctx, "", want)
	if err != nil {
		return nil, err
	}
	return toClaims(claims), nil
}

// Mutation returns MutationResolver implementation.
func (r *Resolver) Mutation() MutationResolver { return &mutationResolver{r} }

// Query returns QueryResolver implementation.
func (r *Resolver) Query() QueryResolver { return &queryResolver{r} }

type mutationResolver struct{ *Resolver }
type queryResolver struct{ *Resolver }
