package calc

import (
	"math"
	"testing"
)

const epsilon = 1e-9

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < epsilon
}

func nearlyEqual(a, b, tol float64) bool {
	return math.Abs(a-b) < tol
}

// --- Sum ---

func TestSumEmpty(t *testing.T) {
	if got := Sum(nil); got != 0 {
		t.Fatalf("Sum(nil) = %f, want 0", got)
	}
}

func TestSumSingle(t *testing.T) {
	if got := Sum([]float64{42}); got != 42 {
		t.Fatalf("Sum([42]) = %f, want 42", got)
	}
}

func TestSumMultiple(t *testing.T) {
	if got := Sum([]float64{1, 2, 3, 4, 5}); got != 15 {
		t.Fatalf("Sum([1..5]) = %f, want 15", got)
	}
}

func TestSumNegatives(t *testing.T) {
	if got := Sum([]float64{-3, -7, 10}); got != 0 {
		t.Fatalf("Sum([-3,-7,10]) = %f, want 0", got)
	}
}

// --- Average ---

func TestAverageEmpty(t *testing.T) {
	if got := Average(nil); got != 0 {
		t.Fatalf("Average(nil) = %f, want 0", got)
	}
}

func TestAverageSingle(t *testing.T) {
	if got := Average([]float64{7}); got != 7 {
		t.Fatalf("Average([7]) = %f, want 7", got)
	}
}

func TestAverageMultiple(t *testing.T) {
	if got := Average([]float64{2, 4, 6}); got != 4 {
		t.Fatalf("Average([2,4,6]) = %f, want 4", got)
	}
}

// --- Median ---

func TestMedianEmpty(t *testing.T) {
	if got := Median(nil); got != 0 {
		t.Fatalf("Median(nil) = %f, want 0", got)
	}
}

func TestMedianSingle(t *testing.T) {
	if got := Median([]float64{5}); got != 5 {
		t.Fatalf("Median([5]) = %f, want 5", got)
	}
}

func TestMedianOdd(t *testing.T) {
	if got := Median([]float64{3, 1, 2}); got != 2 {
		t.Fatalf("Median([3,1,2]) = %f, want 2", got)
	}
}

func TestMedianEven(t *testing.T) {
	if got := Median([]float64{4, 1, 3, 2}); got != 2.5 {
		t.Fatalf("Median([4,1,3,2]) = %f, want 2.5", got)
	}
}

func TestMedianDoesNotMutateInput(t *testing.T) {
	input := []float64{3, 1, 2}
	Median(input)
	if input[0] != 3 || input[1] != 1 || input[2] != 2 {
		t.Fatalf("Median mutated input: %v", input)
	}
}

// --- Variance & StdDev ---

func TestVarianceEmpty(t *testing.T) {
	if got := Variance(nil); got != 0 {
		t.Fatalf("Variance(nil) = %f, want 0", got)
	}
}

func TestVarianceSingle(t *testing.T) {
	if got := Variance([]float64{5}); got != 0 {
		t.Fatalf("Variance([5]) = %f, want 0", got)
	}
}

func TestVarianceMultiple(t *testing.T) {
	// Population variance of [2,4,4,4,5,5,7,9]:
	// mean=5, sum_sq=9+1+1+1+0+0+4+16=32, var=32/8=4.0
	got := Variance([]float64{2, 4, 4, 4, 5, 5, 7, 9})
	if !nearlyEqual(got, 4.0, 1e-6) {
		t.Fatalf("Variance = %f, want 4.0", got)
	}
}

func TestVarianceIdentical(t *testing.T) {
	if got := Variance([]float64{7, 7, 7}); got != 0 {
		t.Fatalf("Variance([7,7,7]) = %f, want 0", got)
	}
}

func TestStdDevMultiple(t *testing.T) {
	// std_dev([2,4,4,4,5,5,7,9]) = sqrt(4) = 2
	got := StdDev([]float64{2, 4, 4, 4, 5, 5, 7, 9})
	if !nearlyEqual(got, 2.0, 1e-6) {
		t.Fatalf("StdDev = %f, want 2.0", got)
	}
}

// --- Percentile ---

func TestPercentileEmpty(t *testing.T) {
	if got := Percentile(nil, 0.9); got != 0 {
		t.Fatalf("Percentile(nil, 0.9) = %f, want 0", got)
	}
}

func TestPercentileSingle(t *testing.T) {
	if got := Percentile([]float64{42}, 0.9); got != 42 {
		t.Fatalf("Percentile([42], 0.9) = %f, want 42", got)
	}
}

