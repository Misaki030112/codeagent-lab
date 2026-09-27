"""Tests for the stats and report modules."""

from __future__ import annotations

import json
import math
import os
import subprocess
import sys
import tempfile
import unittest
from datetime import datetime, timedelta, timezone
from pathlib import Path

# Add the python dir to path so imports work regardless of cwd.
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from stats import (
    Event,
    ParseWarning,
    WindowConfig,
    average,
    build_summary,
    build_window_summaries,
    build_window_summaries_with_config,
    filter_events,
    median,
    parse_csv,
    parse_csv_events,
    parse_window_size,
    percent_change,
    percentile,
    std_dev,
    variance,
)

REPO_ROOT = Path(__file__).resolve().parent.parent
STATS_PY = str(Path(__file__).resolve().parent / "stats.py")


def _write_csv(test_case: unittest.TestCase, content: str) -> str:
    f = tempfile.NamedTemporaryFile(mode="w", suffix=".csv", delete=False, newline="")
    f.write(content)
    f.close()
    test_case.addCleanup(os.unlink, f.name)
    return f.name


class TestAverage(unittest.TestCase):
    def test_empty(self):
        self.assertEqual(average([]), 0.0)

    def test_single(self):
        self.assertEqual(average([5]), 5.0)

    def test_multiple(self):
        self.assertAlmostEqual(average([1, 2, 3, 4, 5]), 3.0)

    def test_negatives(self):
        self.assertAlmostEqual(average([-10, 10]), 0.0)

    def test_generator(self):
        self.assertAlmostEqual(average(x for x in [2, 4, 6]), 4.0)


class TestMedian(unittest.TestCase):
    def test_empty(self):
        self.assertEqual(median([]), 0.0)

    def test_single(self):
        self.assertEqual(median([42]), 42)

    def test_odd_count(self):
        self.assertEqual(median([3, 1, 2]), 2)

    def test_even_count(self):
        self.assertEqual(median([4, 1, 3, 2]), 2.5)

    def test_negatives(self):
        self.assertEqual(median([-5, -1, -3]), -3)

    def test_duplicates(self):
        self.assertEqual(median([7, 7, 7, 7]), 7)

    def test_generator(self):
        self.assertEqual(median(x for x in [5, 3, 1]), 3)


class TestVariance(unittest.TestCase):
    def test_empty(self):
        self.assertEqual(variance([]), 0.0)

    def test_single(self):
        self.assertEqual(variance([5]), 0.0)

    def test_identical(self):
        self.assertEqual(variance([7, 7, 7]), 0.0)

    def test_population(self):
        # [2,4,4,4,5,5,7,9]: mean=5, sum_sq=32, var=32/8=4.0
        self.assertAlmostEqual(variance([2, 4, 4, 4, 5, 5, 7, 9]), 4.0)

    def test_simple(self):
        # [1,2,3,4,5]: mean=3, sum_sq=10, var=2.0
        self.assertAlmostEqual(variance([1, 2, 3, 4, 5]), 2.0)


class TestStdDev(unittest.TestCase):
    def test_empty(self):
        self.assertEqual(std_dev([]), 0.0)

    def test_single(self):
        self.assertEqual(std_dev([5]), 0.0)

    def test_matches_sqrt_variance(self):
        vals = [2, 4, 4, 4, 5, 5, 7, 9]
        self.assertAlmostEqual(std_dev(vals), math.sqrt(variance(vals)))

    def test_known_value(self):
        # std_dev([1,2,3,4,5]) = sqrt(2)
        self.assertAlmostEqual(std_dev([1, 2, 3, 4, 5]), math.sqrt(2))


