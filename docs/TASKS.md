# Test prompts

## Simple prompts

- Issue comment: `/dev:plan explain this repository structure`
- Issue comment: `/dev:code add zero-division handling to go/calc.go and tests`
- PR comment: `/dev:review`
- Mention: `@misaki-codeagent-dev summarize the risk in this change`

## Complex planning prompt (`/dev:plan`)

> Design a streaming pipeline that reads a CSV file of timestamped numeric
> events, computes rolling 5-minute window summaries using the existing
> Go `BuildSummary` function, and exposes the results via a minimal HTTP
> endpoint that returns JSON. The Python CLI should also gain a
> `--file` flag that reads the same CSV format and prints per-window
> summaries. Outline the new files, shared schema, error handling
> strategy, and test plan.

## Implementation prompt (`/dev:code`)

> Add a `Variance(values []float64) float64` and
> `StdDev(values []float64) float64` to `go/stats.go`, with full
> table-driven tests. Then add matching `variance()` and `std_dev()`
> to `python/stats.py` (with tests), and include both new fields in
> each language's `build_summary` output. Update the README to reflect
> the new fields.

## Review prompt (`/dev:review`)

> Review the latest PR for correctness, edge-case coverage, and
> cross-language consistency. Verify that the summary schema
> (`count`, `sum`, `min`, `max`, `average`, `median`) is identical
> across Go structs, Python dicts, and documentation. Flag any
> missing tests for empty input, negative numbers, or single-element
> edge cases.

## Manual verification steps

### Go

```bash
cd go && go test -v ./...
```

Expected: all tests pass, including `stats_test.go` cases for empty
input, negatives, duplicates, and non-mutation of input slices.

### Python — tests

```bash
python3 -m unittest discover -s python -p "test_*.py" -v
```

Expected: all tests pass, covering average, median, percent_change,
and build_summary with edge cases.

### Python — CLI

```bash
python3 python/stats.py --values 10,20,30
```

Expected JSON output:

```json
{
  "count": 3,
  "sum": 60.0,
  "min": 10.0,
  "max": 30.0,
  "average": 20.0,
  "median": 20.0
}
```

### Python — CSV rolling window

```bash
python3 python/stats.py --file events.csv
```

Where `events.csv` contains:

```csv
timestamp,value
2026-04-01T10:00:00Z,10
2026-04-01T10:02:00Z,20
2026-04-01T10:06:00Z,30
```

Expected JSON output:

```json
{
  "windows": [
    {
      "window_start": "2026-04-01T10:00:00Z",
      "window_end": "2026-04-01T10:05:00Z",
      "summary": { "count": 2, "sum": 30.0, "min": 10.0, "max": 20.0, "average": 15.0, "median": 15.0 }
    },
    {
      "window_start": "2026-04-01T10:05:00Z",
      "window_end": "2026-04-01T10:10:00Z",
      "summary": { "count": 1, "sum": 30.0, "min": 30.0, "max": 30.0, "average": 30.0, "median": 30.0 }
    }
  ]
}
```

### Go — HTTP endpoint

```bash
cd go && go run ./cmd/server
# In another terminal:
curl -F "file=@events.csv" http://localhost:8080/api/window-summary
```

Expected: JSON output matching the same window schema as the Python CLI.

### TypeScript — spot-check examples

| Expression | Expected output |
|---|---|
| `slugify("Hello__World!! ")` | `"hello-world"` |
| `slugify("  --leading-- ")` | `"leading"` |
| `formatMetricLabel("avg_session_time")` | `"Avg Session Time"` |
| `formatMetricLabel("avgSessionTime")` | `"Avg Session Time"` |
| `truncateMiddle("abcdefghij", 7)` | `"ab...ij"` |
| `truncateMiddle("short", 10)` | `"short"` |

### TypeScript — boundary behaviour

#### `slugify`

The pipeline applied in order:

1. `trim()` — removes leading/trailing whitespace before any other step.
2. `toLowerCase()` — full lowercase conversion.
3. `replace(/_/g, '-')` — every underscore becomes a hyphen.
4. `replace(/[^\w\s-]/g, '')` — strips punctuation (keeps letters, digits, spaces, hyphens).
5. `replace(/[\s-]+/g, '-')` — collapses any run of spaces and/or hyphens to a single hyphen.
6. `replace(/^-+|-+$/g, '')` — removes any leading or trailing hyphens from the result.

