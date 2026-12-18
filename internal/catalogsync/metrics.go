package catalogsync

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Metrics are the catalog service's Prometheus metrics. A nil *Metrics
// records nothing.
type Metrics struct {
	runs         *prometheus.CounterVec // job runs, by job and result
	lastSuccess  *prometheus.GaugeVec   // unix time of each job's last good run
	items        *prometheus.CounterVec // items fetched, by result
	recipes      prometheus.Counter     // recipes saved
	buildChanges prometheus.Counter     // new static builds after the first
}

// Item results, for the items metric. A saved item counts under its namespace.
const (
	resultMissing = "missing"
	resultInvalid = "invalid"
	resultError   = "error"
)

// NewMetrics creates the metrics and registers them with reg.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		runs: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ah_catalog_job_runs_total", Help: "Job runs, by job and result (ok or error).",
		}, []string{"job", "result"}),
		lastSuccess: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "ah_catalog_job_last_success_timestamp_seconds", Help: "When the job last ran without error.",
		}, []string{"job"}),
		items: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ah_catalog_items_total", Help: "Items fetched, by result: the namespace that had it, missing, invalid or error.",
		}, []string{"result"}),
		recipes: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "ah_catalog_recipes_saved_total", Help: "Recipes saved.",
		}),
		buildChanges: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "ah_catalog_build_changes_total", Help: "New static data builds seen (game updates).",
		}),
	}
	reg.MustRegister(m.runs, m.lastSuccess, m.items, m.recipes, m.buildChanges)
	return m
}

// jobDone records one job run that ended at time at.
func (m *Metrics) jobDone(job string, err error, at time.Time) {
	if m == nil {
		return
	}
	if err != nil {
		m.runs.WithLabelValues(job, "error").Inc()
		return
	}
	m.runs.WithLabelValues(job, "ok").Inc()
	m.lastSuccess.WithLabelValues(job).Set(float64(at.Unix()))
}

func (m *Metrics) item(result string) {
	if m != nil {
		m.items.WithLabelValues(result).Inc()
	}
}

func (m *Metrics) recipe() {
	if m != nil {
		m.recipes.Inc()
	}
}

func (m *Metrics) buildChanged() {
	if m != nil {
		m.buildChanges.Inc()
	}
}
