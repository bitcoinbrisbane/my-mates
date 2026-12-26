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
		{"{me{plate}}", token, "choose your cover first"},
		{"{claims{id}}", token, "admins only"},
		{`mutation{beginSignUp(name:\"Lee\"){options}}`, "", "mates.test"},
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
}

func TestWhoCanSeeWhat(t *testing.T) {
	st := storetest.Open(t, time.Now)
	if err := st.PutMember(context.Background(), store.Member{ID: "sam", Name: "Sam", Plate: "482 MTE", Size: cover.Large, ParksPerMonth: 20}); err != nil {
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
