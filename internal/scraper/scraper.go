// Package scraper polls every auction house hourly and stores what changed
// in the raw schema (PLAN.md §5.3). It records facts only: no inference.
package scraper

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/ingest"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// API is the part of *blizzard.Client the scraper uses.
type API interface {
	Region() string
	DynamicNamespace() string
	Get(ctx context.Context, path, namespace string, ifModifiedSince time.Time) (*blizzard.Response, error)
	AuctionHouses(ctx context.Context, rs blizzard.Entry) ([]blizzard.House, error)
}

// Store is the part of *store.Raw the scraper uses.
type Store interface {
	UpsertRuleset(ctx context.Context, rs blizzard.Entry, at time.Time) error
	UpsertHouse(ctx context.Context, h blizzard.House, at time.Time) (int16, error)
	OpenListings(ctx context.Context, houseKey int16, kind blizzard.Kind) (map[int64]ingest.Listing, error)
	RecentRowCounts(ctx context.Context, houseKey int16, kind blizzard.Kind, n int) ([]int, error)
	LatestLastModified(ctx context.Context, houseKey int16, kind blizzard.Kind) (time.Time, error)
	SaveSnapshot(ctx context.Context, s store.SnapshotWrite) (int64, error)
	EnsurePartitions(ctx context.Context, now time.Time, days int) ([]string, error)
	ApplyRetention(ctx context.Context) ([]string, error)
}

// Config tunes the scraper. The zero value of a field means its default.
type Config struct {
	RulesetID   int64         // ruleset to list houses and fetch through; default 2 (Normal)
	Concurrency int           // fetches at once; default 3
	Rediscover  time.Duration // how often to re-read the house list; default 24h
	Maintenance time.Duration // partitions, retention, payload pruning; default 1h
	Payloads    Payloads      // where payload files go; Keep defaults to 7 days
}

func (c Config) withDefaults() Config {
	if c.RulesetID == 0 {
		c.RulesetID = 2
	}
	if c.Concurrency <= 0 {
		c.Concurrency = 3
	}
	if c.Rediscover <= 0 {
		c.Rediscover = 24 * time.Hour
	}
	if c.Maintenance <= 0 {
		c.Maintenance = time.Hour
	}
	if c.Payloads.Keep <= 0 {
		c.Payloads.Keep = 7 * 24 * time.Hour
	}
	return c
}

// Scraper polls auction houses and stores snapshots.
type Scraper struct {
	api     API
	store   Store
	cfg     Config
	metrics *Metrics
	log     *slog.Logger
	now     func() time.Time
	sem     chan struct{} // limits concurrent fetches

	started     time.Time
	lastSuccess atomic.Int64 // unix nanoseconds of the last good poll
}

// New returns a scraper. metrics may be nil.
func New(api API, st Store, cfg Config, metrics *Metrics, log *slog.Logger) *Scraper {
	cfg = cfg.withDefaults()
	return &Scraper{api: api, store: st, cfg: cfg, metrics: metrics, log: log, now: time.Now,
		sem: make(chan struct{}, cfg.Concurrency)}
}

// healthyWithin: the scraper is unhealthy if no poll succeeded for this long.
const healthyWithin = 15 * time.Minute

// Healthy reports whether a poll succeeded recently, or the scraper only
// just started.
func (s *Scraper) Healthy(now time.Time) bool {
	last := time.Unix(0, s.lastSuccess.Load())
	return now.Sub(s.started) < healthyWithin || now.Sub(last) < healthyWithin
}

// Run polls until ctx is cancelled. It re-reads the house list every
// Rediscover interval, restarting the watchers.
func (s *Scraper) Run(ctx context.Context) error {
	s.started = s.now()
	for ctx.Err() == nil {
		targets, err := s.discover(ctx)
		if err != nil {
			s.log.Error("discovering houses", "err", err)
			sleep(ctx, fallbackEvery)
			continue
		}
		s.log.Info("watching", "endpoints", len(targets))
		cycle, cancel := context.WithTimeout(ctx, s.cfg.Rediscover)
		s.watchAll(cycle, targets)
		cancel()
	}
	return nil
}

