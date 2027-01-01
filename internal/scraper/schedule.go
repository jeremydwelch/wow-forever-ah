package scraper

import "time"

// Timing within a run, from the 24h watch (docs/discovery.md, "Update
// cadence"): every house updates exactly hourly, all within about 30 s, at a
// minute that drifts. A run can start at any minute: it takes the newest
// update, and waits only if the next one is due.
const (
	cadence    = time.Hour        // time between a house's updates
	dueEarly   = 10 * time.Minute // count the next update as due this long before the hour is up
	retryLate  = time.Minute      // while an update is late
	retryError = 5 * time.Minute  // after a failed attempt (the client has already retried briefly)
	staleAfter = 12 * time.Hour   // email the owner once a house is this old (deploy/terraform/prod/monitoring.tf)
)

// updateDue reports whether a house last updated at lastModified should have
// a newer update by now, or any moment. An unknown last update counts as due.
func updateDue(now, lastModified time.Time) bool {
	return lastModified.IsZero() || now.Sub(lastModified) >= cadence-dueEarly
}

// retryWait is how long to wait before polling again: err is the last
// attempt's error, nil if the update just isn't there yet.
func retryWait(err error) time.Duration {
	if err != nil {
		return retryError
	}
	return retryLate
}
