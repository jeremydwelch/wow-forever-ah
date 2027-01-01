// Package scraper polls every auction house once and stores what changed in
// the raw schema (docs/design/scraper.md). It records facts only: no inference.
package scraper

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/job"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// API is the part of *blizzard.Client the scraper uses.
type API interface {
	Region() string
	DynamicNamespace() string
	Get(ctx context.Context, path, namespace string, ifModifiedSince time.Time) (*blizzard.Response, error)
	Rulesets(ctx context.Context) ([]blizzard.Entry, error)
	Ruleset(ctx context.Context, id int64) (blizzard.Ruleset, error)
	AuctionHouses(ctx context.Context, rs blizzard.Entry) ([]auction.House, error)
}

// Store is the part of *store.Raw the scraper uses.
type Store interface {
	UpsertRuleset(ctx context.Context, rulesetID int64, name, status string, at time.Time) error
	UpsertHouse(ctx context.Context, h auction.House, at time.Time) (int16, error)
	OpenListings(ctx context.Context, houseKey int16, kind auction.Kind) (map[int64]auction.Listing, error)
	RecentRowCounts(ctx context.Context, houseKey int16, kind auction.Kind, n int) ([]int, error)
	LatestLastModified(ctx context.Context, houseKey int16, kind auction.Kind) (time.Time, error)
	SaveSnapshot(ctx context.Context, s store.SnapshotWrite) (int64, error)
	EnsurePartitions(ctx context.Context, now time.Time, days int) ([]string, error)
	ApplyRetention(ctx context.Context) ([]string, error)
}

// Config tunes the scraper. The zero value of a field means its default.
type Config struct {
	RulesetID   int64         // ruleset to list houses and fetch through; default 2 (Normal)
	Concurrency int           // fetches at once; default 3
	Patience    time.Duration // how long a run waits for late updates; default 15m
	Payloads    Payloads      // where payload files go; Keep defaults to 7 days
}

func (c Config) withDefaults() Config {
	if c.RulesetID == 0 {
		c.RulesetID = 2
	}
	if c.Concurrency <= 0 {
		c.Concurrency = 3
	}
	if c.Patience <= 0 {
		c.Patience = 15 * time.Minute
	}
	if c.Payloads.Keep <= 0 {
		c.Payloads.Keep = 7 * 24 * time.Hour
	}
	return c
}

// Scraper polls auction houses and stores snapshots.
type Scraper struct {
	api   API
	store Store
	cfg   Config
	log   *slog.Logger
	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration) bool // false once ctx is done
	sem   chan struct{}                                   // limits concurrent fetches
}

// New returns a scraper.
func New(api API, st Store, cfg Config, log *slog.Logger) *Scraper {
	cfg = cfg.withDefaults()
	return &Scraper{api: api, store: st, cfg: cfg, log: log, now: time.Now, sleep: job.Sleep,
		sem: make(chan struct{}, cfg.Concurrency)}
}

// Run makes one pass: it gets this hour's update of every house, waiting up
// to Patience for late ones, then cleans up old data. It fails if any
// endpoint or any cleanup step did; what succeeded is stored either way.
func (s *Scraper) Run(ctx context.Context) (Summary, error) {
	start := s.now()
	// First, because listings can't be stored without today's partition.
	if err := s.ensurePartitions(ctx, start); err != nil {
		return Summary{}, err
	}
	targets, err := s.discover(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("discovering houses: %w", err)
	}
	sum := s.updateAll(ctx, targets, start.Add(s.cfg.Patience))
	if err := s.saveRulesets(ctx); err != nil {
		s.log.Warn("saving rulesets failed", "err", err) // no price depends on them
	}
	err = errors.Join(sum.err(), s.cleanUp(ctx))
	sum.Took = s.now().Sub(start)
	return sum, err
}

// discover lists the configured ruleset's houses, records them and returns one target
// per house and kind.
func (s *Scraper) discover(ctx context.Context) ([]target, error) {
	now := s.now()
	houses, err := s.api.AuctionHouses(ctx, blizzard.Entry{ID: s.cfg.RulesetID})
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
		for _, k := range auction.Kinds {
			targets = append(targets, target{house: h, key: key, kind: k})
		}
	}
	return targets, nil
}

