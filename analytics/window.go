package analytics

import "math"

// Result is the analytics snapshot for the latest point.
// Forecast and RollingAverage are the mean of the current window:
// the task uses that mean as the prediction of the next point.
type Result struct {
	RollingAverage float64 `json:"rolling_average"`
	Forecast       float64 `json:"forecast"`
	Std            float64 `json:"std"`
	ZScore         float64 `json:"z_score"`
	Anomaly        bool    `json:"anomaly"`
	Count          int     `json:"count"`
}

// Window is a fixed-size ring of load samples.
type Window struct {
	size      int
	threshold float64
	buf       []float64
	pos       int
	n         int
}

func NewWindow(size int, threshold float64) *Window {
	if size < 2 {
		size = 2
	}
	if threshold <= 0 {
		threshold = 2
	}
	return &Window{
		size:      size,
		threshold: threshold,
		buf:       make([]float64, size),
	}
}

func (w *Window) Len() int { return w.n }

func (w *Window) Ordered() []float64 {
	src := w.ordered()
	out := make([]float64, len(src))
	copy(out, src)
	return out
}

func (w *Window) ordered() []float64 {
	if w.n == 0 {
		return nil
	}
	if w.n < w.size {
		return w.buf[:w.n]
	}
	out := make([]float64, w.size)
	tail := copy(out, w.buf[w.pos:])
	copy(out[tail:], w.buf[:w.pos])
	return out
}

func (w *Window) push(v float64) {
	if w.n < w.size {
		w.buf[w.n] = v
		w.n++
		return
	}
	w.buf[w.pos] = v
	w.pos = (w.pos + 1) % w.size
}

// Add appends one sample. Anomaly is |z| > threshold against the previous full window.
func (w *Window) Add(v float64) Result {
	baseline := w.ordered()
	full := len(baseline) >= w.size
	var z, std float64
	anomaly := false
	if full {
		mean, baseStd := meanStd(baseline)
		std = baseStd
		z = zscore(v, mean, baseStd)
		anomaly = math.Abs(z) > w.threshold
	}
	w.push(v)
	current := w.ordered()
	meanAfter, stdAfter := meanStd(current)
	if !full {
		std = stdAfter
	}
	return Result{
		RollingAverage: meanAfter,
		Forecast:       meanAfter,
		Std:            std,
		ZScore:         z,
		Anomaly:        anomaly,
		Count:          len(current),
	}
}

// Recompute repeats the analytics for the latest point from a saved baseline.
// baseline is the window before that point was added.
func Recompute(baseline []float64, last float64, size int, threshold float64) Result {
	series := append(append([]float64{}, baseline...), last)
	current := series
	if len(baseline) >= size {
		current = series[1:]
	}
	mean, curStd := meanStd(current)
	res := Result{
		RollingAverage: mean,
		Forecast:       mean,
		Std:            curStd,
		Count:          len(current),
	}
	if len(baseline) >= size {
		baseMean, baseStd := meanStd(baseline)
		res.Std = baseStd
		res.ZScore = zscore(last, baseMean, baseStd)
		res.Anomaly = math.Abs(res.ZScore) > threshold
	}
	return res
}

func meanStd(vals []float64) (float64, float64) {
	if len(vals) == 0 {
		return 0, 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	mean := sum / float64(len(vals))
	var ss float64
	for _, v := range vals {
		d := v - mean
		ss += d * d
	}
	return mean, math.Sqrt(ss / float64(len(vals)))
}

func zscore(v, mean, std float64) float64 {
	if std > 1e-9 {
		return (v - mean) / std
	}
	if v > mean {
		return 1e6
	}
	if v < mean {
		return -1e6
	}
	return 0
}
