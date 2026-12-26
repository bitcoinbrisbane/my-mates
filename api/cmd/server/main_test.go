package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
	"github.com/bitcoinbrisbane/my-mates/api/internal/passkey"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store/storetest"
)

func post(t *testing.T, h http.Handler, query, user, admin string) string {
	t.Helper()
	r := httptest.NewRequest("POST", "/graphql", strings.NewReader(`{"query":"`+query+`"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Dev-User", user)
	r.Header.Set("X-Dev-Admin", admin)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	b, _ := io.ReadAll(w.Body)
	return string(b)
}

func testKeys(t *testing.T, st *store.Store) *passkey.Service {
	t.Helper()
	keys, err := passkey.New(st, "mates.test", []string{"https://mates.test"})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestTokens(t *testing.T) {
	ctx := context.Background()
	st := storetest.Open(t, time.Now)
	token, _, err := st.CreateAccount(ctx, store.Account{ID: "kim", Name: "Kim"}, []byte("key"), []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	h := routes(st, testKeys(t, st), "TEAM.app", false)
	ask := func(query, token string) string {
		r := httptest.NewRequest("POST", "/graphql", strings.NewReader(`{"query":"`+query+`"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Body.String()
	}
	for _, c := range []struct{ query, token, want string }{
		{"{account{name}}", token, `"Kim"`},
		{"{account{name}}", "wrong", `"account":null`},
		{"{me{plate}}", token, "not found"},
		{`mutation{signUp(input:{name:\"Kim\",plate:\"1 kim\",state:NSW,size:SMALL,parksPerMonth:10}){id plate}}`, token, `"id":"kim","plate":"1 KIM"`},
		{"{claims{id}}", token, "admins only"},
		{`mutation{beginCreatePasskey(name:\"Lee\"){options}}`, "", "mates.test"},
		{"mutation{signOut}", token, "true"},
		{"{account{name}}", token, `"account":null`},
	} {
		if got := ask(c.query, c.token); !strings.Contains(got, c.want) {
			t.Errorf("%s: got %s, want %s", c.query, got, c.want)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/.well-known/apple-app-site-association", nil))
	if !strings.Contains(w.Body.String(), `"apps":["TEAM.app"]`) {
		t.Errorf("got %s", w.Body)
	}

	// With no domain set, everything but signing in works.
	h = routes(st, nil, "", false)
	if got := ask("mutation{beginSignIn{id}}", ""); !strings.Contains(got, "isn't set up yet") {
		t.Errorf("got %s", got)
	}
	if got := ask("{plans{size}}", ""); !strings.Contains(got, "SMALL") {
		t.Errorf("got %s", got)
	}
}

func TestWhoCanSeeWhat(t *testing.T) {
	st := storetest.Open(t, time.Now)
	if err := st.PutMember(context.Background(), store.Member{ID: "sam", Plate: "482 MTE", State: "QLD", Size: cover.Large, ParksPerMonth: 20}); err != nil {
		t.Fatal(err)
	}
	keys := testKeys(t, st)
	dev, prod := routes(st, keys, "", true), routes(st, keys, "", false)
	for _, c := range []struct {
		name               string
		h                  http.Handler
		query, user, admin string
		want               string
	}{
		{"plans are public", prod, "{plans{size}}", "", "", `"SMALL"`},
		{"member", dev, "{me{plate}}", "sam", "", "482 MTE"},
		{"signed out", dev, "{me{plate}}", "", "", "sign in first"},
		{"member asks for the claims queue", dev, "{claims{id}}", "sam", "", "admins only"},
		{"admin", dev, "{claims{id}}", "alex", "true", `"claims":[]`},
		{"sign up", dev, "mutation{signUp(input:{name:\\\"Kim\\\",plate:\\\"1 kim\\\",state:NSW,size:SMALL,parksPerMonth:10}){plate state claimsUsed}}", "kim", "", `"plate":"1 KIM","state":"NSW","claimsUsed":0`},
		{"sign up signed out", dev, "mutation{signUp(input:{name:\\\"Kim\\\",plate:\\\"1 kim\\\",state:NSW,size:SMALL,parksPerMonth:10}){id}}", "", "", "sign in first"},
		{"change car", dev, "mutation{setCar(plate:\\\"77 abc\\\",state:VIC){plate state}}", "kim", "", `"plate":"77 ABC","state":"VIC"`},
		{"change cover", dev, "mutation{changeCover(size:LARGE,parksPerMonth:40){size parksPerMonth}}", "kim", "", `"size":"LARGE","parksPerMonth":40`},
		{"no such price", dev, "mutation{changeCover(size:LARGE,parksPerMonth:41){size}}", "kim", "", "no plan with that size"},
		{"development headers do nothing in production", prod, "{claims{id}}", "alex", "true", "sign in first"},
	} {
		if got := post(t, c.h, c.query, c.user, c.admin); !strings.Contains(got, c.want) {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestDatabaseErrorsStayPrivate(t *testing.T) {
	st := storetest.Open(t, time.Now)
	h := routes(st, testKeys(t, st), "", true)
	st.Close()
	got := post(t, h, "{me{plate}}", "sam", "")
	if !strings.Contains(got, "something went wrong") || strings.Contains(got, "pool") {
		t.Errorf("got %s", got)
	}
	if got := post(t, h, "{nope}", "", ""); !strings.Contains(got, "Cannot query field") {
		t.Errorf("a mistake in the query should be explained, got %s", got)
	}
}

// A member sees why a claim was declined and when it was paid, but not who decided.
func TestClaimFromBothSides(t *testing.T) {
	st := storetest.Open(t, time.Now)
	ctx := context.Background()
	if err := st.PutMember(ctx, store.Member{ID: "sam", Plate: "482 MTE", State: "QLD", Size: cover.Large, ParksPerMonth: 20}); err != nil {
		t.Fatal(err)
	}
	p, err := st.StartParking(ctx, "sam", "Park Road", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	h := routes(st, testKeys(t, st), "", true)
	submit := "mutation{submitClaim(input:{sessionId:\\\"" + p.ID + "\\\",kind:OVERSTAY,amountCents:11000,happenedAt:\\\"" +
		time.Now().Format(time.RFC3339Nano) + "\\\",issuer:\\\"Brisbane City Council\\\",reference:\\\"QP 77\\\",dueOn:\\\"" +
		time.Now().AddDate(0, 0, 28).Format(time.DateOnly) + "\\\"}){id reference plate daysUntilDue}}"
	got := post(t, h, submit, "sam", "")
	if !strings.Contains(got, `"reference":"QP77","plate":"482 MTE","daysUntilDue":2`) {
		t.Fatalf("got %s", got)
	}
	id := got[strings.Index(got, `"id":"`)+6:][:36]
	decide := "mutation{decideClaim(id:\\\"" + id + "\\\",approve:false%s){status declineReason}}"
	for _, c := range []struct{ name, query, user, admin, want string }{
		{"the same fine again", submit, "sam", "", "already been claimed"},
		{"member decides", strings.Replace(decide, "%s", "", 1), "sam", "", "admins only"},
		{"decline with no reason", strings.Replace(decide, "%s", "", 1), "alex", "true", "say why"},
		{"decline", strings.Replace(decide, "%s", `,reason:\"Wrong car\"`, 1), "alex", "true", `"status":"DECLINED","declineReason":"Wrong car"`},
		{"pay a declined claim", "mutation{recordPayment(input:{claimId:\\\"" + id + "\\\",paidOn:\\\"2026-01-01\\\",amountCents:11000,receiptNumber:\\\"X\\\"}){id}}", "alex", "true", "only an approved claim"},
		{"member reads the reason", "{me{claims{declineReason issuer payment{paidOn}}}}", "sam", "", `"declineReason":"Wrong car","issuer":"Brisbane City Council","payment":null`},
		{"member asks who decided", "{me{claims{history{by}}}}", "sam", "", "admins only"},
		{"admin reads the history", "{claims{history{kind by note}}}", "alex", "true", `{"kind":"DECLINED","by":"alex","note":"Wrong car"}`},
	} {
		if got := post(t, h, c.query, c.user, c.admin); !strings.Contains(got, c.want) {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}

	// Approved, then paid to the council.
	got = post(t, h, strings.Replace(submit, "QP 77", "QP 78", 1), "sam", "")
	id = got[strings.Index(got, `"id":"`)+6:][:36]
	if got := post(t, h, "mutation{decideClaim(id:\\\""+id+"\\\",approve:true){status}}", "alex", "true"); !strings.Contains(got, "APPROVED") {
		t.Fatalf("got %s", got)
	}
	today := time.Now().UTC().Format(time.DateOnly)
	pay := "mutation{recordPayment(input:{claimId:\\\"" + id + "\\\",paidOn:\\\"" + today + "\\\",amountCents:11000,receiptNumber:\\\"BCC-5\\\"}){daysUntilDue payment{paidOn amountCents receiptNumber}}}"
	if got, want := post(t, h, pay, "alex", "true"), `"daysUntilDue":null,"payment":{"paidOn":"`+today+`","amountCents":11000,"receiptNumber":"BCC-5"}`; !strings.Contains(got, want) {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := post(t, h, pay, "alex", "true"); !strings.Contains(got, "already been paid") {
		t.Errorf("paid twice: got %s", got)
	}
	if got := post(t, h, pay, "sam", ""); !strings.Contains(got, "admins only") {
		t.Errorf("member records a payment: got %s", got)
	}
}
