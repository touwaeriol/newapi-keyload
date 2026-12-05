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
import { useQueryClient } from '@tanstack/react-query'
import type { TFunction } from 'i18next'
import { AlertCircle, Ban, CheckCircle2, Clock, Loader2, MinusCircle, RefreshCw, Trash2, Undo2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  SideDrawerSection,
  SideDrawerSectionHeader,
  sideDrawerContentClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { CHANNEL_TYPES } from '@/features/channels/constants'
import { formatTimestamp } from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  type ChannelKdMeta,
  type MergedField,
  useIsAdmin,
  PUSH_STATUS_META,
  type PushRecord,
  pushChannel,
  removePush,
  SITE_TYPE_CAN_DELETE,
} from './api'
import { KdDeleteChannelDialog } from './delete-dialog'
import { useKdMeta } from './hooks'

/** i18n label of the remote-side flag found by the scheduled sync ('' when the remote channel is just enabled). */
function remoteFlagLabel(p: PushRecord, t: TFunction): string {
  if (p.remote_status === 'disabled_by_site') return t('Disabled by site')
  if (p.remote_status === 'archived') return t('Remotely disabled and archived')
  return ''
}

function retryLabel(p: PushRecord, t: TFunction): string {
  if (p.withdrawn || p.status === 'pushed') return t('Push again')
  if (p.status === 'pending') return t('Push now')
  return t('Retry')
}

/** Labels are i18n keys. */
const FIELD_SOURCE_META: Record<MergedField['source'], { label: string; variant: 'blue' | 'purple' | 'neutral' }> = {
  supplier: { label: 'Supplier', variant: 'blue' },
  template: { label: 'Template', variant: 'purple' },
  intersect: { label: 'Supplier ∩ accepted by site', variant: 'blue' },
  empty: { label: 'Not set', variant: 'neutral' },
}

const ICONS = { pushed: CheckCircle2, pending: Clock, pushing: Loader2, failed: AlertCircle, skipped: MinusCircle }

export function PushBadge(props: { status: PushRecord['status']; label?: string; className?: string }) {
  const { t } = useTranslation()
  const meta = PUSH_STATUS_META[props.status]
  return (
    <StatusBadge
      label={props.label ?? t(meta.label)}
      variant={meta.variant}
      icon={ICONS[props.status]}
      type='badge'
      size='sm'
      copyable={false}
      className={props.className}
    />
  )
}

/** Table cell: one badge per target site; click opens the push detail sheet. */
export function PushStatusCell(props: { channelId: number; channelName: string; channelType: number }) {
  const { t } = useTranslation()
  const meta = useKdMeta()
  const [open, setOpen] = useState(false)
  const m = meta.data?.[props.channelId]
  if (!m) return <span className='text-muted-foreground text-xs'>-</span>
  return (
    <>
      <button type='button' className='flex max-w-72 flex-col items-start gap-1 text-left' onClick={() => setOpen(true)}>
        {m.deleting && (
          <StatusBadge label={m.deleting.state === 'deleting' ? t('Deleting') : t('Deletion partially failed')} variant='danger' icon={Trash2} type='badge' size='sm' copyable={false} />
        )}
        <span className='flex flex-wrap gap-1'>
          {m.pushes.length === 0 && <span className='text-muted-foreground text-xs'>{t('No site accepts this type')}</span>}
          {m.pushes.map((p) => (
            <span key={p.site_id} title={p.remote_status === 'disabled_by_site' ? p.remote_status_reason : p.reason || t(PUSH_STATUS_META[p.status].label)}>
              <PushBadge
                status={p.remote_channel_id && p.remote_status === 'disabled_by_site' ? 'failed' : p.status}
                label={[p.site_name ?? `#${p.site_id}`, p.remote_channel_id ? remoteFlagLabel(p, t) : '', p.pending_sync ? t('Pending sync') : ''].filter(Boolean).join(' · ')}
                className='cursor-pointer'
              />
            </span>
          ))}
        </span>
        {m.last_synced_at && <span className='text-muted-foreground text-[11px]'>{t('Last sync {{time}}', { time: formatTimestamp(m.last_synced_at).slice(5, 16) })}</span>}
      </button>
      {open && (
        <PushDetailSheet open={open} onOpenChange={setOpen} channelId={props.channelId} channelName={props.channelName} channelType={props.channelType} />
      )}
    </>
  )
}

/** Admin-only column: the account that owns the channel (a supplier or an admin). */
export function OwnerCell(props: { channelId: number }) {
  const meta = useKdMeta()
  const m = meta.data?.[props.channelId]
  return <span className='text-sm'>{m?.owner_name ?? '-'}</span>
}

