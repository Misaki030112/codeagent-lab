"""Cross-language analytics summary toolkit — Python module.

Provides statistical functions, multi-metric CSV parsing, window aggregation,
and a multi-command CLI matching the Go API contract.

Usage as CLI:
    python3 python/stats.py summary --values 1,2,3
    python3 python/stats.py summary --file events.csv --metric revenue
    python3 python/stats.py window-summary --file events.csv --metric revenue --window-size 5m
    python3 python/stats.py report --file events.csv --metric revenue
"""

from __future__ import annotations

import argparse
import csv
import json
import math
import sys
from datetime import datetime, timedelta, timezone
from typing import Iterable, Optional

# ---------------------------------------------------------------------------
# Statistical functions
# ---------------------------------------------------------------------------

def average(values: Iterable[float]) -> float:
    """Return the arithmetic mean. Returns 0 for empty input."""
    items = list(values)
    if not items:
        return 0.0
    return sum(items) / len(items)


def median(values: Iterable[float]) -> float:
    """Return the median. Returns 0 for empty input."""
    items = sorted(values)
    n = len(items)
    if n == 0:
        return 0.0
    if n % 2 == 1:
        return items[n // 2]
    return (items[n // 2 - 1] + items[n // 2]) / 2


def variance(values: Iterable[float]) -> float:
    """Return the population variance. Returns 0 for fewer than 2 values."""
    items = list(values)
    n = len(items)
    if n < 2:
        return 0.0
    mean = sum(items) / n
    return sum((v - mean) ** 2 for v in items) / n


def std_dev(values: Iterable[float]) -> float:
    """Return the population standard deviation."""
    return math.sqrt(variance(values))


def percentile(values: Iterable[float], p: float) -> float:
    """Return the p-th percentile (0 <= p <= 1) using linear interpolation.

    Returns 0 for empty input; returns the single value for a one-element list.
    Uses the same algorithm as the Go implementation for cross-language consistency.
    """
    items = sorted(values)
    n = len(items)
    if n == 0:
        return 0.0
    if n == 1:
        return items[0]
    idx = p * (n - 1)
    lower = int(math.floor(idx))
    upper = int(math.ceil(idx))
    if lower == upper:
        return items[lower]
    frac = idx - lower
    return items[lower] + frac * (items[upper] - items[lower])


def percent_change(prev: float, current: float) -> float:
    """Return the percentage change from prev to current.

    Raises ValueError if prev is zero.
    """
    if prev == 0:
        raise ValueError("previous value cannot be zero")
    return ((current - prev) / abs(prev)) * 100


def build_summary(values: Iterable[float]) -> dict:
    """Return an extended summary dict.

    Fields: count, sum, min, max, average, median, variance, std_dev,
    p90, p95, first, last, delta, percent_change.

    percent_change is null when the first value is zero (undefined division).
    All numeric fields are 0 for empty input.
    """
    items = list(values)
    if not items:
        return {
            "count": 0,
            "sum": 0.0,
            "min": 0.0,
            "max": 0.0,
            "average": 0.0,
            "median": 0.0,
            "variance": 0.0,
            "std_dev": 0.0,
            "p90": 0.0,
            "p95": 0.0,
            "first": 0.0,
            "last": 0.0,
            "delta": 0.0,
            "percent_change": None,
        }

    first = items[0]
    last = items[-1]
    delta = last - first
    pc = None
    if first != 0:
        pc = ((last - first) / abs(first)) * 100

    return {
        "count": len(items),
        "sum": sum(items),
        "min": min(items),
        "max": max(items),
        "average": average(items),
        "median": median(items),
        "variance": variance(items),
        "std_dev": std_dev(items),
        "p90": percentile(items, 0.90),
        "p95": percentile(items, 0.95),
        "first": first,
        "last": last,
        "delta": delta,
        "percent_change": pc,
    }


# ---------------------------------------------------------------------------
# Event model
# ---------------------------------------------------------------------------

class Event:
    __slots__ = ("timestamp", "metric", "value", "dimension", "source")

    def __init__(
        self,
        timestamp: datetime,
        metric: str,
        value: float,
        dimension: str = "",
        source: str = "",
    ) -> None:
        self.timestamp = timestamp
        self.metric = metric
        self.value = value
        self.dimension = dimension
        self.source = source


class WindowConfig:
    def __init__(
        self,
        window_size: timedelta = timedelta(minutes=5),
        fill_empty_windows: bool = False,
        group_by: str = "metric",
    ) -> None:
        self.window_size = window_size
        self.fill_empty_windows = fill_empty_windows
        self.group_by = group_by  # "metric" or "metric_dimension"


DEFAULT_WINDOW_CONFIG = WindowConfig()


def parse_window_size(s: str) -> timedelta:
    """Parse a window-size string (e.g. '5m', '1h', '30s') to a timedelta.

    Raises ValueError for unrecognised formats.
    """
    if len(s) < 2:
        raise ValueError(f"invalid window size: {s!r}")
    unit = s[-1]
    try:
        n = int(s[:-1])
    except ValueError:
        raise ValueError(f"invalid window size: {s!r}")
    if n <= 0:
        raise ValueError(f"window size must be positive: {s!r}")
    if unit == "s":
        return timedelta(seconds=n)
    if unit == "m":
        return timedelta(minutes=n)
    if unit == "h":
        return timedelta(hours=n)
    raise ValueError(f"unsupported window size unit {unit!r} in {s!r}")


def format_window_size(td: timedelta) -> str:
    """Format a timedelta as a compact window-size string."""
    total = int(td.total_seconds())
    if total % 3600 == 0:
        return f"{total // 3600}h"
    if total % 60 == 0:
        return f"{total // 60}m"
    return f"{total}s"


# ---------------------------------------------------------------------------
# CSV parsing
# ---------------------------------------------------------------------------

class ParseWarning:
    def __init__(self, line: int, field: str, message: str) -> None:
        self.line = line
        self.field = field
        self.message = message

    def to_dict(self) -> dict:
        d: dict = {"message": self.message}
        if self.line:
            d["line"] = self.line
        if self.field:
            d["field"] = self.field
        return d


def parse_csv(filepath: str) -> list[tuple[datetime, float]]:
    """Parse a legacy two-column CSV (timestamp,value).

    Returns a list of (datetime, float) tuples. Invalid rows are warned and
    skipped. Raises SystemExit on fatal errors (missing file, bad header).
    """
    try:
        f = open(filepath, newline="")
    except OSError as exc:
        print(f"Error opening file: {exc}", file=sys.stderr)
        sys.exit(1)

    with f:
        reader = csv.reader(f)
        try:
            header = next(reader)
        except StopIteration:
            print("Error: CSV file is empty", file=sys.stderr)
            sys.exit(1)

        if len(header) < 2 or header[0] != "timestamp" or header[1] != "value":
            print(
                f"Error: invalid CSV header: expected [timestamp, value], got {header}",
                file=sys.stderr,
            )
            sys.exit(1)

        events: list[tuple[datetime, float]] = []
        for line_num, row in enumerate(reader, start=2):
            if len(row) < 2:
                print(f"Warning: line {line_num}: expected 2 columns, got {len(row)}", file=sys.stderr)
                continue
            try:
                ts = datetime.fromisoformat(row[0])
            except ValueError:
                print(f"Warning: line {line_num}: invalid timestamp {row[0]!r}", file=sys.stderr)
                continue
            if ts.tzinfo is None:
                print(f"Warning: line {line_num}: timestamp {row[0]!r} has no timezone", file=sys.stderr)
                continue
            try:
                val = float(row[1])
            except ValueError:
                print(f"Warning: line {line_num}: invalid value {row[1]!r}", file=sys.stderr)
                continue
            events.append((ts, val))

    return events


def parse_csv_events(filepath: str) -> tuple[list[Event], list[ParseWarning]]:
    """Parse a multi-metric CSV (timestamp,metric,value[,dimension[,source]]).

    Returns (events, warnings). Invalid rows produce warnings and are skipped.
    Raises SystemExit on fatal errors (missing file, bad header).
    """
    try:
        f = open(filepath, newline="")
    except OSError as exc:
        print(f"Error opening file: {exc}", file=sys.stderr)
        sys.exit(1)

    with f:
        reader = csv.reader(f)
        try:
            header = next(reader)
        except StopIteration:
            print("Error: CSV file is empty", file=sys.stderr)
            sys.exit(1)

        if len(header) < 3 or header[0] != "timestamp" or header[1] != "metric" or header[2] != "value":
            print(
                f"Error: invalid CSV header: expected [timestamp, metric, value, ...], got {header}",
                file=sys.stderr,
            )
            sys.exit(1)

        events: list[Event] = []
        warnings: list[ParseWarning] = []

        for line_num, row in enumerate(reader, start=2):
            if len(row) < 3:
                warnings.append(ParseWarning(line_num, "", f"expected at least 3 columns, got {len(row)}"))
                continue
            try:
                ts = datetime.fromisoformat(row[0])
            except ValueError:
                warnings.append(ParseWarning(line_num, "timestamp", f"invalid timestamp {row[0]!r}"))
                continue
            if ts.tzinfo is None:
                ts = ts.replace(tzinfo=timezone.utc)

            metric = row[1]
            if not metric:
                warnings.append(ParseWarning(line_num, "metric", "metric is empty"))
                continue

            try:
                val = float(row[2])
            except ValueError:
                warnings.append(ParseWarning(line_num, "value", f"invalid value {row[2]!r}"))
                continue

            dimension = row[3] if len(row) > 3 else ""
            source = row[4] if len(row) > 4 else ""
            events.append(Event(ts, metric, val, dimension, source))

    return events, warnings


# ---------------------------------------------------------------------------
# Filtering & sorting
# ---------------------------------------------------------------------------

def filter_events(events: list[Event], metric: str, dimension: str = "") -> list[Event]:
    """Return events matching the given metric (and optional dimension)."""
    return [
        e for e in events
        if e.metric == metric and (not dimension or e.dimension == dimension)
    ]


# ---------------------------------------------------------------------------
# Window aggregation
# ---------------------------------------------------------------------------

def _window_start(ts: datetime, window_size: timedelta) -> datetime:
    """Return the start of the bucket containing ts."""
    ts_utc = ts.astimezone(timezone.utc)
    total_seconds = int(window_size.total_seconds())
    epoch = int(ts_utc.timestamp())
    bucket = epoch - (epoch % total_seconds)
    return datetime.fromtimestamp(bucket, tz=timezone.utc)


def build_window_summaries(
    events: list[tuple[datetime, float]],
) -> list[dict]:
    """Group legacy (datetime, float) events into 5-minute windows.

    Kept for backward compatibility with old callers.
    """
    if not events:
        return []

    ws = timedelta(minutes=5)
    buckets: dict[datetime, list[float]] = {}
    for ts, val in events:
        start = _window_start(ts, ws)
        buckets.setdefault(start, []).append(val)

    result = []
    for start in sorted(buckets.keys()):
        end = start + ws
        result.append({
            "window_start": start.strftime("%Y-%m-%dT%H:%M:%SZ"),
            "window_end": end.strftime("%Y-%m-%dT%H:%M:%SZ"),
            "summary": build_summary(buckets[start]),
        })
    return result


def build_window_summaries_with_config(
    events: list[Event],
    cfg: WindowConfig = DEFAULT_WINDOW_CONFIG,
) -> list[dict]:
    """Group multi-metric Event objects into tumbling windows.

    Output is sorted by (window_start, metric, dimension) for stability.
    When cfg.fill_empty_windows is True, gaps are filled with zero summaries.
    """
    if not events:
        return []

    ws = cfg.window_size

    buckets: dict[tuple, list[float]] = {}
    all_starts: set[datetime] = set()

    for e in sorted(events, key=lambda x: x.timestamp):
        start = _window_start(e.timestamp, ws)
        all_starts.add(start)
        dim = e.dimension if cfg.group_by == "metric_dimension" else ""
        key = (start, e.metric, dim)
        buckets.setdefault(key, []).append(e.value)

    if cfg.fill_empty_windows and all_starts:
        min_start = min(all_starts)
        max_start = max(all_starts)
        mds: set[tuple[str, str]] = {(k[1], k[2]) for k in buckets}
        cur = min_start
        while cur <= max_start:
            for metric, dim in mds:
                k = (cur, metric, dim)
                buckets.setdefault(k, None)  # type: ignore[arg-type]
            cur = cur + ws

    result = []
    for key in sorted(buckets.keys()):
        start, metric, dim = key
        end = start + ws
        values = buckets[key] or []
        ws_dict: dict = {
            "window_start": start.strftime("%Y-%m-%dT%H:%M:%SZ"),
            "window_end": end.strftime("%Y-%m-%dT%H:%M:%SZ"),
            "metric": metric,
            "summary": build_summary(values),
        }
        if dim:
            ws_dict["dimension"] = dim
        result.append(ws_dict)
    return result


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------

def _add_file_args(parser: argparse.ArgumentParser) -> None:
    parser.add_argument("--file", help="Path to CSV file (multi-metric format)")
    parser.add_argument("--metric", help="Filter by metric name")
    parser.add_argument("--dimension", default="", help="Filter by dimension")


def cmd_summary(args: argparse.Namespace) -> None:
    if args.values is not None:
        try:
            nums = [float(v.strip()) for v in args.values.split(",") if v.strip()]
        except ValueError as exc:
            print(f"Error parsing values: {exc}", file=sys.stderr)
            sys.exit(1)
        result = build_summary(nums)
    elif args.file is not None:
        events, warnings = parse_csv_events(args.file)
        for w in warnings:
            print(f"Warning: {w.message}", file=sys.stderr)
        metric = args.metric or ""
        if metric:
            events = filter_events(events, metric, args.dimension)
        events.sort(key=lambda e: e.timestamp)
        values = [e.value for e in events]
        result = {
            "metric": metric or None,
            "dimension": args.dimension or None,
            "summary": build_summary(values),
            "warnings": [w.to_dict() for w in warnings] if warnings else None,
        }
        result = {k: v for k, v in result.items() if v is not None}
    else:
        print("Error: --values or --file required", file=sys.stderr)
        sys.exit(1)
    print(json.dumps(result, indent=2))


def cmd_window_summary(args: argparse.Namespace) -> None:
    if not args.file:
        print("Error: --file required for window-summary", file=sys.stderr)
        sys.exit(1)

    events, warnings = parse_csv_events(args.file)
    for w in warnings:
        print(f"Warning: {w.message}", file=sys.stderr)

    cfg = WindowConfig(
        window_size=parse_window_size(args.window_size) if args.window_size else timedelta(minutes=5),
        fill_empty_windows=args.fill_empty_windows,
        group_by="metric_dimension" if args.group_by == "dimension" else "metric",
    )

    metric = args.metric or ""
    if metric:
        events = filter_events(events, metric, args.dimension)

    windows = build_window_summaries_with_config(events, cfg)
    result: dict = {"windows": windows}
    if warnings:
        result["warnings"] = [w.to_dict() for w in warnings]
    print(json.dumps(result, indent=2))


def cmd_report(args: argparse.Namespace) -> None:
    if not args.file:
        print("Error: --file required for report", file=sys.stderr)
        sys.exit(1)
    if not args.metric:
        print("Error: --metric required for report", file=sys.stderr)
        sys.exit(1)

    events, warnings = parse_csv_events(args.file)
    for w in warnings:
        print(f"Warning: {w.message}", file=sys.stderr)

    cfg = WindowConfig(
        window_size=parse_window_size(args.window_size) if args.window_size else timedelta(minutes=5),
        fill_empty_windows=args.fill_empty_windows,
        group_by="metric_dimension" if args.group_by == "dimension" else "metric",
    )

    from python.report import build_report  # type: ignore[import]
    result = build_report(events, warnings, args.metric, args.dimension or "", cfg)
    print(json.dumps(result, indent=2))


def main() -> None:
    parser = argparse.ArgumentParser(description="Analytics CLI")
    sub = parser.add_subparsers(dest="command")

    # summary subcommand
    p_summary = sub.add_parser("summary", help="Compute summary statistics")
    group = p_summary.add_mutually_exclusive_group(required=True)
    group.add_argument("--values", help="Comma-separated numbers")
    group.add_argument("--file", help="Path to CSV file")
    p_summary.add_argument("--metric", help="Filter by metric (with --file)")
    p_summary.add_argument("--dimension", default="", help="Filter by dimension")

    # window-summary subcommand
    p_win = sub.add_parser("window-summary", help="Compute per-window summaries")
    _add_file_args(p_win)
    p_win.add_argument("--window-size", default="5m", help="Window size (e.g. 1m, 5m, 1h)")
    p_win.add_argument("--fill-empty-windows", action="store_true")
    p_win.add_argument("--group-by", choices=["metric", "dimension"], default="metric")

    # report subcommand
    p_rep = sub.add_parser("report", help="Generate analytics report")
    _add_file_args(p_rep)
    p_rep.add_argument("--window-size", default="5m", help="Window size")
    p_rep.add_argument("--fill-empty-windows", action="store_true")
    p_rep.add_argument("--group-by", choices=["metric", "dimension"], default="metric")

    # Legacy top-level flags for backward compatibility
    parser.add_argument("--values", help="(legacy) Comma-separated numbers")
    parser.add_argument("--file", help="(legacy) Path to CSV file")

    args = parser.parse_args()

    if args.command == "summary":
        cmd_summary(args)
    elif args.command == "window-summary":
        cmd_window_summary(args)
    elif args.command == "report":
        cmd_report(args)
    elif hasattr(args, "values") and args.values is not None:
        # Legacy: python3 stats.py --values ...
        try:
            nums = [float(v.strip()) for v in args.values.split(",") if v.strip()]
        except ValueError as exc:
            print(f"Error parsing values: {exc}", file=sys.stderr)
            sys.exit(1)
        print(json.dumps(build_summary(nums), indent=2))
    elif hasattr(args, "file") and args.file is not None:
        # Legacy: python3 stats.py --file ...
        events_legacy = parse_csv(args.file)
        windows = build_window_summaries(events_legacy)
        print(json.dumps({"windows": windows}, indent=2))
    else:
        parser.print_help()
        sys.exit(1)


if __name__ == "__main__":
    main()
