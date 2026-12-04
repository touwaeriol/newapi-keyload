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
import { useQuery } from '@tanstack/react-query'
import { type ColumnDef } from '@tanstack/react-table'
import { useMemo, useState } from 'react'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { CompactDateTimeRangePicker } from '@/features/usage-logs/components/compact-date-time-range-picker'
import { formatTimestamp } from '@/lib/format'
import { getUsers } from '@/features/users/api'

import { getPushLogs, getSiteNames, kdKeys, type PushLogRow, useIsAdmin } from './api'

/** Every remote call the platform makes on a site. */
const ACTIONS = ['创建渠道', '更新渠道', '删除渠道']
/** 自动 = channel / site change; 手动重试 = retry button; 管理员撤回 = admin withdrew it; 用户删除 = channel deleted (site by site) */
const TRIGGERS = ['自动', '手动重试', '管理员撤回', '用户删除']

function requestExample(l: PushLogRow) {
  const remote = /#(\d+)/.exec(l.message)?.[1] ?? '3321'
  if (l.action === '删除渠道') return `DELETE /api/channel/${remote}`
  const body = `{
  "name": "${l.channel_name}",
  "key": "sk-****",
  "group": "default,vip",
  "models": "claude-opus-4-1,claude-sonnet-4-5",
  "priority": 10, "weight": 100,
  "tag": "claude-pool", "auto_ban": 1
}`
  return l.action === '更新渠道' ? `PUT /api/channel/\n${body.replace('{', `{\n  "id": ${remote},`)}` : `POST /api/channel/\n{ "mode": "single", "channel": ${body.replace(/\n/g, '\n  ')} }`
}

/** KeyDispatch: push / sync log table (same DataTablePage as new-api logs). */
export function PushLogsTable() {
  const isAdmin = useIsAdmin()
  const siteNames = useQuery({ queryKey: kdKeys.siteNames, queryFn: getSiteNames })
  const owners = useQuery({ queryKey: ['kd-owner-options'], queryFn: () => getUsers({ p: 1, page_size: 100 }), enabled: isAdmin })
  const [globalFilter, setGlobalFilter] = useState('')
  const [columnFilters, setColumnFilters] = useState<{ id: string; value: unknown }[]>([])
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [range, setRange] = useState<{ start?: Date; end?: Date }>({ start: new Date(Date.now() - 7 * 86400000), end: undefined })
  const [detail, setDetail] = useState<PushLogRow | null>(null)
  const f = (id: string) => ((columnFilters.find((x) => x.id === id)?.value as string[] | undefined) ?? [])[0] ?? ''
  const params = {
    p: pagination.pageIndex + 1,
    page_size: pagination.pageSize,
    keyword: globalFilter,
    site_id: f('site_name'),
    result: f('success'),
    action: f('action'),
    trigger: f('trigger'),
    supplier_id: f('supplier_name'),
    start_timestamp: range.start ? Math.floor(range.start.getTime() / 1000) : '',
    end_timestamp: range.end ? Math.floor(range.end.getTime() / 1000) : '',
  }
  const q = useQuery({ queryKey: ['kd-push-logs', params], queryFn: () => getPushLogs(params), placeholderData: (p) => p })

  const columns = useMemo<ColumnDef<PushLogRow>[]>(() => [
    { accessorKey: 'created_at', header: '时间', size: 160, cell: ({ row }) => <span className='text-muted-foreground font-mono text-xs'>{formatTimestamp(row.original.created_at)}</span> },
    { accessorKey: 'channel_name', header: '渠道', size: 160, meta: { mobileTitle: true }, cell: ({ row }) => <button type='button' className='font-medium hover:underline' onClick={() => setDetail(row.original)}>{row.original.channel_name}</button> },
    ...(isAdmin ? [{ accessorKey: 'supplier_name', header: '所属用户', size: 140 } as ColumnDef<PushLogRow>] : []),
    { accessorKey: 'site_name', header: '站点', size: 110 },
    { accessorKey: 'action', header: '操作', size: 110, cell: ({ row }) => <StatusBadge label={row.original.action} autoColor={row.original.action} size='sm' copyable={false} /> },
    { accessorKey: 'trigger', header: '触发方式', size: 90, cell: ({ row }) => <span className='text-xs'>{row.original.trigger}</span> },
    { accessorKey: 'success', header: '结果', size: 80, meta: { mobileBadge: true }, cell: ({ row }) => (row.original.success ? <StatusBadge label='成功' variant='success' copyable={false} /> : <StatusBadge label='失败' variant='danger' copyable={false} />) },
    { accessorKey: 'use_time', header: '耗时', size: 80, cell: ({ row }) => <span className='font-mono text-xs'>{row.original.use_time} ms</span> },
    { accessorKey: 'message', header: '信息', size: 260, cell: ({ row }) => <span className='text-muted-foreground truncate text-xs'>{row.original.message}</span> },
  ], [isAdmin])

  const { table } = useDataTable({
    data: q.data?.items ?? [],
    columns,
    columnFilters,
    onColumnFiltersChange: (u) => { setColumnFilters(typeof u === 'function' ? u(columnFilters) : u); setPagination((p) => ({ ...p, pageIndex: 0 })) },
    globalFilter,
    onGlobalFilterChange: (u) => { setGlobalFilter(typeof u === 'function' ? u(globalFilter) : u); setPagination((p) => ({ ...p, pageIndex: 0 })) },
    pagination,
    onPaginationChange: (u) => setPagination(typeof u === 'function' ? u(pagination) : u),
    manualPagination: true,
    manualFiltering: true,
    totalCount: q.data?.total ?? 0,
  })

  return (
    <>
      <DataTablePage
        table={table}
        columns={columns}
        isLoading={q.isLoading}
        isFetching={q.isFetching}
        emptyTitle='没有推送日志'
        emptyDescription='调整筛选条件或时间范围再试'
        skeletonKeyPrefix='push-logs-skeleton'
        applyHeaderSize
        toolbarProps={{
          searchPlaceholder: '按渠道名称筛选…',
          searchDebounceMs: 400,
          additionalSearch: <CompactDateTimeRangePicker start={range.start} end={range.end} onChange={(r) => { setRange(r); setPagination((p) => ({ ...p, pageIndex: 0 })) }} />,
          filters: [
            { columnId: 'site_name', title: '站点', options: (siteNames.data ?? []).map((s) => ({ label: s.name, value: String(s.id) })), singleSelect: true },
            ...(isAdmin ? [{ columnId: 'supplier_name', title: '所属用户', options: (owners.data?.data?.items ?? []).map((u) => ({ label: u.display_name || u.username, value: String(u.id) })), singleSelect: true }] : []),
            { columnId: 'action', title: '操作', options: ACTIONS.map((a) => ({ label: a, value: a })), singleSelect: true },
            { columnId: 'trigger', title: '触发方式', options: TRIGGERS.map((a) => ({ label: a, value: a })), singleSelect: true },
            { columnId: 'success', title: '结果', options: [{ label: '成功', value: 'success' }, { label: '失败', value: 'failed' }], singleSelect: true },
          ],
        }}
      />
      <Dialog open={Boolean(detail)} onOpenChange={(v) => !v && setDetail(null)}>
        <DialogContent className='sm:max-w-2xl'>
          <DialogHeader>
            <DialogTitle>推送日志 #{detail?.id}</DialogTitle>
            <DialogDescription>{detail && `${formatTimestamp(detail.created_at)} · ${detail.action} · ${detail.trigger}`}</DialogDescription>
          </DialogHeader>
          {detail && (
            <div className='flex flex-col gap-3 text-sm'>
              <div className='grid grid-cols-2 gap-3 sm:grid-cols-4'>
                <div><div className='text-muted-foreground text-xs'>渠道</div><div className='mt-1 font-medium'>{detail.channel_name}</div></div>
                <div><div className='text-muted-foreground text-xs'>站点</div><div className='mt-1'>{detail.site_name}</div></div>
                <div><div className='text-muted-foreground text-xs'>结果</div><div className='mt-1'>{detail.success ? <StatusBadge label='成功' variant='success' copyable={false} /> : <StatusBadge label='失败' variant='danger' copyable={false} />}</div></div>
                <div><div className='text-muted-foreground text-xs'>耗时</div><div className='mt-1'>{detail.use_time} ms</div></div>
              </div>
              <div className='text-xs font-medium'>请求（Key 已脱敏）</div>
              <pre className='bg-muted overflow-auto rounded-lg p-3 font-mono text-xs'>{requestExample(detail)}</pre>
              <div className='text-xs font-medium'>响应</div>
              <pre className='bg-muted overflow-auto rounded-lg p-3 font-mono text-xs'>{detail.success ? '{ "success": true, "message": "", "data": { "id": 3321 } }' : `{ "success": false, "message": "${detail.message}" }`}</pre>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
