// Package catalogsync keeps the catalog schema filled with static game data
// (PLAN.md §5.4): item metadata and icons for every item on the AH or in a
// recipe, professions with their recipes, and the data build they came from.
// It is the only writer of the catalog schema.
package catalogsync

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
)

// API is the part of *blizzard.Client the syncer uses.
type API interface {
	StaticNamespace() string
	StaticClassicNamespace() string
	Item(ctx context.Context, namespace string, id int64) (*blizzard.ItemDoc, error)
	ItemIcon(ctx context.Context, namespace string, mediaID int64) (string, error)
	Professions(ctx context.Context) (*blizzard.ProfessionIndexDoc, error)
	Profession(ctx context.Context, id int64) (*blizzard.ProfessionDoc, error)
	SkillTier(ctx context.Context, professionID, tierID int64) (*blizzard.SkillTierDoc, error)
	Recipe(ctx context.Context, id int64) (*blizzard.RecipeDoc, error)
}

// Store is the part of *store.Catalog the syncer uses.
type Store interface {
	UnknownItemIDs(ctx context.Context, max int) ([]int32, error)
	MissingItemsDue(ctx context.Context, now time.Time, max int) ([]int32, error)
	StaleItemIDs(ctx context.Context, max int) ([]int32, error)
	SaveItem(ctx context.Context, it catalog.Item, at time.Time) error
	MarkMissing(ctx context.Context, id int32, at, retryAfter time.Time) error
	RecordBuild(ctx context.Context, build string, at time.Time) (isNew bool, err error)
	LatestBuild(ctx context.Context) (string, error)
	SaveProfession(ctx context.Context, p catalog.Profession, at time.Time) error
	SaveSkillTier(ctx context.Context, st catalog.SkillTier, at time.Time) error
	SaveRecipe(ctx context.Context, r catalog.Recipe, at time.Time) error
}

// Config tunes the syncer. The zero value of a field means its default.
type Config struct {
	ItemsEvery   time.Duration // look for items to fetch; default 10m
	RecipesEvery time.Duration // walk every profession's recipes; default 24h
	BuildEvery   time.Duration // check the data build; default 1h
	RetryAfter   time.Duration // rerun a failed job after; default 10m
	MissingRetry time.Duration // try an item found nowhere again after; default 7 days
	Batch        int           // item IDs read per query (each scans open listings); default 1000
	MaxPerRun    int           // a run stops after the batch that reaches this many items; default 4000
	Pace         time.Duration // pause after each item or recipe fetched; default 250ms
}

func (c Config) withDefaults() Config {
	def := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	def(&c.ItemsEvery, 10*time.Minute)
	def(&c.RecipesEvery, 24*time.Hour)
	def(&c.BuildEvery, time.Hour)
	def(&c.RetryAfter, 10*time.Minute)
	def(&c.MissingRetry, 7*24*time.Hour)
	def(&c.Pace, 250*time.Millisecond)
	if c.Batch <= 0 {
		c.Batch = 1000
	}
	if c.MaxPerRun <= 0 {
		c.MaxPerRun = 4000
	}
	return c
}

// Syncer runs the catalog jobs.
type Syncer struct {
	api     API
	db      Store
	cfg     Config
	metrics *Metrics
	log     *slog.Logger
	now     func() time.Time
	pause   func(ctx context.Context, d time.Duration) bool

	refreshRecipes chan struct{} // a new build asks for a recipe walk now
	started        time.Time
	lastSuccess    atomic.Int64 // unix nanoseconds of the last job run without error
}

// New returns a syncer. metrics may be nil.
func New(api API, db Store, cfg Config, metrics *Metrics, log *slog.Logger) *Syncer {
	return &Syncer{api: api, db: db, cfg: cfg.withDefaults(), metrics: metrics, log: log,
		now: time.Now, pause: sleep, refreshRecipes: make(chan struct{}, 1)}
}

// healthyWithin: the syncer is unhealthy if no job succeeded for this long.
// The build check runs hourly, so a healthy syncer succeeds at least that often.
const healthyWithin = 90 * time.Minute

// Healthy reports whether a job succeeded recently, or the syncer only just
// started.
func (s *Syncer) Healthy(now time.Time) bool {
	last := time.Unix(0, s.lastSuccess.Load())
	return now.Sub(s.started) < healthyWithin || now.Sub(last) < healthyWithin
}

// job is one of the syncer's periodic tasks.
type job struct {
	name  string
	every time.Duration
	run   func(context.Context) error
	kick  <-chan struct{} // runs the job early; may be nil
}

// Run runs every job on its own timer until ctx is cancelled.
func (s *Syncer) Run(ctx context.Context) error {
	s.started = s.now()
	jobs := []job{
		{name: "build", every: s.cfg.BuildEvery, run: s.checkBuild},
		{name: "items", every: s.cfg.ItemsEvery, run: s.syncItems},
		{name: "recipes", every: s.cfg.RecipesEvery, run: s.syncRecipes, kick: s.refreshRecipes},
	}
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		go func() { defer wg.Done(); s.loop(ctx, j) }()
	}
	wg.Wait()
	return nil
}

// loop runs j now and then again after each interval (sooner after a
// failure, or when kicked), until ctx ends.
func (s *Syncer) loop(ctx context.Context, j job) {
	for {
		wait := j.every
		if err := s.runJob(ctx, j); err != nil {
			wait = min(s.cfg.RetryAfter, j.every)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case <-j.kick:
		}
	}
}

// runJob runs j once, logging and counting the outcome.
func (s *Syncer) runJob(ctx context.Context, j job) error {
	start := s.now()
	err := j.run(ctx)
	if ctx.Err() != nil {
		return err // shutting down: not a failure
	}
	s.metrics.jobDone(j.name, err, s.now())
	if err != nil {
		s.log.Error("job failed", "job", j.name, "err", err)
		return err
	}
	s.log.Info("job done", "job", j.name, "took", s.now().Sub(start).Round(time.Millisecond))
	s.lastSuccess.Store(s.now().UnixNano())
	return nil
}

// sleep waits for d and reports whether ctx is still live.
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
