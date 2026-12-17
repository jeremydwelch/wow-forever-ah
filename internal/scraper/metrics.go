package scraper

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Metrics are the scraper's Prometheus metrics.
type Metrics struct {
	polls       *prometheus.CounterVec // by kind and result
	lastSuccess *prometheus.GaugeVec   // unix time of the last good poll, by house and kind
	snapshots   *prometheus.CounterVec // by kind and status
	versions    *prometheus.CounterVec // listing versions inserted or closed, by kind
}

// Poll results, for the polls metric.
const (
	resultChanged     = "changed"
	resultNotModified = "not_modified"
	resultError       = "error"
)

// NewMetrics creates the metrics and registers them with reg.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		polls: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ah_scraper_polls_total", Help: "Polls of an auctions endpoint, by result.",
		}, []string{"kind", "result"}),
		lastSuccess: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "ah_scraper_last_success_timestamp_seconds", Help: "When the endpoint was last polled without error.",
		}, []string{"house", "kind"}),
		snapshots: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ah_scraper_snapshots_total", Help: "Snapshots stored, by status.",
		}, []string{"kind", "status"}),
		versions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ah_scraper_listing_versions_total", Help: "Listing versions inserted or closed.",
		}, []string{"kind", "change"}),
	}
	reg.MustRegister(m.polls, m.lastSuccess, m.snapshots, m.versions)
	return m
}

// observe records the outcome of one poll at time at.
func (m *Metrics) observe(t target, r pollResult, err error, at time.Time) {
	kind := t.kind.String()
	switch {
	case err != nil:
		m.polls.WithLabelValues(kind, resultError).Inc()
		return
	case !r.changed:
		m.polls.WithLabelValues(kind, resultNotModified).Inc()
	default:
		m.polls.WithLabelValues(kind, resultChanged).Inc()
		m.snapshots.WithLabelValues(kind, r.status).Inc()
		m.versions.WithLabelValues(kind, "inserted").Add(float64(r.inserted))
		m.versions.WithLabelValues(kind, "closed").Add(float64(r.closed))
	}
	m.lastSuccess.WithLabelValues(strconv.FormatInt(t.house.HouseID, 10), kind).Set(float64(at.Unix()))
}
