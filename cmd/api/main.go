// Command api serves the website's JSON API until it's stopped
// (docs/design/api.md). It only reads, and connects as ah_api.
//
// Environment (real env vars win over the -env file):
//
//	DATABASE_URL     connection string for role ah_api (required)
//	BLIZZARD_REGION  us (default) or eu
//	PORT             port to listen on, 8080 by default; Cloud Run sets it
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/httpapi"
	"github.com/jeremydwelch/wow-forever-ah/internal/job"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

func main() {
	job.Job{Name: "api", MaxConns: 4, Work: serve}.Main()
}

func serve(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) ([]slog.Attr, error) {
	region, err := config.RegionFromEnv()
	if err != nil {
		return nil, err
	}
	srv := &http.Server{
		Addr:         ":" + cmp.Or(os.Getenv("PORT"), "8080"),
		Handler:      http.TimeoutHandler(httpapi.New(store.NewSite(pool, region), log), 10*time.Second, `{"error":"took too long"}`),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  2 * time.Minute,
	}
	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		// Cloud Run kills it 10 seconds after asking it to stop.
		grace, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		stopped <- srv.Shutdown(grace)
	}()
	log.Info("listening", "addr", srv.Addr, "region", region)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return nil, err
	}
	return nil, <-stopped
}