func TestPercentileP50(t *testing.T) {
	// p50 of [1..10] = 5.5
	vals := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	got := Percentile(vals, 0.5)
	if !nearlyEqual(got, 5.5, 1e-6) {
		t.Fatalf("Percentile p50 = %f, want 5.5", got)
	}
}

func TestPercentileP90(t *testing.T) {
	// p90 of [1..10]: idx=0.9*9=8.1, values[8]+0.1*(values[9]-values[8])=9+0.1=9.1
	vals := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	got := Percentile(vals, 0.9)
	if !nearlyEqual(got, 9.1, 1e-6) {
		t.Fatalf("Percentile p90 = %f, want 9.1", got)
	}
}

func TestPercentileDoesNotMutateInput(t *testing.T) {
	input := []float64{5, 3, 1}
	Percentile(input, 0.9)
	if input[0] != 5 || input[1] != 3 || input[2] != 1 {
		t.Fatalf("Percentile mutated input: %v", input)
	}
}

// --- PercentChange ---

func TestPercentChangePositive(t *testing.T) {
	got, err := PercentChange(100, 150)
	if err != nil || got != 50 {
		t.Fatalf("PercentChange(100,150) = %f,%v, want 50,nil", got, err)
	}
}

func TestPercentChangeNegative(t *testing.T) {
	got, err := PercentChange(200, 100)
	if err != nil || got != -50 {
		t.Fatalf("PercentChange(200,100) = %f,%v, want -50,nil", got, err)
	}
}

func TestPercentChangeZeroPrev(t *testing.T) {
	if _, err := PercentChange(0, 50); err == nil {
		t.Fatal("PercentChange(0, 50) expected error")
	}
}

// --- BuildSummary ---

func TestBuildSummaryEmpty(t *testing.T) {
	s := BuildSummary(nil)
	if s.Count != 0 || s.Sum != 0 || s.PercentChange != nil {
		t.Fatalf("BuildSummary(nil) = %+v, want zero", s)
	}
}

func TestBuildSummarySingle(t *testing.T) {
	s := BuildSummary([]float64{10})
	if s.Count != 1 || s.Sum != 10 || s.Min != 10 || s.Max != 10 {
		t.Fatalf("BuildSummary([10]) basic fields wrong: %+v", s)
	}
	if s.Variance != 0 || s.StdDev != 0 {
		t.Fatalf("BuildSummary([10]) variance/stddev should be 0: %+v", s)
	}
	if s.First != 10 || s.Last != 10 || s.Delta != 0 {
		t.Fatalf("BuildSummary([10]) first/last/delta wrong: %+v", s)
	}
}

func TestBuildSummaryMultiple(t *testing.T) {
	s := BuildSummary([]float64{1, 2, 3, 4, 5})
	if s.Count != 5 || s.Sum != 15 || s.Min != 1 || s.Max != 5 {
		t.Fatalf("BuildSummary basic fields: %+v", s)
	}
	if s.Average != 3 || s.Median != 3 {
		t.Fatalf("BuildSummary avg/median: %+v", s)
	}
	// variance([1,2,3,4,5]) = mean=3, sum_sq=4+1+0+1+4=10, var=10/5=2
	if !nearlyEqual(s.Variance, 2.0, 1e-6) {
		t.Fatalf("Variance = %f, want 2", s.Variance)
	}
	if !nearlyEqual(s.StdDev, math.Sqrt(2), 1e-6) {
		t.Fatalf("StdDev = %f, want sqrt(2)", s.StdDev)
	}
	if s.First != 1 || s.Last != 5 || s.Delta != 4 {
		t.Fatalf("First/Last/Delta: %+v", s)
	}
	if s.PercentChange == nil || !nearlyEqual(*s.PercentChange, 400.0, 1e-6) {
		t.Fatalf("PercentChange should be 400: %v", s.PercentChange)
	}
}

func TestBuildSummaryFirstZeroPctChangeNil(t *testing.T) {
	s := BuildSummary([]float64{0, 5, 10})
	if s.PercentChange != nil {
		t.Fatalf("PercentChange should be nil when first=0, got %v", *s.PercentChange)
	}
}

func TestBuildSummaryP90P95(t *testing.T) {
	// [80, 100, 120, 150, 200]
	s := BuildSummary([]float64{100, 120, 80, 150, 200})
	// p90: sorted[3]+0.6*(sorted[4]-sorted[3])=150+30=180
	if !nearlyEqual(s.P90, 180.0, 1e-6) {
		t.Fatalf("P90 = %f, want 180", s.P90)
	}
	// p95: 150+0.8*50=190
	if !nearlyEqual(s.P95, 190.0, 1e-6) {
		t.Fatalf("P95 = %f, want 190", s.P95)
	}
}
