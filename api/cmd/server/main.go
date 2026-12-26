// Command server runs the Mates Parking GraphQL API.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"

	"github.com/bitcoinbrisbane/my-mates/api/graph"
	"github.com/bitcoinbrisbane/my-mates/api/internal/auth"
	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
	"github.com/bitcoinbrisbane/my-mates/api/internal/store"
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
	log.Printf("listening on %s (development: %t)", addr, dev)
	srv := &http.Server{Addr: addr, Handler: routes(store.New(time.Now, zone), dev), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func routes(st *store.Store, dev bool) http.Handler {
	cfg := graph.Config{Resolvers: &graph.Resolver{Store: st}}
	cfg.Directives.Admin = func(ctx context.Context, _ any, next graphql.Resolver) (any, error) {
		if _, err := auth.Admin(ctx); err != nil {
			return nil, err
		}
		return next(ctx)
	}
	gql := handler.New(graph.NewExecutableSchema(cfg))
	gql.AddTransport(transport.POST{})

	mux := http.NewServeMux()
	if dev {
		gql.Use(extension.Introspection{})
		mux.Handle("GET /{$}", playground.Handler("Mates Parking", "/graphql"))
		st.PutMember(store.Member{ID: "sam", Name: "Sam Taylor", Plate: "482 MTE", Size: cover.Large, ParksPerMonth: 20})
	}
	mux.Handle("POST /graphql", http.MaxBytesHandler(auth.Middleware(dev, gql), 1<<20))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	return mux
}
