/**
 * Build and parse API query parameters for the analytics endpoints.
 */

import type { ReportParams, WindowSummaryParams } from './types.js'

/** Build URLSearchParams for a /api/window-summary request. */
export function buildWindowSummaryQuery(params: WindowSummaryParams): URLSearchParams {
  const p = new URLSearchParams()
  if (params.metric) p.set('metric', params.metric)
  if (params.dimension) p.set('dimension', params.dimension)
  if (params.windowSize) p.set('window_size', params.windowSize)
  if (params.fillEmptyWindows) p.set('fill_empty_windows', 'true')
  if (params.groupBy) p.set('group_by', params.groupBy)
  return p
}

/** Build URLSearchParams for a /api/report request. */
export function buildReportQuery(params: ReportParams): URLSearchParams {
  const p = new URLSearchParams()
  p.set('metric', params.metric)
  if (params.dimension) p.set('dimension', params.dimension)
  if (params.windowSize) p.set('window_size', params.windowSize)
  if (params.fillEmptyWindows) p.set('fill_empty_windows', 'true')
  if (params.groupBy) p.set('group_by', params.groupBy)
  return p
}

/** Parse URL search params into a partial ReportParams object. */
export function parseURLState(url: URL): Partial<ReportParams> {
  const p = url.searchParams
  const result: Partial<ReportParams> = {}
  const metric = p.get('metric')
  if (metric) result.metric = metric
  const dimension = p.get('dimension')
  if (dimension) result.dimension = dimension
  const windowSize = p.get('window_size')
  if (windowSize) result.windowSize = windowSize
  const fill = p.get('fill_empty_windows')
  if (fill === 'true') result.fillEmptyWindows = true
  const groupBy = p.get('group_by')
  if (groupBy === 'metric' || groupBy === 'metric_dimension') {
    result.groupBy = groupBy
  }
  return result
}

/** Build a full API path with query string for a window-summary request. */
export function windowSummaryURL(base: string, params: WindowSummaryParams): string {
  const qs = buildWindowSummaryQuery(params).toString()
  return qs ? `${base}/api/window-summary?${qs}` : `${base}/api/window-summary`
}

/** Build a full API path with query string for a report request. */
export function reportURL(base: string, params: ReportParams): string {
  const qs = buildReportQuery(params).toString()
  return qs ? `${base}/api/report?${qs}` : `${base}/api/report`
}
