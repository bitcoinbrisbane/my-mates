package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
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
	dev := routes(store.New(time.Now, time.UTC), true)
	prod := routes(store.New(time.Now, time.UTC), false)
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
