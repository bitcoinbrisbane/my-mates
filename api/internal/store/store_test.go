package store_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
	. "github.com/bitcoinbrisbane/my-mates/api/internal/store"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store/storetest"
)

var ctx = context.Background()

func setup(t *testing.T, size cover.Size, parks int) (*Store, *time.Time) {
	now := time.Date(2026, 12, 24, 4, 15, 0, 0, time.UTC)
	s := storetest.Open(t, func() time.Time { return now })
	for _, id := range []string{"a", "b"} {
		want(t, s.PutMember(ctx, Member{ID: id, State: "QLD", Size: size, ParksPerMonth: parks}), nil)
	}
	return s, &now
}

func want(t *testing.T, got, err error) {
	t.Helper()
	if !errors.Is(got, err) {
		t.Fatalf("got %v, want %v", got, err)
	}
}

func TestParkingAllowance(t *testing.T) {
	s, now := setup(t, cover.Small, 1)
	_, err := s.StartParking(ctx, "a", "Park Road", now.Add(-time.Minute))
	want(t, err, ErrBadTimes)
	_, err = s.StartParking(ctx, "a", "Park Road", now.Add(time.Hour))
	want(t, err, nil)
	_, err = s.StartParking(ctx, "a", "Park Road", now.Add(time.Hour))
	want(t, err, ErrAlreadyParked)
	_, err = s.EndParking(ctx, "a")
	want(t, err, nil)
	_, err = s.StartParking(ctx, "a", "Park Road", now.Add(time.Hour))
	want(t, err, ErrNoParksLeft)
	*now = now.AddDate(0, 0, 10) // the next month
	_, err = s.StartParking(ctx, "a", "Park Road", now.Add(time.Hour))
	want(t, err, nil)
}

func TestClaimRules(t *testing.T) {
	s, now := setup(t, cover.Small, 10)
	p, err := s.StartParking(ctx, "a", "Park Road", now.Add(time.Hour))
	want(t, err, nil)
	start := *now
	*now = now.Add(2 * time.Hour)

	_, err = s.SubmitClaim(ctx, "b", p.ID, cover.Overstay, 110_00, *now)
	want(t, err, ErrNotFound) // someone else's session
	_, err = s.SubmitClaim(ctx, "a", p.ID, cover.Towing, 110_00, *now)
	want(t, err, ErrNotCovered)
	_, err = s.SubmitClaim(ctx, "a", p.ID, cover.Overstay, 110_00, start.Add(-time.Minute))
	want(t, err, ErrOutsidePark)
	_, err = s.SubmitClaim(ctx, "a", p.ID, cover.Overstay, 0, *now)
	want(t, err, ErrBadAmount)

	c, err := s.SubmitClaim(ctx, "a", p.ID, cover.Overstay, 200_00, *now)
	want(t, err, nil)
	if c.PayableCents != 150_00 {
		t.Fatalf("payable %d, want the Small limit", c.PayableCents)
	}
	_, err = s.SubmitClaim(ctx, "a", p.ID, cover.Overstay, 110_00, *now)
	want(t, err, nil)
	_, err = s.SubmitClaim(ctx, "a", p.ID, cover.Overstay, 110_00, *now)
	want(t, err, ErrNoClaimsLeft)

	_, err = s.DecideClaim(ctx, "admin", c.ID, false)
	want(t, err, nil)
	_, err = s.DecideClaim(ctx, "admin", c.ID, true)
	want(t, err, ErrDecided)
	_, err = s.SubmitClaim(ctx, "a", p.ID, cover.Overstay, 110_00, *now)
	want(t, err, nil) // a declined claim frees its slot

	open, err := s.Claims(ctx, "", Pending)
	want(t, err, nil)
	if len(open) != 2 {
		t.Fatalf("%d claims to review, want 2", len(open))
	}
	other, err := s.Claims(ctx, "b", "")
	want(t, err, nil)
	if len(other) != 0 {
		t.Fatalf("b can see %d of a's claims", len(other))
	}
}

