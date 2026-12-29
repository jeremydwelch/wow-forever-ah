// Package job is the shared startup of the run-once jobs (cmd/scraper,
// cmd/catalog, cmd/analyzer) and of cmd/api: settings, JSON logs, signals, the database and the exit code.
package job

import (
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// Job is one run-once command.
type Job struct {
	Name     string // for the log, e.g. "scraper"
	MaxConns int32  // database connections
	// Work does the job. It returns what to log as "run finished", nil if it
	// never got started, even with an error. Returning store.ErrLocked skips
	// the run without failing it.
	Work func(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) (summary []slog.Attr, err error)
}

// Main runs the job, and exits 1 if it failed.
func (j Job) Main() {
	envFile := flag.String("env", ".env", "file to load settings from (real env vars take precedence)")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := j.run(ctx, *envFile, os.Stdout)
	stop()
	if err != nil {
		os.Exit(1)
	}
}

// run runs the job and logs how it ended to out.
func (j Job) run(ctx context.Context, envFile string, out io.Writer) error {
	log := slog.New(slog.NewJSONHandler(out, nil))
	summary, err := j.work(ctx, envFile, log)
	if summary != nil {
		log.LogAttrs(ctx, slog.LevelInfo, "run finished", summary...)
	}
	if errors.Is(err, store.ErrLocked) {
		log.Warn("skipped", "reason", err)
		return nil
	}
	if err != nil {
		log.Error(j.Name+" failed", "err", err)
	}
	return err
}

// work loads the settings, connects to the database and calls Work.
func (j Job) work(ctx context.Context, envFile string, log *slog.Logger) ([]slog.Attr, error) {
	warn, err := config.LoadDotEnv(envFile)
	if err != nil {
		return nil, err
	}
	if warn != "" {
		log.Warn(warn)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}
	pool, err := store.Open(ctx, url, j.MaxConns)
	if err != nil {
		return nil, err
	}
	defer pool.Close()
	return j.Work(ctx, pool, log)
}
