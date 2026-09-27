# API Reference

Base URL: `http://localhost:8080` (default)

All POST endpoints accept `multipart/form-data` with a `file` field containing the CSV data.

---

## GET /healthz

Health check.

**Response 200**
```json
{"status": "ok"}
```

---

## GET /api/meta

Version and build metadata.

**Response 200**
```json
{
  "version": "1.0.0",
  "build_time": "2026-05-28T02:00:00Z"
}
```

---

## POST /api/summary

Upload a CSV file and return an extended summary for one metric (or all events if no metric is specified).

**Form fields**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `file` | file | yes | CSV file (multi-metric format) |

**Query parameters**

| Parameter | Default | Description |
|-----------|---------|-------------|
| `metric` | — | Filter by metric name |
| `dimension` | — | Filter by dimension |

**Response 200**
```json
{
  "metric": "revenue",
  "dimension": "cn",
  "summary": {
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
  },
  "warnings": []
}
```

**Error responses**

| Status | `code` | Cause |
|--------|--------|-------|
| 400 | `missing_file` | No `file` field in the upload |
| 400 | `csv_parse_error` | Header row is invalid or file is empty |
| 405 | `method_not_allowed` | Non-POST request |

---

## POST /api/window-summary

Upload a CSV file and return per-window summaries.

**Form fields**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `file` | file | yes | CSV file |

**Query parameters**

| Parameter | Default | Description |
|-----------|---------|-------------|
| `metric` | — | Filter by metric |
| `dimension` | — | Filter by dimension |
| `window_size` | `5m` | Window size (`1m`, `5m`, `15m`, `1h`, …) |
| `fill_empty_windows` | `false` | Fill gaps with zero-count windows |
| `group_by` | `metric` | `metric` or `metric_dimension` |

**Response 200**
```json
{
  "windows": [
    {
      "window_start": "2026-04-01T10:00:00Z",
      "window_end": "2026-04-01T10:05:00Z",
      "metric": "revenue",
      "summary": { "count": 3, "sum": 290.5, ... }
    }
  ],
  "warnings": []
}
```

---

## POST /api/report

Upload a CSV file and return a full analytics report with trend detection and anomaly alerts.

**Form fields**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `file` | file | yes | CSV file |

**Query parameters**

| Parameter | Default | Description |
|-----------|---------|-------------|
| `metric` | — | **Required.** Metric to report on |
| `dimension` | — | Filter by dimension |
| `window_size` | `5m` | Window size |
| `fill_empty_windows` | `false` | Fill gaps |
| `group_by` | `metric` | `metric` or `metric_dimension` |

**Response 200**
```json
{
  "generated_at": "2026-05-28T02:00:00Z",
  "metric": "revenue",
  "dimension": "cn",
  "window_size": "5m",
  "current_windows": [ ... ],
  "overall_summary": { ... },
  "trend": "up",
  "alerts": ["spike"],
  "warnings": []
}
```

**Trend values**

| Value | Meaning |
|-------|---------|
| `up` | Second-half average > first-half by > 10% |
| `down` | Second-half average < first-half by > 10% |
| `flat` | Less than 10% relative change |
| `insufficient_data` | Fewer than 2 windows |

**Alert values**

| Value | Trigger |
|-------|---------|
| `spike` | Window average > overall mean + 2 × std_dev |
| `drop` | Window average < overall mean − 2 × std_dev |
| `high_variance` | Coefficient of variation > 0.5 |

**Error responses**

| Status | `code` | Cause |
|--------|--------|-------|
| 400 | `missing_file` | No `file` field |
| 400 | `missing_metric` | `metric` query param not provided |
| 400 | `csv_parse_error` | CSV is unparseable |
| 405 | `method_not_allowed` | Non-POST request |

---

## Error Response Format

All error responses use a consistent JSON body:

```json
{
  "code": "missing_metric",
  "message": "query parameter 'metric' is required"
}
```

## Warning Format

Parse warnings in responses follow this structure:

```json
{
  "line": 3,
  "field": "timestamp",
  "message": "invalid timestamp \"not-a-time\""
}
```

`line` and `field` are omitted when not applicable.

---

## Example: Full Workflow

```bash
# 1. Start the server
cd go && go run ./cmd/server

# 2. Get a summary of all revenue events
curl -F "file=@fixtures/events/multi_metric.csv" \
  "http://localhost:8080/api/summary?metric=revenue"

# 3. Get 15-minute windows grouped by metric+dimension
curl -F "file=@fixtures/events/multi_metric.csv" \
  "http://localhost:8080/api/window-summary?metric=revenue&window_size=15m&group_by=metric_dimension"

# 4. Get a full report with spike detection
curl -F "file=@fixtures/events/multi_metric.csv" \
  "http://localhost:8080/api/report?metric=revenue"
```
