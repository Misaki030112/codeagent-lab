package calc

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// fixturesDir returns the absolute path to the shared fixtures directory.
func fixturesDir(t *testing.T) string {
	t.Helper()
	// Test file is in go/, fixtures are at ../fixtures/
	abs, err := filepath.Abs("../fixtures")
	if err != nil {
		t.Fatalf("cannot resolve fixtures path: %v", err)
	}
	return abs
}

func nearlyEqualF(a, b, tol float64) bool {
	return math.Abs(a-b) < tol
}

// --- basic.csv: overall revenue summary ---

func TestFixtureBasicCSVSummary(t *testing.T) {
	path := filepath.Join(fixturesDir(t), "events", "basic.csv")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("cannot open basic.csv: %v", err)
	}
	defer f.Close()

	events, errs := ParseCSVEvents(f)
	if len(errs) != 0 {
		t.Fatalf("unexpected parse errors: %v", errs)
	}
	if len(events) != 5 {
		t.Fatalf("expected 5 events, got %d", len(events))
	}

	// Filter and sort by time for deterministic first/last.
	revenue := FilterEvents(events, "revenue", "")
	SortEventsByTime(revenue)
	values := make([]float64, len(revenue))
	for i, e := range revenue {
		values[i] = e.Value
	}

	s := BuildSummary(values)

	assertIntEq(t, "count", s.Count, 5)
	assertFloatEq(t, "sum", s.Sum, 650.0, 1e-6)
	assertFloatEq(t, "min", s.Min, 80.0, 1e-6)
	assertFloatEq(t, "max", s.Max, 200.0, 1e-6)
	assertFloatEq(t, "average", s.Average, 130.0, 1e-6)
	assertFloatEq(t, "median", s.Median, 120.0, 1e-6)
	assertFloatEq(t, "variance", s.Variance, 1760.0, 1e-6)
	assertFloatEq(t, "std_dev", s.StdDev, math.Sqrt(1760.0), 1e-6)
	assertFloatEq(t, "p90", s.P90, 180.0, 1e-6)
	assertFloatEq(t, "p95", s.P95, 190.0, 1e-6)
	assertFloatEq(t, "first", s.First, 100.0, 1e-6)
	assertFloatEq(t, "last", s.Last, 200.0, 1e-6)
	assertFloatEq(t, "delta", s.Delta, 100.0, 1e-6)
	if s.PercentChange == nil {
		t.Fatal("percent_change should not be nil")
	}
	assertFloatEq(t, "percent_change", *s.PercentChange, 100.0, 1e-6)

	// Compare against golden file.
	compareToGoldenSummary(t, filepath.Join(fixturesDir(t), "expected", "basic_summary.json"), s)
}

// --- multi_metric.csv: revenue 5-minute window summaries ---

func TestFixtureMultiMetricRevenue5m(t *testing.T) {
	path := filepath.Join(fixturesDir(t), "events", "multi_metric.csv")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("cannot open multi_metric.csv: %v", err)
	}
	defer f.Close()

	events, errs := ParseCSVEvents(f)
	if len(errs) != 0 {
		t.Fatalf("unexpected parse errors: %v", errs)
	}

	revenue := FilterEvents(events, "revenue", "")
	SortEventsByTime(revenue)
	windows := BuildWindowSummaries(revenue)

	if len(windows) != 2 {
		t.Fatalf("expected 2 revenue windows, got %d", len(windows))
	}

	w0 := windows[0]
	if w0.WindowStart != "2026-04-01T10:00:00Z" {
		t.Fatalf("window 0 start = %s", w0.WindowStart)
	}
	assertIntEq(t, "window0.count", w0.Summary.Count, 3)
	assertFloatEq(t, "window0.sum", w0.Summary.Sum, 290.5, 1e-6)
	assertFloatEq(t, "window0.min", w0.Summary.Min, 80.0, 1e-6)
	assertFloatEq(t, "window0.max", w0.Summary.Max, 120.5, 1e-6)

	w1 := windows[1]
	if w1.WindowStart != "2026-04-01T10:05:00Z" {
		t.Fatalf("window 1 start = %s", w1.WindowStart)
	}
	assertIntEq(t, "window1.count", w1.Summary.Count, 2)
	assertFloatEq(t, "window1.sum", w1.Summary.Sum, 310.0, 1e-6)
	assertFloatEq(t, "window1.variance", w1.Summary.Variance, 2025.0, 1e-6)
	assertFloatEq(t, "window1.std_dev", w1.Summary.StdDev, 45.0, 1e-6)

	// Compare against golden file.
	compareToGoldenWindows(t, filepath.Join(fixturesDir(t), "expected", "multi_metric_revenue_5m.json"), windows)
}

// --- invalid_rows.csv: parse warnings ---

func TestFixtureInvalidRowsWarnings(t *testing.T) {
	path := filepath.Join(fixturesDir(t), "events", "invalid_rows.csv")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("cannot open invalid_rows.csv: %v", err)
	}
	defer f.Close()

	events, errs := ParseCSVEvents(f)
	if len(events) != 3 {
		t.Fatalf("expected 3 valid events, got %d", len(events))
	}
	if len(errs) != 4 {
		t.Fatalf("expected 4 parse warnings, got %d: %v", len(errs), errs)
	}
}

// --- golden file helpers ---

// goldenSummary is the minimal JSON structure stored in basic_summary.json.
type goldenSummary struct {
	Summary Summary `json:"summary"`
}

func compareToGoldenSummary(t *testing.T, path string, got Summary) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Logf("golden file %s not found, skipping comparison", path)
		return
	}
	var golden goldenSummary
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatalf("failed to parse golden file: %v", err)
	}
	tol := 1e-3
	assertFloatEq(t, "golden.sum", got.Sum, golden.Summary.Sum, tol)
	assertFloatEq(t, "golden.average", got.Average, golden.Summary.Average, tol)
	assertFloatEq(t, "golden.variance", got.Variance, golden.Summary.Variance, tol)
	assertFloatEq(t, "golden.std_dev", got.StdDev, golden.Summary.StdDev, tol)
	assertFloatEq(t, "golden.p90", got.P90, golden.Summary.P90, tol)
	assertFloatEq(t, "golden.p95", got.P95, golden.Summary.P95, tol)
}

type goldenWindowResult struct {
	Windows []WindowSummary `json:"windows"`
}

func compareToGoldenWindows(t *testing.T, path string, got []WindowSummary) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Logf("golden file %s not found, skipping comparison", path)
		return
	}
	var golden goldenWindowResult
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatalf("failed to parse golden file: %v", err)
	}
	if len(got) != len(golden.Windows) {
		t.Fatalf("window count mismatch: got %d, golden %d", len(got), len(golden.Windows))
	}
	tol := 1e-3
	for i := range got {
		assertFloatEq(t, "golden.sum", got[i].Summary.Sum, golden.Windows[i].Summary.Sum, tol)
		assertFloatEq(t, "golden.count", float64(got[i].Summary.Count), float64(golden.Windows[i].Summary.Count), 0.5)
		assertFloatEq(t, "golden.average", got[i].Summary.Average, golden.Windows[i].Summary.Average, tol)
	}
}

// --- assertion helpers ---

func assertIntEq(t *testing.T, field string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, want %d", field, got, want)
	}
}

func assertFloatEq(t *testing.T, field string, got, want, tol float64) {
	t.Helper()
	if !nearlyEqualF(got, want, tol) {
		t.Errorf("%s = %f, want %f (tol %g)", field, got, want, tol)
	}
}
