package scraper

import (
	"fmt"
	"log/slog"
	"time"
)

// outcome is how one endpoint's part of a run ended.
type outcome int

const (
	updated  outcome = iota // stored this hour's update
	upToDate                // nothing new, and nothing due
	late                    // the update didn't arrive in time
	failed                  // every attempt ended in an error
)

// Summary counts a run's endpoints (a house's regular or commodity
// listings) by outcome.
type Summary struct {
	Updated, UpToDate, Late, Failed int
	Took                            time.Duration
}

// add counts one endpoint.
func (s *Summary) add(o outcome) {
	switch o {
	case updated:
		s.Updated++
	case upToDate:
		s.UpToDate++
	case late:
		s.Late++
	case failed:
		s.Failed++
	}
}

// err is why the run counts as failed, if it does. Late updates don't fail a
// run: that's the API's doing, and running again wouldn't help.
func (s Summary) err() error {
	if s.Failed == 0 {
		return nil
	}
	return fmt.Errorf("%d endpoints failed", s.Failed)
}

// LogValue logs the summary as a group.
func (s Summary) LogValue() slog.Value {
	return slog.GroupValue(slog.Int("updated", s.Updated), slog.Int("up_to_date", s.UpToDate),
		slog.Int("late", s.Late), slog.Int("failed", s.Failed), slog.Int("took_seconds", int(s.Took.Round(time.Second).Seconds())))
}