// Many requests at once must not get past the limits.
func TestAtTheSameTime(t *testing.T) {
	s, now := setup(t, cover.Small, 10)
	moveBy, happened := now.Add(time.Hour), *now
	count := func(refusal error, do func() error) int64 {
		var ok atomic.Int64
		var wg sync.WaitGroup
		for range 12 {
			wg.Go(func() {
				if err := do(); err == nil {
					ok.Add(1)
				} else if !errors.Is(err, refusal) {
					t.Errorf("got %v, want %v", err, refusal)
				}
			})
		}
		wg.Wait()
		return ok.Load()
	}
	if n := count(ErrAlreadyParked, func() error { _, err := s.StartParking(ctx, "a", "Park Road", moveBy); return err }); n != 1 {
		t.Errorf("%d sessions started, want 1", n)
	}
	p, err := s.Active(ctx, "a")
	want(t, err, nil)
	if n := count(ErrNoClaimsLeft, func() error { _, err := s.SubmitClaim(ctx, "a", p.ID, cover.Overstay, 110_00, happened); return err }); n != cover.ClaimsPerYear {
		t.Errorf("%d claims accepted, want %d", n, cover.ClaimsPerYear)
	}
}

func TestSignUp(t *testing.T) {
	s, _ := setup(t, cover.Small, 10)
	ok := Member{ID: "c", Name: "  Kim   Lee ", Plate: " 482  mte ", State: "QLD", Size: cover.Medium, ParksPerMonth: 20}
	for _, c := range []struct {
		change func(*Member)
		err    error
	}{
		{func(m *Member) { m.Name = " " }, ErrBadName},
		{func(m *Member) { m.Plate = "482-MTE" }, ErrBadPlate},
		{func(m *Member) { m.Plate = "ABCDE12345" }, ErrBadPlate},
		{func(m *Member) { m.State = "QUEENSLAND" }, ErrBadState},
		{func(m *Member) { m.Size = "HUGE" }, cover.ErrUnknownPlan},
		{func(m *Member) { m.ParksPerMonth = 15 }, cover.ErrUnknownPlan},
	} {
		m := ok
		c.change(&m)
		_, err := s.SignUp(ctx, m)
		want(t, err, c.err)
	}
	m, err := s.SignUp(ctx, ok)
	want(t, err, nil)
	if m.Name != "Kim Lee" || m.Plate != "482 MTE" {
		t.Fatalf("got %q with plate %q", m.Name, m.Plate)
	}
	_, err = s.SignUp(ctx, ok)
	want(t, err, ErrAlreadyMember)
}

// A claim is judged on the car and cover its session started with.
func TestChangesAfterParking(t *testing.T) {
	s, now := setup(t, cover.Small, 10)
	_, err := s.SetCar(ctx, "a", "111 AAA", "QLD")
	want(t, err, nil)
	p, err := s.StartParking(ctx, "a", "Park Road", now.Add(time.Hour))
	want(t, err, nil)
	*now = now.Add(2 * time.Hour)

	_, err = s.ChangeCover(ctx, "a", cover.Large, 15)
	want(t, err, cover.ErrUnknownPlan)
	_, err = s.ChangeCover(ctx, "nobody", cover.Large, 40)
	want(t, err, ErrNotFound)
	m, err := s.ChangeCover(ctx, "a", cover.Large, 40)
	want(t, err, nil)
	_, err = s.SetCar(ctx, "a", "999 zzz", "NSW")
	want(t, err, nil)
	if m.Size != cover.Large || m.ParksPerMonth != 40 {
		t.Fatalf("cover is %s with %d parks", m.Size, m.ParksPerMonth)
	}

	_, err = s.SubmitClaim(ctx, "a", p.ID, cover.Towing, 600_00, *now)
	want(t, err, ErrNotCovered) // the session started on Small
	c, err := s.SubmitClaim(ctx, "a", p.ID, cover.Overstay, 600_00, *now)
	want(t, err, nil)
	if c.PayableCents != 150_00 || c.Plate != "111 AAA" || c.State != "QLD" {
		t.Fatalf("claim pays %d for %s %s, want the Small limit and the car that was parked", c.PayableCents, c.Plate, c.State)
	}

	_, err = s.EndParking(ctx, "a")
	want(t, err, nil)
	p, err = s.StartParking(ctx, "a", "Park Road", now.Add(time.Hour))
	want(t, err, nil)
	c, err = s.SubmitClaim(ctx, "a", p.ID, cover.Towing, 600_00, *now)
	want(t, err, nil)
	if c.PayableCents != 600_00 || c.Plate != "999 ZZZ" || c.State != "NSW" {
		t.Fatalf("claim pays %d for %s %s, want the new car and cover", c.PayableCents, c.Plate, c.State)
	}
}
