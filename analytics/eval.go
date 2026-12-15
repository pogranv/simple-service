package analytics

import "math"

// Stats is the accuracy of the rolling-average forecast and the anomaly rule.
// MAPE is computed on normal points only. Recall and false positives use
// points that already had a full window.
type Stats struct {
	Points        int
	Anomalies     int
	MAPE          float64
	Recall        float64
	FalsePositive float64
}

func Evaluate(values []float64, anomaly []bool, size int, threshold float64) Stats {
	w := NewWindow(size, threshold)
	var sum float64
	var n float64
	var tp, fn, fp, normal int
	var prev float64
	for i, v := range values {
		before := w.Len()
		res := w.Add(v)
		if before >= size {
			if anomaly[i] {
				if res.Anomaly {
					tp++
				} else {
					fn++
				}
			} else {
				normal++
				if res.Anomaly {
					fp++
				}
				if math.Abs(v) > 1e-9 {
					sum += math.Abs(prev-v) / math.Abs(v)
					n++
				}
			}
		}
		prev = res.RollingAverage
	}
	st := Stats{Points: len(values), Anomalies: tp + fn}
	if n > 0 {
		st.MAPE = sum / n
	}
	if tp+fn > 0 {
		st.Recall = float64(tp) / float64(tp+fn)
	}
	if normal > 0 {
		st.FalsePositive = float64(fp) / float64(normal)
	}
	return st
}
