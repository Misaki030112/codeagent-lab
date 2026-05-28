# codeagent-lab

Cross-language analytics report platform — a lab repository for CodeAgent integration testing.

## Overview

This repository implements a multi-metric analytics toolkit across three languages that share a unified data model. It is designed for multi-file, cross-language planning, code generation, and review workflows.

| Directory | Language | Purpose |
|-----------|----------|---------|
| `go/` | Go | Core library (`package calc`) and HTTP API server |
| `python/` | Python | Analytics module and multi-command CLI |
| `web/src/` | TypeScript | Dashboard-ready analytics layer |
| `fixtures/` | JSON / CSV | Shared input data and golden expected outputs |
| `docs/` | Markdown | API reference and task notes |

---

## CSV Input Format

### Multi-metric format (primary)

```csv
timestamp,metric,value,dimension,source
2026-04-01T10:00:00Z,revenue,120.5,cn,ads
2026-04-01T10:01:00Z,revenue,80.0,us,organic
2026-04-01T10:02:00Z,latency_ms,240,cn,api
```

| Field | Required | Description |
|-------|----------|-------------|
| `timestamp` | yes | RFC 3339 / ISO 8601 with timezone |
| `metric` | yes | Metric name (e.g. `revenue`, `latency_ms`) |
| `value` | yes | Floating-point number |
| `dimension` | no | Grouping dimension (e.g. region) |
| `source` | no | Event source (retained for future use) |

### Legacy two-column format (backward compat)

```csv
timestamp,value
2026-04-01T10:00:00Z,10
```

---

## Summary Schema

All endpoints and CLI commands return the same extended summary JSON:

```json
{
  "count": 5,
  "sum": 650.0,
  "min": 80.0,
  "max": 200.0,
  "average": 130.0,
  "median": 120.0,
  "variance": 1760.0,
  "std_dev": 41.9524,
  "p90": 180.0,
  "p95": 190.0,
  "first": 100.0,
  "last": 200.0,
  "delta": 100.0,
  "percent_change": 100.0
}
```

`percent_change` is `null` when `first == 0` (undefined division). All fields are `0` for empty input.

Statistics use **population variance** (÷ N, not N−1) and **linear interpolation** for percentiles.

---

## Report Schema

```json
{
  "generated_at": "2026-05-28T02:00:00Z",
  "metric": "revenue",
  "dimension": "cn",
  "window_size": "5m",
  "current_windows": [...],
  "overall_summary": { ... },
  "trend": "up",
  "alerts": ["spike"],
  "warnings": []
}
```

| Field | Values |
|-------|--------|
| `trend` | `up` / `down` / `flat` / `insufficient_data` |
| `alerts` | `spike` / `drop` / `high_variance` (zero or more) |

---

## Quick Start

### Go — run tests

```bash
cd go && PATH=$PATH:/usr/local/go/bin go test ./...
```

### Go — run HTTP server

```bash
cd go && PATH=$PATH:/usr/local/go/bin go run ./cmd/server
```

```bash
# Health check
curl http://localhost:8080/healthz

# Upload multi-metric CSV
curl -F "file=@fixtures/events/multi_metric.csv" \
  "http://localhost:8080/api/summary?metric=revenue"

curl -F "file=@fixtures/events/multi_metric.csv" \
  "http://localhost:8080/api/window-summary?metric=revenue&window_size=5m"

curl -F "file=@fixtures/events/multi_metric.csv" \
  "http://localhost:8080/api/report?metric=revenue"
```

### Python — run tests

```bash
python3 -m unittest discover -s python -p "test_*.py"
```

### Python — CLI

```bash
# Summary from values
python3 python/stats.py summary --values 1,2,3,4,5

# Summary from file
python3 python/stats.py summary --file fixtures/events/basic.csv --metric revenue

# Window summaries
python3 python/stats.py window-summary \
  --file fixtures/events/multi_metric.csv \
  --metric revenue \
  --window-size 5m

# Full report
python3 python/stats.py report \
  --file fixtures/events/multi_metric.csv \
  --metric revenue
```

### TypeScript — run tests

```bash
cd web && npm test
```

---

## API Endpoints

