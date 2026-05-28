package calc

import "time"

// GroupBy controls the field set used for window bucket keys.
type GroupBy string

const (
	GroupByMetric          GroupBy = "metric"
	GroupByMetricDimension GroupBy = "metric_dimension"
)

// WindowConfig controls how events are bucketed into time windows.
type WindowConfig struct {
	WindowSize       time.Duration
	FillEmptyWindows bool
	GroupBy          GroupBy
}

// DefaultWindowConfig is a 5-minute tumbling window grouped by metric.
var DefaultWindowConfig = WindowConfig{
	WindowSize:       5 * time.Minute,
	FillEmptyWindows: false,
	GroupBy:          GroupByMetric,
}

// Event is a single timestamped multi-dimensional observation.
type Event struct {
	Timestamp time.Time
	Metric    string
	Value     float64
	Dimension string
	Source    string
}

// Summary holds extended descriptive statistics for a set of observations.
//
// PercentChange is nil when the first value is zero (undefined division).
// All fields are zero for empty input (Count == 0).
type Summary struct {
	Count         int      `json:"count"`
	Sum           float64  `json:"sum"`
	Min           float64  `json:"min"`
	Max           float64  `json:"max"`
	Average       float64  `json:"average"`
	Median        float64  `json:"median"`
	Variance      float64  `json:"variance"`
	StdDev        float64  `json:"std_dev"`
	P90           float64  `json:"p90"`
	P95           float64  `json:"p95"`
	First         float64  `json:"first"`
	Last          float64  `json:"last"`
	Delta         float64  `json:"delta"`
	PercentChange *float64 `json:"percent_change"`
}

// WindowSummary holds the statistics for one time bucket with metric context.
type WindowSummary struct {
	WindowStart string  `json:"window_start"`
	WindowEnd   string  `json:"window_end"`
	Metric      string  `json:"metric,omitempty"`
	Dimension   string  `json:"dimension,omitempty"`
	Summary     Summary `json:"summary"`
}

// WindowResult is the JSON response for window-summary API calls.
type WindowResult struct {
	Windows  []WindowSummary `json:"windows"`
	Warnings []Warning       `json:"warnings,omitempty"`
}

// SummaryResult is the JSON response for /api/summary.
type SummaryResult struct {
	Metric    string    `json:"metric,omitempty"`
	Dimension string    `json:"dimension,omitempty"`
	Summary   Summary   `json:"summary"`
	Warnings  []Warning `json:"warnings,omitempty"`
}

// Trend describes the directional pattern for a metric over time.
type Trend string

const (
	TrendUp               Trend = "up"
	TrendDown             Trend = "down"
	TrendFlat             Trend = "flat"
	TrendInsufficientData Trend = "insufficient_data"
)

// Alert signals a notable anomaly detected in the data.
type Alert string

const (
	AlertSpike        Alert = "spike"
	AlertDrop         Alert = "drop"
	AlertHighVariance Alert = "high_variance"
)

// Report is the high-level analytics output for one metric/dimension pair.
type Report struct {
	GeneratedAt     string          `json:"generated_at"`
	Metric          string          `json:"metric"`
	Dimension       string          `json:"dimension,omitempty"`
	WindowSize      string          `json:"window_size"`
	CurrentWindows  []WindowSummary `json:"current_windows"`
	PreviousWindows []WindowSummary `json:"previous_windows,omitempty"`
	OverallSummary  Summary         `json:"overall_summary"`
	Trend           Trend           `json:"trend"`
	Alerts          []Alert         `json:"alerts,omitempty"`
	Warnings        []Warning       `json:"warnings,omitempty"`
}

// Warning is a structured non-fatal parse or aggregation notice.
type Warning struct {
	Line    int    `json:"line,omitempty"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// APIError is the body returned for all HTTP error responses.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
