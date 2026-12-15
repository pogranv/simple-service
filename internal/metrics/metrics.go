package metrics

import (
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Metrics exported for Prometheus and Grafana.
type Metrics struct {
	requests    *prometheus.CounterVec
	latency     *prometheus.HistogramVec
	anomalies   prometheus.Counter
	anomalyRate prometheus.Gauge
	rps         prometheus.Gauge

	mu    sync.Mutex
	times []time.Time
}

func New(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "HTTP requests by method, path and status.",
		}, []string{"method", "path", "status"}),
		latency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request latency in seconds.",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1},
		}, []string{"path"}),
		anomalies: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "anomaly_total",
			Help: "Anomalies detected by the z-score rule.",
		}),
		anomalyRate: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "anomaly_rate",
			Help: "Anomalies detected during the last minute.",
		}),
		rps: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "rps",
			Help: "Accepted metric events per second.",
		}),
	}
	reg.MustRegister(m.requests, m.latency, m.anomalies, m.anomalyRate, m.rps)
	return m
}

func (m *Metrics) Observe(method, path, status string, seconds float64) {
	m.requests.WithLabelValues(method, path, status).Inc()
	m.latency.WithLabelValues(path).Observe(seconds)
}

func (m *Metrics) SetRPS(v float64) {
	m.rps.Set(v)
}

func (m *Metrics) MarkAnomaly(now time.Time) {
	m.anomalies.Inc()
	m.mu.Lock()
	m.times = append(m.times, now)
	m.pruneLocked(now)
	m.mu.Unlock()
}

func (m *Metrics) Prune(now time.Time) {
	m.mu.Lock()
	m.pruneLocked(now)
	m.mu.Unlock()
}

func (m *Metrics) pruneLocked(now time.Time) {
	cutoff := now.Add(-time.Minute)
	drop := 0
	for drop < len(m.times) && !m.times[drop].After(cutoff) {
		drop++
	}
	m.times = m.times[drop:]
	m.anomalyRate.Set(float64(len(m.times)))
}
