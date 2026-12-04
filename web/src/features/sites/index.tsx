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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { type ColumnDef } from '@tanstack/react-table'
import { Edit, Layers, ListFilter, PlugZap, Plus, Power, PowerOff, RefreshCw, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTablePage, DISABLED_ROW_DESKTOP, DISABLED_ROW_MOBILE, useDataTable } from '@/components/data-table'
import { BadgeListCell } from '@/components/data-table/core/badge-list-cell'
import { DataTableRowActionMenu } from '@/components/data-table/core/row-action-menu'
import { SectionPageLayout } from '@/components/layout'
import { MaskedValueDisplay } from '@/components/masked-value-display'
import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { Button } from '@/components/ui/button'
import { DropdownMenuItem, DropdownMenuSeparator, DropdownMenuShortcut } from '@/components/ui/dropdown-menu'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { deleteSite, getSites, type Site, syncSite, testSite, updateSite } from '@/features/kd/api'
import { formatTimestamp } from '@/lib/format'

import { ConnBadge, SyncBadge, typeLabel } from './shared'
import { SiteMutateDrawer } from './site-drawer'

export function Sites() {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [drawer, setDrawer] = useState<{ open: boolean; site?: Site | null }>({ open: false })
  const [toDelete, setToDelete] = useState<Site | null>(null)
  const [toDisable, setToDisable] = useState<Site | null>(null)
  const [testing, setTesting] = useState<Record<number, boolean>>({})
  const [globalFilter, setGlobalFilter] = useState('')
  const [columnFilters, setColumnFilters] = useState<{ id: string; value: unknown }[]>([])
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const sitesQuery = useQuery({ queryKey: ['kd-sites'], queryFn: () => getSites() })
  const refresh = () => qc.invalidateQueries({ queryKey: ['kd-sites'] })

  const runTest = async (s: Site) => {
    setTesting((x) => ({ ...x, [s.id]: true }))
    try {
      const r = await testSite(s.id)
      toast.success(`${s.name} 连通正常（${r.latency}ms，${s.site_type} ${r.version}，${s.auth_type === 'password' ? '账号登录成功' : 'API Key 有效'}）`)
    } catch (e) {
      toast.error(`${s.name} 连接失败：${(e as Error).message}`)
    } finally {
      setTesting((x) => ({ ...x, [s.id]: false }))
      refresh()
    }
  }
  const toggle = useMutation({
    mutationFn: (s: Site) => updateSite({ id: s.id, status: s.status === 1 ? 2 : 1 }),
    onSuccess: (s) => { toast.success(s.status === 1 ? '站点已启用，已重新评估并补推待推送的渠道' : '站点已停用：暂停推送和同步，已推送的远程渠道保持不变'); refresh() },
  })

  const columns = useMemo<ColumnDef<Site>[]>(() => [
    { accessorKey: 'id', header: 'ID', cell: ({ row }) => <TableId value={row.original.id} className='w-[50px]' />, size: 70 },
    {
      accessorKey: 'name', header: '站点', meta: { mobileTitle: true }, size: 180,
      cell: ({ row }) => (
        <div className='min-w-0'>
          <Link to='/sites/$siteId' params={{ siteId: String(row.original.id) }} className='font-medium hover:underline'>{row.original.name}</Link>
          <div className='text-muted-foreground truncate text-xs'>{row.original.remark || `远程渠道 ${row.original.remote_channel_count} 个`}</div>
        </div>
      ),
    },
    { accessorKey: 'site_type', header: '站点类型', size: 100, cell: ({ row }) => <StatusBadge label={row.original.site_type} variant='blue' type='badge' copyable={false} /> },
    {
      accessorKey: 'status', header: '状态', meta: { mobileBadge: true }, size: 90,
      cell: ({ row }) => row.original.status === 1 ? <StatusBadge label='已启用' variant='success' copyable={false} /> : <StatusBadge label='已禁用' variant='danger' copyable={false} />,
      filterFn: (row, id, value: string[]) => !value?.length || value.includes(String(row.getValue(id))),
    },
    { accessorKey: 'base_url', header: 'Base URL', meta: { mobileHidden: true }, size: 220, cell: ({ row }) => <span className='text-muted-foreground font-mono text-xs'>{row.original.base_url}</span> },
    { id: 'credential', header: '访问凭据', meta: { mobileHidden: true }, size: 180, cell: ({ row }) => {
      const s = row.original
      const masked = s.auth_type === 'password' ? `${s.login_username} / ${s.password_masked}` : `${s.credential_masked} · UID ${s.credential_user_id}`
      return (
        <div className='flex flex-col gap-0.5'>
          <span className='text-muted-foreground text-[11px]'>{s.auth_type === 'password' ? '账号密码' : 'API Key + 用户 ID'}</span>
          <MaskedValueDisplay label='访问凭据（仅显示掩码）' fullValue={masked} maskedValue={masked} copyTooltip='复制' copyAriaLabel='复制掩码' />
        </div>
      )
    } },
    {
      id: 'types', header: '可接收渠道类型', size: 220, meta: { mobileHidden: true },
      cell: ({ row }) => (
        <BadgeListCell items={row.original.channel_types.map((t) => <StatusBadge key={t} label={typeLabel(t)} autoColor={typeLabel(t)} size='sm' copyable={false} />)} />
      ),
    },
    { accessorKey: 'template_count', header: '模板', size: 70, cell: ({ row }) => <span className='tabular-nums'>{row.original.template_count}</span> },
    { id: 'conn', header: '连通性', size: 150, cell: ({ row }) => <ConnBadge site={row.original} testing={testing[row.original.id]} /> },
    {
      id: 'sync', header: '同步状态', size: 140,
      cell: ({ row }) => (
        <div className='flex flex-col'>
          <SyncBadge site={row.original} />
          <span className='text-muted-foreground text-[11px]'>{formatTimestamp(row.original.last_sync_at)}</span>
        </div>
      ),
    },
    {
      id: 'actions', header: '操作', enableSorting: false, enableHiding: false, meta: { pinned: 'right' as const },
      cell: ({ row }) => {
        const s = row.original
        return (
          <div className='-ml-1.5 flex items-center gap-1'>
            <Tooltip>
              <TooltipTrigger render={<Button variant='ghost' size='icon-sm' aria-label='编辑' onClick={() => setDrawer({ open: true, site: s })} />}>
                <Edit />
              </TooltipTrigger>
              <TooltipContent>编辑</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger render={<Button variant='ghost' size='icon-sm' aria-label='测试连通性' onClick={() => runTest(s)} />}>
                <PlugZap />
              </TooltipTrigger>
              <TooltipContent>测试连通性</TooltipContent>
            </Tooltip>
            <DataTableRowActionMenu ariaLabel='更多' modal={false}>
              <DropdownMenuItem onClick={() => navigate({ to: '/sites/$siteId', params: { siteId: String(s.id) }, search: { tab: 'templates' } })}>
                模板<DropdownMenuShortcut><Layers size={16} /></DropdownMenuShortcut>
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => navigate({ to: '/sites/$siteId', params: { siteId: String(s.id) }, search: { tab: 'types' } })}>
                可接收渠道类型<DropdownMenuShortcut><ListFilter size={16} /></DropdownMenuShortcut>
              </DropdownMenuItem>
              <DropdownMenuItem onClick={async () => { try { await syncSite(s.id); toast.success(`${s.name} 同步完成`) } catch (e) { toast.error((e as Error).message) } refresh() }}>
                立即同步<DropdownMenuShortcut><RefreshCw size={16} /></DropdownMenuShortcut>
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => (s.status === 1 ? setToDisable(s) : toggle.mutate(s))}>
                {s.status === 1 ? '停用' : '启用'}
                <DropdownMenuShortcut>{s.status === 1 ? <PowerOff size={16} /> : <Power size={16} />}</DropdownMenuShortcut>
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant='destructive' onClick={() => setToDelete(s)}>
                删除<DropdownMenuShortcut><Trash2 size={16} /></DropdownMenuShortcut>
              </DropdownMenuItem>
            </DataTableRowActionMenu>
          </div>
        )
      },
    },
  // eslint-disable-next-line react-hooks/exhaustive-deps
  ], [testing])

  const { table } = useDataTable({
    data: sitesQuery.data?.items ?? [],
    columns,
    columnFilters,
    onColumnFiltersChange: (u) => setColumnFilters(typeof u === 'function' ? u(columnFilters) : u),
    globalFilter,
    onGlobalFilterChange: (u) => setGlobalFilter(typeof u === 'function' ? u(globalFilter) : u),
    pagination,
    onPaginationChange: (u) => setPagination(typeof u === 'function' ? u(pagination) : u),
    globalFilterFn: (row, _c, v) => [row.original.name, row.original.base_url].some((x) => x.toLowerCase().includes(String(v).toLowerCase())),
  })

  return (
    <>
      <SectionPageLayout fixedContent>
        <SectionPageLayout.Title>站点管理</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button variant='outline' size='sm' onClick={() => (sitesQuery.data?.items ?? []).forEach((s) => runTest(s))}>
            <PlugZap />全部测试
          </Button>
          <Button size='sm' onClick={() => setDrawer({ open: true, site: null })}>
            <Plus />新增站点
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <DataTablePage
            table={table}
            columns={columns}
            isLoading={sitesQuery.isLoading}
            isFetching={sitesQuery.isFetching}
            emptyTitle='还没有站点'
            emptyDescription='新增一个 new-api 站点，作为渠道的推送目标。'
            skeletonKeyPrefix='sites-skeleton'
            applyHeaderSize
            toolbarProps={{
              searchPlaceholder: '按名称或地址筛选…',
              filters: [{ columnId: 'status', title: '状态', options: [{ label: '已启用', value: '1' }, { label: '已禁用', value: '2' }], singleSelect: true }],
            }}
            getRowClassName={(row, { isMobile }) => (row.original.status === 1 ? undefined : isMobile ? DISABLED_ROW_MOBILE : DISABLED_ROW_DESKTOP)}
          />
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <SiteMutateDrawer open={drawer.open} onOpenChange={(v) => setDrawer({ open: v, site: v ? drawer.site : null })} site={drawer.site} />
      <ConfirmDialog
        open={Boolean(toDelete)}
        onOpenChange={(v) => !v && setToDelete(null)}
        destructive
        title={`删除站点「${toDelete?.name ?? ''}」？`}
        desc='平台中该站点的模板和推送记录会被删除；远程站点上已创建的渠道不会被删除。'
        confirmText='删除'
        handleConfirm={async () => { if (toDelete) { await deleteSite(toDelete.id); toast.success('已删除'); setToDelete(null); refresh(); qc.invalidateQueries({ queryKey: ['channels'] }) } }}
      />
      <ConfirmDialog
        open={Boolean(toDisable)}
        onOpenChange={(v) => !v && setToDisable(null)}
        destructive
        title={`停用站点「${toDisable?.name ?? ''}」？`}
        desc='停用只是暂停向该站点推送和定时同步；已推送的远程渠道保持不变，不会删除。重新启用后会补推待推送的渠道。'
        confirmText='停用'
        handleConfirm={() => { if (toDisable) { toggle.mutate(toDisable); setToDisable(null) } }}
      />
    </>
  )
}
