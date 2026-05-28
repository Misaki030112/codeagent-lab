package calc

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// BuildReport constructs a Report for the given events, metric, and optional dimension.
// It uses cfg for window aggregation. Events should be pre-parsed (not filtered).
func BuildReport(events []Event, parseWarnings []Warning, metric, dimension string, cfg WindowConfig) Report {
	filtered := FilterEvents(events, metric, dimension)
	SortEventsByTime(filtered)

	windows := BuildWindowSummariesWithConfig(filtered, cfg)
	if windows == nil {
		windows = []WindowSummary{}
	}

	values := make([]float64, len(filtered))
	for i, e := range filtered {
		values[i] = e.Value
	}

	overall := BuildSummary(values)
	trend := detectTrend(windows)
	alerts := detectAlerts(windows, overall)

	return Report{
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
		Metric:         metric,
		Dimension:      dimension,
		WindowSize:     formatWindowSize(cfg.WindowSize),
		CurrentWindows: windows,
		OverallSummary: overall,
		Trend:          trend,
		Alerts:         alerts,
		Warnings:       parseWarnings,
	}
}

// detectTrend computes the trend by comparing averages of the first and second
// halves of the window list. Returns TrendInsufficientData when fewer than 2 windows.
func detectTrend(windows []WindowSummary) Trend {
	n := len(windows)
	if n < 2 {
		return TrendInsufficientData
	}

	mid := n / 2
	var firstSum, secondSum float64
	for i := 0; i < mid; i++ {
		firstSum += windows[i].Summary.Average
	}
	for i := mid; i < n; i++ {
		secondSum += windows[i].Summary.Average
	}
	firstAvg := firstSum / float64(mid)
	secondAvg := secondSum / float64(n-mid)

	if firstAvg == 0 {
		if secondAvg > 0 {
			return TrendUp
		}
		return TrendFlat
	}

	pct := (secondAvg - firstAvg) / math.Abs(firstAvg) * 100
	switch {
	case pct > 10:
		return TrendUp
	case pct < -10:
		return TrendDown
	default:
		return TrendFlat
	}
}

// detectAlerts identifies anomalies across windows relative to the overall summary.
// Returns nil when no alerts are triggered.
func detectAlerts(windows []WindowSummary, overall Summary) []Alert {
	if overall.Count < 2 {
		return nil
	}

	seen := make(map[Alert]struct{})
	var alerts []Alert
	addAlert := func(a Alert) {
		if _, ok := seen[a]; !ok {
			seen[a] = struct{}{}
			alerts = append(alerts, a)
		}
	}

	// High variance: coefficient of variation > 0.5
	if overall.Average != 0 && overall.StdDev/math.Abs(overall.Average) > 0.5 {
		addAlert(AlertHighVariance)
	}

	// Spike / drop: window average deviates more than 2 std devs from overall mean.
	if overall.StdDev > 0 {
		threshold := 2 * overall.StdDev
		for _, ws := range windows {
			diff := ws.Summary.Average - overall.Average
			if diff > threshold {
				addAlert(AlertSpike)
			} else if diff < -threshold {
				addAlert(AlertDrop)
			}
		}
	}

	sort.Slice(alerts, func(i, j int) bool { return alerts[i] < alerts[j] })
	return alerts
}

// formatWindowSize converts a time.Duration to a compact window-size string.
func formatWindowSize(d time.Duration) string {
	switch {
	case d%time.Hour == 0:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d%time.Minute == 0:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
}
