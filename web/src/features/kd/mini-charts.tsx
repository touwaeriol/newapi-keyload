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
/**
 * Prototype build: lightweight SVG charts standing in for VChart so the static
 * prototype fits the 5 MB hosting limit. The production app should keep using
 * new-api's VChart-based charts.
 */
import { useState } from 'react'

type Series = { key: string; label: string; color: string }

function Tip(props: { x: number; y: number; title: string; rows: { label: string; color: string; value: number }[] }) {
  return (
    <div
      className='bg-popover text-popover-foreground ring-foreground/10 pointer-events-none absolute z-10 min-w-32 rounded-lg px-2.5 py-2 text-xs shadow-md ring-1'
      style={{ left: props.x, top: props.y }}
    >
      <div className='mb-1 font-medium'>{props.title}</div>
      {props.rows.map((r) => (
        <div key={r.label} className='flex items-center justify-between gap-4'>
          <span className='flex items-center gap-1.5'>
            <span className='inline-block size-2 rounded-sm' style={{ background: r.color }} />
            {r.label}
          </span>
          <span className='font-mono'>{r.value}</span>
        </div>
      ))}
    </div>
  )
}

function Legend(props: { series: Series[] }) {
  return (
    <div className='text-muted-foreground flex justify-end gap-3 px-2 pb-1 text-xs'>
      {props.series.map((s) => (
        <span key={s.key} className='flex items-center gap-1.5'>
          <span className='inline-block size-2.5 rounded-sm' style={{ background: s.color }} />
          {s.label}
        </span>
      ))}
    </div>
  )
}

const W = 560
const H = 230
const PL = 36
const PR = 10
const PT = 10
const PB = 26

function niceMax(v: number) {
  if (v <= 0) return 10
  const p = Math.pow(10, Math.floor(Math.log10(v)))
  return Math.ceil(v / p) * p
}

function Grid(props: { max: number; y: (v: number) => number }) {
  return (
    <>
      {[0, 1, 2, 3, 4].map((i) => {
        const v = (props.max / 4) * i
        return (
          <g key={i}>
            <line x1={PL} x2={W - PR} y1={props.y(v)} y2={props.y(v)} stroke='var(--border)' strokeDasharray='3 3' />
            <text x={PL - 6} y={props.y(v) + 3} textAnchor='end' fontSize='10' fill='var(--muted-foreground)'>{Math.round(v)}</text>
          </g>
        )
      })}
    </>
  )
}

export function StackedBarChart(props: { data: Record<string, number | string>[]; xKey: string; series: Series[] }) {
  const [hover, setHover] = useState<{ i: number; x: number; y: number } | null>(null)
  const totals = props.data.map((d) => props.series.reduce((a, s) => a + Number(d[s.key] || 0), 0))
  const max = niceMax(Math.max(0, ...totals))
  const y = (v: number) => PT + (H - PT - PB) * (1 - v / max)
  const bw = (W - PL - PR) / Math.max(1, props.data.length)
  return (
    <div className='relative'>
      <Legend series={props.series} />
      <svg viewBox={`0 0 ${W} ${H}`} className='w-full'>
        <Grid max={max} y={y} />
        {props.data.map((d, i) => {
          let acc = 0
          const x = PL + i * bw + bw * 0.18
          const w = bw * 0.64
          return (
            <g
              key={i}
              onMouseMove={(e) => setHover({ i, x: (e.nativeEvent.offsetX ?? 0) + 12, y: (e.nativeEvent.offsetY ?? 0) + 12 })}
              onMouseLeave={() => setHover(null)}
            >
              <rect x={PL + i * bw} y={PT} width={bw} height={H - PT - PB} fill={hover?.i === i ? 'var(--muted)' : 'transparent'} opacity={0.6} />
              {props.series.map((s) => {
                const v = Number(d[s.key] || 0)
                const y0 = y(acc)
                acc += v
                const y1 = y(acc)
                return <rect key={s.key} x={x} y={y1} width={w} height={Math.max(0, y0 - y1 - 1)} rx={2} fill={s.color} />
              })}
              {i % 2 === 0 && (
                <text x={x + w / 2} y={H - 8} textAnchor='middle' fontSize='10' fill='var(--muted-foreground)'>{String(d[props.xKey])}</text>
              )}
            </g>
          )
        })}
      </svg>
      {hover && (
        <Tip
          x={hover.x}
          y={hover.y}
          title={String(props.data[hover.i][props.xKey])}
          rows={props.series.map((s) => ({ label: s.label, color: s.color, value: Number(props.data[hover.i][s.key] || 0) }))}
        />
      )}
    </div>
  )
}

export function MultiLineChart(props: { data: Record<string, number | string>[]; xKey: string; series: Series[] }) {
  const [hover, setHover] = useState<{ i: number; x: number; y: number } | null>(null)
  const max = niceMax(Math.max(0, ...props.data.flatMap((d) => props.series.map((s) => Number(d[s.key] || 0)))))
  const n = Math.max(2, props.data.length)
  const x = (i: number) => PL + ((W - PL - PR) * i) / (n - 1)
  const y = (v: number) => PT + (H - PT - PB) * (1 - v / max)
  return (
    <div className='relative'>
      <Legend series={props.series} />
      <svg
        viewBox={`0 0 ${W} ${H}`}
        className='w-full'
        onMouseMove={(e) => {
          const rect = (e.currentTarget as SVGSVGElement).getBoundingClientRect()
          const px = ((e.clientX - rect.left) / rect.width) * W
          const i = Math.max(0, Math.min(props.data.length - 1, Math.round(((px - PL) / (W - PL - PR)) * (n - 1))))
          setHover({ i, x: e.clientX - rect.left + 12, y: e.clientY - rect.top + 12 })
        }}
        onMouseLeave={() => setHover(null)}
      >
        <Grid max={max} y={y} />
        {props.data.map((d, i) =>
          i % 2 === 0 ? (
            <text key={i} x={x(i)} y={H - 8} textAnchor='middle' fontSize='10' fill='var(--muted-foreground)'>{String(d[props.xKey])}</text>
          ) : null
        )}
        {props.series.map((s) => (
          <path
            key={s.key}
            d={props.data.map((d, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(Number(d[s.key] || 0)).toFixed(1)}`).join(' ')}
            fill='none'
            stroke={s.color}
            strokeWidth={2}
            strokeLinejoin='round'
            strokeLinecap='round'
          />
        ))}
        {hover && (
          <>
            <line x1={x(hover.i)} x2={x(hover.i)} y1={PT} y2={H - PB} stroke='var(--muted-foreground)' strokeDasharray='3 3' />
            {props.series.map((s) => (
              <circle key={s.key} cx={x(hover.i)} cy={y(Number(props.data[hover.i][s.key] || 0))} r={4} fill={s.color} stroke='var(--card)' strokeWidth={2} />
            ))}
          </>
        )}
      </svg>
      {hover && (
        <Tip
          x={hover.x}
          y={hover.y}
          title={String(props.data[hover.i][props.xKey])}
          rows={props.series.map((s) => ({ label: s.label, color: s.color, value: Number(props.data[hover.i][s.key] || 0) }))}
        />
      )}
    </div>
  )
}
