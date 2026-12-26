// Package auth works out who is calling, from the token they got when they
// signed in with a passkey.
package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
	"github.com/bitcoinbrisbane/my-mates/api/internal/usererr"
)

const (
	ErrSignedOut = usererr.Error("sign in first")
	ErrForbidden = usererr.Error("admins only")
)

type User struct {
	ID, Name string
	Admin    bool
	Token    string // empty for the development headers
}

type key struct{}

func With(ctx context.Context, u User) context.Context { return context.WithValue(ctx, key{}, u) }

func Current(ctx context.Context) (User, error) {
	u, ok := ctx.Value(key{}).(User)
	if !ok || u.ID == "" {
		return User{}, ErrSignedOut
	}
	return u, nil
}

func Admin(ctx context.Context) (User, error) {
	u, err := Current(ctx)
	if err == nil && !u.Admin {
		err = ErrForbidden
	}
	return u, err
}

// Middleware reads "Authorization: Bearer <token>". In development only, it also
// reads X-Dev-User and X-Dev-Admin when there is no token. A token that is wrong
// or has expired counts as signed out.
func Middleware(st *store.Store, dev bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			a, err := st.SignedIn(r.Context(), token)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				log.Printf("checking a sign-in: %v", err)
				http.Error(w, "something went wrong", http.StatusInternalServerError)
				return
			}
			if err == nil {
				r = r.WithContext(With(r.Context(), User{ID: a.ID, Name: a.Name, Admin: a.Admin, Token: token}))
			}
		} else if id := r.Header.Get("X-Dev-User"); dev && id != "" {
			r = r.WithContext(With(r.Context(), User{ID: id, Name: id, Admin: r.Header.Get("X-Dev-Admin") == "true"}))
		}
		next.ServeHTTP(w, r)
	})
}
