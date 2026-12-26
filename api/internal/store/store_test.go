package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
	. "github.com/bitcoinbrisbane/my-mates/api/internal/store"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store/storetest"
)

var ctx = context.Background()

var fines atomic.Int64

const council = "Brisbane City Council"

// submit sends in a claim for a fine from the council, due four weeks after it happened.
func submit(s *Store, member, session string, kind cover.Kind, cents int, at time.Time, reference string) (Claim, error) {
	return s.SubmitClaim(ctx, member, NewClaim{SessionID: session, Kind: kind, AmountCents: cents, HappenedAt: at,
		Issuer: council, Reference: reference, DueOn: at.AddDate(0, 0, 28)})
}

// ref returns the number of a fine nobody has claimed.
func ref() string { return fmt.Sprintf("FINE%d", fines.Add(1)) }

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

	_, err = submit(s, "b", p.ID, cover.Overstay, 110_00, *now, ref())
	want(t, err, ErrNotFound) // someone else's session
	_, err = submit(s, "a", p.ID, cover.Towing, 110_00, *now, ref())
	want(t, err, ErrNotCovered)
	_, err = submit(s, "a", p.ID, cover.Overstay, 110_00, start.Add(-time.Minute), ref())
	want(t, err, ErrOutsidePark)
	_, err = submit(s, "a", p.ID, cover.Overstay, 0, *now, ref())
	want(t, err, ErrBadAmount)

	c, err := submit(s, "a", p.ID, cover.Overstay, 200_00, *now, ref())
	want(t, err, nil)
	if c.PayableCents != 150_00 {
		t.Fatalf("payable %d, want the Small limit", c.PayableCents)
	}
	_, err = submit(s, "a", p.ID, cover.Overstay, 110_00, *now, ref())
	want(t, err, nil)
	_, err = submit(s, "a", p.ID, cover.Overstay, 110_00, *now, ref())
	want(t, err, ErrNoClaimsLeft)

	_, err = s.DecideClaim(ctx, "admin", c.ID, false, "The photo is of another car")
	want(t, err, nil)
	_, err = s.DecideClaim(ctx, "admin", c.ID, true, "")
	want(t, err, ErrDecided)
	_, err = submit(s, "a", p.ID, cover.Overstay, 110_00, *now, ref())
	want(t, err, nil) // a declined claim frees its slot

	open, err := s.Queue(ctx, Pending, 50, 0)
	want(t, err, nil)
	if len(open) != 2 {
		t.Fatalf("%d claims to review, want 2", len(open))
	}
	other, err := s.Claims(ctx, "b")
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
	if n := count(ErrNoClaimsLeft, func() error {
		_, err := submit(s, "a", p.ID, cover.Overstay, 110_00, happened, ref())
		return err
	}); n != cover.ClaimsPerYear {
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

	_, err = submit(s, "a", p.ID, cover.Towing, 600_00, *now, ref())
	want(t, err, ErrNotCovered) // the session started on Small
	c, err := submit(s, "a", p.ID, cover.Overstay, 600_00, *now, ref())
	want(t, err, nil)
	if c.PayableCents != 150_00 || c.Plate != "111 AAA" || c.State != "QLD" {
		t.Fatalf("claim pays %d for %s %s, want the Small limit and the car that was parked", c.PayableCents, c.Plate, c.State)
	}

	_, err = s.EndParking(ctx, "a")
	want(t, err, nil)
	p, err = s.StartParking(ctx, "a", "Park Road", now.Add(time.Hour))
	want(t, err, nil)
	c, err = submit(s, "a", p.ID, cover.Towing, 600_00, *now, ref())
	want(t, err, nil)
	if c.PayableCents != 600_00 || c.Plate != "999 ZZZ" || c.State != "NSW" {
		t.Fatalf("claim pays %d for %s %s, want the new car and cover", c.PayableCents, c.Plate, c.State)
	}
}

