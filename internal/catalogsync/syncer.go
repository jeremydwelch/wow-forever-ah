// Package catalogsync fills the catalog schema with static game data
// (docs/design/catalog.md): the data build, professions with their recipes, and
// item metadata and icons for every item on the AH or in a recipe. A run
// does only what's needed and then returns; cmd/catalog runs it on demand.
package catalogsync

import (
	"context"
	"log/slog"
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
	StaleItemIDs(ctx context.Context, fetchedBefore time.Time, max int) ([]int32, error)
	SaveItem(ctx context.Context, it catalog.Item, at time.Time) error
	MarkMissing(ctx context.Context, id int32, at, retryAfter time.Time) error
	RecordBuild(ctx context.Context, build string, at time.Time) (isNew bool, err error)
	LatestBuild(ctx context.Context) (string, error)
	RecipesSyncedAt(ctx context.Context, build string) (time.Time, error)
	MarkRecipesSynced(ctx context.Context, build string, at time.Time) error
	SaveProfession(ctx context.Context, p catalog.Profession, at time.Time) error
	SaveSkillTier(ctx context.Context, st catalog.SkillTier, at time.Time) error
	SaveRecipe(ctx context.Context, r catalog.Recipe, at time.Time) error
	DeleteRecipesFetchedBefore(ctx context.Context, t time.Time) (int64, error)
}

// maxAge is the age at which stored data is fetched again. The API terms allow
// 30 days; the job runs weekly, so this leaves room for one missed run.
const maxAge = 15 * 24 * time.Hour

// Config tunes the syncer. The zero value of a field means its default.
type Config struct {
	MissingRetry time.Duration // try an item found nowhere again after; default 7 days
	Batch        int           // item IDs read per query (each scans open listings); default 1000
	Pace         time.Duration // pause after each item or recipe fetched; default 250ms
}

func (c Config) withDefaults() Config {
	if c.MissingRetry <= 0 {
		c.MissingRetry = 7 * 24 * time.Hour
	}
	if c.Batch <= 0 {
		c.Batch = 1000
	}
	if c.Pace <= 0 {
		c.Pace = 250 * time.Millisecond
	}
	return c
}

// Syncer brings the catalog up to date. One Sync at a time.
type Syncer struct {
	api   API
	db    Store
	cfg   Config
	log   *slog.Logger
	now   func() time.Time
	pause func(ctx context.Context, d time.Duration) bool

	sum Summary // of the current Sync
}

// New returns a syncer.
func New(api API, db Store, cfg Config, log *slog.Logger) *Syncer {
	return &Syncer{api: api, db: db, cfg: cfg.withDefaults(), log: log, now: time.Now, pause: sleep}
}

// Sync records the current data build, walks the recipes if this build has had
// no complete walk within maxAge, then fetches every item that is unknown, due
// a retry, or stale (from an older build or past maxAge). It stops at the first API or
// database error. The summary covers what was done, even on error.
func (s *Syncer) Sync(ctx context.Context) (Summary, error) {
	s.sum = Summary{}
	start := s.now()
	err := s.sync(ctx)
	s.sum.Took = s.now().Sub(start)
	return s.sum, err
}

func (s *Syncer) sync(ctx context.Context) error {
	build, err := s.checkBuild(ctx)
	if err != nil {
		return err
	}
	if err := s.syncRecipesFor(ctx, build); err != nil {
		return err
	}
	return s.syncItems(ctx)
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
