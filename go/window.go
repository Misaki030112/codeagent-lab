package calc

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"time"
)

// maxUploadSize is the maximum allowed CSV upload size (10 MB).
const maxUploadSize = 10 << 20

// ParseCSV parses a legacy two-column CSV (timestamp,value).
// Each event gets Metric="default". Invalid rows produce errors but do not
// stop parsing.
func ParseCSV(r io.Reader) ([]Event, []error) {
	reader := csv.NewReader(r)
	header, err := reader.Read()
	if err != nil {
		return nil, []error{fmt.Errorf("failed to read CSV header: %w", err)}
	}
	if len(header) < 2 || header[0] != "timestamp" || header[1] != "value" {
		return nil, []error{fmt.Errorf("invalid CSV header: expected [timestamp, value], got %v", header)}
	}

	var events []Event
	var errs []error
	lineNum := 1
	for {
		lineNum++
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: %w", lineNum, err))
			continue
		}
		if len(record) < 2 {
			errs = append(errs, fmt.Errorf("line %d: expected 2 columns, got %d", lineNum, len(record)))
			continue
		}
		ts, err := time.Parse(time.RFC3339, record[0])
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: invalid timestamp %q: %w", lineNum, record[0], err))
			continue
		}
		val, err := strconv.ParseFloat(record[1], 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: invalid value %q: %w", lineNum, record[1], err))
			continue
		}
		events = append(events, Event{Timestamp: ts, Metric: "default", Value: val})
	}
	return events, errs
}

// ParseCSVEvents parses the multi-metric CSV format:
//
//	timestamp,metric,value[,dimension[,source]]
//
// Rows with missing or empty metric are skipped with a warning.
func ParseCSVEvents(r io.Reader) ([]Event, []error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1 // variable columns

	header, err := reader.Read()
	if err != nil {
		return nil, []error{fmt.Errorf("failed to read CSV header: %w", err)}
	}
	if len(header) < 3 || header[0] != "timestamp" || header[1] != "metric" || header[2] != "value" {
		return nil, []error{fmt.Errorf("invalid CSV header: expected [timestamp, metric, value, ...], got %v", header)}
	}

	var events []Event
	var errs []error
	lineNum := 1
	for {
		lineNum++
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: %w", lineNum, err))
			continue
		}
		if len(record) < 3 {
			errs = append(errs, fmt.Errorf("line %d: expected at least 3 columns, got %d", lineNum, len(record)))
			continue
		}
		ts, err := time.Parse(time.RFC3339, record[0])
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: invalid timestamp %q: %w", lineNum, record[0], err))
			continue
		}
		metric := record[1]
		if metric == "" {
			errs = append(errs, fmt.Errorf("line %d: metric is empty", lineNum))
			continue
		}
		val, err := strconv.ParseFloat(record[2], 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: invalid value %q: %w", lineNum, record[2], err))
			continue
		}
		e := Event{Timestamp: ts, Metric: metric, Value: val}
		if len(record) > 3 {
			e.Dimension = record[3]
		}
		if len(record) > 4 {
			e.Source = record[4]
		}
		events = append(events, e)
	}
	return events, errs
}

// bucketKey is used internally to group events for window aggregation.
type bucketKey struct {
	Start     time.Time
	Metric    string
	Dimension string
}

// windowStart returns the start of the bucket containing t for the given window size.
func windowStart(t time.Time, windowSize time.Duration) time.Time {
	return t.UTC().Truncate(windowSize)
}

// BuildWindowSummaries groups events using the DefaultWindowConfig (5-min, by metric).
func BuildWindowSummaries(events []Event) []WindowSummary {
	return BuildWindowSummariesWithConfig(events, DefaultWindowConfig)
}

