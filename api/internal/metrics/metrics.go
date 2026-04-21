// Package metrics holds Prometheus instruments for the API service. The HTTP
// instrumentation middleware below labels every request with route + method +
// status, so dashboards can break down latency / error rate by endpoint.
package metrics

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "api_http_requests_total",
		Help: "HTTP requests handled by the API.",
	}, []string{"route", "method", "code"})

	HTTPDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "api_http_request_duration_seconds",
		Help:    "Latency of HTTP requests handled by the API.",
		Buckets: prometheus.ExponentialBuckets(0.001, 2, 14),
	}, []string{"route"})

	CacheLookups = promauto.NewCounter(prometheus.CounterOpts{
		Name: "api_cache_lookups_total",
		Help: "API in-process / Redis cache lookups attempted.",
	})

	CacheHits = promauto.NewCounter(prometheus.CounterOpts{
		Name: "api_cache_hits_total",
		Help: "API cache lookups that returned a value.",
	})

	WSSubscribers = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "ws_subscribers_total",
		Help: "Currently connected WebSocket subscribers.",
	})

	WSMessages = promauto.NewCounter(prometheus.CounterOpts{
		Name: "ws_messages_total",
		Help: "Total WebSocket payloads delivered to clients.",
	})

	WSDropped = promauto.NewCounter(prometheus.CounterOpts{
		Name: "ws_dropped_total",
		Help: "WebSocket payloads dropped due to slow consumers.",
	})
)

// statusRecorder captures the response status code so we can tag the metric.
type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (s *statusRecorder) WriteHeader(c int) {
	s.code = c
	s.ResponseWriter.WriteHeader(c)
}

// Hijack delegates to the wrapped ResponseWriter when it supports hijacking.
// Without this, gorilla/websocket would fail the upgrade on /ws because the
// underlying http.ResponseWriter is hidden behind our recorder.
func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := s.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, errors.New("response writer does not implement http.Hijacker")
}

// Flush forwards to the underlying writer when supported, so SSE and other
// streaming endpoints behave correctly under the metrics middleware.
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Instrument wraps an HTTP handler with Prometheus counters/histograms. Routes
// are sourced from chi's RouteContext so high-cardinality URLs (e.g. /tx/{hash})
// collapse to a single label value.
func Instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: 200}
		next.ServeHTTP(rec, r)
		route := chi.RouteContext(r.Context()).RoutePattern()
		if route == "" {
			route = "unknown"
		}
		HTTPRequests.WithLabelValues(route, r.Method, strconv.Itoa(rec.code)).Inc()
		HTTPDuration.WithLabelValues(route).Observe(time.Since(t).Seconds())
	})
}