class TestPercentile(unittest.TestCase):
    def test_empty(self):
        self.assertEqual(percentile([], 0.9), 0.0)

    def test_single(self):
        self.assertEqual(percentile([42], 0.9), 42.0)

    def test_p50(self):
        # p50 of [1..10] = 5.5
        self.assertAlmostEqual(percentile(list(range(1, 11)), 0.5), 5.5)

    def test_p90(self):
        # p90 of [1..10]: idx=8.1, 9+0.1=9.1
        self.assertAlmostEqual(percentile(list(range(1, 11)), 0.9), 9.1)

    def test_p95_five_elements(self):
        # p95 of [80,100,120,150,200]: idx=0.95*4=3.8, 150+0.8*50=190
        self.assertAlmostEqual(percentile([100, 120, 80, 150, 200], 0.95), 190.0)


class TestPercentChange(unittest.TestCase):
    def test_increase(self):
        self.assertAlmostEqual(percent_change(100, 150), 50.0)

    def test_decrease(self):
        self.assertAlmostEqual(percent_change(200, 100), -50.0)

    def test_no_change(self):
        self.assertAlmostEqual(percent_change(42, 42), 0.0)

    def test_zero_prev_raises(self):
        with self.assertRaises(ValueError):
            percent_change(0, 50)

    def test_negative_prev(self):
        self.assertAlmostEqual(percent_change(-100, -50), 50.0)


class TestBuildSummary(unittest.TestCase):
    def test_empty(self):
        s = build_summary([])
        self.assertEqual(s["count"], 0)
        self.assertIsNone(s["percent_change"])

    def test_single(self):
        s = build_summary([10])
        self.assertEqual(s["count"], 1)
        self.assertEqual(s["variance"], 0.0)
        self.assertEqual(s["std_dev"], 0.0)
        self.assertEqual(s["first"], 10.0)
        self.assertEqual(s["last"], 10.0)
        self.assertEqual(s["delta"], 0.0)

    def test_multiple_basic_fields(self):
        s = build_summary([1, 2, 3, 4, 5])
        self.assertEqual(s["count"], 5)
        self.assertEqual(s["sum"], 15)
        self.assertEqual(s["min"], 1)
        self.assertEqual(s["max"], 5)
        self.assertAlmostEqual(s["average"], 3.0)
        self.assertEqual(s["median"], 3)

    def test_variance_and_stddev(self):
        s = build_summary([1, 2, 3, 4, 5])
        self.assertAlmostEqual(s["variance"], 2.0)
        self.assertAlmostEqual(s["std_dev"], math.sqrt(2))

    def test_p90_p95(self):
        s = build_summary([100, 120, 80, 150, 200])
        self.assertAlmostEqual(s["p90"], 180.0)
        self.assertAlmostEqual(s["p95"], 190.0)

    def test_first_last_delta(self):
        s = build_summary([10, 20, 15])
        self.assertEqual(s["first"], 10.0)
        self.assertEqual(s["last"], 15.0)
        self.assertEqual(s["delta"], 5.0)

    def test_percent_change(self):
        s = build_summary([100, 200])
        self.assertAlmostEqual(s["percent_change"], 100.0)

    def test_percent_change_none_when_first_zero(self):
        s = build_summary([0, 50, 100])
        self.assertIsNone(s["percent_change"])

    def test_keys_present(self):
        s = build_summary([1, 2, 3])
        for key in ("count", "sum", "min", "max", "average", "median",
                    "variance", "std_dev", "p90", "p95",
                    "first", "last", "delta", "percent_change"):
            self.assertIn(key, s)


class TestParseWindowSize(unittest.TestCase):
    def test_minutes(self):
        self.assertEqual(parse_window_size("5m"), timedelta(minutes=5))

    def test_hours(self):
        self.assertEqual(parse_window_size("1h"), timedelta(hours=1))

    def test_seconds(self):
        self.assertEqual(parse_window_size("30s"), timedelta(seconds=30))

    def test_invalid_raises(self):
        with self.assertRaises(ValueError):
            parse_window_size("bad")
        with self.assertRaises(ValueError):
            parse_window_size("0m")