Boundary cases and their expected outputs:

| Expression | Expected output | Why |
|---|---|---|
| `slugify("  hello   world  ")` | `"hello-world"` | Leading/trailing spaces trimmed; internal run collapsed |
| `slugify("hello__world")` | `"hello-world"` | Double underscore → double hyphen → single hyphen (step 3 + 5) |
| `slugify("hello---world")` | `"hello-world"` | Consecutive hyphens collapsed in step 5 |
| `slugify("hello_-_world")` | `"hello-world"` | Mixed underscore+hyphen run collapsed |
| `slugify("  --leading-- ")` | `"leading"` | Trim + leading/trailing hyphens stripped |
| `slugify("!@#$%")` | `""` | All chars stripped; empty string returned |
| `slugify("café")` | `"caf"` | Non-ASCII `é` removed by step 4; `\w` matches only `[a-zA-Z0-9_]` in JS |

#### `formatMetricLabel`

The pipeline applied in order:

1. `replace(/_/g, ' ')` — converts snake_case underscores to spaces.
2. `replace(/([a-z])([A-Z])/g, '$1 $2')` — inserts a space before each uppercase letter preceded by a lowercase letter (camelCase splitting).
3. `replace(/\b\w/g, c => c.toUpperCase())` — title-cases the first character of every word.

Boundary cases and their expected outputs:

| Expression | Expected output | Why |
|---|---|---|
| `formatMetricLabel("total_revenue")` | `"Total Revenue"` | Underscore → space, then title-case |
| `formatMetricLabel("avgSessionTime")` | `"Avg Session Time"` | camelCase split then title-case |
| `formatMetricLabel("avg_session_time")` | `"Avg Session Time"` | snake_case |
| `formatMetricLabel("URLPath")` | `"URLPath"` | No lowercase-then-uppercase boundary, not split |
| `formatMetricLabel("myURLPath")` | `"My URLPath"` | Only the `y→U` boundary is split; `URL` stays together |
| `formatMetricLabel("already Title")` | `"Already Title"` | No separators, already spaced — title-casing applied |
| `formatMetricLabel("")` | `""` | Empty string passes through unchanged |

#### `truncateMiddle`

Boundary constraints:

- If `max < 4`, it is silently clamped to `4`. The minimum meaningful output is `"x...y"` (1 char + `...` + 1 char = 5 chars) but with `max=4` the split is `keep=1`, `front=ceil(0.5)=1`, `back=floor(0.5)=0`, so the result is `input[0] + "..."` with no trailing char.
- If `input.length <= max`, the original string is returned unchanged — no ellipsis is ever added.
- The ellipsis `"..."` is always exactly 3 characters. The kept characters around it are `keep = max - 3`, split asymmetrically: `front = ceil(keep/2)`, `back = floor(keep/2)` (front gets the extra character when `keep` is odd).

Boundary cases and their expected outputs:

| Expression | Expected output | Why |
|---|---|---|
| `truncateMiddle("abcdefghij", 7)` | `"ab...ij"` | `keep=4`, `front=2`, `back=2` |
| `truncateMiddle("abcdefghij", 8)` | `"abc...ij"` | `keep=5`, `front=3`, `back=2` |
| `truncateMiddle("short", 10)` | `"short"` | `length(5) <= max(10)` → unchanged |
| `truncateMiddle("abcd", 4)` | `"abcd"` | `length(4) <= max(4)` → unchanged |
| `truncateMiddle("abcde", 4)` | `"a..."` | `max=4`, `keep=1`, `front=1`, `back=0` — no trailing char |
| `truncateMiddle("abcde", 3)` | `"a..."` | `max` clamped to 4, same as above |
| `truncateMiddle("abcde", 1)` | `"a..."` | `max` clamped to 4, same as above |
| `truncateMiddle("", 7)` | `""` | Empty string: `length(0) <= max(7)` → unchanged |