// discover lists the ruleset's houses, records them and returns one target
// per house and kind.
func (s *Scraper) discover(ctx context.Context) ([]target, error) {
	now := s.now()
	rs := blizzard.Entry{ID: s.cfg.RulesetID}
	if err := s.store.UpsertRuleset(ctx, rs, now); err != nil {
		return nil, err
	}
	houses, err := s.api.AuctionHouses(ctx, rs)
	if err != nil {
		return nil, err
	}
	if len(houses) == 0 {
		return nil, errors.New("no auction houses listed")
	}
	var targets []target
	for _, h := range houses {
		key, err := s.store.UpsertHouse(ctx, h, now)
		if err != nil {
			return nil, fmt.Errorf("house %d: %w", h.HouseID, err)
		}
		for _, k := range blizzard.Kinds {
			targets = append(targets, target{house: h, key: key, kind: k})
		}
	}
	return targets, nil
}

// watchAll runs maintenance and one watcher per target until ctx ends.
func (s *Scraper) watchAll(ctx context.Context, targets []target) {
	var wg sync.WaitGroup
	wg.Add(1 + len(targets))
	go func() { defer wg.Done(); s.maintain(ctx) }()
	for _, t := range targets {
		go func() { defer wg.Done(); s.watch(ctx, t) }()
	}
	wg.Wait()
}

// watch polls one target whenever it's due, until ctx ends. The first poll
// is immediate and conditional on the newest update already stored.
func (s *Scraper) watch(ctx context.Context, t target) {
	lastModified, err := s.store.LatestLastModified(ctx, t.key, t.kind)
	if err != nil {
		s.log.Error("loading last update", "target", t, "err", err)
	}
	next := s.now()
	for sleep(ctx, next.Sub(s.now())) {
		r, err := s.pollLimited(ctx, t, lastModified)
		s.record(t, r, err)
		next = s.nextPoll(r, err, lastModified)
		if err == nil {
			lastModified = r.lastModified
		}
	}
}

// pollLimited polls once the concurrency limit allows.
func (s *Scraper) pollLimited(ctx context.Context, t target, lastModified time.Time) (pollResult, error) {
	select {
	case s.sem <- struct{}{}:
	case <-ctx.Done():
		return pollResult{}, ctx.Err()
	}
	defer func() { <-s.sem }()
	return s.poll(ctx, t, lastModified)
}

// nextPoll is when to poll a target again after a poll's outcome.
func (s *Scraper) nextPoll(r pollResult, err error, lastModified time.Time) time.Time {
	now := s.now()
	switch {
	case err != nil:
		return nextAfterError(now)
	case r.changed && !r.lastModified.IsZero():
		return nextAfterChange(r.lastModified)
	case r.changed: // no Last-Modified header: nothing to anchor the hour to
		return now.Add(fallbackEvery)
	}
	return nextAfterNotModified(now, lastModified)
}

// record logs and counts one poll's outcome.
func (s *Scraper) record(t target, r pollResult, err error) {
	now := s.now()
	if s.metrics != nil {
		s.metrics.observe(t, r, err, now)
	}
	switch {
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		return
	case err != nil:
		s.log.Warn("poll failed", "target", t, "err", err)
		return
	case r.changed:
		s.log.Info("snapshot", "target", t, "id", r.snapshotID, "rows", r.rows, "status", r.status,
			"inserted", r.inserted, "closed", r.closed, "last_modified", r.lastModified)
	}
	s.lastSuccess.Store(now.UnixNano())
}

// maintain keeps partitions ahead, applies retention and prunes payload
// files, now and then every Maintenance interval, until ctx ends.
func (s *Scraper) maintain(ctx context.Context) {
	for {
		s.maintainOnce(ctx)
		if !sleep(ctx, s.cfg.Maintenance) {
			return
		}
	}
}

// maintainOnce runs each maintenance step, logging failures.
func (s *Scraper) maintainOnce(ctx context.Context) {
	now := s.now()
	if created, err := s.store.EnsurePartitions(ctx, now, 3); err != nil {
		s.log.Error("ensuring partitions", "err", err)
	} else if len(created) > 0 {
		s.log.Info("created partitions", "partitions", created)
	}
	if dropped, err := s.store.ApplyRetention(ctx); err != nil {
		s.log.Error("applying retention", "err", err)
	} else if len(dropped) > 0 {
		s.log.Info("dropped partitions", "partitions", dropped)
	}
	if n, err := s.cfg.Payloads.Prune(now); err != nil {
		s.log.Error("pruning payloads", "err", err)
	} else if n > 0 {
		s.log.Info("pruned payload files", "files", n)
	}
}

// sleep waits for d (returning at once if d <= 0) and reports whether ctx is
// still live.
func sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
