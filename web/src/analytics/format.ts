/**
 * Display formatting helpers for analytics values.
 *
 * Pure functions — no side effects, no DOM dependencies.
 */

import type { AlertKind, Summary, Trend } from './types.js'

/** Format a numeric value with a fixed number of decimal places. */
export function formatNumber(value: number, decimals = 2): string {
  return value.toFixed(decimals)
}

/** Format a percent_change value, returning "N/A" when null. */
export function formatPercent(value: number | null, decimals = 2): string {
  if (value === null) return 'N/A'
  const sign = value >= 0 ? '+' : ''
  return `${sign}${value.toFixed(decimals)}%`
}

/** Return a human-readable label for a Trend value. */
export function formatTrend(trend: Trend): string {
  const labels: Record<Trend, string> = {
    up: '↑ Up',
    down: '↓ Down',
    flat: '→ Flat',
    insufficient_data: '— Insufficient Data',
  }
  return labels[trend] ?? trend
}

/** Return a human-readable label for an AlertKind. */
export function formatAlert(alert: AlertKind): string {
  const labels: Record<AlertKind, string> = {
    spike: '⚠ Spike',
    drop: '⚠ Drop',
    high_variance: '⚠ High Variance',
  }
  return labels[alert] ?? alert
}

/** Format a window-size string to a human-readable label. */
export function formatWindowSize(windowSize: string): string {
  const match = windowSize.match(/^(\d+)([smh])$/)
  if (!match) return windowSize
  const [, n, unit] = match
  const units: Record<string, string> = { s: 'second', m: 'minute', h: 'hour' }
  const label = units[unit] ?? unit
  return `${n} ${label}${Number(n) !== 1 ? 's' : ''}`
}

/** Format an ISO 8601 timestamp to a compact local time string. */
export function formatTimestamp(iso: string): string {
  try {
    return new Date(iso).toLocaleString()
  } catch {
    return iso
  }
}

/**
 * Format a Summary field value with appropriate precision.
 * Returns "N/A" for null percent_change.
 */
export function formatSummaryField(
  key: keyof Summary,
  value: number | null,
): string {
  if (value === null) return 'N/A'
  if (key === 'count') return String(value)
  if (key === 'percent_change') return formatPercent(value)
  return formatNumber(value)
}
