package store

import (
	"errors"
	"testing"
	"time"

	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
)

func setup(size cover.Size, parks int) (*Store, *time.Time) {
	now := time.Date(2026, 12, 24, 4, 15, 0, 0, time.UTC)
	s := New(func() time.Time { return now }, time.UTC)
	s.PutMember(Member{ID: "a", Size: size, ParksPerMonth: parks})
	s.PutMember(Member{ID: "b", Size: size, ParksPerMonth: parks})
	return s, &now
}

func want(t *testing.T, got, err error) {
	t.Helper()
	if !errors.Is(got, err) {
		t.Fatalf("got %v, want %v", got, err)
	}
}

func TestParkingAllowance(t *testing.T) {
	s, now := setup(cover.Small, 1)
	_, err := s.StartParking("a", "Park Road", now.Add(-time.Minute))
	want(t, err, ErrBadTimes)
	_, err = s.StartParking("a", "Park Road", now.Add(time.Hour))
	want(t, err, nil)
	_, err = s.StartParking("a", "Park Road", now.Add(time.Hour))
	want(t, err, ErrAlreadyParked)
	_, err = s.EndParking("a")
	want(t, err, nil)
	_, err = s.StartParking("a", "Park Road", now.Add(time.Hour))
	want(t, err, ErrNoParksLeft)
	*now = now.AddDate(0, 0, 10) // the next month
	_, err = s.StartParking("a", "Park Road", now.Add(time.Hour))
	want(t, err, nil)
}

func TestClaimRules(t *testing.T) {
	s, now := setup(cover.Small, 10)
	p, _ := s.StartParking("a", "Park Road", now.Add(time.Hour))
	start := *now
	*now = now.Add(2 * time.Hour)

	_, err := s.SubmitClaim("b", p.ID, cover.Overstay, 110_00, *now)
	want(t, err, ErrNotFound) // someone else's session
	_, err = s.SubmitClaim("a", p.ID, cover.Towing, 110_00, *now)
	want(t, err, ErrNotCovered)
	_, err = s.SubmitClaim("a", p.ID, cover.Overstay, 110_00, start.Add(-time.Minute))
	want(t, err, ErrOutsidePark)
	_, err = s.SubmitClaim("a", p.ID, cover.Overstay, 0, *now)
	want(t, err, ErrBadAmount)

	c, err := s.SubmitClaim("a", p.ID, cover.Overstay, 200_00, *now)
	want(t, err, nil)
	if c.PayableCents != 150_00 {
		t.Fatalf("payable %d, want the Small limit", c.PayableCents)
	}
	_, err = s.SubmitClaim("a", p.ID, cover.Overstay, 110_00, *now)
	want(t, err, nil)
	_, err = s.SubmitClaim("a", p.ID, cover.Overstay, 110_00, *now)
	want(t, err, ErrNoClaimsLeft)

	_, err = s.DecideClaim("admin", c.ID, false)
	want(t, err, nil)
	_, err = s.DecideClaim("admin", c.ID, true)
	want(t, err, ErrDecided)
	_, err = s.SubmitClaim("a", p.ID, cover.Overstay, 110_00, *now)
	want(t, err, nil) // a declined claim frees its slot
}
