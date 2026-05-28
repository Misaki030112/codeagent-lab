package calc

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// --- ParseCSV (legacy 2-column) ---

func TestParseCSVNormal(t *testing.T) {
	input := "timestamp,value\n2026-04-01T10:00:00Z,10\n2026-04-01T10:02:00Z,20\n"
	events, errs := ParseCSV(strings.NewReader(input))
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0].Value != 10 || events[1].Value != 20 {
		t.Fatalf("unexpected values: %v", events)
	}
	if events[0].Metric != "default" {
		t.Fatalf("legacy CSV should set Metric='default', got %q", events[0].Metric)
	}
}

func TestParseCSVEmptyFile(t *testing.T) {
	events, errs := ParseCSV(strings.NewReader(""))
	if len(events) != 0 || len(errs) != 1 {
		t.Fatalf("expected 0 events and 1 error, got %d events %d errs", len(events), len(errs))
	}
}

func TestParseCSVHeaderOnly(t *testing.T) {
	events, errs := ParseCSV(strings.NewReader("timestamp,value\n"))
	if len(events) != 0 || len(errs) != 0 {
		t.Fatalf("expected 0 events 0 errs, got %d events %d errs", len(events), len(errs))
	}
}

func TestParseCSVInvalidHeader(t *testing.T) {
	events, errs := ParseCSV(strings.NewReader("time,val\n1,2\n"))
	if len(events) != 0 || len(errs) != 1 || !strings.Contains(errs[0].Error(), "invalid CSV header") {
		t.Fatalf("expected header error, got events=%d errs=%v", len(events), errs)
	}
}

func TestParseCSVInvalidTimestamp(t *testing.T) {
	input := "timestamp,value\nnot-a-time,10\n2026-04-01T10:00:00Z,20\n"
	events, errs := ParseCSV(strings.NewReader(input))
	if len(events) != 1 || len(errs) != 1 || !strings.Contains(errs[0].Error(), "invalid timestamp") {
		t.Fatalf("expected 1 event and timestamp error, got events=%d errs=%v", len(events), errs)
	}
}

func TestParseCSVInvalidValue(t *testing.T) {
	input := "timestamp,value\n2026-04-01T10:00:00Z,abc\n2026-04-01T10:01:00Z,5\n"
	events, errs := ParseCSV(strings.NewReader(input))
	if len(events) != 1 || len(errs) != 1 || !strings.Contains(errs[0].Error(), "invalid value") {
		t.Fatalf("expected 1 event and value error, got events=%d errs=%v", len(events), errs)
	}
}

// --- ParseCSVEvents (multi-metric 3+ column) ---

func TestParseCSVEventsNormal(t *testing.T) {
	input := "timestamp,metric,value,dimension,source\n" +
		"2026-04-01T10:00:00Z,revenue,120.5,cn,ads\n" +
		"2026-04-01T10:01:00Z,latency_ms,240.0,us,api\n"
	events, errs := ParseCSVEvents(strings.NewReader(input))
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0].Metric != "revenue" || events[0].Value != 120.5 || events[0].Dimension != "cn" {
		t.Fatalf("event 0 wrong: %+v", events[0])
	}
	if events[1].Metric != "latency_ms" || events[1].Source != "api" {
		t.Fatalf("event 1 wrong: %+v", events[1])
	}
}

func TestParseCSVEventsInvalidHeader(t *testing.T) {
	_, errs := ParseCSVEvents(strings.NewReader("timestamp,value\n"))
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "invalid CSV header") {
		t.Fatalf("expected header error, got %v", errs)
	}
}

func TestParseCSVEventsEmptyMetricSkipped(t *testing.T) {
	input := "timestamp,metric,value\n" +
		"2026-04-01T10:00:00Z,,100.0\n" +
		"2026-04-01T10:01:00Z,revenue,200.0\n"
	events, errs := ParseCSVEvents(strings.NewReader(input))
	if len(events) != 1 || len(errs) != 1 {
		t.Fatalf("expected 1 event, 1 warning, got %d events %d errs", len(events), len(errs))
	}
}

func TestParseCSVEventsThreeColumns(t *testing.T) {
	input := "timestamp,metric,value\n2026-04-01T10:00:00Z,revenue,99.9\n"
	events, errs := ParseCSVEvents(strings.NewReader(input))
	if len(errs) != 0 || len(events) != 1 {
		t.Fatalf("unexpected result: events=%d errs=%v", len(events), errs)
	}
	if events[0].Dimension != "" || events[0].Source != "" {
		t.Fatalf("optional fields should be empty: %+v", events[0])
	}
}

// --- BuildWindowSummaries ---