See [`docs/API.md`](docs/API.md) for full API documentation.

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/healthz` | Health check |
| `GET` | `/api/meta` | Version metadata |
| `POST` | `/api/summary` | Overall summary for a metric |
| `POST` | `/api/window-summary` | Per-window summaries |
| `POST` | `/api/report` | Full analytics report |

---

## TypeScript Analytics Layer

| File | Purpose |
|------|---------|
| `web/src/analytics/types.ts` | TypeScript types mirroring Go schema |
| `web/src/analytics/format.ts` | Number, percent, trend, alert formatters |
| `web/src/analytics/transform.ts` | Convert Report → view-model, table rows, chart points |
| `web/src/analytics/query.ts` | Build/parse API query params and URLs |

---

## Fixtures and Contract Tests

Shared fixtures in `fixtures/` validate cross-language consistency:

```
fixtures/
  events/
    basic.csv               — 5 revenue events in one 5-minute window
    multi_metric.csv        — revenue + latency_ms, two 5-minute windows
    invalid_rows.csv        — 4 invalid rows, 3 valid events
  expected/
    basic_summary.json      — golden summary for basic.csv
    multi_metric_revenue_5m.json  — golden window output
```

Both Go (`go/fixtures_test.go`) and Python (`python/test_stats.py`) parse the same CSV files and compare against the same golden JSON, verifying cross-language consistency.

---

## Boundary Behaviour

| Scenario | Behaviour |
|----------|-----------|
| Empty CSV | Returns 0-count summary / empty windows array |
| Single value | Variance = 0, StdDev = 0, Delta = 0, PercentChange = null if value == 0 |
| `first == 0` | `percent_change = null` (identical in Go and Python) |
| Invalid row | Skipped with structured warning; valid rows still processed |
| Empty metric field | Row skipped with warning |
| No timezone in timestamp (Python) | Treated as UTC with warning |
| Missing `metric` query param on `/api/summary` | Returns all metrics |
| Window boundary event | Belongs to the **next** window (`[start, end)` semantics) |

---

## Window Aggregation Design

| Aspect | Rule |
|--------|------|
| Window type | Fixed tumbling buckets (not sliding) |
| Default window | 5 minutes |
| Supported sizes | `1m`, `5m`, `15m`, `1h` (and any `Ns`/`Nm`/`Nh`) |
| Boundary | `[start, end)` — event at `10:05:00` → `10:05–10:10` bucket |
| Group-by | `metric` (default) or `metric_dimension` |
| Empty windows | Not emitted unless `fill_empty_windows=true` |
| Output order | Sorted by `(window_start, metric, dimension)` |

---

## Go Package API (`package calc`)

### Statistical functions

| Function | Description |
|----------|-------------|
| `Sum(values)` | Sum |
| `Average(values)` | Arithmetic mean |
| `Median(values)` | Median (non-mutating) |
| `Variance(values)` | Population variance |
| `StdDev(values)` | Population standard deviation |
| `Percentile(values, p)` | p-th percentile, linear interpolation |
| `PercentChange(prev, current)` | Percentage change |
| `BuildSummary(values)` | Full extended summary |

### Parsing and aggregation

| Function | Description |
|----------|-------------|
| `ParseCSV(r)` | Parse legacy `timestamp,value` CSV |
| `ParseCSVEvents(r)` | Parse multi-metric CSV |
| `FilterEvents(events, metric, dim)` | Filter by metric/dimension |
| `SortEventsByTime(events)` | In-place sort by timestamp |
| `BuildWindowSummaries(events)` | 5-minute windows (default config) |
| `BuildWindowSummariesWithConfig(events, cfg)` | Configurable windows |
| `BuildReport(events, warnings, metric, dim, cfg)` | Full report |

---

## Python Module API (`python/stats.py`)

| Function | Description |
|----------|-------------|
| `average(values)` | Arithmetic mean |
| `median(values)` | Median |
| `variance(values)` | Population variance |
| `std_dev(values)` | Population standard deviation |
| `percentile(values, p)` | p-th percentile |
| `percent_change(prev, current)` | Percentage change |
| `build_summary(values)` | Full extended summary dict |
| `parse_csv(filepath)` | Parse legacy CSV |
| `parse_csv_events(filepath)` | Parse multi-metric CSV |
| `filter_events(events, metric, dim)` | Filter events |
| `build_window_summaries(events)` | Legacy window aggregation |
| `build_window_summaries_with_config(events, cfg)` | Configurable windows |

### `python/report.py`

| Function | Description |
|----------|-------------|
| `build_report(events, warnings, metric, dim, cfg)` | Full report dict |
