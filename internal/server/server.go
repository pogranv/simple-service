package server

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/pprof"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"simple-service/analytics"
	"simple-service/internal/cache"
	"simple-service/internal/metrics"
)

type Config struct {
	Port      string
	Window    int
	Threshold float64
}

type Server struct {
	port      string
	windowN   int
	threshold float64
	window    *analytics.Window
	ch        chan analytics.Point
	store     cache.Store
	met       *metrics.Metrics
	reg       *prometheus.Registry

	mu       sync.RWMutex
	baseline []float64
	last     float64
	hasLast  bool
	accepted atomic.Uint64
}

type analyzeResponse struct {
	analytics.Result
	Source string `json:"source"`
}

func New(cfg Config, store cache.Store) *Server {
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.Window < 2 {
		cfg.Window = 50
	}
	if cfg.Threshold <= 0 {
		cfg.Threshold = 2
	}
	reg := prometheus.NewRegistry()
	reg.MustRegister(prometheus.NewGoCollector())
	reg.MustRegister(prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	return &Server{
		port:      cfg.Port,
		windowN:   cfg.Window,
		threshold: cfg.Threshold,
		window:    analytics.NewWindow(cfg.Window, cfg.Threshold),
		ch:        make(chan analytics.Point, 8192),
		store:     store,
		met:       metrics.New(reg),
		reg:       reg,
	}
}

func (s *Server) Start() {
	go s.worker()
	go s.rateLoop()
}

func (s *Server) ListenAndServe() error {
	httpServer := &http.Server{
		Addr:              ":" + s.port,
		Handler:           s.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return httpServer.ListenAndServe()
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /metrics", s.ingest)
	mux.HandleFunc("GET /metrics", promhttp.HandlerFor(s.reg, promhttp.HandlerOpts{}).ServeHTTP)
	mux.HandleFunc("GET /analyze", s.analyze)
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return s.instrument(mux)
}

func (s *Server) worker() {
	for point := range s.ch {
		baseline := s.window.Ordered()
		res := s.window.Add(point.RPS)
		s.mu.Lock()
		s.baseline = baseline
		s.last = point.RPS
		s.hasLast = true
		s.mu.Unlock()
		if res.Anomaly {
			s.met.MarkAnomaly(time.Now())
			log.Printf("anomaly timestamp=%d cpu=%.3f rps=%.3f z=%.3f", point.Timestamp, point.CPU, point.RPS, res.ZScore)
		}
		if s.store != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			if err := s.store.Save(ctx, res); err != nil {
				log.Printf("redis save: %v", err)
			}
			cancel()
		}
	}
}

func (s *Server) rateLoop() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var prev uint64
	for now := range ticker.C {
		cur := s.accepted.Load()
		s.met.SetRPS(float64(cur - prev))
		prev = cur
		s.met.Prune(now)
	}
}

func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "read body"})
		return
	}
	points, err := decodePoints(body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	for i := range points {
		if points[i].Timestamp == 0 {
			points[i].Timestamp = time.Now().Unix()
		}
		select {
		case s.ch <- points[i]:
			s.accepted.Add(1)
		default:
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "busy"})
			return
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (s *Server) analyze(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("cache") != "0" && s.store != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 100*time.Millisecond)
		res, err := s.store.Load(ctx)
		cancel()
		if err == nil {
			writeJSON(w, http.StatusOK, analyzeResponse{Result: res, Source: "redis"})
			return
		}
	}
	s.mu.RLock()
	baseline := append([]float64(nil), s.baseline...)
	last := s.last
	has := s.hasLast
	s.mu.RUnlock()
	if !has {
		writeJSON(w, http.StatusOK, analyzeResponse{Source: "compute"})
		return
	}
	res := analytics.Recompute(baseline, last, s.windowN, s.threshold)
	writeJSON(w, http.StatusOK, analyzeResponse{Result: res, Source: "compute"})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
		s.met.Observe(r.Method, r.URL.Path, strconv.Itoa(sw.code), time.Since(start).Seconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	code  int
	wrote bool
}

func (s *statusWriter) WriteHeader(code int) {
	if s.wrote {
		return
	}
	s.wrote = true
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if !s.wrote {
		s.code = http.StatusOK
		s.wrote = true
	}
	return s.ResponseWriter.Write(b)
}

func decodePoints(body []byte) ([]analytics.Point, error) {
	trimmed := trimSpace(body)
	if len(trimmed) == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	if trimmed[0] == '[' {
		var points []analytics.Point
		if err := json.Unmarshal(body, &points); err != nil {
			return nil, err
		}
		return points, nil
	}
	var point analytics.Point
	if err := json.Unmarshal(body, &point); err != nil {
		return nil, err
	}
	return []analytics.Point{point}, nil
}

func trimSpace(b []byte) []byte {
	i := 0
	j := len(b)
	for i < j && (b[i] == ' ' || b[i] == '\n' || b[i] == '\t' || b[i] == '\r') {
		i++
	}
	for j > i && (b[j-1] == ' ' || b[j-1] == '\n' || b[j-1] == '\t' || b[j-1] == '\r') {
		j--
	}
	return b[i:j]
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