class TestParseCSVEvents(unittest.TestCase):
    def test_normal(self):
        path = _write_csv(
            self,
            "timestamp,metric,value,dimension,source\n"
            "2026-04-01T10:00:00+00:00,revenue,120.5,cn,ads\n"
            "2026-04-01T10:01:00+00:00,latency_ms,240.0,us,api\n",
        )
        events, warnings = parse_csv_events(path)
        self.assertEqual(len(events), 2)
        self.assertEqual(len(warnings), 0)
        self.assertEqual(events[0].metric, "revenue")
        self.assertEqual(events[0].value, 120.5)
        self.assertEqual(events[0].dimension, "cn")
        self.assertEqual(events[1].metric, "latency_ms")

    def test_empty_metric_skipped(self):
        path = _write_csv(
            self,
            "timestamp,metric,value\n"
            "2026-04-01T10:00:00+00:00,,100.0\n"
            "2026-04-01T10:01:00+00:00,revenue,200.0\n",
        )
        events, warnings = parse_csv_events(path)
        self.assertEqual(len(events), 1)
        self.assertEqual(len(warnings), 1)

    def test_invalid_value_skipped(self):
        path = _write_csv(
            self,
            "timestamp,metric,value\n"
            "2026-04-01T10:00:00+00:00,revenue,not-a-number\n"
            "2026-04-01T10:01:00+00:00,revenue,50.0\n",
        )
        events, warnings = parse_csv_events(path)
        self.assertEqual(len(events), 1)
        self.assertEqual(len(warnings), 1)

    def test_three_columns(self):
        path = _write_csv(
            self,
            "timestamp,metric,value\n"
            "2026-04-01T10:00:00+00:00,revenue,99.9\n",
        )
        events, _ = parse_csv_events(path)
        self.assertEqual(events[0].dimension, "")
        self.assertEqual(events[0].source, "")


class TestParseCSVLegacy(unittest.TestCase):
    def test_normal(self):
        path = _write_csv(
            self,
            "timestamp,value\n2026-04-01T10:00:00+00:00,10\n2026-04-01T10:02:00+00:00,20\n",
        )
        events = parse_csv(path)
        self.assertEqual(len(events), 2)
        self.assertEqual(events[0][1], 10.0)

    def test_empty_file_exits(self):
        path = _write_csv(self, "")
        with self.assertRaises(SystemExit):
            parse_csv(path)

    def test_invalid_header_exits(self):
        path = _write_csv(self, "time,val\n1,2\n")
        with self.assertRaises(SystemExit):
            parse_csv(path)


class TestFilterEvents(unittest.TestCase):
    def test_by_metric(self):
        events = [
            Event(datetime(2026, 1, 1, tzinfo=timezone.utc), "revenue", 100),
            Event(datetime(2026, 1, 2, tzinfo=timezone.utc), "latency", 200),
            Event(datetime(2026, 1, 3, tzinfo=timezone.utc), "revenue", 150),
        ]
        filtered = filter_events(events, "revenue")
        self.assertEqual(len(filtered), 2)

    def test_by_metric_and_dimension(self):
        events = [
            Event(datetime(2026, 1, 1, tzinfo=timezone.utc), "revenue", 100, dimension="cn"),
            Event(datetime(2026, 1, 2, tzinfo=timezone.utc), "revenue", 200, dimension="us"),
        ]
        filtered = filter_events(events, "revenue", "cn")
        self.assertEqual(len(filtered), 1)
        self.assertEqual(filtered[0].value, 100)


