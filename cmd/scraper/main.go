// Command scraper polls every WoW Forever auction house hourly and stores
// what changed in the raw schema (PLAN.md §5.3). It connects as ah_scraper.
//
// Environment (real env vars win over the -env file):
//
//	DATABASE_URL            connection string for role ah_scraper (required)
//	BLIZZARD_CLIENT_ID      API credentials (required)
//	BLIZZARD_CLIENT_SECRET
//	BLIZZARD_REGION         us or eu
//	PAYLOAD_DIR             where payload files go (default data/payloads)
//	METRICS_ADDR            address for /metrics and /healthz (default :9101)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/scraper"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

func main() {
	envFile := flag.String("env", ".env", "file to load settings from (real env vars take precedence)")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *envFile, log); err != nil {
		log.Error("scraper failed", "err", err)
		os.Exit(1)
	}
}

// run wires the scraper to the database, the API and the metrics server, and
// runs until ctx is cancelled.
func run(ctx context.Context, envFile string, log *slog.Logger) error {
	if warn, err := config.LoadDotEnv(envFile); err != nil {
		return err
	} else if warn != "" {
		log.Warn(warn)
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	creds, err := config.BlizzardFromEnv()
	if err != nil {
		return err
	}

	pool, err := store.Open(ctx, dbURL, 4)
	if err != nil {
		return err
	}
	defer pool.Close()
	api, err := blizzard.New(creds.Region, creds.ClientID, creds.ClientSecret)
	if err != nil {
		return err
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	cfg := scraper.Config{Payloads: scraper.Payloads{Dir: envOr("PAYLOAD_DIR", "data/payloads")}}
	s := scraper.New(api, store.NewRaw(pool, creds.Region), cfg, scraper.NewMetrics(reg), log)

	srv := &http.Server{Addr: envOr("METRICS_ADDR", ":9101"), Handler: handler(reg, s), ReadHeaderTimeout: 5 * time.Second}
	go serve(srv, log)
	defer shutdown(srv)

	log.Info("scraper starting", "region", creds.Region, "metrics", srv.Addr)
	return s.Run(ctx)
}

// handler serves /metrics and /healthz.
func handler(reg *prometheus.Registry, s *scraper.Scraper) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		if !s.Healthy(time.Now()) {
			http.Error(w, "no successful poll in the last 15 minutes", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	return mux
}

// serve runs the metrics server, logging if it stops unexpectedly.
func serve(srv *http.Server, log *slog.Logger) {
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("metrics server", "err", err)
	}
}

// shutdown stops the metrics server, waiting briefly for open requests.
func shutdown(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

// envOr returns the environment variable key, or def when it's unset.
func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
