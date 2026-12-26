// Command server runs the Mates Parking GraphQL API.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/vektah/gqlparser/v2/gqlerror"

	"github.com/bitcoinbrisbane/my-mates/api/graph"
	"github.com/bitcoinbrisbane/my-mates/api/internal/auth"
	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
	"github.com/bitcoinbrisbane/my-mates/api/internal/passkey"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
	"github.com/bitcoinbrisbane/my-mates/api/internal/usererr"
)

func main() {
	// Development must be asked for, so a forgotten setting leaves it off.
	dev := os.Getenv("APP_ENV") == "development"
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	zone, err := time.LoadLocation("Australia/Brisbane")
	if err != nil {
		log.Fatal(err)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("set DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := store.Open(ctx, url, time.Now, zone)
	if err != nil {
		log.Fatal(err)
	}
	if dev {
		if err := st.PutMember(ctx, store.Member{ID: "sam", Name: "Sam Taylor", Plate: "482 MTE", State: "QLD", Size: cover.Large, ParksPerMonth: 20}); err != nil {
			log.Fatal(err)
		}
	}
	// Passkeys belong to a domain. In development that is localhost, with the
	// website and admin site's own ports. Elsewhere both must be set, or nobody
	// can sign in.
	domain, origins := os.Getenv("PASSKEY_DOMAIN"), strings.Fields(strings.ReplaceAll(os.Getenv("PASSKEY_ORIGINS"), ",", " "))
	if dev && domain == "" {
		domain, origins = "localhost", []string{"http://localhost:5173", "http://localhost:5174"}
	}
	var pk *passkey.Handler
	if domain != "" {
		if pk, err = passkey.New(st, domain, origins); err != nil {
			log.Fatal(err)
		}
	}
	log.Printf("listening on %s (development: %t, passkeys for: %q)", addr, dev, domain)
	srv := &http.Server{Addr: addr, Handler: routes(st, dev, pk), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

// routes takes a nil pk when passkeys are not set up.
func routes(st *store.Store, dev bool, pk *passkey.Handler) http.Handler {
	cfg := graph.Config{Resolvers: &graph.Resolver{Store: st}}
	cfg.Directives.Admin = func(ctx context.Context, _ any, next graphql.Resolver) (any, error) {
		if _, err := auth.Admin(ctx); err != nil {
			return nil, err
		}
		return next(ctx)
	}
	gql := handler.New(graph.NewExecutableSchema(cfg))
	gql.AddTransport(transport.POST{})
	gql.SetErrorPresenter(present)

	mux := http.NewServeMux()
	if dev {
		gql.Use(extension.Introspection{})
		mux.Handle("GET /{$}", playground.Handler("Mates Parking", "/graphql"))
	}
	// The development headers, when allowed, win over a session cookie.
	api := auth.Middleware(dev, gql)
	if pk != nil {
		api = pk.Middleware(api)
		sub := http.NewServeMux()
		pk.Routes(sub)
		mux.Handle("/auth/", pk.Middleware(auth.Middleware(dev, sub)))
	}
	mux.Handle("POST /graphql", http.MaxBytesHandler(api, 1<<20))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := st.Ping(r.Context()); err != nil {
			log.Print(err)
			http.Error(w, "no database", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok\n"))
	})
	return mux
}

// present shows errors about the request and logs the rest, which could hold
// details of the database.
func present(ctx context.Context, err error) *gqlerror.Error {
	out := graphql.DefaultErrorPresenter(ctx, err)
	var safe usererr.Error
	if out.Err == nil || errors.As(err, &safe) {
		return out
	}
	log.Printf("%s: %v", out.Path, err)
	return &gqlerror.Error{Message: "something went wrong", Path: out.Path, Locations: out.Locations}
}