func TestClaimHistory(t *testing.T) {
	s, now := setup(t, cover.Small, 10)
	for _, id := range []string{"a", "b"} {
		_, err := s.StartParking(ctx, id, "Park Road", now.Add(time.Hour))
		want(t, err, nil)
	}
	pa, _ := s.Active(ctx, "a")
	pb, _ := s.Active(ctx, "b")
	*now = now.Add(time.Hour)
	fine := NewClaim{SessionID: pa.ID, Kind: cover.Overstay, AmountCents: 110_00, HappenedAt: *now,
		Issuer: "  Brisbane  City Council ", Reference: "qp 1234-5678", DueOn: now.AddDate(0, 0, 28)}
	with := func(change func(*NewClaim)) NewClaim {
		n := fine
		change(&n)
		return n
	}

	_, err := s.SubmitClaim(ctx, "a", with(func(n *NewClaim) { n.Reference = " - " }))
	want(t, err, ErrBadReference)
	_, err = s.SubmitClaim(ctx, "a", with(func(n *NewClaim) { n.Issuer = " B " }))
	want(t, err, ErrBadIssuer)
	_, err = s.SubmitClaim(ctx, "a", with(func(n *NewClaim) { n.DueOn = now.AddDate(0, 0, -1) }))
	want(t, err, ErrBadDueDate)
	c, err := s.SubmitClaim(ctx, "a", fine)
	want(t, err, nil)
	if *c.Reference != "QP12345678" || *c.Issuer != council || !c.DueOn.Equal(time.Date(2027, 1, 21, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("fine %s from %s is due %v", *c.Reference, *c.Issuer, c.DueOn)
	}
	// The same fine again, by the member or by anyone else.
	_, err = s.SubmitClaim(ctx, "a", fine)
	want(t, err, ErrClaimedBefore)
	_, err = s.SubmitClaim(ctx, "b", with(func(n *NewClaim) {
		n.SessionID, n.Issuer, n.Reference = pb.ID, "BRISBANE CITY COUNCIL", "QP-1234 5678"
	}))
	want(t, err, ErrClaimedBefore)
	// Another issuer can use the same number.
	_, err = s.SubmitClaim(ctx, "b", with(func(n *NewClaim) { n.SessionID, n.Issuer = pb.ID, "Logan City Council" }))
	want(t, err, nil)

	today := *now
	_, err = s.RecordPayment(ctx, "alex", c.ID, today, 110_00, "R-1")
	want(t, err, ErrNotApproved)
	_, err = s.DecideClaim(ctx, "alex", c.ID, false, "  ")
	want(t, err, ErrNeedsReason)
	*now = now.Add(time.Hour)
	c, err = s.DecideClaim(ctx, "alex", c.ID, false, "The fine is for another car")
	want(t, err, nil)
	if c.DeclineReason == nil || *c.DeclineReason != "The fine is for another car" {
		t.Fatalf("decline reason is %v", c.DeclineReason)
	}
	if s.DaysUntilDue(c) != nil {
		t.Fatal("a declined claim has nothing due")
	}
	_, err = s.RecordPayment(ctx, "alex", c.ID, today, 110_00, "R-1")
	want(t, err, ErrNotApproved)

	// A declined claim doesn't stop the fine being claimed again.
	c, err = s.SubmitClaim(ctx, "a", with(func(n *NewClaim) { n.HappenedAt = now.Add(-time.Hour) }))
	want(t, err, nil)
	c, err = s.DecideClaim(ctx, "blake", c.ID, true, "Checked against the sign photo")
	want(t, err, nil)
	if c.DeclineReason != nil || c.PaidAt != nil {
		t.Fatalf("approved claim has reason %v, paid %v", c.DeclineReason, c.PaidAt)
	}
	if d := s.DaysUntilDue(c); d == nil || *d != 28 {
		t.Fatalf("due in %v days, want 28", d)
	}
	_, err = s.RecordPayment(ctx, "blake", c.ID, today, 110_00, " ")
	want(t, err, ErrBadReceipt)
	_, err = s.RecordPayment(ctx, "blake", c.ID, today, 0, "R-1")
	want(t, err, ErrBadAmount)
	_, err = s.RecordPayment(ctx, "blake", c.ID, today.AddDate(0, 0, 1), 110_00, "R-1")
	want(t, err, ErrBadPaidOn)
	_, err = s.RecordPayment(ctx, "blake", "nope", today, 110_00, "R-1")
	want(t, err, ErrNotFound)
	*now = now.AddDate(0, 0, 30) // two days late
	if d := s.DaysUntilDue(c); d == nil || *d != -2 {
		t.Fatalf("due in %v days, want -2", d)
	}
	c, err = s.RecordPayment(ctx, "blake", c.ID, now.AddDate(0, 0, -1), 110_00, " R-1 ")
	want(t, err, nil)
	if !c.PaidAt.Equal(*now) || !c.PaidOn.Equal(time.Date(2027, 1, 22, 0, 0, 0, 0, time.UTC)) || *c.PaidCents != 110_00 || *c.ReceiptNumber != "R-1" {
		t.Fatalf("payment is %v on %v, %d cents, receipt %s", c.PaidAt, c.PaidOn, *c.PaidCents, *c.ReceiptNumber)
	}
	if s.DaysUntilDue(c) != nil {
		t.Fatal("a paid claim has nothing due")
	}
	_, err = s.RecordPayment(ctx, "blake", c.ID, *now, 110_00, "R-2")
	want(t, err, ErrAlreadyPaid)

	got, err := s.ClaimHistory(ctx, c.ID)
	want(t, err, nil)
	decided := today.Add(time.Hour)
	wantEvents := []ClaimEvent{
		{Submitted, "a", decided, ""},
		{ApprovedThen, "blake", decided, "Checked against the sign photo"},
		{Paid, "blake", *now, "R-1"},
	}
	if len(got) != len(wantEvents) {
		t.Fatalf("history is %v", got)
	}
	for i, w := range wantEvents {
		if g := got[i]; g.Kind != w.Kind || g.By != w.By || !g.At.Equal(w.At) || g.Note != w.Note {
			t.Errorf("event %d is %v, want %v", i, g, w)
		}
	}
}

// Admins see the claim that is due soonest first, and paid claims last.
func TestQueueOrder(t *testing.T) {
	s, now := setup(t, cover.Small, 10)
	var park [2]Session
	for i, id := range []string{"a", "b"} {
		var err error
		park[i], err = s.StartParking(ctx, id, "Park Road", now.Add(time.Hour))
		want(t, err, nil)
	}
	var ids []string
	for i, days := range []int{20, 5, 10, 1} {
		member := []string{"a", "b"}[i%2]
		c, err := s.SubmitClaim(ctx, member, NewClaim{SessionID: park[i%2].ID, Kind: cover.Overstay, AmountCents: 50_00, HappenedAt: *now,
			Issuer: council, Reference: ref(), DueOn: now.AddDate(0, 0, days)})
		want(t, err, nil)
		_, err = s.DecideClaim(ctx, "alex", c.ID, true, "")
		want(t, err, nil)
		ids = append(ids, c.ID)
		*now = now.Add(time.Minute)
	}
	_, err := s.RecordPayment(ctx, "alex", ids[3], *now, 50_00, "R-9") // the most urgent is paid
	want(t, err, nil)
	got, err := s.Queue(ctx, Approved, 50, 0)
	want(t, err, nil)
	order := []string{ids[1], ids[2], ids[0], ids[3]}
	for i, id := range order {
		if got[i].ID != id {
			t.Fatalf("claim %d in the queue is due %v", i, got[i].DueOn)
		}
	}

	// In pages of three: the first three, then the one that is left.
	n, err := s.QueueCount(ctx, Approved)
	want(t, err, nil)
	page1, err := s.Queue(ctx, Approved, 3, 0)
	want(t, err, nil)
	page2, err := s.Queue(ctx, Approved, 3, 3)
	want(t, err, nil)
	if n != 4 || len(page1) != 3 || len(page2) != 1 || page1[2].ID != order[2] || page2[0].ID != order[3] {
		t.Fatalf("%d claims in pages of %d and %d", n, len(page1), len(page2))
	}
	if n, _ := s.QueueCount(ctx, Pending); n != 0 {
		t.Fatalf("%d pending claims, want none", n)
	}
	all, err := s.Queue(ctx, "", 1000, -5) // a silly page is cut to size
	want(t, err, nil)
	if len(all) != 4 {
		t.Fatalf("%d claims", len(all))
	}

	c, err := s.Claim(ctx, ids[0])
	want(t, err, nil)
	p, err := s.Session(ctx, c.SessionID)
	want(t, err, nil)
	if p.ID != park[0].ID || c.MemberID != "a" {
		t.Fatalf("claim %s is %s's, in session %s", c.ID, c.MemberID, p.ID)
	}
	_, err = s.Claim(ctx, "nope")
	want(t, err, ErrNotFound)
}

// One fine sent in many times at once is taken once.
func TestSameFineAtTheSameTime(t *testing.T) {
	s, now := setup(t, cover.Small, 10)
	var ok atomic.Int64
	var wg sync.WaitGroup
	for _, id := range []string{"a", "b"} {
		p, err := s.StartParking(ctx, id, "Park Road", now.Add(time.Hour))
		want(t, err, nil)
		for range 6 {
			wg.Go(func() {
				_, err := submit(s, id, p.ID, cover.Overstay, 110_00, *now, "SAME-FINE")
				if err == nil {
					ok.Add(1)
				} else if !errors.Is(err, ErrClaimedBefore) {
					t.Errorf("got %v", err)
				}
			})
		}
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Errorf("%d claims accepted for one fine", ok.Load())
	}
}