// BuildWindowSummariesWithConfig groups events into tumbling windows according to cfg.
// Empty windows are filled with a zero Summary when cfg.FillEmptyWindows is true.
// Output is sorted by (window_start, metric, dimension) for stable ordering.
func BuildWindowSummariesWithConfig(events []Event, cfg WindowConfig) []WindowSummary {
	if len(events) == 0 {
		return nil
	}

	type bucket struct {
		values    []float64
		origOrder []int // tracks insertion order for first/last
	}

	buckets := make(map[bucketKey]*bucket)
	var minStart, maxStart time.Time

	for _, e := range events {
		ws := windowStart(e.Timestamp, cfg.WindowSize)
		key := bucketKey{Start: ws, Metric: e.Metric}
		if cfg.GroupBy == GroupByMetricDimension {
			key.Dimension = e.Dimension
		}
		if b, ok := buckets[key]; ok {
			b.values = append(b.values, e.Value)
		} else {
			buckets[key] = &bucket{values: []float64{e.Value}}
		}
		if minStart.IsZero() || ws.Before(minStart) {
			minStart = ws
		}
		if ws.After(maxStart) {
			maxStart = ws
		}
	}

	// Collect and sort keys for stable output.
	keys := make([]bucketKey, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ki, kj := keys[i], keys[j]
		if !ki.Start.Equal(kj.Start) {
			return ki.Start.Before(kj.Start)
		}
		if ki.Metric != kj.Metric {
			return ki.Metric < kj.Metric
		}
		return ki.Dimension < kj.Dimension
	})

	result := make([]WindowSummary, 0, len(keys))

	if cfg.FillEmptyWindows {
		// Collect unique (metric, dimension) pairs.
		type metricDim struct{ Metric, Dimension string }
		mdSet := make(map[metricDim]struct{})
		for k := range buckets {
			mdSet[metricDim{k.Metric, k.Dimension}] = struct{}{}
		}
		mds := make([]metricDim, 0, len(mdSet))
		for md := range mdSet {
			mds = append(mds, md)
		}
		sort.Slice(mds, func(i, j int) bool {
			if mds[i].Metric != mds[j].Metric {
				return mds[i].Metric < mds[j].Metric
			}
			return mds[i].Dimension < mds[j].Dimension
		})

		for ws := minStart; !ws.After(maxStart); ws = ws.Add(cfg.WindowSize) {
			for _, md := range mds {
				k := bucketKey{Start: ws, Metric: md.Metric, Dimension: md.Dimension}
				ws2 := ws.Add(cfg.WindowSize)
				if b, ok := buckets[k]; ok {
					result = append(result, WindowSummary{
						WindowStart: ws.Format(time.RFC3339),
						WindowEnd:   ws2.Format(time.RFC3339),
						Metric:      md.Metric,
						Dimension:   md.Dimension,
						Summary:     BuildSummary(b.values),
					})
				} else {
					result = append(result, WindowSummary{
						WindowStart: ws.Format(time.RFC3339),
						WindowEnd:   ws2.Format(time.RFC3339),
						Metric:      md.Metric,
						Dimension:   md.Dimension,
						Summary:     Summary{},
					})
				}
			}
		}
		return result
	}

	for _, k := range keys {
		b := buckets[k]
		result = append(result, WindowSummary{
			WindowStart: k.Start.Format(time.RFC3339),
			WindowEnd:   k.Start.Add(cfg.WindowSize).Format(time.RFC3339),
			Metric:      k.Metric,
			Dimension:   k.Dimension,
			Summary:     BuildSummary(b.values),
		})
	}
	return result
}

// FilterEvents returns events matching the given metric (and optionally dimension).
// An empty dimension string skips dimension filtering.
func FilterEvents(events []Event, metric, dimension string) []Event {
	out := make([]Event, 0, len(events))
	for _, e := range events {
		if e.Metric != metric {
			continue
		}
		if dimension != "" && e.Dimension != dimension {
			continue
		}
		out = append(out, e)
	}
	return out
}

// SortEventsByTime sorts a slice of events in ascending timestamp order.
func SortEventsByTime(events []Event) {
	sort.Slice(events, func(i, j int) bool {
		return events[i].Timestamp.Before(events[j].Timestamp)
	})
}

// HandleWindowSummary handles POST /api/window-summary.
// Accepts multipart form upload with field "file" (CSV).
// Query params: metric, dimension, window_size, fill_empty_windows.
func HandleWindowSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "missing_file", fmt.Sprintf("failed to read uploaded file: %v", err))
		return
	}
	defer file.Close()

	events, parseErrs := ParseCSVEvents(file)
	if len(events) == 0 && len(parseErrs) > 0 {
		writeJSONError(w, http.StatusBadRequest, "csv_parse_error", fmt.Sprintf("CSV parsing failed: %v", parseErrs[0]))
		return
	}

	cfg := buildWindowConfig(r)
	metric := r.FormValue("metric")
	dimension := r.FormValue("dimension")
	if metric != "" {
		events = FilterEvents(events, metric, dimension)
	}

	windows := BuildWindowSummariesWithConfig(events, cfg)
	if windows == nil {
		windows = []WindowSummary{}
	}

	writeJSON(w, WindowResult{
		Windows:  windows,
		Warnings: warningsFromErrors(parseErrs),
	})
}

// HandleSummary handles POST /api/summary.
// Accepts multipart form upload with field "file" (CSV).
// Query params: metric (required for multi-metric CSV), dimension.
func HandleSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "missing_file", fmt.Sprintf("failed to read uploaded file: %v", err))
		return
	}
	defer file.Close()

	events, parseErrs := ParseCSVEvents(file)
	if len(events) == 0 && len(parseErrs) > 0 {
		writeJSONError(w, http.StatusBadRequest, "csv_parse_error", fmt.Sprintf("CSV parsing failed: %v", parseErrs[0]))
		return
	}

	metric := r.FormValue("metric")
	dimension := r.FormValue("dimension")
	if metric != "" {
		events = FilterEvents(events, metric, dimension)
	}

	SortEventsByTime(events)
	values := make([]float64, len(events))
	for i, e := range events {
		values[i] = e.Value
	}

	writeJSON(w, SummaryResult{
		Metric:    metric,
		Dimension: dimension,
		Summary:   BuildSummary(values),
		Warnings:  warningsFromErrors(parseErrs),
	})
}

// buildWindowConfig extracts WindowConfig from HTTP request query params.
func buildWindowConfig(r *http.Request) WindowConfig {
	cfg := DefaultWindowConfig
	if ws := r.FormValue("window_size"); ws != "" {
		if ns, ok := ParseDuration(ws); ok {
			cfg.WindowSize = time.Duration(ns)
		}
	}
	if r.FormValue("fill_empty_windows") == "true" {
		cfg.FillEmptyWindows = true
	}
	if r.FormValue("group_by") == "metric_dimension" {
		cfg.GroupBy = GroupByMetricDimension
	}
	return cfg
}

// writeJSON writes a JSON response with 200 status and indented encoding.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}
