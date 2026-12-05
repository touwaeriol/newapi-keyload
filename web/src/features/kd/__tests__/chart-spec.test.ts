/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { describe, expect, test } from 'vitest'

import { buildKdChartSpec, toLongRows } from '../lib/chart-spec'

const SERIES = [
  { key: 'success', label: 'Success', color: '#22c55e' },
  { key: 'failed', label: 'Failed', color: '#ef4444' },
]

describe('toLongRows', () => {
  test('wide day rows become one point per series, missing values count as 0', () => {
    const rows = toLongRows([{ date: '12-01', success: 3 }], 'date', SERIES)

    expect(rows).toEqual([
      { x: '12-01', series: 'Success', value: 3 },
      { x: '12-01', series: 'Failed', value: 0 },
    ])
  })

  test('no rows produce no points', () => {
    expect(toLongRows([], 'date', SERIES)).toEqual([])
  })
})

describe('buildKdChartSpec', () => {
  test('stacked bar spec stacks the series and pins colours to labels', () => {
    const spec = buildKdChartSpec('stacked-bar', [], 'date', SERIES)

    expect(spec.type).toBe('bar')
    expect(spec.stack).toBe(true)
    expect(spec.color).toEqual({
      type: 'ordinal',
      domain: ['Success', 'Failed'],
      range: ['#22c55e', '#ef4444'],
    })
  })

  test('line spec is not stacked', () => {
    const spec = buildKdChartSpec('line', [], 'date', SERIES)

    expect(spec.type).toBe('line')
    expect(spec.stack).toBeUndefined()
  })
})