func TestBuildWindowSummariesEmpty(t *testing.T) {
	if result := BuildWindowSummaries(nil); result != nil {
		t.Fatalf("expected nil, got %v", result)
	}
}

func TestBuildWindowSummariesSingleWindow(t *testing.T) {
	events := []Event{
		{Timestamp: mustParseTime("2026-04-01T10:00:00Z"), Metric: "m", Value: 10},
		{Timestamp: mustParseTime("2026-04-01T10:02:00Z"), Metric: "m", Value: 20},
		{Timestamp: mustParseTime("2026-04-01T10:04:59Z"), Metric: "m", Value: 30},
	}
	windows := BuildWindowSummaries(events)
	if len(windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(windows))
	}
	w := windows[0]
	if w.WindowStart != "2026-04-01T10:00:00Z" {
		t.Fatalf("window_start = %s", w.WindowStart)
	}
	if w.WindowEnd != "2026-04-01T10:05:00Z" {
		t.Fatalf("window_end = %s", w.WindowEnd)
	}
	if w.Summary.Count != 3 || w.Summary.Sum != 60 {
		t.Fatalf("count=%d sum=%f, want 3/60", w.Summary.Count, w.Summary.Sum)
	}
}

func TestBuildWindowSummariesMultipleWindows(t *testing.T) {
	events := []Event{
		{Timestamp: mustParseTime("2026-04-01T10:00:00Z"), Metric: "m", Value: 10},
		{Timestamp: mustParseTime("2026-04-01T10:06:00Z"), Metric: "m", Value: 30},
		{Timestamp: mustParseTime("2026-04-01T10:11:00Z"), Metric: "m", Value: 40},
	}
	windows := BuildWindowSummaries(events)
	if len(windows) != 3 {
		t.Fatalf("expected 3 windows, got %d", len(windows))
	}
}

func TestBuildWindowSummariesBoundaryPoint(t *testing.T) {
	events := []Event{
		{Timestamp: mustParseTime("2026-04-01T10:04:59Z"), Metric: "m", Value: 1},
		{Timestamp: mustParseTime("2026-04-01T10:05:00Z"), Metric: "m", Value: 2},
	}
	windows := BuildWindowSummaries(events)
	if len(windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(windows))
	}
	if windows[0].Summary.Sum != 1 || windows[1].Summary.Sum != 2 {
		t.Fatalf("boundary sums wrong: %v %v", windows[0].Summary.Sum, windows[1].Summary.Sum)
	}
}

func TestBuildWindowSummariesConfigurableWindow(t *testing.T) {
	cfg := WindowConfig{WindowSize: time.Minute, GroupBy: GroupByMetric}
	events := []Event{
		{Timestamp: mustParseTime("2026-04-01T10:00:00Z"), Metric: "m", Value: 1},
		{Timestamp: mustParseTime("2026-04-01T10:00:30Z"), Metric: "m", Value: 2},
		{Timestamp: mustParseTime("2026-04-01T10:01:00Z"), Metric: "m", Value: 3},
	}
	windows := BuildWindowSummariesWithConfig(events, cfg)
	if len(windows) != 2 {
		t.Fatalf("expected 2 windows for 1m config, got %d", len(windows))
	}
	if windows[0].Summary.Count != 2 || windows[1].Summary.Count != 1 {
		t.Fatalf("window counts wrong: %d %d", windows[0].Summary.Count, windows[1].Summary.Count)
	}
}

func TestBuildWindowSummariesMultiMetric(t *testing.T) {
	events := []Event{
		{Timestamp: mustParseTime("2026-04-01T10:00:00Z"), Metric: "revenue", Value: 100},
		{Timestamp: mustParseTime("2026-04-01T10:01:00Z"), Metric: "latency", Value: 200},
		{Timestamp: mustParseTime("2026-04-01T10:02:00Z"), Metric: "revenue", Value: 150},
	}
	windows := BuildWindowSummaries(events)
	// Both metrics in same window → 2 window summaries
	if len(windows) != 2 {
		t.Fatalf("expected 2 window summaries (one per metric), got %d", len(windows))
	}
}

func TestBuildWindowSummariesFillEmpty(t *testing.T) {
	cfg := WindowConfig{
		WindowSize:       5 * time.Minute,
		FillEmptyWindows: true,
		GroupBy:          GroupByMetric,
	}
	events := []Event{
		{Timestamp: mustParseTime("2026-04-01T10:00:00Z"), Metric: "m", Value: 1},
		{Timestamp: mustParseTime("2026-04-01T10:10:00Z"), Metric: "m", Value: 2},
	}
	windows := BuildWindowSummariesWithConfig(events, cfg)
	// Should have 3 windows: 10:00, 10:05 (empty), 10:10
	if len(windows) != 3 {
		t.Fatalf("expected 3 windows with fill_empty_windows, got %d", len(windows))
	}
	if windows[1].Summary.Count != 0 {
		t.Fatalf("middle window should be empty, count=%d", windows[1].Summary.Count)
	}
}

