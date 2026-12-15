package analytics

import (
	"math"
	"testing"
)

func TestAccuracy(t *testing.T) {
	const (
		points    = 1000
		anomalies = 24
		seed      = 42
		window    = 50
		threshold = 2.0
	)
	values, flags := Generate(points, anomalies, seed)
	st := Evaluate(values, flags, window, threshold)
	t.Logf("points=%d anomalies=%d seed=%d window=%d threshold=%.0f MAPE=%.2f%% recall=%.2f%% false_positive=%.2f%%",
		st.Points, st.Anomalies, seed, window, threshold, st.MAPE*100, st.Recall*100, st.FalsePositive*100)
	if st.Anomalies < 20 {
		t.Fatalf("anomalies = %d, want at least 20", st.Anomalies)
	}
	if st.MAPE >= 0.30 {
		t.Fatalf("MAPE = %.2f%%, want < 30%%", st.MAPE*100)
	}
	if st.Recall < 0.70 {
		t.Fatalf("recall = %.2f%%, want >= 70%%", st.Recall*100)
	}
	if st.FalsePositive >= 0.10 {
		t.Fatalf("false positive = %.2f%%, want < 10%%", st.FalsePositive*100)
	}
}

func TestSpikeOnFlatSeries(t *testing.T) {
	w := NewWindow(50, 2)
	for i := 0; i < 50; i++ {
		res := w.Add(50)
		if res.Anomaly {
			t.Fatalf("point %d flagged on a flat series", i)
		}
	}
	res := w.Add(80)
	if !res.Anomaly {
		t.Fatalf("spike not flagged, z=%v", res.ZScore)
	}
}

func TestRecomputeMatchesAdd(t *testing.T) {
	w := NewWindow(50, 2)
	var (
		base []float64
		last float64
		got  Result
	)
	for i := 0; i < 80; i++ {
		base = w.Ordered()
		last = 50 + float64(i%5)
		got = w.Add(last)
	}
	again := Recompute(base, last, 50, 2)
	if again.Anomaly != got.Anomaly || math.Abs(again.ZScore-got.ZScore) > 1e-9 {
		t.Fatalf("recompute z=%v anomaly=%v, add z=%v anomaly=%v", again.ZScore, again.Anomaly, got.ZScore, got.Anomaly)
	}
	if math.Abs(again.RollingAverage-got.RollingAverage) > 1e-9 {
		t.Fatalf("average %v vs %v", again.RollingAverage, got.RollingAverage)
	}
}
