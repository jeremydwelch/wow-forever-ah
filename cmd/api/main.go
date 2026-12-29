// Command api serves the website and its JSON API until it's stopped
// (docs/design/api.md). It only reads, and connects as ah_api.
//
// Environment (real env vars win over the -env file):
//
//	DATABASE_URL     connection string for role ah_api (required)
//	BLIZZARD_REGION  us (default) or eu
//	SITE_PASSWORD    password visitors need (required); set but empty means none
//	WEB_DIR          folder with the built site; without it, only the API is served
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

// routes is the whole site: the API, behind the password if there is one, and
// the web files. The files hold no prices, and the password page is one of them.
func routes(api http.Handler) (http.Handler, error) {
	password, ok := os.LookupEnv("SITE_PASSWORD")
	if !ok {
		return nil, errors.New("SITE_PASSWORD is not set (set it to nothing for a site without a password)")
	}
	if password != "" {
		api = httpapi.RequirePassword(password, api)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	if dir := os.Getenv("WEB_DIR"); dir != "" {
		mux.Handle("/", httpapi.Web(os.DirFS(dir)))
	}
	return mux, nil
}

func serve(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) ([]slog.Attr, error) {
	region, err := config.RegionFromEnv()
	if err != nil {
		return nil, err
	}
	handler, err := routes(httpapi.New(store.NewSite(pool, region), log))
	if err != nil {
		return nil, err
	}
	srv := &http.Server{
		Addr:         ":" + cmp.Or(os.Getenv("PORT"), "8080"),
		Handler:      http.TimeoutHandler(handler, 10*time.Second, `{"error":"took too long"}`),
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