export function PushDetailSheet(props: {
  open: boolean
  onOpenChange: (v: boolean) => void
  channelId: number
  channelName: string
  channelType: number
}) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const meta = useKdMeta()
  const isAdmin = useIsAdmin()
  const [busy, setBusy] = useState<number | 'all' | null>(null)
  const m: ChannelKdMeta | undefined = meta.data?.[props.channelId]
  const typeLabel = CHANNEL_TYPES[props.channelType as keyof typeof CHANNEL_TYPES] ?? String(props.channelType)
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['channels'] })
    qc.invalidateQueries({ queryKey: ['kd-push-logs'] })
    qc.invalidateQueries({ queryKey: ['kd-sites'] })
  }

  const run = async (siteId?: number) => {
    setBusy(siteId ?? 'all')
    try {
      const res = await pushChannel(props.channelId, siteId)
      const r = siteId ? res.find((x) => x.site_id === siteId) : undefined
      if (r && r.status !== 'pushed') toast.error(t('Not pushed: {{reason}}', { reason: r.reason }))
      else toast.success(t('Push completed'))
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
      refresh()
    }
  }

  const [deleteOpen, setDeleteOpen] = useState(false)
  // skipped because the site is disabled or the rule is not met: a retry cannot change that (withdrawn ones can be re-pushed by admins)
  const blocked = (p: PushRecord) => p.status === 'skipped' && !p.withdrawn
  const retryable = m?.deleting ? [] : (m?.pushes ?? []).filter((p) => p.status !== 'pushed' && !p.withdrawn && !blocked(p))

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-xl')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>
            {props.channelName}
            <span className='text-muted-foreground ml-2 text-sm font-normal'>#{props.channelId} · {typeLabel}</span>
          </SheetTitle>
          <SheetDescription>{t('The platform automatically pushes the channel to sites that accept its type; view each site\'s result here and retry failures')}</SheetDescription>
        </SheetHeader>
        <div className={sideDrawerFormClassName()}>
          <SideDrawerSection>
            <SideDrawerSectionHeader
              title={t('Site push status')}
              description={t('Owner: {{owner}} · Key: {{key}} · Base URL: {{baseUrl}} · Last sync: {{time}}', { owner: m?.owner_name ?? '-', key: m?.key_masked ?? '-', baseUrl: m?.base_url || t('(empty)'), time: m?.last_synced_at ? formatTimestamp(m.last_synced_at) : '-' })}
              icon={<RefreshCw className='h-4 w-4' />}
              iconTone='info'
            />
            {m?.deleting && (
              <div className='border-destructive/40 bg-destructive/5 flex flex-col gap-2 rounded-lg border p-3 text-sm' data-testid='kd-deleting-banner'>
                <div className='text-destructive flex items-center gap-1.5 font-medium'>
                  <Trash2 className='size-4' />
                  {m.deleting.state === 'deleting' ? t('Deleting: local channel kept') : t('Deletion partially failed: local channel kept')}
                </div>
                <div className='text-muted-foreground text-xs'>{m.deleting.reason}</div>
                <div>
                  <Button size='xs' variant='outline' onClick={() => setDeleteOpen(true)}><RefreshCw />{t('Retry deletion')}</Button>
                </div>
              </div>
            )}
            {retryable.length > 0 && (
              <div className='flex flex-wrap gap-2'>
                <Button size='sm' variant='outline' disabled={busy !== null} onClick={() => run()}>
                  {busy === 'all' ? <Loader2 className='animate-spin' /> : <RefreshCw />}
                  {t('Retry all failed / pending ({{count}})', { count: retryable.length })}
                </Button>
              </div>
            )}
            <div className='flex flex-col gap-3'>
              {(m?.pushes ?? []).map((p) => {
                const ruleBlocked = blocked(p)
                const canRetry = !ruleBlocked && !m?.deleting && (!p.withdrawn || isAdmin)
                return (
                  <div key={p.site_id} className='border-border/60 rounded-lg border p-3'>
                    <div className='flex items-center gap-2'>
                      <span className='font-medium'>{p.site_name ?? `#${p.site_id}`}</span>
                      <span className='flex-1' />
                      {busy === p.site_id ? <PushBadge status='pushing' /> : <PushBadge status={p.status} />}
                    </div>
                    <div className='text-muted-foreground mt-2 grid grid-cols-2 gap-1 text-xs'>
                      <span>{t('Applied template: {{name}}', { name: p.template_name ?? t('None (use the channel\'s own fields)') })}</span>
                      <span>{t('Remote channel ID: {{id}}', { id: p.remote_channel_id ? `#${p.remote_channel_id}` : '-' })}</span>
                      <span>{t('Last push: {{time}}', { time: p.last_pushed_at ? formatTimestamp(p.last_pushed_at) : '-' })}</span>
                      <span>{t('Last sync: {{time}}', { time: p.last_synced_at ? formatTimestamp(p.last_synced_at) : '-' })}</span>
                      {p.remote_channel_id != null && <span>{t('Remote status: {{status}}', { status: remoteFlagLabel(p, t) || t('Enable') })}</span>}
                      {p.remote_channel_id != null && <span>{t('Used quota (pulled back): {{quota}} (${{usd}})', { quota: (p.used_quota ?? 0).toLocaleString(), usd: ((p.used_quota ?? 0) / 500000).toFixed(2) })}</span>}
                    </div>
                    {p.remote_channel_id != null && p.remote_status === 'disabled_by_site' && (
                      <div className='bg-warning/10 text-warning mt-2 flex items-start gap-1.5 rounded-md px-2.5 py-2 text-xs'>
                        <Ban className='mt-0.5 size-3.5 shrink-0' />
                        {t('{{reason}} (found by scheduled sync)', { reason: p.remote_status_reason ?? t('The site automatically disabled this channel') })}
                      </div>
                    )}
                    {p.pending_sync && (
                      <div className='bg-warning/10 text-warning mt-2 flex items-start gap-1.5 rounded-md px-2.5 py-2 text-xs' data-testid='kd-pending-sync'>
                        <RefreshCw className='mt-0.5 size-3.5 shrink-0' />
                        {t('Pending sync: the channel was changed while the site was disabled, so the remote still has the old config; it syncs automatically after the site is enabled')}
                      </div>
                    )}
                    {p.reason && (
                      <div className={cn('mt-2 flex items-start gap-1.5 rounded-md px-2.5 py-2 text-xs', p.status === 'failed' ? 'bg-destructive/10 text-destructive' : 'bg-muted text-muted-foreground')}>
                        <AlertCircle className='mt-0.5 size-3.5 shrink-0' />
                        <span className='font-mono break-all'>{p.withdrawn && !isAdmin ? t('Withdrawn by an admin') : p.reason}</span>
                      </div>
                    )}
                    {p.fields && p.fields.length > 0 && <MergedFields fields={p.fields} />}
                    {(canRetry || (isAdmin && !m?.deleting)) && (
                      <div className='mt-2 flex gap-1.5'>
                        {canRetry && (
                          <Button size='xs' variant='outline' disabled={busy !== null} onClick={() => run(p.site_id)}>
                            <RefreshCw />
                            {retryLabel(p, t)}
                          </Button>
                        )}
                        {isAdmin && !m?.deleting && p.status === 'pushed' && (
                          <Button
                            size='xs'
                            variant='ghost'
                            onClick={async () => {
                              try {
                                await removePush(props.channelId, p.site_id)
                                toast.success(SITE_TYPE_CAN_DELETE[p.site_type ?? 'new-api'] === false ? t('Withdrawn from the site (remote channel disabled and archived)') : t('Withdrawn from the site (remote channel deleted)'))
                              } catch (e) {
                                toast.error((e as Error).message)
                              }
                              refresh()
                            }}
                          >
                            <Undo2 />
                            {t('Withdraw from site')}
                          </Button>
                        )}
                      </div>
                    )}
                  </div>
                )
              })}
              {m && m.pushes.length === 0 && <p className='text-muted-foreground text-sm'>{t('No site currently accepts the {{type}} type, so the channel is only stored on the platform. It will be pushed automatically once an admin enables this type for a site.', { type: typeLabel })}</p>}
            </div>
          </SideDrawerSection>
        </div>
        {deleteOpen && (
          <KdDeleteChannelDialog open={deleteOpen} onOpenChange={setDeleteOpen} channelId={props.channelId} channelName={props.channelName} retry />
        )}
      </SheetContent>
    </Sheet>
  )
}

/** Final fields sent to the site: models = supplier ∩ the site's accepted list, the rest from the template. */
function MergedFields(props: { fields: MergedField[] }) {
  const { t } = useTranslation()
  return (
    <details className='mt-2 text-xs' data-testid='kd-merged-fields'>
      <summary className='text-muted-foreground cursor-pointer select-none'>{t('Pushed fields (models: your models accepted by this site; group and the other fields: the site template)')}</summary>
      <table className='mt-1.5 w-full'>
        <tbody>
          {props.fields.map((f) => (
            <tr key={f.key} className='border-border/50 border-t'>
              <td className='text-muted-foreground w-20 py-1 pr-2 align-top'>{f.label}</td>
              <td className='py-1 pr-2 font-mono break-all'>{f.value || '-'}</td>
              <td className='w-16 py-1 text-right align-top'>
                <StatusBadge label={t(FIELD_SOURCE_META[f.source].label)} variant={FIELD_SOURCE_META[f.source].variant} type='badge' size='sm' copyable={false} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </details>
  )
}
