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
import type { ColumnDef } from '@tanstack/react-table'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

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

import {
  getPushLogs,
  getSiteNames,
  kdKeys,
  PUSH_LOG_ACTIONS,
  PUSH_LOG_TRIGGERS,
  type PushLogRow,
  useIsAdmin,
} from './api'

/** KeyDispatch: push / sync log table (same DataTablePage as new-api logs). */
export function PushLogsTable() {
  const { t } = useTranslation()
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
    operation: f('operation'),
    trigger: f('trigger'),
    owner_id: f('owner_name'),
    start_timestamp: range.start ? Math.floor(range.start.getTime() / 1000) : '',
    end_timestamp: range.end ? Math.floor(range.end.getTime() / 1000) : '',
  }
  const q = useQuery({ queryKey: ['kd-push-logs', params], queryFn: () => getPushLogs(params), placeholderData: (p) => p })

  const columns = useMemo<ColumnDef<PushLogRow>[]>(() => [
    { accessorKey: 'created_at', header: t('Time'), size: 160, cell: ({ row }) => <span className='text-muted-foreground font-mono text-xs'>{formatTimestamp(row.original.created_at)}</span> },
    { accessorKey: 'channel_name', header: t('Channel'), size: 160, meta: { mobileTitle: true }, cell: ({ row }) => <button type='button' className='font-medium hover:underline' onClick={() => setDetail(row.original)}>{row.original.channel_name}</button> },
    ...(isAdmin ? [{ accessorKey: 'owner_name', header: t('Owner'), size: 140 } as ColumnDef<PushLogRow>] : []),
    { accessorKey: 'site_name', header: t('Site'), size: 110 },
    { accessorKey: 'operation', header: t('Operation'), size: 110, cell: ({ row }) => <StatusBadge label={t(PUSH_LOG_ACTIONS[row.original.operation] ?? row.original.operation)} autoColor={row.original.operation} size='sm' copyable={false} /> },
    { accessorKey: 'trigger', header: t('Trigger'), size: 90, cell: ({ row }) => <span className='text-xs'>{t(PUSH_LOG_TRIGGERS[row.original.trigger] ?? row.original.trigger)}</span> },
    { accessorKey: 'success', header: t('Result'), size: 80, meta: { mobileBadge: true }, cell: ({ row }) => (row.original.success ? <StatusBadge label={t('Success')} variant='success' copyable={false} /> : <StatusBadge label={t('Failed')} variant='danger' copyable={false} />) },
    { accessorKey: 'duration_ms', header: t('Duration'), size: 80, cell: ({ row }) => <span className='font-mono text-xs'>{row.original.duration_ms} ms</span> },
    { accessorKey: 'message', header: t('Message'), size: 260, cell: ({ row }) => <span className='text-muted-foreground truncate text-xs'>{row.original.message}</span> },
  ], [isAdmin, t])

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
        emptyTitle={t('No push logs')}
        emptyDescription={t('Adjust the filters or time range and try again')}
        skeletonKeyPrefix='push-logs-skeleton'
        applyHeaderSize
        toolbarProps={{
          searchPlaceholder: t('Filter by channel name...'),
          searchDebounceMs: 400,
          additionalSearch: <CompactDateTimeRangePicker start={range.start} end={range.end} onChange={(r) => { setRange(r); setPagination((p) => ({ ...p, pageIndex: 0 })) }} />,
          filters: [
            { columnId: 'site_name', title: t('Site'), options: (siteNames.data ?? []).map((s) => ({ label: s.name, value: String(s.id) })), singleSelect: true },
            ...(isAdmin ? [{ columnId: 'owner_name', title: t('Owner'), options: (owners.data?.data?.items ?? []).map((u) => ({ label: u.display_name || u.username, value: String(u.id) })), singleSelect: true }] : []),
            { columnId: 'operation', title: t('Operation'), options: Object.entries(PUSH_LOG_ACTIONS).map(([value, label]) => ({ label: t(label), value })), singleSelect: true },
            { columnId: 'trigger', title: t('Trigger'), options: Object.entries(PUSH_LOG_TRIGGERS).map(([value, label]) => ({ label: t(label), value })), singleSelect: true },
            { columnId: 'success', title: t('Result'), options: [{ label: t('Success'), value: 'success' }, { label: t('Failed'), value: 'failed' }], singleSelect: true },
          ],
        }}
      />
      <Dialog open={Boolean(detail)} onOpenChange={(v) => !v && setDetail(null)}>
        <DialogContent className='sm:max-w-2xl'>
          <DialogHeader>
            <DialogTitle>{t('Push log #{{id}}', { id: detail?.id })}</DialogTitle>
            <DialogDescription>{detail && `${formatTimestamp(detail.created_at)} · ${t(PUSH_LOG_ACTIONS[detail.operation] ?? detail.operation)} · ${t(PUSH_LOG_TRIGGERS[detail.trigger] ?? detail.trigger)}`}</DialogDescription>
          </DialogHeader>
          {detail && (
            <div className='flex flex-col gap-3 text-sm'>
              <div className='grid grid-cols-2 gap-3 sm:grid-cols-4'>
                <div><div className='text-muted-foreground text-xs'>{t('Channel')}</div><div className='mt-1 font-medium'>{detail.channel_name}</div></div>
                <div><div className='text-muted-foreground text-xs'>{t('Site')}</div><div className='mt-1'>{detail.site_name}</div></div>
                <div><div className='text-muted-foreground text-xs'>{t('Result')}</div><div className='mt-1'>{detail.success ? <StatusBadge label={t('Success')} variant='success' copyable={false} /> : <StatusBadge label={t('Failed')} variant='danger' copyable={false} />}</div></div>
                <div><div className='text-muted-foreground text-xs'>{t('Duration')}</div><div className='mt-1'>{detail.duration_ms} ms</div></div>
              </div>
              <div className='text-xs font-medium'>{t('Request (Key masked)')}</div>
              <pre className='bg-muted overflow-auto rounded-lg p-3 font-mono text-xs'>{detail.request_summary || '-'}</pre>
              <div className='text-xs font-medium'>{t('Response')}</div>
              <pre className='bg-muted overflow-auto rounded-lg p-3 font-mono text-xs'>{detail.response_summary || detail.message || '-'}</pre>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
