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
import { useTranslation } from 'react-i18next'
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
  const { t } = useTranslation()
  if (props.site.status !== 1) return <StatusBadge label={t('Deactivated')} variant='neutral' copyable={false} />
  if (props.site.conn_status === 'ok') return <StatusBadge label={t('Online · {{latency}}ms', { latency: props.site.latency })} variant='success' showDot copyable={false} />
  return <StatusBadge label={t('Connection failed')} variant='danger' showDot copyable={false} />
}

/** KeyDispatch overview (replaces the new-api overview content, same building blocks). */
export function KdOverview() {
  const { t } = useTranslation()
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
          title={t('Channel count')}
          value={d?.channels ?? 0}
          description={isAdmin ? t('From {{count}} suppliers', { count: d?.suppliers ?? 0 }) : t('Channels you entered')}
          icon={Radio}
          tone='accent-1'
          loading={q.isLoading}
          details={[{ label: t('Enable'), value: String(d?.enabled ?? 0), tone: 'success' }, { label: t('Disable'), value: String((d?.channels ?? 0) - (d?.enabled ?? 0)), tone: 'muted' }]}
        />
        <StatCard
          title={t('Push success rate')}
          value={`${rate.toFixed(1)}%`}
          description={t('Counted per "channel × site"')}
          icon={Send}
          tone='accent-2'
          loading={q.isLoading}
          sparkline={days.map((x) => x.success)}
          details={[{ label: t('Pushed'), value: String(d?.pushed ?? 0), tone: 'success' }, { label: t('Failed'), value: String(d?.failed ?? 0), tone: 'destructive' }]}
        />
        <StatCard
          title={t('To be handled')}
          value={(d?.pending ?? 0) + (d?.failed ?? 0)}
          description={t('Pending push + push failed')}
          icon={Clock}
          tone='accent-3'
          loading={q.isLoading}
          details={[{ label: t('Pending push'), value: String(d?.pending ?? 0), tone: 'warning' }, { label: t('Failed'), value: String(d?.failed ?? 0), tone: 'destructive' }]}
          action={<Link to='/channels' className='text-primary text-xs hover:underline'>{t('Go handle')}</Link>}
        />
        <StatCard
          title={t('Used quota')}
          value={`$${money.toFixed(2)}`}
          description={t('{{amount}} quota · pulled from sites periodically, display only, no limit', { amount: compact(d?.used ?? 0) })}
          icon={Gauge}
          tone='accent-1'
          loading={q.isLoading}
          details={[{ label: t('Last sync'), value: d?.last_synced_at ? formatTimestamp(d.last_synced_at).slice(5, 16) : '-' }]}
        />
      </div>

      {(d?.site_disabled.length ?? 0) > 0 && (
        <Alert className='border-warning/40 bg-warning/5' data-testid='site-disabled-alert'>
          <Ban className='text-warning' />
          <AlertTitle>{t('{{count}} channels were auto-disabled by sites (found by scheduled sync)', { count: d!.site_disabled.length })}</AlertTitle>
          <AlertDescription>
            <ul className='mt-1 flex flex-col gap-1'>
              {d!.site_disabled.map((x) => (
                <li key={`${x.channel_id}-${x.site_id}`} className='text-sm'>
                  <span className='font-medium'>{x.channel_name}</span>
                  {isAdmin && <span className='text-muted-foreground'>{t('({{name}})', { name: x.owner_name })}</span>}
                  <span> {t('on "{{site}}": {{reason}}', { site: x.site_name, reason: x.reason })}</span>
                  <span className='text-muted-foreground text-xs'> · {t('synced at {{time}}', { time: formatTimestamp(x.synced_at) })}</span>
                </li>
              ))}
            </ul>
            <p className='text-muted-foreground mt-1 text-xs'>{t('The platform only syncs the status and does not handle it automatically; check the key and re-enable the channel on the remote site, or delete the channel.')}</p>
          </AlertDescription>
        </Alert>
      )}
      {(d?.deleting.length ?? 0) > 0 && (
        <Alert variant='destructive'>
          <Trash2 />
          <AlertTitle>{t('{{count}} channel deletions not completed (kept locally)', { count: d!.deleting.length })}</AlertTitle>
          <AlertDescription>
            <ul className='mt-1 flex flex-col gap-1'>
              {d!.deleting.map((x) => (
                <li key={x.channel_id} className='text-sm'><span className='font-medium'>{x.channel_name}</span> · {x.state === 'deleting' ? t('Deleting: {{reason}}', { reason: x.reason }) : t('Partially failed: {{reason}}', { reason: x.reason })}</li>
              ))}
            </ul>
            <Link to='/channels' className='text-primary text-xs hover:underline'>{t('Retry the deletion in the push details on the Channels page →')}</Link>
          </AlertDescription>
        </Alert>
      )}

      <div className='grid gap-4 lg:grid-cols-2'>
        <PanelWrapper title={t('Push trend')} description={t('Daily remote calls in the last 14 days (create / update / delete channel)')} loading={q.isLoading} height='h-72'>
          <div className='p-3'>{d && <KdChart kind='stacked-bar' data={days} xKey='date' series={[{ key: 'success', label: t('Success'), color: '#22c55e' }, { key: 'failed', label: t('Failed'), color: '#ef4444' }]} />}</div>
        </PanelWrapper>
        <PanelWrapper title={t('Calls per site')} description={isAdmin ? t('Daily requests (thousands) in the last 14 days, pulled from sites by scheduled sync') : t('Daily requests (thousands) in the last 14 days, pulled from sites by scheduled sync, only your channels')} loading={q.isLoading} height='h-72'>
          <div className='p-3'>{d && <KdChart kind='line' data={days} xKey='date' series={siteSeries.map((x, i) => ({ key: x.key, label: x.name, color: seriesColors[i % seriesColors.length] ?? '#5B8FF9' }))} />}</div>
        </PanelWrapper>
      </div>

      <div className='grid gap-4 lg:grid-cols-5'>
        <PanelWrapper
          className='lg:col-span-3'
          title={t('Site status')}
          description={isAdmin ? t('All remote sites · online {{online}} / {{total}}', { online: d?.sites.filter((s) => s.status === 1 && s.conn_status === 'ok').length ?? 0, total: d?.sites.length ?? 0 }) : t('Sites your channels have been pushed to')}
          headerActions={isAdmin ? <Link to='/sites' className='text-primary text-xs hover:underline'>{t('Site management')}</Link> : undefined}
          loading={q.isLoading}
          height='h-auto'
        >
          <div className='p-3'>
            <StaticDataTable
              data={d?.sites ?? []}
              getRowKey={(s) => s.id}
              columns={[
                { id: 'name', header: t('Site'), cell: (s) => <span className='font-medium'>{s.name}</span> },
                { id: 'type', header: t('Type'), cell: (s) => <StatusBadge label={s.site_type} variant='blue' type='badge' copyable={false} /> },
                { id: 'conn', header: t('Connectivity'), cell: (s) => <ConnBadge site={s} /> },
                { id: 'sync', header: t('Sync'), cell: (s) => <StatusBadge label={{ synced: t('Synced'), partial: t('Partially failed'), failed: t('Sync failed') }[s.sync_status]} variant={({ synced: 'success', partial: 'warning', failed: 'danger' } as const)[s.sync_status]} copyable={false} /> },
                { id: 'last', header: t('Last sync'), cell: (s) => <span className='text-muted-foreground text-xs'>{s.status === 1 ? formatTimestamp(s.last_sync_at).slice(5, 16) : t('Paused')}</span> },
                { id: 'n', header: isAdmin ? t('Pushed channels') : t('My channels'), cell: (s) => <span className='tabular-nums'>{s.my_channels}</span> },
              ]}
            />
          </div>
        </PanelWrapper>
        <PanelWrapper className='lg:col-span-2' title={t('Recent push failures')} description={t('Click "Retry" to push again now, or see the reason on the Channels page')} loading={q.isLoading} height='h-auto'>
          <div className='flex flex-col gap-2 p-3'>
            {(d?.failures ?? []).length === 0 && <p className='text-muted-foreground p-4 text-center text-sm'>{t('No failed pushes')}</p>}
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
                    if (p?.status === 'pushed') toast.success(t('Retry succeeded'))
                    else toast.error(t('Still failed: {{reason}}', { reason: p?.reason }))
                    qc.invalidateQueries({ queryKey: kdKeys.overview })
                    qc.invalidateQueries({ queryKey: ['channels'] })
                  }}
                >
                  <RefreshCw />{t('Retry')}
                </Button>
              </div>
            ))}
          </div>
        </PanelWrapper>
      </div>
    </div>
  )
}
