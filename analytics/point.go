package analytics

// Point is one load sample. JSON keys: timestamp, cpu, rps.
type Point struct {
	Timestamp int64   `json:"timestamp"`
	CPU       float64 `json:"cpu"`
	RPS       float64 `json:"rps"`
}
