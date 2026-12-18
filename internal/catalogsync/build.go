package catalogsync

import (
	"context"
	"errors"
	"fmt"
)

// checkBuild records the static data build the API is serving, read from
// the profession index (a small document that carries it). A build seen
// for the first time after an earlier one is a game update: every item is
// then stale (StaleItemIDs) and the recipes are walked again now.
func (s *Syncer) checkBuild(ctx context.Context) error {
	idx, err := s.api.Professions(ctx)
	if err != nil {
		return fmt.Errorf("profession index: %w", err)
	}
	build := idx.Build()
	if build == "" {
		return errors.New("profession index has no versioned namespace in its links")
	}
	prev, err := s.db.LatestBuild(ctx)
	if err != nil {
		return err
	}
	isNew, err := s.db.RecordBuild(ctx, build, s.now())
	if err != nil || !isNew {
		return err
	}
	if prev == "" {
		s.log.Info("first static build recorded", "build", build)
		return nil
	}
	s.onNewBuild(prev, build)
	return nil
}

// onNewBuild refreshes the catalog after a game update and asks an admin
// to re-check the hand-kept vendor item list.
func (s *Syncer) onNewBuild(prev, build string) {
	s.log.Warn("static build changed: refreshing the catalog; re-check the vendor item list with `probe reagents`",
		"from", prev, "to", build)
	s.metrics.buildChanged()
	select {
	case s.refreshRecipes <- struct{}{}:
	default: // a refresh is already pending
	}
}