// saveRulesets records every ruleset's name and status. One that fails doesn't
// stop the others.
func (s *Scraper) saveRulesets(ctx context.Context) error {
	entries, err := s.api.Rulesets(ctx)
	if err != nil {
		return fmt.Errorf("listing rulesets: %w", err)
	}
	var errs []error
	for _, e := range entries {
		rs, err := s.api.Ruleset(ctx, e.ID)
		if err == nil {
			err = s.saveRuleset(ctx, rs)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("ruleset %d: %w", e.ID, err))
		}
	}
	return errors.Join(errs...)
}

// saveRuleset stores what it can, and fails if a part is missing, which means we
// misread the document.
func (s *Scraper) saveRuleset(ctx context.Context, rs blizzard.Ruleset) error {
	if err := s.store.UpsertRuleset(ctx, rs.ID, rs.Name, rs.Status, s.now()); err != nil {
		return err
	}
	if rs.Name == "" || rs.Status == "" {
		return fmt.Errorf("no name or status in the document: %+v", rs)
	}
	return nil
}

// updateAll updates every target, waiting for late ones until deadline.
func (s *Scraper) updateAll(ctx context.Context, targets []target, deadline time.Time) Summary {
	outcomes := make([]outcome, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Go(func() { outcomes[i] = s.update(ctx, t, deadline) })
	}
	wg.Wait()
	var sum Summary
	for _, o := range outcomes {
		sum.add(o)
	}
	return sum
}

// update polls one target until it has the current hour's update, or
// deadline is too close to try again. Polls are conditional on the newest
// update already stored, so running again never stores one twice.
func (s *Scraper) update(ctx context.Context, t target, deadline time.Time) outcome {
	lastModified, err := s.store.LatestLastModified(ctx, t.key, t.kind)
	if err != nil {
		s.log.Error("loading last update", "target", t, "err", err)
		return failed
	}
	result := upToDate
	for {
		r, err := s.pollLimited(ctx, t, lastModified)
		s.logPoll(t, r, err)
		if r.changed {
			result, lastModified = updated, r.lastModified
		}
		noStamp := r.changed && lastModified.IsZero() // can't tell which hour it was
		if err == nil && (noStamp || !updateDue(s.now(), lastModified)) {
			return result
		}
		wait := retryWait(err)
		if s.now().Add(wait).After(deadline) {
			return s.giveUp(t, lastModified, err)
		}
		if !s.sleep(ctx, wait) {
			return s.giveUp(t, lastModified, ctx.Err())
		}
	}
}

// giveUp logs a target whose update never arrived. err is the last attempt's.
func (s *Scraper) giveUp(t target, lastModified time.Time, err error) outcome {
	if err != nil {
		s.log.Error("giving up", "target", t, "err", err)
		return failed
	}
	age := s.now().Sub(lastModified)
	s.log.Warn("update is late", "target", t, "last_modified", lastModified, "age", age.Round(time.Second).String())
	if age >= staleAfter {
		return stale
	}
	return late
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

// logPoll logs a poll that failed or stored a snapshot.
func (s *Scraper) logPoll(t target, r pollResult, err error) {
	switch {
	case err != nil:
		s.log.Warn("poll failed", "target", t, "err", err)
	case r.changed:
		s.log.Info("snapshot", "target", t, "id", r.snapshotID, "rows", r.rows, "duplicates", r.duplicates, "status", r.status,
			"inserted", r.inserted, "closed", r.closed, "last_modified", r.lastModified)
	}
}

// ensurePartitions creates the partitions for today and the next two days.
func (s *Scraper) ensurePartitions(ctx context.Context, now time.Time) error {
	created, err := s.store.EnsurePartitions(ctx, now, 3)
	if err != nil {
		return fmt.Errorf("ensuring partitions: %w", err)
	}
	if len(created) > 0 {
		s.log.Info("created partitions", "partitions", created)
	}
	return nil
}

// cleanUp applies retention and prunes payload files. Each step runs even if
// the other fails.
func (s *Scraper) cleanUp(ctx context.Context) error {
	dropped, err := s.store.ApplyRetention(ctx)
	if err != nil {
		err = fmt.Errorf("applying retention: %w", err)
	} else if len(dropped) > 0 {
		s.log.Info("dropped partitions", "partitions", dropped)
	}
	return errors.Join(err, s.prunePayloads())
}

// prunePayloads deletes old payload files, unless something else does.
func (s *Scraper) prunePayloads() error {
	if s.cfg.Payloads.NoPrune {
		return nil
	}
	n, err := s.cfg.Payloads.Prune(s.now())
	if n > 0 {
		s.log.Info("pruned payload files", "files", n)
	}
	return err
}
