// Package auth works out who is calling. Passkeys are not built yet: until they
// are, only the development headers exist, and they work only when dev is true.
package auth

import (
	"context"
	"net/http"

	"github.com/bitcoinbrisbane/my-mates/api/internal/usererr"
)

const (
	ErrSignedOut = usererr.Error("sign in first")
	ErrForbidden = usererr.Error("admins only")
)

type User struct {
	ID    string
	Admin bool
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

// Middleware reads X-Dev-User and X-Dev-Admin in development and nothing otherwise.
func Middleware(dev bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.Header.Get("X-Dev-User"); dev && id != "" {
			r = r.WithContext(With(r.Context(), User{ID: id, Admin: r.Header.Get("X-Dev-Admin") == "true"}))
		}
		next.ServeHTTP(w, r)
	})
}
