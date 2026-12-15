package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIngestAnalyzeAndMetrics(t *testing.T) {
	srv := New(Config{Window: 50, Threshold: 2}, nil)
	srv.Start()
	h := srv.Routes()

	for i := 0; i < 60; i++ {
		body := `{"timestamp":1,"cpu":15,"rps":50}`
		rr := post(t, h, "/metrics", body)
		if rr.Code != http.StatusAccepted {
			t.Fatalf("ingest status %d body %s", rr.Code, rr.Body.String())
		}
	}

	res := waitAnalyze(t, h, func(r analyzeResponse) bool {
		return r.Count == 50 && r.Source == "compute" && !r.Anomaly
	})
	if res.RollingAverage < 49 || res.RollingAverage > 51 {
		t.Fatalf("average = %v", res.RollingAverage)
	}

	rr := post(t, h, "/metrics", `{"timestamp":2,"cpu":90,"rps":500}`)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("spike status %d", rr.Code)
	}
	spiked := waitAnalyze(t, h, func(r analyzeResponse) bool {
		return r.Anomaly && r.ZScore > 2
	})
	if spiked.Source != "compute" {
		t.Fatalf("source = %s", spiked.Source)
	}

	m := get(t, h, "/metrics")
	if m.Code != http.StatusOK || !strings.Contains(m.Body.String(), "anomaly_rate") {
		t.Fatalf("metrics status %d", m.Code)
	}
	if !strings.Contains(m.Body.String(), "http_requests_total") {
		t.Fatal("http_requests_total missing")
	}

	bad := post(t, h, "/metrics", `{`)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad json status %d", bad.Code)
	}
}

func post(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func waitAnalyze(t *testing.T, h http.Handler, ok func(analyzeResponse) bool) analyzeResponse {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	var last analyzeResponse
	for time.Now().Before(deadline) {
		rr := get(t, h, "/analyze?cache=0")
		if rr.Code != http.StatusOK {
			t.Fatalf("analyze status %d", rr.Code)
		}
		last = decodeAnalyze(t, rr.Body)
		if ok(last) {
			return last
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("analyze did not match, last=%+v", last)
	return last
}

func decodeAnalyze(t *testing.T, body io.Reader) analyzeResponse {
	t.Helper()
	var res analyzeResponse
	if err := json.NewDecoder(body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	return res
}