class TestBuildWindowSummariesWithConfig(unittest.TestCase):
    def _ts(self, s: str) -> datetime:
        return datetime.fromisoformat(s)

    def test_empty(self):
        self.assertEqual(build_window_summaries_with_config([]), [])

    def test_single_window(self):
        events = [
            Event(self._ts("2026-04-01T10:00:00+00:00"), "m", 10.0),
            Event(self._ts("2026-04-01T10:02:00+00:00"), "m", 20.0),
        ]
        windows = build_window_summaries_with_config(events)
        self.assertEqual(len(windows), 1)
        self.assertEqual(windows[0]["summary"]["count"], 2)
        self.assertEqual(windows[0]["summary"]["sum"], 30.0)

    def test_configurable_window(self):
        cfg = WindowConfig(window_size=timedelta(minutes=1))
        events = [
            Event(self._ts("2026-04-01T10:00:00+00:00"), "m", 1.0),
            Event(self._ts("2026-04-01T10:00:30+00:00"), "m", 2.0),
            Event(self._ts("2026-04-01T10:01:00+00:00"), "m", 3.0),
        ]
        windows = build_window_summaries_with_config(events, cfg)
        self.assertEqual(len(windows), 2)
        self.assertEqual(windows[0]["summary"]["count"], 2)
        self.assertEqual(windows[1]["summary"]["count"], 1)

    def test_multi_metric_separate_windows(self):
        events = [
            Event(self._ts("2026-04-01T10:00:00+00:00"), "revenue", 100.0),
            Event(self._ts("2026-04-01T10:01:00+00:00"), "latency", 200.0),
        ]
        windows = build_window_summaries_with_config(events)
        self.assertEqual(len(windows), 2)


class TestBuildWindowSummariesLegacy(unittest.TestCase):
    def _ts(self, s: str) -> datetime:
        return datetime.fromisoformat(s)

    def test_empty(self):
        self.assertEqual(build_window_summaries([]), [])

    def test_single_window(self):
        events = [
            (self._ts("2026-04-01T10:00:00+00:00"), 10.0),
            (self._ts("2026-04-01T10:02:00+00:00"), 20.0),
        ]
        windows = build_window_summaries(events)
        self.assertEqual(len(windows), 1)
        self.assertEqual(windows[0]["summary"]["count"], 2)


# ---------------------------------------------------------------------------
# Fixtures / contract tests
# ---------------------------------------------------------------------------

