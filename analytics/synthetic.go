package analytics

import (
	"math"
	"math/rand"
)

// Generate builds a sine-plus-noise series and plants upward spikes.
// Spike indexes are returned so recall can be computed against known positions.
func Generate(n, anomalyCount int, seed int64) ([]float64, []bool) {
	rng := rand.New(rand.NewSource(seed))
	values := make([]float64, n)
	flags := make([]bool, n)
	for i := 0; i < n; i++ {
		wave := 3 * math.Sin(2*math.Pi*float64(i)/1000)
		values[i] = 50 + wave + rng.NormFloat64()*0.4
	}
	if anomalyCount <= 0 || n <= 50 {
		return values, flags
	}
	gap := (n - 50) / anomalyCount
	if gap < 1 {
		gap = 1
	}
	placed := 0
	for i := 50; i < n && placed < anomalyCount; i += gap {
		values[i] += 30
		flags[i] = true
		placed++
	}
	return values, flags
}
