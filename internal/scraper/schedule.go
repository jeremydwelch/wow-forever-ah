package scraper

import "time"

// Poll timing, from the 24h watch (docs/discovery.md, "Update cadence"):
// every house updates exactly hourly, so poll just after the next expected
// update, retry briefly until it lands, and fall back to slow polling if a
// house goes quiet.
const (
	cadence       = time.Hour        // time between a house's updates
	margin        = 2 * time.Minute  // wait after the expected update
	retryEvery    = time.Minute      // while an update is late
	overdueAfter  = 70 * time.Minute // past this, the house counts as overdue
	fallbackEvery = 5 * time.Minute  // overdue, unknown, or after an error
)

// nextAfterChange is when to poll after seeing an update stamped lastModified.
func nextAfterChange(lastModified time.Time) time.Time {
	return lastModified.Add(cadence + margin)
}

// nextAfterNotModified is when to poll after a 304: soon while the update is
// only a little late, slowly once the house is overdue or its last update
// is unknown.
func nextAfterNotModified(now, lastModified time.Time) time.Time {
	if overdue(now, lastModified) {
		return now.Add(fallbackEvery)
	}
	return now.Add(retryEvery)
}

// nextAfterError is when to poll after a failed attempt.
func nextAfterError(now time.Time) time.Time {
	return now.Add(fallbackEvery)
}

// overdue reports whether a house last updated at lastModified has missed
// its hourly update. An unknown last update counts as overdue.
func overdue(now, lastModified time.Time) bool {
	return lastModified.IsZero() || now.Sub(lastModified) > overdueAfter
}
