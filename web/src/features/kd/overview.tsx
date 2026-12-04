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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { AlertCircle, Ban, Gauge, Radio, RefreshCw, Send, Clock, Trash2 } from 'lucide-react'
import { toast } from 'sonner'

import { StaticDataTable } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { formatTimestamp } from '@/lib/format'
import { PanelWrapper } from '@/features/dashboard/components/ui/panel-wrapper'
import { StatCard } from '@/features/dashboard/components/ui/stat-card'


import { getOverview, kdKeys, pushChannel, type Site, useIsAdmin } from './api'
import { KdChart } from './charts'
import { getDashboardChartColors } from '@/features/dashboard/lib/charts'

const compact = (n: number) => (n >= 1e6 ? `${(n / 1e6).toFixed(1)}M` : n >= 1e3 ? `${(n / 1e3).toFixed(1)}K` : String(n))

function ConnBadge(props: { site: Site }) {
  if (props.site.status !== 1) return <StatusBadge label='已停用' variant='neutral' copyable={false} />
  if (props.site.conn_status === 'ok') return <StatusBadge label={`在线 · ${props.site.latency}ms`} variant='success' showDot copyable={false} />
  return <StatusBadge label='连接失败' variant='danger' showDot copyable={false} />
}

/** KeyDispatch overview (replaces the new-api overview content, same building blocks). */
export function KdOverview() {
  const qc = useQueryClient()
  const isAdmin = useIsAdmin()
  const q = useQuery({ queryKey: kdKeys.overview, queryFn: getOverview })
  const d = q.data
  const rate = d && d.pushed + d.failed ? (d.pushed / (d.pushed + d.failed)) * 100 : 0
  const days = d?.days ?? []

  const siteSeries = d?.site_series ?? []
  const seriesColors = getDashboardChartColors(siteSeries.length)
  const money = d ? d.used / (d.quota_per_unit || 500000) : 0

  return (
    <div className='flex flex-col gap-4'>
      <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-4'>
        <StatCard
          title='渠道数'
          value={d?.channels ?? 0}
          description={isAdmin ? `来自 ${d?.suppliers ?? 0} 个供应商` : '你录入的渠道'}
          icon={Radio}
          tone='accent-1'
          loading={q.isLoading}
          details={[{ label: '启用', value: String(d?.enabled ?? 0), tone: 'success' }, { label: '禁用', value: String((d?.channels ?? 0) - (d?.enabled ?? 0)), tone: 'muted' }]}
        />
        <StatCard
          title='推送成功率'
          value={`${rate.toFixed(1)}%`}
          description='按「渠道 × 站点」统计'
          icon={Send}
          tone='accent-2'
          loading={q.isLoading}
          sparkline={days.map((x) => x.success)}
          details={[{ label: '已推送', value: String(d?.pushed ?? 0), tone: 'success' }, { label: '失败', value: String(d?.failed ?? 0), tone: 'destructive' }]}
        />
        <StatCard
          title='待处理'
          value={(d?.pending ?? 0) + (d?.failed ?? 0)}
          description='待推送 + 推送失败'
          icon={Clock}
          tone='accent-3'
          loading={q.isLoading}
          details={[{ label: '待推送', value: String(d?.pending ?? 0), tone: 'warning' }, { label: '失败', value: String(d?.failed ?? 0), tone: 'destructive' }]}
          action={<Link to='/channels' className='text-primary text-xs hover:underline'>去处理</Link>}
        />
        <StatCard
          title='已用额度'
          value={`$${money.toFixed(2)}`}
          description={`${compact(d?.used ?? 0)} quota · 站点定时回拉，仅展示，不设上限`}
          icon={Gauge}
          tone='accent-1'
          loading={q.isLoading}
          details={[{ label: '最近同步', value: d?.last_synced_at ? formatTimestamp(d.last_synced_at).slice(5, 16) : '-' }]}
        />
      </div>

      {(d?.site_disabled.length ?? 0) > 0 && (
        <Alert className='border-warning/40 bg-warning/5' data-testid='site-disabled-alert'>
          <Ban className='text-warning' />
          <AlertTitle>{d!.site_disabled.length} 个渠道被站点自动禁用（定时同步发现）</AlertTitle>
          <AlertDescription>
            <ul className='mt-1 flex flex-col gap-1'>
              {d!.site_disabled.map((x) => (
                <li key={`${x.channel_id}-${x.site_id}`} className='text-sm'>
                  <span className='font-medium'>{x.channel_name}</span>
                  {isAdmin && <span className='text-muted-foreground'>（{x.owner_name}）</span>}
                  <span> 在「{x.site_name}」：{x.reason}</span>
                  <span className='text-muted-foreground text-xs'> · 同步于 {formatTimestamp(x.synced_at)}</span>
                </li>
              ))}
            </ul>
            <p className='text-muted-foreground mt-1 text-xs'>平台只同步状态不自动处理；请检查 Key 后在远程站点重新启用，或删除该渠道。</p>
          </AlertDescription>
        </Alert>
      )}
      {(d?.deleting.length ?? 0) > 0 && (
        <Alert variant='destructive'>
          <Trash2 />
          <AlertTitle>{d!.deleting.length} 个渠道删除未完成（本地已保留）</AlertTitle>
          <AlertDescription>
            <ul className='mt-1 flex flex-col gap-1'>
              {d!.deleting.map((x) => (
                <li key={x.channel_id} className='text-sm'><span className='font-medium'>{x.channel_name}</span> · {x.state === 'deleting' ? '删除中' : '部分失败'}：{x.reason}</li>
              ))}
            </ul>
            <Link to='/channels' className='text-primary text-xs hover:underline'>到渠道页的推送详情里重试删除 →</Link>
          </AlertDescription>
        </Alert>
      )}

      <div className='grid gap-4 lg:grid-cols-2'>
        <PanelWrapper title='推送趋势' description='近 14 天每日远程调用次数（创建 / 更新 / 删除渠道）' loading={q.isLoading} height='h-72'>
          <div className='p-3'>{d && <KdChart kind='stacked-bar' data={days} xKey='date' series={[{ key: 'success', label: '成功', color: '#22c55e' }, { key: 'failed', label: '失败', color: '#ef4444' }]} />}</div>
        </PanelWrapper>
        <PanelWrapper title='各站点调用量' description={`近 14 天每日请求数（千次），由定时同步从站点回拉${isAdmin ? '' : '，仅含你的渠道'}`} loading={q.isLoading} height='h-72'>
          <div className='p-3'>{d && <KdChart kind='line' data={days} xKey='date' series={siteSeries.map((x, i) => ({ key: x.key, label: x.name, color: seriesColors[i % seriesColors.length] ?? '#5B8FF9' }))} />}</div>
        </PanelWrapper>
      </div>

      <div className='grid gap-4 lg:grid-cols-5'>
        <PanelWrapper
          className='lg:col-span-3'
          title='站点状态'
          description={isAdmin ? `全部远程站点 · 在线 ${d?.sites.filter((s) => s.status === 1 && s.conn_status === 'ok').length ?? 0} / ${d?.sites.length ?? 0}` : '你的渠道已推送到的站点'}
          headerActions={isAdmin ? <Link to='/sites' className='text-primary text-xs hover:underline'>站点管理</Link> : undefined}
          loading={q.isLoading}
          height='h-auto'
        >
          <div className='p-3'>
            <StaticDataTable
              data={d?.sites ?? []}
              getRowKey={(s) => s.id}
              columns={[
                { id: 'name', header: '站点', cell: (s) => <span className='font-medium'>{s.name}</span> },
                { id: 'type', header: '类型', cell: (s) => <StatusBadge label={s.site_type} variant='blue' type='badge' copyable={false} /> },
                { id: 'conn', header: '连通性', cell: (s) => <ConnBadge site={s} /> },
                { id: 'sync', header: '同步', cell: (s) => <StatusBadge label={{ synced: '已同步', partial: '部分失败', failed: '同步失败' }[s.sync_status]} variant={({ synced: 'success', partial: 'warning', failed: 'danger' } as const)[s.sync_status]} copyable={false} /> },
                { id: 'last', header: '最近同步', cell: (s) => <span className='text-muted-foreground text-xs'>{s.status === 1 ? formatTimestamp(s.last_sync_at).slice(5, 16) : '已暂停'}</span> },
                { id: 'n', header: isAdmin ? '已推送渠道' : '我的渠道', cell: (s) => <span className='tabular-nums'>{s.my_channels}</span> },
              ]}
            />
          </div>
        </PanelWrapper>
        <PanelWrapper className='lg:col-span-2' title='最近推送失败' description='点「重试」立即重推，或到渠道页查看原因' loading={q.isLoading} height='h-auto'>
          <div className='flex flex-col gap-2 p-3'>
            {(d?.failures ?? []).length === 0 && <p className='text-muted-foreground p-4 text-center text-sm'>没有失败的推送</p>}
            {(d?.failures ?? []).slice(0, 5).map((f) => (
              <div key={`${f.channel_id}-${f.site_id}`} className='border-border/60 flex items-start gap-3 rounded-lg border p-3'>
                <AlertCircle className='text-destructive mt-0.5 size-4 shrink-0' />
                <div className='min-w-0 flex-1'>
                  <div className='text-sm font-medium'>{f.channel_name} <span className='text-muted-foreground font-normal'>→ {f.site_name}</span></div>
                  <div className='text-muted-foreground truncate text-xs' title={f.reason}>{f.reason}</div>
                </div>
                <Button
                  size='xs'
                  variant='outline'
                  onClick={async () => {
                    const r = await pushChannel(f.channel_id, f.site_id)
                    const p = r.find((x) => x.site_id === f.site_id)
                    if (p?.status === 'pushed') toast.success('重试成功')
                    else toast.error(`仍然失败：${p?.reason}`)
                    qc.invalidateQueries({ queryKey: kdKeys.overview })
                    qc.invalidateQueries({ queryKey: ['channels'] })
                  }}
                >
                  <RefreshCw />重试
                </Button>
              </div>
            ))}
          </div>
        </PanelWrapper>
      </div>
    </div>
  )
}
