# codeagent-lab

Cross-language analytics summary toolkit — a lab repository for CodeAgent integration testing.

## Overview

This repository implements a small but realistic analytics toolkit across three languages, sharing a unified **summary** schema (`count`, `sum`, `min`, `max`, `average`, `median`). It is designed to exercise multi-file, cross-language planning, code generation, and review workflows.

## Layout

| Directory | Language | Purpose |
|-----------|----------|---------|
| `go/` | Go | Arithmetic helpers (`calc.go`) and statistical summary functions (`stats.go`) |
| `python/` | Python | Reusable stats module with CLI entry point (`stats.py`) |
| `web/` | TypeScript | Display/string helpers (`string.ts`) and the front-desk page for the wheel-throwing class desk (`wheel-class.ts`) |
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

Upload a CSV file to get rolling 5-minute window summaries:

```bash
curl -F "file=@events.csv" http://localhost:8080/api/window-summary
```

### Go — wheel-throwing class desk (front-desk page + waitlist API)

Build the front-desk page once, then start the server:

```bash
cd web && npm install && npm run build && cd ..
cd go && go run ./cmd/server    # serves the page at http://localhost:8080/ and the API under /api/
```

The server flags are `-addr` (default `:8080`), `-web` (built page directory, default `../web/static`),
and `-data` (JSON file that stores today's sessions and waitlists, default `wheel-class.json`; pass `-data ""`
to keep state in memory only).

A fresh desk starts with no sessions. Use **新增场次** on the page to schedule today's classes, register
guests (directly while a seat is free), then keep waitlists per session: add names on the spot, mark who has
been called, filter to people not called yet (queue numbers stay unchanged), seat the first person in line when
a cancellation frees a seat, or remove a guest with a confirmation step (removals can be undone for nine seconds).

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

### Python — CSV rolling window

```bash
python3 python/stats.py --file events.csv
```

Output (JSON):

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
- `NewWheelClassDesk(opts) (*WheelClassDesk, error)` — desk state, reloaded from `DataPath` when set
- `RegisterWheelClassRoutes(mux, desk)` — registers the wheel-class desk API routes

### Wheel-class desk API (`go/waitlist.go`)

| Method & path | Purpose |
|---------------|---------|
| `GET /api/wheel-class` | Today's date, studio clock, sessions with rosters/vacancy, and the sorted waitlist |
| `POST /api/wheel-class/sessions` | Schedule a session (`time`, `end`, `title`, `coach`, `capacity`) |
| `POST /api/wheel-class/sessions/{id}/guests` | Register a guest while a seat is free (`name`) |
| `POST /api/wheel-class/sessions/{id}/cancellations` | Record a guest cancellation, freeing a seat (`guestId`) |
| `POST /api/waitlist` | Add a person to one session's waitlist (`sessionId`, `name`, `phone`, `source`) |
| `DELETE /api/waitlist/{id}` | Remove a waitlist entry |
| `POST /api/waitlist/restore` | Put a removed entry back at its original place (`entry`) |
| `POST /api/waitlist/{id}/contact` | Mark or clear "already called" (`contacted`) |
| `POST /api/waitlist/{id}/seat` | Give a waitlist entry a seat when a seat is free |

Errors are JSON `{"error": "..."}` with 422 for invalid input, 409 for conflicts (duplicate name or
session time, full session), and 404 for entries that are gone. Waitlist entries are ordered by
registration time (`joinedAt`, then `id`), so positions are stable; the contact filter never renumbers them.

### Web helper (`web/src/waitlist.ts`)

- `sortQueue(entries)` / `queueForSession(waitlist, sessionId)` — queue order
- `visibleQueue(queue, onlyUncontacted)` — filtered rows that keep their original positions
- `filterSummary(queue)` — uncontacted count and the text beside the "只看未联系" switch
- `validateWaitlistInput(name, phone)` / `validateSessionDraft(draft)` — client-side checks matching the API

### Python (`stats`)

- `average(values)` → `float`
- `median(values)` → `float`
- `percent_change(prev, current)` → `float`
- `build_summary(values)` → `dict`
- `parse_csv(filepath)` → `list[tuple[datetime, float]]`
- `build_window_summaries(events)` → `list[dict]`

## CSV input format

```csv
timestamp,value
2026-04-01T10:00:00Z,10
2026-04-01T10:02:00Z,20
2026-04-01T10:06:00Z,30
```

- `timestamp`: RFC 3339 format (UTC recommended)
- `value`: floating-point number

## Rolling window design

| Aspect | Rule |
|--------|------|
| Window type | Fixed 5-minute time buckets (not sliding) |
| Boundary | `[start, end)` — an event at exactly `10:05:00` belongs to the `10:05–10:10` bucket |
| Out-of-order input | Sorted by timestamp before grouping |
| Empty windows | Not emitted — only windows containing events appear in output |
| Invalid rows | Skipped with warnings; valid rows are still processed |
| Shared schema | `window_start`, `window_end`, `summary` with `count`/`sum`/`min`/`max`/`average`/`median` |
