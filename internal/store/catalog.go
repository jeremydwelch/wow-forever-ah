package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// Catalog is the catalog service's access to the catalog schema. It
// connects as ah_catalog.
type Catalog struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

// NewCatalog returns catalog-schema access.
func NewCatalog(pool *pgxpool.Pool) *Catalog {
	return &Catalog{pool: pool, q: db.New(pool)}
}

// UnknownItemIDs returns up to max item IDs that are on the AH, in a recipe or
// teach one, but are neither stored nor known to be missing, lowest first.
func (c *Catalog) UnknownItemIDs(ctx context.Context, max int) ([]int32, error) {
	teaching, err := catalog.RecipeItems()
	if err != nil {
		return nil, err
	}
	p := db.UnknownItemIDsParams{MaxIds: clampInt32(max)}
	for recipe, items := range teaching {
		for _, item := range items {
			p.TeachingItems = append(p.TeachingItems, item)
			p.TaughtRecipes = append(p.TaughtRecipes, recipe)
		}
	}
	return c.q.UnknownItemIDs(ctx, p)
}

// MissingItemsDue returns up to max missing item IDs whose retry time is at
// or before now.
func (c *Catalog) MissingItemsDue(ctx context.Context, now time.Time, max int) ([]int32, error) {
	return c.q.MissingItemsDue(ctx, db.MissingItemsDueParams{Now: now, MaxIds: clampInt32(max)})
}

// StaleItemIDs returns up to max stored item IDs fetched before the newest
// build was first seen, before fetchedBefore or before previews were kept,
// lowest first.
func (c *Catalog) StaleItemIDs(ctx context.Context, fetchedBefore time.Time, max int) ([]int32, error) {
	return c.q.StaleItemIDs(ctx, db.StaleItemIDsParams{FetchedBefore: fetchedBefore, MaxIds: clampInt32(max)})
}

// SaveItem stores an item fetched at time at, and forgets that it was missing.
func (c *Catalog) SaveItem(ctx context.Context, it catalog.Item, at time.Time) error {
	return pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		if err := q.UpsertItem(ctx, itemParams(it, at)); err != nil {
			return err
		}
		return q.DeleteMissingItem(ctx, it.ID)
	})
}

// MarkMissing records that item id was found in no namespace at time at, to
// be tried again after retryAfter. A stored copy of the item is deleted, in
// the same transaction: it no longer exists upstream.
func (c *Catalog) MarkMissing(ctx context.Context, id int32, at, retryAfter time.Time) error {
	return pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		if err := q.DeleteItem(ctx, id); err != nil {
			return err
		}
		return q.UpsertMissingItem(ctx, db.UpsertMissingItemParams{ID: id, CheckedAt: at, RetryAfter: retryAfter})
	})
}

// RecordBuild stores a static data build seen at time at. isNew is true the
// first time a build is recorded.
func (c *Catalog) RecordBuild(ctx context.Context, build string, at time.Time) (isNew bool, err error) {
	n, err := c.q.InsertBuild(ctx, db.InsertBuildParams{Build: build, FirstSeen: at})
	return n == 1, err
}

// LatestBuild returns the most recently first-seen build, or "" if none.
func (c *Catalog) LatestBuild(ctx context.Context) (string, error) {
	b, err := c.q.LatestBuild(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return b, err
}

// RecipesSyncedAt returns when build's last complete recipe walk started, or
// the zero time if it had none or isn't recorded.
func (c *Catalog) RecipesSyncedAt(ctx context.Context, build string) (time.Time, error) {
	at, err := c.q.RecipesSyncedAt(ctx, build)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && at == nil) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return *at, nil
}

// MarkRecipesSynced records that build had a complete recipe walk, started at at.
// The build must be recorded first.
func (c *Catalog) MarkRecipesSynced(ctx context.Context, build string, at time.Time) error {
	n, err := c.q.MarkRecipesSynced(ctx, db.MarkRecipesSyncedParams{Build: build, RecipesSyncedAt: &at})
	if err == nil && n == 0 {
		err = fmt.Errorf("build %q is not recorded", build)
	}
	return err
}