class TestFixtureBasicCSV(unittest.TestCase):
    fixtures = REPO_ROOT / "fixtures"

    def test_basic_summary(self):
        path = self.fixtures / "events" / "basic.csv"
        if not path.exists():
            self.skipTest("fixture not found")
        events, warnings = parse_csv_events(str(path))
        self.assertEqual(len(warnings), 0)

        revenue = filter_events(events, "revenue")
        revenue.sort(key=lambda e: e.timestamp)
        values = [e.value for e in revenue]
        s = build_summary(values)

        self.assertEqual(s["count"], 5)
        self.assertAlmostEqual(s["sum"], 650.0, places=4)
        self.assertAlmostEqual(s["min"], 80.0, places=4)
        self.assertAlmostEqual(s["max"], 200.0, places=4)
        self.assertAlmostEqual(s["average"], 130.0, places=4)
        self.assertAlmostEqual(s["median"], 120.0, places=4)
        self.assertAlmostEqual(s["variance"], 1760.0, places=4)
        self.assertAlmostEqual(s["std_dev"], math.sqrt(1760.0), places=4)
        self.assertAlmostEqual(s["p90"], 180.0, places=4)
        self.assertAlmostEqual(s["p95"], 190.0, places=4)
        self.assertEqual(s["first"], 100.0)
        self.assertEqual(s["last"], 200.0)
        self.assertAlmostEqual(s["delta"], 100.0, places=4)
        self.assertAlmostEqual(s["percent_change"], 100.0, places=4)

        # Compare against golden file
        golden_path = self.fixtures / "expected" / "basic_summary.json"
        if golden_path.exists():
            golden = json.loads(golden_path.read_text())["summary"]
            self.assertAlmostEqual(s["sum"], golden["sum"], places=2)
            self.assertAlmostEqual(s["average"], golden["average"], places=2)
            self.assertAlmostEqual(s["variance"], golden["variance"], places=2)
            self.assertAlmostEqual(s["p90"], golden["p90"], places=2)

    def test_multi_metric_revenue_5m(self):
        path = self.fixtures / "events" / "multi_metric.csv"
        if not path.exists():
            self.skipTest("fixture not found")
        events, _ = parse_csv_events(str(path))
        revenue = filter_events(events, "revenue")
        revenue.sort(key=lambda e: e.timestamp)
        windows = build_window_summaries_with_config(revenue)

        self.assertEqual(len(windows), 2)

        w0 = windows[0]
        self.assertEqual(w0["window_start"], "2026-04-01T10:00:00Z")
        self.assertEqual(w0["summary"]["count"], 3)
        self.assertAlmostEqual(w0["summary"]["sum"], 290.5, places=4)

        w1 = windows[1]
        self.assertEqual(w1["window_start"], "2026-04-01T10:05:00Z")
        self.assertEqual(w1["summary"]["count"], 2)
        self.assertAlmostEqual(w1["summary"]["variance"], 2025.0, places=4)
        self.assertAlmostEqual(w1["summary"]["std_dev"], 45.0, places=4)

        # Compare against golden
        golden_path = self.fixtures / "expected" / "multi_metric_revenue_5m.json"
        if golden_path.exists():
            golden = json.loads(golden_path.read_text())["windows"]
            for i, gw in enumerate(golden):
                self.assertAlmostEqual(windows[i]["summary"]["sum"], gw["summary"]["sum"], places=2)
                self.assertAlmostEqual(windows[i]["summary"]["average"], gw["summary"]["average"], places=2)

    def test_invalid_rows_warnings(self):
        path = self.fixtures / "events" / "invalid_rows.csv"
        if not path.exists():
            self.skipTest("fixture not found")
        events, warnings = parse_csv_events(str(path))
        self.assertEqual(len(events), 3)
        self.assertEqual(len(warnings), 4)


# ---------------------------------------------------------------------------
# CLI integration tests
# ---------------------------------------------------------------------------

class TestCLISummarySubcommand(unittest.TestCase):
    def test_values(self):
        result = subprocess.run(
            [sys.executable, STATS_PY, "summary", "--values", "1,2,3"],
            capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        data = json.loads(result.stdout)
        self.assertEqual(data["count"], 3)
        self.assertEqual(data["sum"], 6.0)

    def test_values_new_fields(self):
        result = subprocess.run(
            [sys.executable, STATS_PY, "summary", "--values", "1,2,3,4,5"],
            capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        data = json.loads(result.stdout)
        for key in ("variance", "std_dev", "p90", "p95", "first", "last", "delta", "percent_change"):
            self.assertIn(key, data)

    def test_values_and_file_mutually_exclusive(self):
        result = subprocess.run(
            [sys.executable, STATS_PY, "summary", "--values", "1,2", "--file", "x.csv"],
            capture_output=True, text=True,
        )
        self.assertNotEqual(result.returncode, 0)


class TestCLIWindowSummarySubcommand(unittest.TestCase):
    def test_basic(self):
        path = tempfile.NamedTemporaryFile(mode="w", suffix=".csv", delete=False)
        path.write("timestamp,metric,value\n2026-04-01T10:00:00Z,revenue,10\n")
        path.close()
        self.addCleanup(os.unlink, path.name)

        result = subprocess.run(
            [sys.executable, STATS_PY, "window-summary", "--file", path.name, "--metric", "revenue"],
            capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        data = json.loads(result.stdout)
        self.assertIn("windows", data)


class TestCLILegacyCompat(unittest.TestCase):
    def test_legacy_values_flag(self):
        result = subprocess.run(
            [sys.executable, STATS_PY, "--values", "1,2,3"],
            capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        data = json.loads(result.stdout)
        self.assertEqual(data["count"], 3)


if __name__ == "__main__":
    unittest.main()
