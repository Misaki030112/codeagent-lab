import { describe, it, expect } from 'vitest'
import type { Report, Summary, WindowSummary } from './types.js'
import {
  formatNumber,
  formatPercent,
  formatTrend,
  formatAlert,
  formatWindowSize,
  formatSummaryField,
} from './format.js'
import {
  summaryToRows,
  windowsToTable,
  reportToViewModel,
  windowsToChartPoints,
} from './transform.js'
import {
  buildWindowSummaryQuery,
  buildReportQuery,
  parseURLState,
} from './query.js'

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

const emptySummary: Summary = {
  count: 0, sum: 0, min: 0, max: 0, average: 0, median: 0,
  variance: 0, std_dev: 0, p90: 0, p95: 0,
  first: 0, last: 0, delta: 0, percent_change: null,
}

const sampleSummary: Summary = {
  count: 5, sum: 650, min: 80, max: 200, average: 130, median: 120,
  variance: 1760, std_dev: 41.95, p90: 180, p95: 190,
  first: 100, last: 200, delta: 100, percent_change: 100,
}

const sampleWindow: WindowSummary = {
  window_start: '2026-04-01T10:00:00Z',
  window_end: '2026-04-01T10:05:00Z',
  metric: 'revenue',
  summary: sampleSummary,
}

const sampleReport: Report = {
  generated_at: '2026-05-28T02:00:00Z',
  metric: 'revenue',
  window_size: '5m',
  current_windows: [sampleWindow],
  overall_summary: sampleSummary,
  trend: 'up',
  alerts: ['spike'],
}

// ---------------------------------------------------------------------------
// format.ts
// ---------------------------------------------------------------------------

describe('formatNumber', () => {
  it('formats to 2 decimals by default', () => {
    expect(formatNumber(3.14159)).toBe('3.14')
  })
  it('respects custom decimal places', () => {
    expect(formatNumber(1.5, 0)).toBe('2')
    expect(formatNumber(1.5, 4)).toBe('1.5000')
  })
})

describe('formatPercent', () => {
  it('returns N/A for null', () => {
    expect(formatPercent(null)).toBe('N/A')
  })
  it('formats positive with + sign', () => {
    expect(formatPercent(100)).toBe('+100.00%')
  })
  it('formats negative', () => {
    expect(formatPercent(-25.31)).toBe('-25.31%')
  })
  it('formats zero', () => {
    expect(formatPercent(0)).toBe('+0.00%')
  })
})

describe('formatTrend', () => {
  it('formats up', () => {
    expect(formatTrend('up')).toBe('↑ Up')
  })
  it('formats down', () => {
    expect(formatTrend('down')).toBe('↓ Down')
  })
  it('formats flat', () => {
    expect(formatTrend('flat')).toBe('→ Flat')
  })
  it('formats insufficient_data', () => {
    expect(formatTrend('insufficient_data')).toBe('— Insufficient Data')
  })
})

describe('formatAlert', () => {
  it('formats spike', () => {
    expect(formatAlert('spike')).toContain('Spike')
  })
  it('formats high_variance', () => {
    expect(formatAlert('high_variance')).toContain('High Variance')
  })
})

describe('formatWindowSize', () => {
  it('pluralises minutes', () => {
    expect(formatWindowSize('5m')).toBe('5 minutes')
  })
  it('singular minute', () => {
    expect(formatWindowSize('1m')).toBe('1 minute')
  })
  it('hours', () => {
    expect(formatWindowSize('1h')).toBe('1 hour')
  })
})

describe('formatSummaryField', () => {
  it('count as integer string', () => {
    expect(formatSummaryField('count', 5)).toBe('5')
  })
  it('percent_change null → N/A', () => {
    expect(formatSummaryField('percent_change', null)).toBe('N/A')
  })
  it('percent_change value formatted', () => {
    expect(formatSummaryField('percent_change', 100)).toBe('+100.00%')
  })
  it('average formatted to 2 dp', () => {
    expect(formatSummaryField('average', 130.0)).toBe('130.00')
  })
})

// ---------------------------------------------------------------------------
// transform.ts
// ---------------------------------------------------------------------------

describe('summaryToRows', () => {
  it('returns 14 rows (all Summary keys)', () => {
    const rows = summaryToRows(sampleSummary)
    expect(rows).toHaveLength(14)
  })

  it('includes count row', () => {
    const rows = summaryToRows(sampleSummary)
    const countRow = rows.find((r) => r.key === 'count')
    expect(countRow?.value).toBe('5')
  })

  it('formats percent_change', () => {
    const rows = summaryToRows(sampleSummary)
    const pcRow = rows.find((r) => r.key === 'percent_change')
    expect(pcRow?.value).toContain('%')
  })

  it('handles null percent_change', () => {
    const rows = summaryToRows(emptySummary)
    const pcRow = rows.find((r) => r.key === 'percent_change')
    expect(pcRow?.value).toBe('N/A')
  })
})