// Lock takes the catalog-run lock, so only one run writes at a time, or
// returns ErrLocked.
func (c *Catalog) Lock(ctx context.Context) (unlock func(), err error) {
	return takeLock(ctx, c.pool, catalogLock)
}

// SaveProfession stores a profession fetched at time at.
func (c *Catalog) SaveProfession(ctx context.Context, p catalog.Profession, at time.Time) error {
	return c.q.UpsertProfession(ctx, db.UpsertProfessionParams{
		ID: p.ID, Name: p.Name, Type: p.Type, StaticBuild: p.Build, FetchedAt: at,
	})
}

// SaveSkillTier stores a skill tier fetched at time at. Its profession must
// be saved first.
func (c *Catalog) SaveSkillTier(ctx context.Context, st catalog.SkillTier, at time.Time) error {
	return c.q.UpsertSkillTier(ctx, db.UpsertSkillTierParams{
		ID: st.ID, ProfessionID: st.ProfessionID, Name: st.Name,
		MinSkill: st.MinSkill, MaxSkill: st.MaxSkill, StaticBuild: st.Build, FetchedAt: at,
	})
}

// SaveRecipe stores a recipe fetched at time at and replaces its reagents,
// in one transaction. Its skill tier must be saved first.
func (c *Catalog) SaveRecipe(ctx context.Context, r catalog.Recipe, at time.Time) error {
	return pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		if err := q.UpsertRecipe(ctx, recipeParams(r, at)); err != nil {
			return err
		}
		if err := q.DeleteRecipeReagents(ctx, r.ID); err != nil {
			return err
		}
		for _, rg := range r.Reagents {
			if err := q.InsertRecipeReagent(ctx, db.InsertRecipeReagentParams{RecipeID: r.ID, ItemID: rg.ItemID, Quantity: rg.Quantity}); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteRecipesFetchedBefore deletes the professions, skill tiers and recipes
// fetched before t, in one transaction. It returns how many recipes were that old.
func (c *Catalog) DeleteRecipesFetchedBefore(ctx context.Context, t time.Time) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		var err error
		if n, err = q.DeleteRecipesFetchedBefore(ctx, t); err != nil {
			return err
		}
		if err := q.DeleteSkillTiersFetchedBefore(ctx, t); err != nil {
			return err
		}
		return q.DeleteProfessionsFetchedBefore(ctx, t)
	})
	return n, err
}

// itemParams converts an item to its row.
func itemParams(it catalog.Item, at time.Time) db.UpsertItemParams {
	return db.UpsertItemParams{
		ID: it.ID, Name: it.Name, Quality: it.Quality,
		ItemClassID: it.ClassID, ItemClass: it.Class, ItemSubclassID: it.SubclassID, ItemSubclass: it.Subclass,
		ItemLevel: it.ItemLevel, RequiredLevel: it.RequiredLevel, IsStackable: it.Stackable,
		SellPrice: it.SellPrice, PurchasePrice: it.PurchasePrice, PurchaseQuantity: it.PurchaseQuantity,
		IconUrl: nilIfEmpty(it.IconURL), SourceNamespace: it.Namespace, StaticBuild: it.Build, FetchedAt: at,
		Preview: it.Preview,
	}
}

// recipeParams converts a recipe to its row; a recipe crafting nothing has
// NULL crafted columns.
func recipeParams(r catalog.Recipe, at time.Time) db.UpsertRecipeParams {
	p := db.UpsertRecipeParams{
		ID: r.ID, SkillTierID: r.SkillTierID, Category: r.Category, Name: r.Name,
		StaticBuild: r.Build, FetchedAt: at,
	}
	if r.Crafted != nil {
		p.CraftedItemID = &r.Crafted.ItemID
		p.CraftedMin = &r.Crafted.Min
		p.CraftedMax = &r.Crafted.Max
	}
	return p
}
