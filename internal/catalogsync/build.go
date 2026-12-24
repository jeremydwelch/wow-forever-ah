package catalogsync

import (
	"context"
	"errors"
	"fmt"
)

// checkBuild records the static data build the API is serving, read from
// the profession index (a small document that carries it), and returns it.
// A build seen for the first time makes every stored item stale
// (StaleItemIDs) and has no recipe walk yet, so both are refreshed.
func (s *Syncer) checkBuild(ctx context.Context) (string, error) {
	idx, err := s.api.Professions(ctx)
	if err != nil {
		return "", fmt.Errorf("profession index: %w", err)
	}
	build := idx.Build()
	if build == "" {
		return "", errors.New("profession index has no versioned namespace in its links")
	}
	prev, err := s.db.LatestBuild(ctx)
	if err != nil {
		return "", err
	}
	isNew, err := s.db.RecordBuild(ctx, build, s.now())
	if err != nil {
		return "", err
	}
	s.sum.Build, s.sum.NewBuild = build, isNew
	if isNew {
		s.sum.PreviousBuild = prev
	}
	if isNew && prev != "" {
		s.log.Warn("new game build: re-check the vendor item list with `probe reagents`", "build", build, "previous", prev)
	}
	return build, nil
}
