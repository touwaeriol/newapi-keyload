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
export type KdChartKind = 'stacked-bar' | 'line'

export interface KdChartSeries {
  key: string
  label: string
  color: string
}

export interface KdChartPoint {
  x: string
  series: string
  value: number
}

/** Wide rows ({ date, a, b }) → VChart long-format rows ({ x, series, value }). */
export function toLongRows(
  data: Record<string, number | string>[],
  xKey: string,
  series: KdChartSeries[]
): KdChartPoint[] {
  return data.flatMap((row) =>
    series.map((s) => ({
      x: String(row[xKey]),
      series: s.label,
      value: Number(row[s.key] ?? 0) || 0,
    }))
  )
}

/** VChart spec for the overview charts; colours are fixed per series label. */
export function buildKdChartSpec(
  kind: KdChartKind,
  data: Record<string, number | string>[],
  xKey: string,
  series: KdChartSeries[]
): Record<string, unknown> {
  const values = toLongRows(data, xKey, series)
  const color = {
    type: 'ordinal',
    domain: series.map((s) => s.label),
    range: series.map((s) => s.color),
  }
  const common = {
    data: [{ id: 'kd', values }],
    xField: 'x',
    yField: 'value',
    seriesField: 'series',
    color,
    legends: { visible: true, orient: 'top', position: 'end' },
    background: 'transparent',
    axes: [
      { orient: 'bottom', type: 'band' },
      { orient: 'left', type: 'linear', grid: { visible: true } },
    ],
  }
  if (kind === 'stacked-bar') {
    return { ...common, type: 'bar', stack: true, bar: { style: { cornerRadius: 2 } } }
  }
  return { ...common, type: 'line', point: { visible: true, style: { size: 5 } }, line: { style: { lineWidth: 2 } } }
}
