package catalogsync

import (
	"context"
	"errors"
	"fmt"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/narrow"
)

// errNotFound means an item is in no static namespace.
var errNotFound = errors.New("item not found in any namespace")

// syncItems fetches items a batch at a time until none are due. It stops
// at the first API or database error; the next run picks up from there.
func (s *Syncer) syncItems(ctx context.Context) error {
	done := map[int32]bool{} // handled this run
	for {
		ids, err := s.itemsDue(ctx)
		if err != nil || len(ids) == 0 {
			return err
		}
		for _, id := range ids {
			if done[id] {
				// Saving or parking an item makes it not due, so this is a bug;
				// stop rather than fetch it forever.
				return fmt.Errorf("item %d is still due after it was fetched", id)
			}
			done[id] = true
			if err := s.syncItem(ctx, id); err != nil {
				return err
			}
			if !s.pause(ctx, s.cfg.Pace) {
				return ctx.Err()
			}
		}
	}
}

// itemsDue returns up to Batch item IDs to fetch: unknown items first, then
// missing items due a retry, then stale items.
func (s *Syncer) itemsDue(ctx context.Context) ([]int32, error) {
	sources := []func(n int) ([]int32, error){
		func(n int) ([]int32, error) { return s.db.UnknownItemIDs(ctx, n) },
		func(n int) ([]int32, error) { return s.db.MissingItemsDue(ctx, s.now(), n) },
		func(n int) ([]int32, error) { return s.db.StaleItemIDs(ctx, s.now().Add(-maxAge), n) },
	}
	var ids []int32
	for _, src := range sources {
		if len(ids) == s.cfg.Batch {
			break
		}
		more, err := src(s.cfg.Batch - len(ids))
		if err != nil {
			return nil, err
		}
		ids = append(ids, more...)
	}
	return ids, nil
}

// syncItem fetches one item and saves it, or parks it as missing. Counts
// go into the summary once the store accepted the result.
func (s *Syncer) syncItem(ctx context.Context, id int32) error {
	it, err := s.fetchItem(ctx, int64(id))
	switch {
	case errors.Is(err, errNotFound):
		return s.park(ctx, id, &s.sum.ItemsMissing)
	case errors.Is(err, narrow.ErrOutOfRange):
		// Parked like a missing item, so it can't block the queue.
		s.log.Warn("skipping item", "id", id, "err", err)
		return s.park(ctx, id, &s.sum.ItemsInvalid)
	case err != nil:
		return fmt.Errorf("item %d: %w", id, err)
	}
	if err := s.db.SaveItem(ctx, it, s.now()); err != nil {
		return err
	}
	s.sum.itemFound(it.Namespace)
	return nil
}

// park marks an item missing, to be retried after MissingRetry, and counts it.
func (s *Syncer) park(ctx context.Context, id int32, count *int) error {
	now := s.now()
	if err := s.db.MarkMissing(ctx, id, now, now.Add(s.cfg.MissingRetry)); err != nil {
		return err
	}
	*count++
	return nil
}

// fetchItem looks an item up in static-forever, then static-classic.
func (s *Syncer) fetchItem(ctx context.Context, id int64) (catalog.Item, error) {
	for _, ns := range []string{s.api.StaticNamespace(), s.api.StaticClassicNamespace()} {
		d, err := s.api.Item(ctx, ns, id)
		if blizzard.IsNotFound(err) {
			continue
		}
		if err != nil {
			return catalog.Item{}, err
		}
		icon, err := s.icon(ctx, ns, d)
		if err != nil {
			return catalog.Item{}, err
		}
		return toItem(d, ns, icon)
	}
	return catalog.Item{}, errNotFound
}

// icon returns an item's icon URL, or "" if it has no media.
func (s *Syncer) icon(ctx context.Context, ns string, d *blizzard.ItemDoc) (string, error) {
	if d.Media == nil || d.Media.ID == 0 {
		return "", nil
	}
	icon, err := s.api.ItemIcon(ctx, ns, d.Media.ID)
	if blizzard.IsNotFound(err) {
		return "", nil
	}
	return icon, err
}
