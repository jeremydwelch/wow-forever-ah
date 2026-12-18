package catalogsync

import (
	"fmt"
	"io"
	"time"
)

// Summary is what one Sync did.
type Summary struct {
	Build         string // data build the API serves
	PreviousBuild string // set when Build is new and replaced it
	NewBuild      bool

	RecipesWalked  bool // false when this build's recipes were already synced
	RecipesSaved   int
	RecipesSkipped int // 404s and bad documents (professions, tiers or recipes)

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

// Print writes the summary for a person to read.
func (s Summary) Print(w io.Writer, forever, classic string) {
	fmt.Fprintf(w, "catalog sync took %s\n", s.Took.Round(time.Second))
	fmt.Fprintf(w, "  build    %s\n", s.buildLine())
	fmt.Fprintf(w, "  recipes  %s\n", s.recipesLine())
	fmt.Fprintf(w, "  items    %d fetched: %d from %s, %d from %s, %d missing, %d invalid\n",
		s.ItemsFetched(), s.ItemsFound[forever], forever, s.ItemsFound[classic], classic, s.ItemsMissing, s.ItemsInvalid)
}

func (s Summary) buildLine() string {
	switch {
	case s.Build == "":
		return "unknown (not checked)"
	case s.NewBuild && s.PreviousBuild != "":
		return fmt.Sprintf("%s (NEW, was %s: items refreshed; re-check the vendor item list with `probe reagents`)", s.Build, s.PreviousBuild)
	case s.NewBuild:
		return s.Build + " (first seen)"
	}
	return s.Build + " (unchanged)"
}

func (s Summary) recipesLine() string {
	if !s.RecipesWalked {
		return "already synced for this build"
	}
	return fmt.Sprintf("walked: %d saved, %d skipped", s.RecipesSaved, s.RecipesSkipped)
}
