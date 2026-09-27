"""Report generation module — matches the Go report.go contract."""

from __future__ import annotations

import math
from datetime import datetime, timezone
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from stats import Event, WindowConfig, ParseWarning

from stats import (
    build_summary,
    build_window_summaries_with_config,
    filter_events,
    format_window_size,
)


def build_report(
    events: list,
    parse_warnings: list,
    metric: str,
    dimension: str = "",
    cfg=None,
) -> dict:
    """Construct a report dict matching the Go Report schema.

    Parameters
    ----------
    events:         list of Event objects (not yet filtered)
    parse_warnings: ParseWarning objects from CSV parsing
    metric:         metric name to report on
    dimension:      optional dimension filter
    cfg:            WindowConfig (defaults to 5-minute tumbling window)
    """
    if cfg is None:
        from stats import DEFAULT_WINDOW_CONFIG
        cfg = DEFAULT_WINDOW_CONFIG

    filtered = sorted(
        filter_events(events, metric, dimension),
        key=lambda e: e.timestamp,
    )

    windows = build_window_summaries_with_config(filtered, cfg)
    values = [e.value for e in filtered]
    overall = build_summary(values)

    trend = _detect_trend(windows)
    alerts = _detect_alerts(windows, overall)

    report: dict = {
        "generated_at": datetime.now(tz=timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "metric": metric,
        "window_size": format_window_size(cfg.window_size),
        "current_windows": windows,
        "overall_summary": overall,
        "trend": trend,
    }

    if dimension:
        report["dimension"] = dimension

    if alerts:
        report["alerts"] = alerts

    if parse_warnings:
        report["warnings"] = [w.to_dict() for w in parse_warnings]

    return report


def _detect_trend(windows: list[dict]) -> str:
    """Infer trend by comparing first-half vs second-half averages.

    Returns one of: up, down, flat, insufficient_data.
    """
    n = len(windows)
    if n < 2:
        return "insufficient_data"

    mid = n // 2
    first_avg = sum(w["summary"]["average"] for w in windows[:mid]) / mid
    second_avg = sum(w["summary"]["average"] for w in windows[mid:]) / (n - mid)

    if first_avg == 0:
        return "up" if second_avg > 0 else "flat"

    pct = (second_avg - first_avg) / abs(first_avg) * 100
    if pct > 10:
        return "up"
    if pct < -10:
        return "down"
    return "flat"


def _detect_alerts(windows: list[dict], overall: dict) -> list[str]:
    """Detect anomalies in window data relative to the overall summary.

    Returns a sorted list of alert strings (may be empty).
    """
    count = overall.get("count", 0)
    if count < 2:
        return []

    avg = overall.get("average", 0.0)
    sd = overall.get("std_dev", 0.0)
    alerts: set[str] = set()

    # High variance: coefficient of variation > 0.5
    if avg != 0 and sd / abs(avg) > 0.5:
        alerts.add("high_variance")

    # Spike / drop: window average deviates > 2 std devs
    if sd > 0:
        threshold = 2 * sd
        for w in windows:
            diff = w["summary"]["average"] - avg
            if diff > threshold:
                alerts.add("spike")
            elif diff < -threshold:
                alerts.add("drop")

    return sorted(alerts)
