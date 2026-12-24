package catalogsync

import (
	"log/slog"
	"time"
)

// Summary is what one Sync did.
type Summary struct {
	Build         string // data build the API serves
	PreviousBuild string // set when Build is new and replaced it
	NewBuild      bool

	RecipesWalked  bool // false when this build's recipes were synced recently
	RecipesSaved   int
	RecipesSkipped int   // 404s and bad documents (professions, tiers or recipes)
	RecipesDeleted int64 // stored, but not saved by this walk

	ItemsFound   map[string]int // saved, by the namespace that had them
	ItemsMissing int            // in no namespace; retried later
	ItemsInvalid int            // bad documents; parked like missing items

	Took time.Duration
}

// itemFound counts an item saved from namespace ns.
func (s *Summary) itemFound(ns string) {
	if s.ItemsFound == nil {
		s.ItemsFound = map[string]int{}
	}
	s.ItemsFound[ns]++
}

// ItemsFetched is how many items were looked up.
func (s Summary) ItemsFetched() int {
	n := s.ItemsMissing + s.ItemsInvalid
	for _, c := range s.ItemsFound {
		n += c
	}
	return n
}

// LogValue logs the summary as a group.
func (s Summary) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("build", s.Build), slog.Bool("new_build", s.NewBuild),
		slog.Bool("recipes_walked", s.RecipesWalked), slog.Int("recipes_saved", s.RecipesSaved), slog.Int("recipes_skipped", s.RecipesSkipped),
		slog.Int64("recipes_deleted", s.RecipesDeleted),
		slog.Int("items_fetched", s.ItemsFetched()), slog.Any("items_found", s.ItemsFound),
		slog.Int("items_missing", s.ItemsMissing), slog.Int("items_invalid", s.ItemsInvalid),
		slog.Int("took_seconds", int(s.Took.Round(time.Second).Seconds())))
}