describe('windowsToTable', () => {
  it('maps window fields correctly', () => {
    const rows = windowsToTable([sampleWindow])
    expect(rows).toHaveLength(1)
    expect(rows[0].metric).toBe('revenue')
    expect(rows[0].count).toBe(5)
    expect(rows[0].average).toBe(130)
  })

  it('empty input produces empty array', () => {
    expect(windowsToTable([])).toHaveLength(0)
  })
})

describe('reportToViewModel', () => {
  it('sets title from metric', () => {
    const vm = reportToViewModel(sampleReport)
    expect(vm.title).toBe('revenue')
  })

  it('includes dimension in title when present', () => {
    const vm = reportToViewModel({ ...sampleReport, dimension: 'cn' })
    expect(vm.title).toContain('cn')
  })

  it('formats trend', () => {
    const vm = reportToViewModel(sampleReport)
    expect(vm.trend).toContain('Up')
  })

  it('formats alerts', () => {
    const vm = reportToViewModel(sampleReport)
    expect(vm.alerts).toHaveLength(1)
    expect(vm.alerts[0]).toContain('Spike')
  })

  it('has no warnings for clean report', () => {
    const vm = reportToViewModel(sampleReport)
    expect(vm.hasWarnings).toBe(false)
    expect(vm.warningCount).toBe(0)
  })

  it('counts warnings', () => {
    const vm = reportToViewModel({
      ...sampleReport,
      warnings: [{ message: 'w1' }, { message: 'w2' }],
    })
    expect(vm.hasWarnings).toBe(true)
    expect(vm.warningCount).toBe(2)
  })
})

describe('windowsToChartPoints', () => {
  it('extracts average by default', () => {
    const pts = windowsToChartPoints([sampleWindow])
    expect(pts[0].x).toBe('2026-04-01T10:00:00Z')
    expect(pts[0].y).toBe(130)
  })

  it('respects field parameter', () => {
    const pts = windowsToChartPoints([sampleWindow], 'sum')
    expect(pts[0].y).toBe(650)
  })
})

// ---------------------------------------------------------------------------
// query.ts
// ---------------------------------------------------------------------------

describe('buildWindowSummaryQuery', () => {
  it('builds empty params when nothing provided', () => {
    const qs = buildWindowSummaryQuery({})
    expect(qs.toString()).toBe('')
  })

  it('includes metric and dimension', () => {
    const qs = buildWindowSummaryQuery({ metric: 'revenue', dimension: 'cn' })
    expect(qs.get('metric')).toBe('revenue')
    expect(qs.get('dimension')).toBe('cn')
  })

  it('includes fill_empty_windows when true', () => {
    const qs = buildWindowSummaryQuery({ fillEmptyWindows: true })
    expect(qs.get('fill_empty_windows')).toBe('true')
  })

  it('omits fill_empty_windows when false', () => {
    const qs = buildWindowSummaryQuery({ fillEmptyWindows: false })
    expect(qs.get('fill_empty_windows')).toBeNull()
  })
})

describe('buildReportQuery', () => {
  it('always includes metric', () => {
    const qs = buildReportQuery({ metric: 'latency_ms' })
    expect(qs.get('metric')).toBe('latency_ms')
  })

  it('includes window_size', () => {
    const qs = buildReportQuery({ metric: 'm', windowSize: '15m' })
    expect(qs.get('window_size')).toBe('15m')
  })
})

describe('parseURLState', () => {
  it('parses metric and dimension', () => {
    const url = new URL('http://localhost/app?metric=revenue&dimension=cn')
    const state = parseURLState(url)
    expect(state.metric).toBe('revenue')
    expect(state.dimension).toBe('cn')
  })

  it('parses fill_empty_windows', () => {
    const url = new URL('http://localhost/app?fill_empty_windows=true')
    expect(parseURLState(url).fillEmptyWindows).toBe(true)
  })

  it('parses group_by', () => {
    const url = new URL('http://localhost/app?group_by=metric_dimension')
    expect(parseURLState(url).groupBy).toBe('metric_dimension')
  })

  it('ignores unknown group_by values', () => {
    const url = new URL('http://localhost/app?group_by=unknown')
    expect(parseURLState(url).groupBy).toBeUndefined()
  })

  it('returns empty object for no params', () => {
    const url = new URL('http://localhost/app')
    expect(parseURLState(url)).toEqual({})
  })
})
