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
import type { ColumnDef } from '@tanstack/react-table'
import { Edit, Layers, ListFilter, PlugZap, Plus, Power, PowerOff, RefreshCw, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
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

import { typeLabel } from './lib'
import { ConnBadge, SyncBadge } from './shared'
import { SiteMutateDrawer } from './site-drawer'

function disabledRowClass(status: number, isMobile: boolean): string | undefined {
  if (status === 1) return undefined
  return isMobile ? DISABLED_ROW_MOBILE : DISABLED_ROW_DESKTOP
}

export function Sites() {
  const { t } = useTranslation()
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
      toast.success(t('{{name}} is reachable ({{latency}}ms, {{siteType}} {{version}}, {{auth}})', { name: s.name, latency: r.latency, siteType: s.type, version: r.version, auth: s.auth_type === 'password' ? t('Account login succeeded') : t('API Key is valid') }))
    } catch (e) {
      toast.error(t('{{name}} connection failed: {{message}}', { name: s.name, message: (e as Error).message }))
    } finally {
      setTesting((x) => ({ ...x, [s.id]: false }))
      refresh()
    }
  }
  const toggle = useMutation({
    mutationFn: (s: Site) => updateSite({ id: s.id, status: s.status === 1 ? 2 : 1 }),
    onSuccess: (s) => { toast.success(s.status === 1 ? t('Site enabled; channels pending push were re-evaluated and pushed') : t('Site disabled: pushing and syncing are paused, remote channels already pushed stay unchanged')); refresh() },
  })

  const columns = useMemo<ColumnDef<Site>[]>(() => [
    { accessorKey: 'id', header: 'ID', cell: ({ row }) => <TableId value={row.original.id} className='w-[50px]' />, size: 70 },
    {
      accessorKey: 'name', header: t('Site'), meta: { mobileTitle: true }, size: 180,
      cell: ({ row }) => (
        <div className='min-w-0'>
          <Link to='/sites/$siteId' params={{ siteId: String(row.original.id) }} className='font-medium hover:underline'>{row.original.name}</Link>
          <div className='text-muted-foreground truncate text-xs'>{row.original.remark || t('{{count}} remote channels', { count: row.original.remote_channel_count })}</div>
        </div>
      ),
    },
    { accessorKey: 'type', header: t('Site type'), size: 100, cell: ({ row }) => <StatusBadge label={row.original.type} variant='blue' type='badge' copyable={false} /> },
    {
      accessorKey: 'status', header: t('Status'), meta: { mobileBadge: true }, size: 90,
      cell: ({ row }) => row.original.status === 1 ? <StatusBadge label={t('Enabled')} variant='success' copyable={false} /> : <StatusBadge label={t('Disabled')} variant='danger' copyable={false} />,
      filterFn: (row, id, value: string[]) => !value?.length || value.includes(String(row.getValue(id))),
    },
    { accessorKey: 'base_url', header: 'Base URL', meta: { mobileHidden: true }, size: 220, cell: ({ row }) => <span className='text-muted-foreground font-mono text-xs'>{row.original.base_url}</span> },
    { id: 'credential', header: t('Access credentials'), meta: { mobileHidden: true }, size: 180, cell: ({ row }) => {
      const s = row.original
      const masked = s.auth_type === 'password' ? `${s.login_username} / ${s.password_masked}` : `${s.credential_masked} · UID ${s.credential_user_id}`
      return (
        <div className='flex flex-col gap-0.5'>
          <span className='text-muted-foreground text-[11px]'>{s.auth_type === 'password' ? t('Username and password') : t('API Key + user ID')}</span>
          <MaskedValueDisplay label={t('Access credentials (masked only)')} fullValue={masked} maskedValue={masked} copyTooltip={t('Copy')} copyAriaLabel={t('Copy masked value')} />
        </div>
      )
    } },
    {
      id: 'types', header: t('Accepted channel types'), size: 220, meta: { mobileHidden: true },
      cell: ({ row }) => (
        <BadgeListCell items={row.original.channel_types.map((ct) => <StatusBadge key={ct} label={typeLabel(ct, t)} autoColor={typeLabel(ct, t)} size='sm' copyable={false} />)} />
      ),
    },
    { accessorKey: 'template_count', header: t('Templates'), size: 70, cell: ({ row }) => <span className='tabular-nums'>{row.original.template_count}</span> },
    { id: 'conn', header: t('Connectivity'), size: 150, cell: ({ row }) => <ConnBadge site={row.original} testing={testing[row.original.id]} /> },
    {
      id: 'sync', header: t('Sync status'), size: 140,
      cell: ({ row }) => (
        <div className='flex flex-col'>
          <SyncBadge site={row.original} />
          <span className='text-muted-foreground text-[11px]'>{formatTimestamp(row.original.last_synced_at)}</span>
        </div>
      ),
    },
    {
      id: 'actions', header: t('Actions'), enableSorting: false, enableHiding: false, meta: { pinned: 'right' as const },
      cell: ({ row }) => {
        const s = row.original
        return (
          <div className='-ml-1.5 flex items-center gap-1'>
            <Tooltip>
              <TooltipTrigger render={<Button variant='ghost' size='icon-sm' aria-label={t('Edit')} onClick={() => setDrawer({ open: true, site: s })} />}>
                <Edit />
              </TooltipTrigger>
              <TooltipContent>{t('Edit')}</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger render={<Button variant='ghost' size='icon-sm' aria-label={t('Test connectivity')} onClick={() => runTest(s)} />}>
                <PlugZap />
              </TooltipTrigger>
              <TooltipContent>{t('Test connectivity')}</TooltipContent>
            </Tooltip>
            <DataTableRowActionMenu ariaLabel={t('More')} modal={false}>
              <DropdownMenuItem onClick={() => navigate({ to: '/sites/$siteId', params: { siteId: String(s.id) }, search: { tab: 'templates' } })}>
                {t('Templates')}<DropdownMenuShortcut><Layers size={16} /></DropdownMenuShortcut>
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => navigate({ to: '/sites/$siteId', params: { siteId: String(s.id) }, search: { tab: 'types' } })}>
                {t('Accepted channel types')}<DropdownMenuShortcut><ListFilter size={16} /></DropdownMenuShortcut>
              </DropdownMenuItem>
              <DropdownMenuItem onClick={async () => { try { await syncSite(s.id); toast.success(t('{{name}} sync completed', { name: s.name })) } catch (e) { toast.error((e as Error).message) } refresh() }}>
                {t('Sync now')}<DropdownMenuShortcut><RefreshCw size={16} /></DropdownMenuShortcut>
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => (s.status === 1 ? setToDisable(s) : toggle.mutate(s))}>
                {s.status === 1 ? t('Deactivate') : t('Enable')}
                <DropdownMenuShortcut>{s.status === 1 ? <PowerOff size={16} /> : <Power size={16} />}</DropdownMenuShortcut>
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant='destructive' onClick={() => setToDelete(s)}>
                {t('Delete')}<DropdownMenuShortcut><Trash2 size={16} /></DropdownMenuShortcut>
              </DropdownMenuItem>
            </DataTableRowActionMenu>
          </div>
        )
      },
    },
  // eslint-disable-next-line react-hooks/exhaustive-deps
  ], [testing, t])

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
        <SectionPageLayout.Title>{t('Site management')}</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button variant='outline' size='sm' onClick={() => (sitesQuery.data?.items ?? []).forEach((s) => runTest(s))}>
            <PlugZap />{t('Test all')}
          </Button>
          <Button size='sm' onClick={() => setDrawer({ open: true, site: null })}>
            <Plus />{t('Add site')}
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <DataTablePage
            table={table}
            columns={columns}
            isLoading={sitesQuery.isLoading}
            isFetching={sitesQuery.isFetching}
            emptyTitle={t('No sites yet')}
            emptyDescription={t('Add a new-api site as a push target for channels.')}
            skeletonKeyPrefix='sites-skeleton'
            applyHeaderSize
            toolbarProps={{
              searchPlaceholder: t('Filter by name or address…'),
              filters: [{ columnId: 'status', title: t('Status'), options: [{ label: t('Enabled'), value: '1' }, { label: t('Disabled'), value: '2' }], singleSelect: true }],
            }}
            getRowClassName={(row, { isMobile }) => disabledRowClass(row.original.status, isMobile)}
          />
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <SiteMutateDrawer open={drawer.open} onOpenChange={(v) => setDrawer({ open: v, site: v ? drawer.site : null })} site={drawer.site} />
      <ConfirmDialog
        open={Boolean(toDelete)}
        onOpenChange={(v) => !v && setToDelete(null)}
        destructive
        title={t('Delete site "{{name}}"?', { name: toDelete?.name ?? '' })}
        desc={t("The platform's templates and push records for this site will be deleted; channels already created on the remote site will not be deleted.")}
        confirmText={t('Delete')}
        handleConfirm={async () => { if (toDelete) { await deleteSite(toDelete.id); toast.success(t('Deleted.')); setToDelete(null); refresh(); qc.invalidateQueries({ queryKey: ['channels'] }) } }}
      />
      <ConfirmDialog
        open={Boolean(toDisable)}
        onOpenChange={(v) => !v && setToDisable(null)}
        destructive
        title={t('Disable site "{{name}}"?', { name: toDisable?.name ?? '' })}
        desc={t('Disabling only pauses pushing and scheduled syncing for this site; remote channels already pushed stay unchanged and are not deleted. Channels pending push are pushed after re-enabling.')}
        confirmText={t('Deactivate')}
        handleConfirm={() => { if (toDisable) { toggle.mutate(toDisable); setToDisable(null) } }}
      />
    </>
  )
}
