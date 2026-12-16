# codeagent-lab

Cross-language analytics summary toolkit — a lab repository for CodeAgent integration testing.

## Overview

This repository implements a small but realistic analytics toolkit across three languages, sharing a unified **summary** schema (`count`, `sum`, `min`, `max`, `average`, `median`). It is designed to exercise multi-file, cross-language planning, code generation, and review workflows.

## Layout

| Directory | Language | Purpose |
|-----------|----------|---------|
| `go/` | Go | Arithmetic helpers (`calc.go`) and statistical summary functions (`stats.go`) |
| `python/` | Python | Reusable stats module with CLI entry point (`stats.py`) |
| `web/` | TypeScript | Display/string helpers for analytics dashboards (`string.ts`) |
| `docs/` | Markdown | Test prompts and manual verification steps |

## Quick start

### Go — run tests

```bash
cd go && go test ./...
```

### Go — run HTTP server

```bash
cd go && go run ./cmd/server
```

Upload a CSV file for five-minute summaries, or set `window_minutes` to `5`, `15`, or `60`. Invalid or repeated values return HTTP 400.

```bash
curl -F "file=@events.csv" http://localhost:8080/api/window-summary
curl -F "file=@events.csv" 'http://localhost:8080/api/window-summary?window_minutes=15'
```

### Python — run tests

```bash
cd python && python3 -m unittest discover -s . -p "test_*.py"
```

### Python — CLI demo

```bash
python3 python/stats.py --values 1,2,3,4,5
```

Output (JSON):

```json
{
  "count": 5,
  "sum": 15,
  "min": 1,
  "max": 5,
  "average": 3.0,
  "median": 3
}
```

### Python — CSV time windows

With `--file`, use `--window-minutes` to group events into 5, 15, or 60 minute intervals. The default is 5 minutes.

```bash
python3 python/stats.py --file events.csv
python3 python/stats.py --file events.csv --window-minutes 15
```

The first command produces five-minute summaries.

```json
{
  "windows": [
    {
      "window_start": "2026-04-01T10:00:00Z",
      "window_end": "2026-04-01T10:05:00Z",
      "summary": {
        "count": 2,
        "sum": 30.0,
        "min": 10.0,
        "max": 20.0,
        "average": 15.0,
        "median": 15.0
      }
    }
  ]
}
```

> **Note:** `--values` and `--file` are mutually exclusive.

### TypeScript — function reference

| Function | Description | Example |
|----------|-------------|---------|
| `slugify(input)` | URL-safe slug | `"Hello World!"` → `"hello-world"` |
| `formatMetricLabel(key)` | Title-case label from snake/camel key | `"total_revenue"` → `"Total Revenue"` |
| `buildSummaryAnchor(section, label)` | HTML anchor for summary navigation | `("revenue", "Rev")` → `<a href="#revenue">Rev</a>` |
| `truncateMiddle(input, max)` | Ellipsis in the middle | `("abcdefghij", 7)` → `"ab...ij"` |

## API summary

### Go (`package calc`)

- `Add(a, b int) int`
- `Divide(a, b int) (int, error)`
- `Sum(values []float64) float64`
- `Average(values []float64) float64`
- `Median(values []float64) float64`
- `PercentChange(prev, current float64) (float64, error)`
- `BuildSummary(values []float64) Summary`
- `ParseCSV(r io.Reader) ([]Event, []error)` — parse `timestamp,value` CSV
- `BuildWindowSummaries(events []Event) []WindowSummary` — fixed 5-min window aggregation
- `HandleWindowSummary(w, r)` — HTTP handler (POST multipart form with `file` field)

### Python (`stats`)

- `average(values)` → `float`
- `median(values)` → `float`
- `percent_change(prev, current)` → `float`
- `build_summary(values)` → `dict`
- `parse_csv(filepath)` → `list[tuple[datetime, float]]`
- `build_window_summaries(events, window_minutes=5)` → `list[dict]`

## CSV input format

```csv
timestamp,value
2026-04-01T10:00:00Z,10
2026-04-01T10:02:00Z,20
2026-04-01T10:06:00Z,30
```

- `timestamp`: RFC 3339 format (UTC recommended)
- `value`: floating-point number

## Time windows

| Aspect | Rule |
|--------|------|
| Window type | Fixed intervals aligned to the UTC hour. The default is 5 minutes. |
| Boundary | `[start, end)` — with the default interval, an event at exactly `10:05:00` belongs to the `10:05–10:10` bucket |
| Out-of-order input | Grouped by timestamp and returned in chronological order |
| Empty windows | Not emitted — only windows containing events appear in output |
| Invalid rows | Skipped with warnings; valid rows are still processed |
| Shared schema | `window_start`, `window_end`, `summary` with `count`/`sum`/`min`/`max`/`average`/`median` |
