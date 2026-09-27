package calc

import (
	"math"
	"sort"
)

// Sum returns the sum of all values. Returns 0 for an empty slice.
func Sum(values []float64) float64 {
	var total float64
	for _, v := range values {
		total += v
	}
	return total
}

// Average returns the arithmetic mean. Returns 0 for an empty slice.
func Average(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	return Sum(values) / float64(len(values))
}

// Median returns the median without mutating the input. Returns 0 for empty.
func Median(values []float64) float64 {
	n := len(values)
	if n == 0 {
		return 0
	}
	sorted := make([]float64, n)
	copy(sorted, values)
	sort.Float64s(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// Variance returns the population variance. Returns 0 for fewer than 2 values.
func Variance(values []float64) float64 {
	n := len(values)
	if n < 2 {
		return 0
	}
	mean := Average(values)
	var sumSq float64
	for _, v := range values {
		d := v - mean
		sumSq += d * d
	}
	return sumSq / float64(n)
}

// StdDev returns the population standard deviation.
func StdDev(values []float64) float64 {
	return math.Sqrt(Variance(values))
}

// Percentile returns the p-th percentile (0 ≤ p ≤ 1) using linear
// interpolation. Returns 0 for an empty slice; returns the single value for
// a one-element slice.
func Percentile(values []float64, p float64) float64 {
	n := len(values)
	if n == 0 {
		return 0
	}
	sorted := make([]float64, n)
	copy(sorted, values)
	sort.Float64s(sorted)
	if n == 1 {
		return sorted[0]
	}
	idx := p * float64(n-1)
	lower := int(math.Floor(idx))
	upper := int(math.Ceil(idx))
	if lower == upper {
		return sorted[lower]
	}
	frac := idx - float64(lower)
	return sorted[lower] + frac*(sorted[upper]-sorted[lower])
}

// PercentChange calculates the percentage change from prev to current.
// Returns (0, error) when prev is zero.
func PercentChange(prev, current float64) (float64, error) {
	if prev == 0 {
		return 0, errZeroPrev
	}
	return ((current - prev) / math.Abs(prev)) * 100, nil
}

// BuildSummary computes extended descriptive statistics for the given values
// in their original (caller-provided) order. Returns a zero-value Summary
// for empty input.
func BuildSummary(values []float64) Summary {
	n := len(values)
	if n == 0 {
		return Summary{}
	}

	s := Summary{
		Count:    n,
		Sum:      Sum(values),
		Average:  Average(values),
		Median:   Median(values),
		Variance: Variance(values),
		StdDev:   StdDev(values),
		P90:      Percentile(values, 0.90),
		P95:      Percentile(values, 0.95),
		First:    values[0],
		Last:     values[n-1],
		Delta:    values[n-1] - values[0],
	}

	sorted := make([]float64, n)
	copy(sorted, values)
	sort.Float64s(sorted)
	s.Min = sorted[0]
	s.Max = sorted[n-1]

	if values[0] != 0 {
		pc := ((values[n-1] - values[0]) / math.Abs(values[0])) * 100
		s.PercentChange = &pc
	}

	return s
}
