"""Cross-language analytics summary toolkit — Python module.

Provides reusable statistics functions and a CLI entry point.

Usage as module:
    from stats import average, median, percent_change, build_summary

Usage as CLI:
    python3 python/stats.py --values 1,2,3,4,5
    python3 python/stats.py --file events.csv
"""

from __future__ import annotations

import argparse
import csv
import json
import sys
from datetime import datetime, timedelta, timezone
from typing import Iterable

DEFAULT_WINDOW_MINUTES = 5
WINDOW_MINUTES = (DEFAULT_WINDOW_MINUTES, 15, 60)
WINDOW_SIZE = timedelta(minutes=DEFAULT_WINDOW_MINUTES)


def average(values: Iterable[float]) -> float:
    """Return the arithmetic mean. Returns 0 for empty input."""
    items = list(values)
    if not items:
        return 0
    return sum(items) / len(items)


def median(values: Iterable[float]) -> float:
    """Return the median. Returns 0 for empty input."""
    items = sorted(values)
    n = len(items)
    if n == 0:
        return 0
    if n % 2 == 1:
        return items[n // 2]
    return (items[n // 2 - 1] + items[n // 2]) / 2


def percent_change(prev: float, current: float) -> float:
    """Return the percentage change from prev to current.

    Raises ValueError if prev is zero.
    """
    if prev == 0:
        raise ValueError("previous value cannot be zero")
    return ((current - prev) / abs(prev)) * 100


def build_summary(values: Iterable[float]) -> dict:
    """Return a dict with count, sum, min, max, average, and median."""
    items = list(values)
    if not items:
        return {
            "count": 0,
            "sum": 0,
            "min": 0,
            "max": 0,
            "average": 0,
            "median": 0,
        }
    return {
        "count": len(items),
        "sum": sum(items),
        "min": min(items),
        "max": max(items),
        "average": average(items),
        "median": median(items),
    }


def parse_csv(filepath: str) -> list[tuple[datetime, float]]:
    """Parse a CSV file with timestamp,value rows.

    Returns a list of (datetime, float) tuples.
    Prints warnings to stderr for invalid rows but continues parsing.
    Raises SystemExit if the file cannot be opened or has an invalid header.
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
                print(f"Warning: line {line_num}: timestamp {row[0]!r} has no timezone offset", file=sys.stderr)
                continue
            try:
                val = float(row[1])
            except ValueError:
                print(f"Warning: line {line_num}: invalid value {row[1]!r}", file=sys.stderr)
                continue
            events.append((ts, val))

    return events


def build_window_summaries(
    events: list[tuple[datetime, float]],
    window_minutes: int = DEFAULT_WINDOW_MINUTES,
) -> list[dict]:
    """Group events into UTC-aligned 5, 15 or 60 minute windows.

    Uses [start, end) semantics. Out-of-order input is handled gracefully.
    Empty windows are not emitted.
    """
    if not isinstance(window_minutes, int) or window_minutes not in WINDOW_MINUTES:
        raise ValueError("window_minutes must be 5, 15 or 60")
    duration = timedelta(minutes=window_minutes)

    buckets: dict[datetime, list[float]] = {}
    for ts, val in events:
        utc = ts.astimezone(timezone.utc)
        ws = utc.replace(
            minute=utc.minute - utc.minute % window_minutes, second=0, microsecond=0
        )
        buckets.setdefault(ws, []).append(val)

    window_starts = sorted(buckets.keys())
    result = []
    for ws in window_starts:
        we = ws + duration
        result.append(
            {
                "window_start": ws.strftime("%Y-%m-%dT%H:%M:%SZ"),
                "window_end": we.strftime("%Y-%m-%dT%H:%M:%SZ"),
                "summary": build_summary(buckets[ws]),
            }
        )
    return result


def main() -> None:
    parser = argparse.ArgumentParser(description="Analytics summary CLI")
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument(
        "--values",
        help="Comma-separated list of numbers, e.g. 1,2,3,4,5",
    )
    group.add_argument(
        "--file",
        help="Path to a CSV file with timestamp,value columns",
    )
    parser.add_argument(
        "--window-minutes",
        type=int,
        choices=WINDOW_MINUTES,
        help="UTC bucket length for --file (default 5 minutes)",
    )
    args = parser.parse_args()
    if args.window_minutes is not None and args.file is None:
        parser.error("--window-minutes requires --file")

    if args.values is not None:
        try:
            nums = [float(v.strip()) for v in args.values.split(",") if v.strip()]
        except ValueError as exc:
            print(f"Error parsing values: {exc}", file=sys.stderr)
            sys.exit(1)

        result = build_summary(nums)
        print(json.dumps(result, indent=2))
    else:
        events = parse_csv(args.file)
        windows = build_window_summaries(events, args.window_minutes or DEFAULT_WINDOW_MINUTES)
        result = {"windows": windows}
        print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
