package catalogsync

import (
	"context"
	"errors"
	"fmt"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/narrow"
)

// syncRecipesFor walks the recipes unless build had a complete walk within
// maxAge. After a complete walk it deletes what the walk didn't save, because
// the API no longer has it.
func (s *Syncer) syncRecipesFor(ctx context.Context, build string) error {
	start := s.now()
	last, err := s.db.RecipesSyncedAt(ctx, build)
	if err != nil || start.Sub(last) < maxAge {
		return err
	}
	s.sum.RecipesWalked = true
	if err := s.syncRecipes(ctx); err != nil {
		return err
	}
	if s.sum.RecipesSaved == 0 {
		return errors.New("recipe walk found no recipes; keeping the stored ones")
	}
	if s.sum.RecipesDeleted, err = s.db.DeleteRecipesFetchedBefore(ctx, start); err != nil {
		return err
	}
	return s.db.MarkRecipesSynced(ctx, build, start)
}

// syncRecipes walks professions -> skill tiers -> recipes and saves each,
// parents first. A document that 404s or doesn't fit the catalog is logged
// and skipped; any other error stops the walk.
func (s *Syncer) syncRecipes(ctx context.Context) error {
	idx, err := s.api.Professions(ctx)
	if err != nil {
		return fmt.Errorf("profession index: %w", err)
	}
	seen := map[int64]bool{} // recipes already saved in this walk
	for _, p := range idx.Professions {
		if isTestProfession(p.Name) {
			continue
		}
		if err := s.syncProfession(ctx, p.ID, seen); err != nil {
			return err
		}
	}
	return nil
}

// syncProfession saves one profession and walks its skill tiers.
func (s *Syncer) syncProfession(ctx context.Context, id int64, seen map[int64]bool) error {
	d, err := s.api.Profession(ctx, id)
	if err != nil {
		return s.skip(err, "profession", id)
	}
	p, err := toProfession(d)
	if err != nil {
		return s.skip(err, "profession", id)
	}
	if err := s.db.SaveProfession(ctx, p, s.now()); err != nil {
		return err
	}
	for _, t := range d.SkillTiers {
		if err := s.syncSkillTier(ctx, p.ID, t.ID, seen); err != nil {
			return err
		}
	}
	return nil
}

// syncSkillTier saves one skill tier and the recipes in its categories. A
// recipe listed twice is saved once, under the first category it's in.
func (s *Syncer) syncSkillTier(ctx context.Context, professionID int32, tierID int64, seen map[int64]bool) error {
	d, err := s.api.SkillTier(ctx, int64(professionID), tierID)
	if err != nil {
		return s.skip(err, "skill tier", tierID)
	}
	st, err := toSkillTier(d, professionID)
	if err != nil {
		return s.skip(err, "skill tier", tierID)
	}
	if err := s.db.SaveSkillTier(ctx, st, s.now()); err != nil {
		return err
	}
	for _, cat := range d.Categories {
		for _, r := range cat.Recipes {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			if err := s.syncRecipe(ctx, st.ID, cat.Name, r.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// syncRecipe saves one recipe with its reagents, leaving out and logging any
// with no quantity.
func (s *Syncer) syncRecipe(ctx context.Context, tierID int32, category string, id int64) error {
	d, err := s.api.Recipe(ctx, id)
	if err != nil {
		return s.skip(err, "recipe", id)
	}
	used, unused := splitReagents(d.Reagents)
	for _, rg := range unused {
		s.log.Warn("leaving out reagent with no quantity", "recipe", id, "item", rg.Reagent.ID, "quantity", rg.Quantity)
	}
	d.Reagents = used
	r, err := toRecipe(d, tierID, category)
	if err != nil {
		return s.skip(err, "recipe", id)
	}
	if err := s.db.SaveRecipe(ctx, r, s.now()); err != nil {
		return err
	}
	s.sum.RecipesSaved++
	if !s.pause(ctx, s.cfg.Pace) {
		return ctx.Err()
	}
	return nil
}

// skip decides what a failed fetch or conversion means for the walk: a 404
// or bad document is logged and skipped (nil), anything else stops it.
func (s *Syncer) skip(err error, what string, id int64) error {
	if blizzard.IsNotFound(err) || errors.Is(err, narrow.ErrOutOfRange) {
		s.log.Warn("skipping", "what", what, "id", id, "err", err)
		s.sum.RecipesSkipped++
		return nil
	}
	return fmt.Errorf("%s %d: %w", what, id, err)
}