// --- FilterEvents ---

func TestFilterEventsByMetric(t *testing.T) {
	events := []Event{
		{Metric: "revenue", Value: 100},
		{Metric: "latency", Value: 200},
		{Metric: "revenue", Value: 150},
	}
	filtered := FilterEvents(events, "revenue", "")
	if len(filtered) != 2 {
		t.Fatalf("expected 2 revenue events, got %d", len(filtered))
	}
}

func TestFilterEventsByMetricAndDimension(t *testing.T) {
	events := []Event{
		{Metric: "revenue", Dimension: "cn", Value: 100},
		{Metric: "revenue", Dimension: "us", Value: 200},
		{Metric: "revenue", Dimension: "cn", Value: 150},
	}
	filtered := FilterEvents(events, "revenue", "cn")
	if len(filtered) != 2 {
		t.Fatalf("expected 2 cn events, got %d", len(filtered))
	}
}

// --- HTTP Handler (window-summary) ---

func postMultiMetricCSV(t *testing.T, csvData string) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := createMultipartForm(t, "file", "data.csv", csvData)
	req := httptest.NewRequest(http.MethodPost, "/api/window-summary", body)
	req.Header.Set("Content-Type", contentType)
	rr := httptest.NewRecorder()
	HandleWindowSummary(rr, req)
	return rr
}

func decodeWindowResult(t *testing.T, rr *httptest.ResponseRecorder) WindowResult {
	t.Helper()
	var result WindowResult
	if err := json.Unmarshal(rr.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to parse JSON: %v\nbody: %s", err, rr.Body.String())
	}
	return result
}

func TestHandleWindowSummarySuccess(t *testing.T) {
	csv := "timestamp,metric,value\n2026-04-01T10:00:00Z,revenue,10\n2026-04-01T10:02:00Z,revenue,20\n"
	rr := postMultiMetricCSV(t, csv)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	result := decodeWindowResult(t, rr)
	if len(result.Windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(result.Windows))
	}
}

func TestHandleWindowSummaryEmptyCSV(t *testing.T) {
	csv := "timestamp,metric,value\n"
	rr := postMultiMetricCSV(t, csv)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	result := decodeWindowResult(t, rr)
	if len(result.Windows) != 0 {
		t.Fatalf("expected 0 windows, got %d", len(result.Windows))
	}
}

func TestHandleWindowSummaryMethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/window-summary", nil)
	rr := httptest.NewRecorder()
	HandleWindowSummary(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rr.Code)
	}
}

func TestHandleWindowSummaryBadCSV(t *testing.T) {
	rr := postMultiMetricCSV(t, "bad,header\n1,2\n")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleWindowSummaryPartialErrors(t *testing.T) {
	csv := "timestamp,metric,value\nnot-a-time,revenue,10\n2026-04-01T10:00:00Z,revenue,20\n"
	rr := postMultiMetricCSV(t, csv)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	result := decodeWindowResult(t, rr)
	if len(result.Windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(result.Windows))
	}
	if len(result.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d", len(result.Warnings))
	}
	if !strings.Contains(result.Warnings[0].Message, "invalid timestamp") {
		t.Fatalf("expected timestamp warning, got %q", result.Warnings[0].Message)
	}
}

// --- ParseDuration ---

func TestParseDurationMinutes(t *testing.T) {
	ns, ok := ParseDuration("5m")
	if !ok || ns != 5*60*int64(1e9) {
		t.Fatalf("ParseDuration(5m) = %d,%v", ns, ok)
	}
}

func TestParseDurationHours(t *testing.T) {
	ns, ok := ParseDuration("1h")
	if !ok || ns != 3600*int64(1e9) {
		t.Fatalf("ParseDuration(1h) = %d,%v", ns, ok)
	}
}

func TestParseDurationInvalid(t *testing.T) {
	if _, ok := ParseDuration("bad"); ok {
		t.Fatal("ParseDuration(bad) should fail")
	}
	if _, ok := ParseDuration("0m"); ok {
		t.Fatal("ParseDuration(0m) should fail")
	}
}

// --- Helpers ---

func mustParseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func createMultipartForm(t *testing.T, fieldName, fileName, content string) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile(fieldName, fileName)
	if err != nil {
		t.Fatalf("failed to create form file: %v", err)
	}
	part.Write([]byte(content))
	writer.Close()
	return &buf, writer.FormDataContentType()
}
