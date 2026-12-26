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

func TestWhoCanSeeWhat(t *testing.T) {
	st := storetest.Open(t, time.Now)
	if err := st.PutMember(context.Background(), store.Member{ID: "sam", Plate: "482 MTE", State: "QLD", Size: cover.Large, ParksPerMonth: 20}); err != nil {
		t.Fatal(err)
	}
	dev, prod := routes(st, true), routes(st, false)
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
	h := routes(st, true)
	st.Close()
	got := post(t, h, "{me{plate}}", "sam", "")
	if !strings.Contains(got, "something went wrong") || strings.Contains(got, "pool") {
		t.Errorf("got %s", got)
	}
	if got := post(t, h, "{nope}", "", ""); !strings.Contains(got, "Cannot query field") {
		t.Errorf("a mistake in the query should be explained, got %s", got)
	}
}
