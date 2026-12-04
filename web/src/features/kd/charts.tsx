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
import { VChart } from '@visactor/react-vchart'
import { useEffect, useState } from 'react'

import { useTheme } from '@/context/theme-provider'
import { VCHART_OPTION } from '@/lib/vchart'

import { buildKdChartSpec, type KdChartKind, type KdChartSeries } from './lib/chart-spec'

let themeManagerPromise: Promise<
  (typeof import('@visactor/vchart'))['ThemeManager']
> | null = null

interface KdChartProps {
  kind: KdChartKind
  data: Record<string, number | string>[]
  xKey: string
  series: KdChartSeries[]
}

/** Overview charts (push trend, per-site calls) rendered with VChart, like the new-api dashboard. */
export function KdChart(props: KdChartProps) {
  const { resolvedTheme } = useTheme()
  const [themeReady, setThemeReady] = useState(false)

  useEffect(() => {
    let cancelled = false
    const updateTheme = async () => {
      setThemeReady(false)
      themeManagerPromise ??= import('@visactor/vchart').then(
        (m) => m.ThemeManager
      )
      const ThemeManager = await themeManagerPromise
      if (cancelled) return
      ThemeManager.setCurrentTheme(resolvedTheme === 'dark' ? 'dark' : 'light')
      setThemeReady(true)
    }
    void updateTheme()
    return () => {
      cancelled = true
    }
  }, [resolvedTheme])

  const spec = buildKdChartSpec(props.kind, props.data, props.xKey, props.series)
  const chartKey = [props.kind, resolvedTheme, props.data.length, props.series.map((s) => s.key).join(',')].join('-')

  return (
    <div className='h-60 w-full'>
      {themeReady && (
        <VChart
          key={chartKey}
          spec={{ ...spec, theme: resolvedTheme === 'dark' ? 'dark' : 'light' }}
          option={VCHART_OPTION}
        />
      )}
    </div>
  )
}
