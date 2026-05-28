/**
 * Transform analytics API responses into view-model objects suitable for
 * table rendering, chart data, and navigation.
 */

import type { Report, Summary, WindowSummary } from './types.js'
import { formatAlert, formatNumber, formatPercent, formatSummaryField, formatTimestamp, formatTrend } from './format.js'

/** A single row in a summary table. */
export interface SummaryRow {
  key: keyof Summary
  label: string
  value: string
}

/** A single row in a window table. */
export interface WindowTableRow {
  window_start: string
  window_end: string
  metric: string
  dimension: string
  count: number
  sum: number
  average: number
  median: number
  min: number
  max: number
  std_dev: number
  p90: number
  p95: number
  percent_change: number | null
}

/** View-model for a complete Report, ready for dashboard rendering. */
export interface ReportViewModel {
  title: string
  windowSize: string
  generatedAt: string
  trend: string
  alerts: string[]
  summaryRows: SummaryRow[]
  windowTable: WindowTableRow[]
  hasWarnings: boolean
  warningCount: number
}

const SUMMARY_LABELS: Record<keyof Summary, string> = {
  count: 'Count',
  sum: 'Sum',
  min: 'Min',
  max: 'Max',
  average: 'Average',
  median: 'Median',
  variance: 'Variance',
  std_dev: 'Std Dev',
  p90: 'P90',
  p95: 'P95',
  first: 'First',
  last: 'Last',
  delta: 'Delta',
  percent_change: 'Change %',
}

/** Convert a Summary to an array of label/value rows for table display. */
export function summaryToRows(summary: Summary): SummaryRow[] {
  return (Object.keys(SUMMARY_LABELS) as Array<keyof Summary>).map((key) => ({
    key,
    label: SUMMARY_LABELS[key],
    value: formatSummaryField(key, summary[key] as number | null),
  }))
}

/** Convert a list of WindowSummary objects to flat table rows. */
export function windowsToTable(windows: WindowSummary[]): WindowTableRow[] {
  return windows.map((w) => ({
    window_start: formatTimestamp(w.window_start),
    window_end: formatTimestamp(w.window_end),
    metric: w.metric ?? '',
    dimension: w.dimension ?? '',
    count: w.summary.count,
    sum: w.summary.sum,
    average: w.summary.average,
    median: w.summary.median,
    min: w.summary.min,
    max: w.summary.max,
    std_dev: w.summary.std_dev,
    p90: w.summary.p90,
    p95: w.summary.p95,
    percent_change: w.summary.percent_change,
  }))
}

/** Build a full ReportViewModel from a Report API response. */
export function reportToViewModel(report: Report): ReportViewModel {
  const title = report.dimension
    ? `${report.metric} / ${report.dimension}`
    : report.metric

  return {
    title,
    windowSize: report.window_size,
    generatedAt: formatTimestamp(report.generated_at),
    trend: formatTrend(report.trend),
    alerts: (report.alerts ?? []).map(formatAlert),
    summaryRows: summaryToRows(report.overall_summary),
    windowTable: windowsToTable(report.current_windows),
    hasWarnings: (report.warnings?.length ?? 0) > 0,
    warningCount: report.warnings?.length ?? 0,
  }
}

/** Extract chart-friendly [x, y] data points from window summaries. */
export function windowsToChartPoints(
  windows: WindowSummary[],
  field: keyof Pick<Summary, 'average' | 'sum' | 'count' | 'p90' | 'p95'> = 'average',
): Array<{ x: string; y: number }> {
  return windows.map((w) => ({
    x: w.window_start,
    y: w.summary[field] as number,
  }))
}
