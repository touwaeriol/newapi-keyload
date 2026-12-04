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
import { AlertCircle, Ban, CheckCircle2, Clock, Loader2, MinusCircle, RefreshCw, Trash2, Undo2 } from 'lucide-react'
import { useState } from 'react'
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
  getAllTemplates,
  getKdMeta,
  getSites,
  kdKeys,
  useIsAdmin,
  PUSH_STATUS_META,
  type PushRecord,
  pushChannel,
  removePush,
  SITE_TYPE_CAN_DELETE,
} from './api'
import { KdDeleteChannelDialog } from './delete-dialog'

export function useKdMeta() {
  return useQuery({ queryKey: kdKeys.meta, queryFn: getKdMeta, staleTime: 0 })
}
export function useSites() {
  return useQuery({ queryKey: kdKeys.sites, queryFn: () => getSites() })
}
export function useTemplates() {
  return useQuery({ queryKey: kdKeys.templates, queryFn: getAllTemplates })
}

const ICONS = { pushed: CheckCircle2, pending: Clock, pushing: Loader2, failed: AlertCircle, skipped: MinusCircle }

export function PushBadge(props: { status: PushRecord['status']; label?: string; className?: string }) {
  const meta = PUSH_STATUS_META[props.status]
  return (
    <StatusBadge
      label={props.label ?? meta.label}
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
  const meta = useKdMeta()
  const [open, setOpen] = useState(false)
  const m = meta.data?.[props.channelId]
  if (!m) return <span className='text-muted-foreground text-xs'>-</span>
  return (
    <>
      <button type='button' className='flex max-w-72 flex-col items-start gap-1 text-left' onClick={() => setOpen(true)}>
        {m.deleting && (
          <StatusBadge label={m.deleting.state === 'deleting' ? '删除中' : '删除部分失败'} variant='danger' icon={Trash2} type='badge' size='sm' copyable={false} />
        )}
        <span className='flex flex-wrap gap-1'>
          {m.pushes.length === 0 && <span className='text-muted-foreground text-xs'>没有站点接收该类型</span>}
          {m.pushes.map((p) => (
            <span key={p.site_id} title={p.remote_status === 'disabled_by_site' ? p.remote_status_reason : p.reason || PUSH_STATUS_META[p.status].label}>
              <PushBadge
                status={p.remote_id && p.remote_status === 'disabled_by_site' ? 'failed' : p.status}
                label={`${p.site_name ?? `#${p.site_id}`}${!p.remote_id ? '' : p.remote_status === 'disabled_by_site' ? ' · 被站点禁用' : p.remote_status === 'archived' ? ' · 远程已禁用归档' : ''}${p.pending_sync ? ' · 待同步' : ''}`}
                className='cursor-pointer'
              />
            </span>
          ))}
        </span>
        {m.last_synced_at && <span className='text-muted-foreground text-[11px]'>最近同步 {formatTimestamp(m.last_synced_at).slice(5, 16)}</span>}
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
      if (r && r.status !== 'pushed') toast.error(`未推送：${r.reason}`)
      else toast.success('推送完成')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
      refresh()
    }
  }

  const [deleteOpen, setDeleteOpen] = useState(false)
  const blocked = (p: PushRecord) => p.reason.startsWith('不符合站点规则') || p.reason.startsWith('站点已停用')
  const retryable = m?.deleting ? [] : (m?.pushes ?? []).filter((p) => p.status !== 'pushed' && !p.withdrawn && !blocked(p))

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-xl')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>
            {props.channelName}
            <span className='text-muted-foreground ml-2 text-sm font-normal'>#{props.channelId} · {typeLabel}</span>
          </SheetTitle>
          <SheetDescription>平台按渠道类型自动推送到接收该类型的站点；这里查看每个站点的结果，失败可以重试</SheetDescription>
        </SheetHeader>
        <div className={sideDrawerFormClassName()}>
          <SideDrawerSection>
            <SideDrawerSectionHeader
              title='站点推送状态'
              description={`所属用户：${m?.owner_name ?? '-'} · Key：${m?.key_masked ?? '-'} · Base URL：${m?.base_url || '（空）'} · 最近同步：${m?.last_synced_at ? formatTimestamp(m.last_synced_at) : '-'}`}
              icon={<RefreshCw className='h-4 w-4' />}
              iconTone='info'
            />
            {m?.deleting && (
              <div className='border-destructive/40 bg-destructive/5 flex flex-col gap-2 rounded-lg border p-3 text-sm' data-testid='kd-deleting-banner'>
                <div className='text-destructive flex items-center gap-1.5 font-medium'>
                  <Trash2 className='size-4' />
                  {m.deleting.state === 'deleting' ? '删除中' : '删除部分失败'}：本地渠道已保留
                </div>
                <div className='text-muted-foreground text-xs'>{m.deleting.reason}</div>
                <div>
                  <Button size='xs' variant='outline' onClick={() => setDeleteOpen(true)}><RefreshCw />重试删除</Button>
                </div>
              </div>
            )}
            {retryable.length > 0 && (
              <div className='flex flex-wrap gap-2'>
                <Button size='sm' variant='outline' disabled={busy !== null} onClick={() => run()}>
                  {busy === 'all' ? <Loader2 className='animate-spin' /> : <RefreshCw />}
                  重试全部失败 / 待推送（{retryable.length}）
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
                      <span>套用模板：{p.template_name ?? '无（使用渠道自身字段）'}</span>
                      <span>远程渠道 ID：{p.remote_id ? `#${p.remote_id}` : '-'}</span>
                      <span>最近推送：{p.pushed_at ? formatTimestamp(p.pushed_at) : '-'}</span>
                      <span>最近同步：{p.last_synced_at ? formatTimestamp(p.last_synced_at) : '-'}</span>
                      {p.remote_id != null && <span>远程状态：{p.remote_status === 'disabled_by_site' ? '被站点禁用' : p.remote_status === 'archived' ? '远程已禁用归档' : '启用'}</span>}
                      {p.remote_id != null && <span>已用额度（回拉）：{(p.remote_used_quota ?? 0).toLocaleString()}（${((p.remote_used_quota ?? 0) / 500000).toFixed(2)}）</span>}
                    </div>
                    {p.remote_id != null && p.remote_status === 'disabled_by_site' && (
                      <div className='bg-warning/10 text-warning mt-2 flex items-start gap-1.5 rounded-md px-2.5 py-2 text-xs'>
                        <Ban className='mt-0.5 size-3.5 shrink-0' />
                        {p.remote_status_reason ?? '站点自动禁用了这个渠道'}（定时同步发现）
                      </div>
                    )}
                    {p.pending_sync && (
                      <div className='bg-warning/10 text-warning mt-2 flex items-start gap-1.5 rounded-md px-2.5 py-2 text-xs' data-testid='kd-pending-sync'>
                        <RefreshCw className='mt-0.5 size-3.5 shrink-0' />
                        待同步：站点停用期间渠道有修改，远程仍是旧配置；站点启用后自动同步
                      </div>
                    )}
                    {p.reason && (
                      <div className={cn('mt-2 flex items-start gap-1.5 rounded-md px-2.5 py-2 text-xs', p.status === 'failed' ? 'bg-destructive/10 text-destructive' : 'bg-muted text-muted-foreground')}>
                        <AlertCircle className='mt-0.5 size-3.5 shrink-0' />
                        <span className='font-mono break-all'>{p.withdrawn && !isAdmin ? '已被管理员撤回' : p.reason}</span>
                      </div>
                    )}
                    {p.fields && p.fields.length > 0 && <MergedFields fields={p.fields} />}
                    {(canRetry || (isAdmin && !m?.deleting)) && (
                      <div className='mt-2 flex gap-1.5'>
                        {canRetry && (
                          <Button size='xs' variant='outline' disabled={busy !== null} onClick={() => run(p.site_id)}>
                            <RefreshCw />
                            {p.withdrawn ? '重新推送' : p.status === 'pushed' ? '重新推送' : p.status === 'pending' ? '立即推送' : '重试'}
                          </Button>
                        )}
                        {isAdmin && !m?.deleting && p.status === 'pushed' && (
                          <Button
                            size='xs'
                            variant='ghost'
                            onClick={async () => {
                              try {
                                await removePush(props.channelId, p.site_id)
                                toast.success(SITE_TYPE_CAN_DELETE[p.site_type ?? 'new-api'] === false ? '已从站点撤回（远程渠道已禁用归档）' : '已从站点撤回（远程渠道已删除）')
                              } catch (e) {
                                toast.error((e as Error).message)
                              }
                              refresh()
                            }}
                          >
                            <Undo2 />
                            从站点撤回
                          </Button>
                        )}
                      </div>
                    )}
                  </div>
                )
              })}
              {m && m.pushes.length === 0 && <p className='text-muted-foreground text-sm'>目前没有站点接收 {typeLabel} 类型，渠道只保存在平台。管理员给站点勾选该类型后会自动推送。</p>}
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

/** Final fields sent to the site; supplier values win, the template only fills empty ones. */
function MergedFields(props: { fields: MergedField[] }) {
  return (
    <details className='mt-2 text-xs' data-testid='kd-merged-fields'>
      <summary className='text-muted-foreground cursor-pointer select-none'>推送字段（供应商填了就以供应商为准，包括 0 和分组 default；模板只补真正为空的字段）</summary>
      <table className='mt-1.5 w-full'>
        <tbody>
          {props.fields.map((f) => (
            <tr key={f.key} className='border-border/50 border-t'>
              <td className='text-muted-foreground w-20 py-1 pr-2 align-top'>{f.label}</td>
              <td className='py-1 pr-2 font-mono break-all'>{f.value || '-'}</td>
              <td className='w-16 py-1 text-right align-top'>
                <StatusBadge label={f.source === 'supplier' ? '供应商' : f.source === 'template' ? '模板' : '未设置'} variant={f.source === 'supplier' ? 'blue' : f.source === 'template' ? 'purple' : 'neutral'} type='badge' size='sm' copyable={false} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </details>
  )
}
