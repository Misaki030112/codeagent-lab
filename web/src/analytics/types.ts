/**
 * Shared TypeScript types for the cross-language analytics report platform.
 *
 * These types mirror the Go schema (schema.go) and Python dict contracts
 * to enable type-safe dashboard rendering and API communication.
 */

/** Extended descriptive statistics for a set of observations. */
export interface Summary {
  count: number
  sum: number
  min: number
  max: number
  average: number
  median: number
  variance: number
  std_dev: number
  p90: number
  p95: number
  first: number
  last: number
  delta: number
  /** null when the first value is zero (undefined percentage change). */
  percent_change: number | null
}

/** Statistics for one time bucket, with optional metric/dimension context. */
export interface WindowSummary {
  window_start: string // ISO 8601
  window_end: string   // ISO 8601
  metric?: string
  dimension?: string
  summary: Summary
}

/** Response body for /api/window-summary. */
export interface WindowResult {
  windows: WindowSummary[]
  warnings?: Warning[]
}

/** Response body for /api/summary. */
export interface SummaryResult {
  metric?: string
  dimension?: string
  summary: Summary
  warnings?: Warning[]
}

/** Directional pattern detected for a metric over time. */
export type Trend = 'up' | 'down' | 'flat' | 'insufficient_data'

/** Anomaly type detected in the data. */
export type AlertKind = 'spike' | 'drop' | 'high_variance'

/** High-level analytics output for one metric/dimension pair. */
export interface Report {
  generated_at: string // ISO 8601
  metric: string
  dimension?: string
  window_size: string  // e.g. "5m", "1h"
  current_windows: WindowSummary[]
  previous_windows?: WindowSummary[]
  overall_summary: Summary
  trend: Trend
  alerts?: AlertKind[]
  warnings?: Warning[]
}

/** Structured non-fatal parse or aggregation notice. */
export interface Warning {
  line?: number
  field?: string
  message: string
}

/** HTTP error response body. */
export interface APIError {
  code: string
  message: string
}

/** Parameters for window-summary API queries. */
export interface WindowSummaryParams {
  metric?: string
  dimension?: string
  windowSize?: string
  fillEmptyWindows?: boolean
  groupBy?: 'metric' | 'metric_dimension'
}

/** Parameters for the report API endpoint. */
export interface ReportParams {
  metric: string
  dimension?: string
  windowSize?: string
  fillEmptyWindows?: boolean
  groupBy?: 'metric' | 'metric_dimension'
}
