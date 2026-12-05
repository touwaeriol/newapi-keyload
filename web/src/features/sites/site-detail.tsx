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
import { getRouteApi, Link } from '@tanstack/react-router'
import type { TFunction } from 'i18next'
import { CheckCircle2, Edit, FlaskConical, Info, PlugZap, Plus, RefreshCw, Search, XCircle } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StaticDataTable, type StaticDataTableColumn } from '@/components/data-table'
import { BadgeListCell } from '@/components/data-table/core/badge-list-cell'
import { MultiSelect } from '@/components/multi-select'
import { SectionPageLayout } from '@/components/layout'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Breadcrumb, BreadcrumbItem, BreadcrumbLink, BreadcrumbList, BreadcrumbPage, BreadcrumbSeparator } from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getGroups } from '@/features/channels/api'
import { ChannelsProvider } from '@/features/channels/components/channels-provider'
import { ChannelMutateDrawer } from '@/features/channels/components/drawers/channel-mutate-drawer'
import { CHANNEL_TYPE_OPTIONS } from '@/features/channels/constants'
import { getSite, getSyncLogs, SITE_TYPE_CAN_DELETE, saveTemplate, type Site, type SiteTemplate, SYNC_TRIGGERS, syncSite, testSite, updateSite } from '@/features/kd/api'
import { PushBadge, PushDetailSheet } from '@/features/kd/push-status'
import { BASE_URL_RULE_EXAMPLES, type BaseUrlRuleIssue, checkBaseUrlRule, DEFAULT_BASE_URL_RULE, validateBaseUrlRule } from '@/features/kd/base-url-rule'
import { type KdTemplateMode, templateExtras } from '@/features/kd/lib/template'
import { getChannelTypeIcon } from '@/features/channels/lib/channel-utils'
import { formatTimestamp } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { POPULAR_TYPES, typeLabel } from './lib'
import { ChannelTypeTag, ConnBadge, SyncBadge } from './shared'
import { SiteMutateDrawer } from './site-drawer'

const route = getRouteApi('/_authenticated/sites/$siteId')
type TabKey = 'templates' | 'types' | 'channels' | 'sync'

function syncScheduleLabel(site: Site, t: TFunction): string {
  if (site.status !== 1) return t('Site disabled, sync paused')
  if (!site.sync_interval) return t('Off')
  return t('Every {{minutes}} minutes · next {{time}}', { minutes: site.sync_interval, time: formatTimestamp(site.next_sync_at).slice(11, 16) })
}

function syncScheduleShort(site: Site, t: TFunction): string {
  if (site.status !== 1) return t('paused (site disabled)')
  if (!site.sync_interval) return t('Off')
  return t('every {{minutes}} minutes', { minutes: site.sync_interval })
}

function ruleTestLabel(r: { ok: boolean; error?: BaseUrlRuleIssue }, t: TFunction): string {
  if (r.error) return t('Rule is invalid')
  return r.ok ? t('Matches, will push') : t('Does not match, skipped')
}

/** Hint under a Base URL rule input: syntax error, or what the empty / default rule means. */
function RuleHint(props: { issue: BaseUrlRuleIssue | null | undefined; empty: boolean; isDefault: boolean }) {
  const { t } = useTranslation()
  if (props.issue) return <span className='text-destructive text-xs'>{t(props.issue.key, props.issue.params)}</span>
  if (props.empty) return <span className='text-muted-foreground text-xs'>{t('Empty means the default rule base_url == null (the API address must be empty)')}</span>
  if (props.isDefault) return <span className='text-muted-foreground text-xs'>{t('Default: the API address must be empty')}</span>
  return null
}

export function SiteDetail() {
  const { t } = useTranslation()
  const params = route.useParams()
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const siteId = Number(params.siteId)
  const qc = useQueryClient()
  const siteQuery = useQuery({ queryKey: ['kd-sites', siteId], queryFn: () => getSite(siteId), retry: false })
  const [editOpen, setEditOpen] = useState(false)
  const tab: TabKey = (search.tab as TabKey) || 'templates'
  const site = siteQuery.data
  const refresh = () => qc.invalidateQueries({ queryKey: ['kd-sites'] })

  if (siteQuery.isError) {
    return (
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Site not found')}</SectionPageLayout.Title>
        <SectionPageLayout.Content>
          <Link to='/sites' className='text-primary text-sm hover:underline'>{t('Back to site management')}</Link>
        </SectionPageLayout.Content>
      </SectionPageLayout>
    )
  }

  return (
    <ChannelsProvider>
      <SectionPageLayout>
        <SectionPageLayout.Breadcrumb>
          <Breadcrumb>
            <BreadcrumbList>
              <BreadcrumbItem>
                <BreadcrumbLink render={<Link to='/sites' />}>{t('Site management')}</BreadcrumbLink>
              </BreadcrumbItem>
              <BreadcrumbSeparator />
              <BreadcrumbItem>
                <BreadcrumbPage>{site?.name ?? '…'}</BreadcrumbPage>
              </BreadcrumbItem>
            </BreadcrumbList>
          </Breadcrumb>
        </SectionPageLayout.Breadcrumb>
        <SectionPageLayout.Title>
          <span className='flex items-center gap-2'>
            {site?.name}
            {site && <StatusBadge label={site.type} variant='blue' type='badge' copyable={false} />}
            {site && site.status !== 1 && <StatusBadge label={t('Deactivated')} variant='neutral' type='badge' copyable={false} />}
          </span>
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button variant='outline' size='sm' onClick={async () => { try { const r = await testSite(siteId); toast.success(t('Reachable ({{latency}}ms)', { latency: r.latency })) } catch (e) { toast.error((e as Error).message) } refresh() }}>
            <PlugZap />{t('Test connectivity')}
          </Button>
          <Button variant='outline' size='sm' onClick={async () => { try { await syncSite(siteId); toast.success(t('Sync completed: channel status and usage pulled')) } catch (e) { toast.error((e as Error).message) } refresh() }}>
            <RefreshCw />{t('Sync now')}
          </Button>
          <Button size='sm' onClick={() => setEditOpen(true)}>
            <Edit />{t('Edit site')}
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          {site && (
            <div className='flex flex-col gap-4'>
              <Card size='sm'>
                <CardContent className='grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2 lg:grid-cols-4'>
                  <Kv k='Base URL' v={<span className='font-mono text-xs'>{site.base_url}</span>} />
                  <Kv k={t('Access credentials')} v={<span className='font-mono text-xs'>{site.auth_type === 'password' ? t('Username and password · {{username}} / {{password}}', { username: site.login_username, password: site.password_masked }) : `API Key ${site.credential_masked} · New-Api-User ${site.credential_user_id}`}</span>} />
                  <Kv k={t('Connectivity')} v={<ConnBadge site={site} />} />
                  <Kv k={t('Sync status')} v={<span className='flex items-center gap-2'><SyncBadge site={site} /><span className='text-muted-foreground text-xs'>{formatTimestamp(site.last_synced_at)}</span></span>} />
                  <Kv k={t('Site type')} v={<span className='text-xs'>{site.type}{SITE_TYPE_CAN_DELETE[site.type] === false ? t(' · channels can only be disabled and archived, not deleted') : ''}</span>} />
                  <Kv k={t('Scheduled sync')} v={<span className='text-xs'>{syncScheduleLabel(site, t)}</span>} />
                </CardContent>
              </Card>
              <Tabs value={tab} onValueChange={(v) => navigate({ search: { tab: v as TabKey } })}>
                <TabsList>
                  <TabsTrigger value='templates'>{t('Templates · {{count}}', { count: site.templates?.length ?? 0 })}</TabsTrigger>
                  <TabsTrigger value='types'>{t('Accepted channel types and rules · {{count}}', { count: site.channel_types.length })}</TabsTrigger>
                  <TabsTrigger value='channels'>{t('Pushed channels · {{count}}', { count: site.channels?.length ?? 0 })}</TabsTrigger>
                  <TabsTrigger value='sync'>{t('Sync records')}</TabsTrigger>
                </TabsList>
              </Tabs>
              {tab === 'templates' && <TemplatesTab site={site} />}
              {tab === 'types' && <TypesTab site={site} onSaved={refresh} />}
              {tab === 'channels' && <ChannelsTab site={site} />}
              {tab === 'sync' && <SyncTab site={site} />}
            </div>
          )}
        </SectionPageLayout.Content>
      </SectionPageLayout>
      <SiteMutateDrawer open={editOpen} onOpenChange={setEditOpen} site={site} />
    </ChannelsProvider>
  )
}

function Kv(props: { k: string; v: React.ReactNode }) {
  return (
    <div className='min-w-0'>
      <div className='text-muted-foreground text-xs'>{props.k}</div>
      <div className='mt-1 truncate'>{props.v}</div>
    </div>
  )
}

// ---------------- 模板 ----------------
function TemplatesTab(props: { site: Site }) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [mode, setMode] = useState<KdTemplateMode | null>(null)
  const templates = props.site.templates ?? []
  const missing = props.site.channel_types.filter((ct) => !templates.some((x) => x.channel_type === ct))
  const refresh = () => { qc.invalidateQueries({ queryKey: ['kd-sites'] }); qc.invalidateQueries({ queryKey: ['channels'] }) }

  const open = (template?: SiteTemplate, presetType?: number) => {
    setMode({
      siteId: props.site.id,
      siteName: props.site.name,
      template,
      defaultType: presetType ?? missing[0] ?? props.site.channel_types[0] ?? 1,
      onSubmit: async (v) => {
        const type = Number(v.type)
        if (!props.site.channel_types.includes(type)) {
          toast.error(t('This site does not accept {{type}}; select it in "Accepted channel types" first', { type: typeLabel(type, t) }))
          return
        }
        if (templates.some((x) => x.channel_type === type && x.id !== template?.id)) {
          toast.error(t('{{type}} already has a template; each type can have only one, edit the existing template instead', { type: typeLabel(type, t) }))
          return
        }
        await saveTemplate(props.site.id, {
          id: template?.id,
          name: v.name || t('{{type}} template', { type: typeLabel(type, t) }),
          channel_type: type,
          group: Array.isArray(v.group) ? v.group.join(',') : String(v.group ?? ''),
          models: v.models ?? '',
          model_mapping: v.model_mapping ?? '',
          priority: Number(v.priority ?? 0),
          weight: Number(v.weight ?? 0),
          tag: v.tag ?? '',
          auto_ban: Number(v.auto_ban ?? 1),
          test_model: v.test_model ?? '',
          base_url: v.base_url ?? '',
          status_code_mapping: v.status_code_mapping ?? '',
          param_override: v.param_override ?? '',
          remark: v.remark ?? '',
          is_default: true,
          name_rule: templateExtras.name_rule,
        })
        toast.success(template ? t('Template saved') : t('Template created'))
        setMode(null)
        refresh()
      },
    })
  }

  const columns: StaticDataTableColumn<SiteTemplate>[] = [
    { id: 'name', header: t('Template name'), cell: (x) => (
      <span className='flex items-center gap-2 font-medium'>
        {x.name}
        {!props.site.channel_types.includes(x.channel_type) && <StatusBadge label={t('Type not accepted')} variant='neutral' type='badge' copyable={false} />}
      </span>
    ) },
    { id: 'type', header: t('Channel type'), cell: (x) => <ChannelTypeTag type={x.channel_type} /> },
    { id: 'group', header: t('Group'), cell: (x) => <BadgeListCell items={x.group.split(',').filter(Boolean).map((g) => <StatusBadge key={g} label={g} autoColor={g} size='sm' copyable={false} />)} /> },
    { id: 'models', header: t('Accepted models'), cell: (x) => (x.models ? <BadgeListCell items={x.models.split(',').filter(Boolean).map((m) => <StatusBadge key={m} label={m} autoColor={m} size='sm' className='font-mono' copyable={false} />)} /> : <span className='text-muted-foreground'>{t('All')}</span>) },
    { id: 'pw', header: t('Priority / Weight'), cell: (x) => <span className='tabular-nums'>{x.priority ?? '-'} / {x.weight ?? '-'}</span> },
    { id: 'tag', header: t('Tag'), cell: (x) => (x.tag ? <StatusBadge label={x.tag} autoColor={x.tag} size='sm' copyable={false} /> : <span className='text-muted-foreground'>-</span>) },
    { id: 'mapping', header: t('Model mapping'), cell: (x) => (x.model_mapping ? t('{{count}} entries', { count: Object.keys(safeJson(x.model_mapping)).length }) : '-') },
    { id: 'autoban', header: t('Auto disable'), cell: (x) => (x.auto_ban ? <StatusBadge label={t('On')} variant='success' copyable={false} /> : <StatusBadge label={t('Closed')} variant='neutral' copyable={false} />) },
    { id: 'actions', header: t('Actions'), cell: (x) => (
      <Button variant='ghost' size='icon-sm' aria-label={t('Edit')} onClick={() => open(x)}><Edit /></Button>
    ) },
  ]

  return (
    <div className='flex flex-col gap-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground text-sm'>{t('Each accepted channel type has exactly one template, created when the type is checked. When pushing, the template decides the group, model mapping, priority, weight, test model, auto disable and overrides; the models pushed are the supplier\'s models that the template\'s accepted list takes (empty list = every model). Changes are re-evaluated and synced automatically.')}</p>
        <Button size='sm' disabled={!missing.length} onClick={() => open()}>
          <Plus />{t('New template')}
        </Button>
      </div>
      {missing.length > 0 && (
        <Alert>
          <Info />
          <AlertDescription className='flex flex-wrap items-center gap-x-1'>
            {t('These accepted types have no group configured, so their channels are skipped; set a group:')}
            {missing.map((ct) => (
              <Button key={ct} variant='link' size='xs' className='h-auto px-1' onClick={() => open(undefined, ct)}>{typeLabel(ct, t)}</Button>
            ))}
          </AlertDescription>
        </Alert>
      )}
      <StaticDataTable columns={columns} data={templates} getRowKey={(x) => x.id} emptyContent={t('No templates yet')} />
      {mode && (
        <ChannelMutateDrawer open onOpenChange={(v) => !v && setMode(null)} currentRow={null} kdTemplate={mode} />
      )}
    </div>
  )
}

function safeJson(s: string): Record<string, unknown> {
  try { return JSON.parse(s) as Record<string, unknown> } catch { return {} }
}

// ---------------- 可接收渠道类型 + Base URL 规则 ----------------
/** group lists of each type's template */
function templateGroups(templates: SiteTemplate[]): Record<number, string[]> {
  return Object.fromEntries(templates.map((x) => [x.channel_type, x.group.split(',').map((g) => g.trim()).filter(Boolean)]))
}

function TypesTab(props: { site: Site; onSaved: () => void }) {
  const { t } = useTranslation()
  const [selected, setSelected] = useState<number[]>(props.site.channel_types)
  const [rules, setRules] = useState<Record<number, string>>(props.site.type_rules)
  const [q, setQ] = useState('')
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState<number | null>(null)
  const templates = useMemo(() => props.site.templates ?? [], [props.site.templates])
  const savedGroups = useMemo(() => templateGroups(templates), [templates])
  const [groups, setGroups] = useState<Record<number, string[]>>(savedGroups)
  useEffect(() => {
    setSelected(props.site.channel_types)
    setRules(props.site.type_rules)
    setGroups(savedGroups)
  }, [props.site.channel_types, props.site.type_rules, savedGroups])
  const groupsQuery = useQuery({ queryKey: ['groups'], queryFn: getGroups })
  const groupOptions = useMemo(() => {
    const all = new Set([...(groupsQuery.data?.data ?? []), ...Object.values(groups).flat()])
    return [...all].map((g) => ({ value: g, label: g }))
  }, [groupsQuery.data, groups])
  const options = useMemo(() => CHANNEL_TYPE_OPTIONS.filter((o) => o.value > 0 && (!q || o.label.toLowerCase().includes(q.toLowerCase()))), [q])
  /** an empty input means the default rule */
  const ruleOf = (ct: number) => (rules[ct] ?? '').trim() || DEFAULT_BASE_URL_RULE
  const sortedSelected = [...selected].sort((x, y) => x - y)
  const serialize = (types: number[], r: (ct: number) => string) => JSON.stringify([...types].sort((x, y) => x - y).map((ct) => [ct, r(ct)]))
  const groupsOf = (ct: number) => groups[ct] ?? []
  const dirty =
    serialize(selected, ruleOf) !== serialize(props.site.channel_types, (ct) => props.site.type_rules[ct] ?? DEFAULT_BASE_URL_RULE) ||
    serialize(selected, (ct) => groupsOf(ct).join(',')) !== serialize(props.site.channel_types, (ct) => (savedGroups[ct] ?? []).join(','))
  const errors = Object.fromEntries(sortedSelected.map((ct) => [ct, validateBaseUrlRule(ruleOf(ct))]))
  const missingGroup = sortedSelected.filter((ct) => groupsOf(ct).length === 0)
  const hasError = Object.values(errors).some(Boolean) || missingGroup.length > 0
  const toggle = (ct: number) => setSelected((s) => (s.includes(ct) ? s.filter((x) => x !== ct) : [...s, ct]))

  return (
    <div className='flex flex-col gap-4'>
      <Card size='sm'>
        <CardContent className='flex flex-col gap-4'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <div>
              <div className='text-sm font-semibold'>{t('Channel types accepted')}</div>
              <div className='text-muted-foreground text-xs'>{t('Checked types are pushed to this site automatically (the Base URL rule below must also be met). Selected {{selected}} / {{total}}', { selected: selected.length, total: CHANNEL_TYPE_OPTIONS.filter((o) => o.value > 0).length })}</div>
            </div>
            <div className='flex flex-wrap items-center gap-2'>
              <div className='relative'>
                <Search className='text-muted-foreground absolute top-1/2 left-2.5 size-4 -translate-y-1/2' />
                <Input className='h-8 w-48 pl-8' placeholder={t('Search types')} value={q} onChange={(e) => setQ(e.target.value)} />
              </div>
              <Button variant='outline' size='sm' onClick={() => setSelected([...new Set([...selected, ...POPULAR_TYPES])])}>{t('Select popular')}</Button>
              <Button variant='outline' size='sm' onClick={() => setSelected(CHANNEL_TYPE_OPTIONS.filter((o) => o.value > 0).map((o) => o.value))}>{t('Select all')}</Button>
              <Button variant='ghost' size='sm' onClick={() => setSelected([])}>{t('Clear')}</Button>
            </div>
          </div>
          <div className='grid max-h-72 gap-2 overflow-y-auto sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4'>
            {options.map((o) => {
              const on = selected.includes(o.value)
              const n = templates.filter((x) => x.channel_type === o.value).length
              return (
                <label key={o.value} className={cn('border-border/60 hover:bg-muted/50 flex cursor-pointer items-center gap-2.5 rounded-lg border px-3 py-2 text-sm transition-colors', on && 'border-primary/35 bg-primary/5 ring-primary/20 ring-1')}>
                  <Checkbox checked={on} onCheckedChange={() => toggle(o.value)} />
                  <span className='inline-flex shrink-0'>{getLobeIcon(`${getChannelTypeIcon(o.value)}.Color`, 16)}</span>
                  <span className='min-w-0 flex-1 truncate'>{o.label}</span>
                  {n > 0 && <StatusBadge label={t('Has template')} variant='blue' type='badge' size='sm' copyable={false} />}
                </label>
              )
            })}
          </div>
        </CardContent>
      </Card>

      <div className='grid gap-4 xl:grid-cols-[minmax(0,1fr)_340px]'>
        <Card size='sm'>
          <CardContent className='flex flex-col gap-3'>
            <div>
              <div className='text-sm font-semibold'>{t('Base URL rule')}</div>
              <div className='text-muted-foreground text-xs'>{t('A channel\'s API address (base_url) must meet its type\'s rule to be pushed to this site; otherwise it is skipped and its push status shows "Does not match site rule". By default it must be empty.')}</div>
            </div>
            {sortedSelected.length === 0 && <p className='text-muted-foreground text-sm'>{t('First check the accepted channel types above')}</p>}
            {sortedSelected.map((ct) => (
              <div key={ct} className='border-border/60 grid gap-2 rounded-lg border p-3 md:grid-cols-[180px_minmax(0,1fr)_auto] md:items-start'>
                <div className='flex min-w-0 flex-col gap-1 pt-1'>
                  <ChannelTypeTag type={ct} />
                  <span className='text-muted-foreground truncate text-xs'>{t('Template: {{name}}', { name: templates.find((x) => x.channel_type === ct)?.name ?? t('None') })}</span>
                </div>
                <div className='flex min-w-0 flex-col gap-1'>
                  <Input
                    aria-label={t('Base URL rule for {{type}}', { type: typeLabel(ct, t) })}
                    className={cn('font-mono text-xs', errors[ct] && 'border-destructive')}
                    value={rules[ct] ?? DEFAULT_BASE_URL_RULE}
                    placeholder={DEFAULT_BASE_URL_RULE}
                    onChange={(e) => setRules({ ...rules, [ct]: e.target.value })}
                  />
                  <RuleHint issue={errors[ct]} empty={!(rules[ct] ?? '').trim()} isDefault={ruleOf(ct) === DEFAULT_BASE_URL_RULE} />
                  <div className='mt-1 flex flex-col gap-1' data-testid={`kd-type-group-${ct}`}>
                    <Label className='text-xs'>{t('Group *')}</Label>
                    <MultiSelect
                      options={groupOptions}
                      selected={groupsOf(ct)}
                      onChange={(v) => setGroups({ ...groups, [ct]: v })}
                      placeholder={t('Select or type the remote site\'s groups')}
                      allowCreate
                    />
                    <span className={cn('text-xs', groupsOf(ct).length ? 'text-muted-foreground' : 'text-destructive')}>
                      {groupsOf(ct).length
                        ? t('Pushed channels of this type join these groups on the site (several are joined with commas)')
                        : t('Required: channels of this type are skipped until a group is set')}
                    </span>
                  </div>
                </div>
                <div className='flex gap-1'>
                  <Button variant='outline' size='sm' onClick={() => setTesting(ct)}><FlaskConical />{t('Test')}</Button>
                  {ruleOf(ct) !== DEFAULT_BASE_URL_RULE && (
                    <Button variant='ghost' size='sm' onClick={() => setRules({ ...rules, [ct]: DEFAULT_BASE_URL_RULE })}>{t('Restore default')}</Button>
                  )}
                </div>
              </div>
            ))}
          </CardContent>
        </Card>
        <RuleSyntaxCard />
      </div>

      <div className='flex flex-wrap items-center justify-between gap-2'>
        <span className='text-muted-foreground text-xs'>{missingGroup.length > 0 ? t('Set a group for every checked type before saving') : t('After saving, the platform re-evaluates all channels with the new types and rules: newly eligible channels are pushed automatically; channels no longer eligible have their remote channels removed and are marked "Skipped".')}</span>
        <div className='flex gap-2'>
          <Button variant='outline' size='sm' disabled={!dirty} onClick={() => { setSelected(props.site.channel_types); setRules(props.site.type_rules); setGroups(savedGroups) }}>{t('Revert')}</Button>
          <Button
            size='sm'
            disabled={!dirty || saving || hasError}
            onClick={async () => {
              setSaving(true)
              try {
                await updateSite({
                  id: props.site.id,
                  channel_types: selected,
                  type_rules: Object.fromEntries(selected.map((ct) => [ct, ruleOf(ct)])),
                  type_groups: Object.fromEntries(selected.map((ct) => [ct, groupsOf(ct).join(',')])),
                  type_template_names: Object.fromEntries(selected.map((ct) => [ct, t('{{type}} template', { type: typeLabel(ct, t) })])),
                })
                toast.success(t('Saved; channel pushes were re-evaluated with the new types and rules'))
                props.onSaved()
              } catch (e) {
                toast.error((e as Error).message)
              } finally {
                setSaving(false)
              }
            }}
          >
            {t('Save')}
          </Button>
        </div>
      </div>
      {testing != null && (
        <RuleTestDialog
          typeName={typeLabel(testing, t)}
          rule={ruleOf(testing)}
          onClose={() => setTesting(null)}
          onApply={(r) => { setRules({ ...rules, [testing]: r }); setTesting(null) }}
        />
      )}
    </div>
  )
}

function RuleSyntaxCard() {
  const { t } = useTranslation()
  return (
    <Card size='sm'>
      <CardContent className='flex flex-col gap-2 text-xs'>
        <div className='text-sm font-semibold'>{t('Rule syntax')}</div>
        <ul className='text-muted-foreground flex list-disc flex-col gap-1 pl-4'>
          <li><code className='bg-muted rounded px-1 font-mono'>base_url == null</code> {t('empty (blank also counts as empty)')}</li>
          <li><code className='bg-muted rounded px-1 font-mono'>base_url == &quot;https://…&quot;</code> / <code className='bg-muted rounded px-1 font-mono'>!=</code> {t('equals / not equals')}</li>
          <li><code className='bg-muted rounded px-1 font-mono'>base_url in [&quot;a&quot;, &quot;b&quot;]</code> {t('is one of them;')}<code className='bg-muted rounded px-1 font-mono'>not in</code> {t('is none of them')}</li>
          <li><code className='bg-muted rounded px-1 font-mono'>base_url matches &quot;{t('regex')}&quot;</code> {t('matches the regular expression')}</li>
          <li><code className='bg-muted rounded px-1 font-mono'>&amp;&amp;</code> {t('and,')}<code className='bg-muted rounded px-1 font-mono'>||</code> {t('or (&& binds tighter, no parentheses);')}<code className='bg-muted rounded px-1 font-mono'>true</code> {t('no restriction')}</li>
        </ul>
        <div className='text-muted-foreground'>{t('Leading/trailing spaces and the trailing "/" are removed before comparing.')}</div>
        <div className='mt-1 text-sm font-semibold'>{t('Examples')}</div>
        <div className='flex flex-col gap-1.5'>
          {BASE_URL_RULE_EXAMPLES.map((e) => (
            <div key={e.rule}>
              <code className='bg-muted block rounded px-1.5 py-1 font-mono break-all'>{e.rule}</code>
              <span className='text-muted-foreground'>{t(e.desc)}</span>
            </div>
          ))}
        </div>
      </CardContent>
    </Card>
  )
}

function RuleTestDialog(props: { typeName: string; rule: string; onClose: () => void; onApply: (rule: string) => void }) {
  const { t } = useTranslation()
  const [rule, setRule] = useState(props.rule)
  const [urls, setUrls] = useState('')
  const err = validateBaseUrlRule(rule)
  // duplicates collapse into one row so each URL can key its row
  const lines = [...new Set(urls.split('\n'))]
  return (
    <Dialog open onOpenChange={(v) => !v && props.onClose()}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>{t('Test Base URL rule · {{type}}', { type: props.typeName })}</DialogTitle>
          <DialogDescription>{t('One API address per line; an empty line means empty (null). Results update live.')}</DialogDescription>
        </DialogHeader>
        <div className='flex flex-col gap-3'>
          <div className='grid gap-1.5'>
            <Label>{t('Rule')}</Label>
            <Input className={cn('font-mono text-xs', err && 'border-destructive')} value={rule} onChange={(e) => setRule(e.target.value)} />
            {err && <span className='text-destructive text-xs'>{t(err.key, err.params)}</span>}
          </div>
          <div className='grid gap-1.5'>
            <Label>{t('Test addresses')}</Label>
            <Textarea className='font-mono text-xs' rows={4} placeholder='https://api.openai.com' value={urls} onChange={(e) => setUrls(e.target.value)} />
          </div>
          <div className='flex flex-col gap-1' data-testid='rule-test-results'>
            {lines.map((u) => {
              const r = checkBaseUrlRule(rule, u)
              return (
                <div key={u} className='flex items-center gap-2 text-xs'>
                  {r.ok ? <CheckCircle2 className='text-success size-3.5' /> : <XCircle className='text-destructive size-3.5' />}
                  <span className='font-mono'>{u.trim() || t('(left empty)')}</span>
                  <span className='text-muted-foreground'>{ruleTestLabel(r, t)}</span>
                </div>
              )
            })}
          </div>
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={props.onClose}>{t('Close')}</Button>
          <Button disabled={Boolean(err) || rule === props.rule} onClick={() => props.onApply(rule)}>{t('Use this rule')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

// ---------------- 推送渠道（列表与标签计数同一来源） ----------------
function ChannelsTab(props: { site: Site }) {
  const { t } = useTranslation()
  const [detail, setDetail] = useState<{ id: number; name: string; type: number } | null>(null)
  const rows = props.site.channels ?? []
  const count = (st: string) => rows.filter((r) => r.push.status === st).length
  return (
    <>
      <p className='text-muted-foreground text-sm'>
        {t('{{total}} channels of accepted types: pushed {{pushed}} · failed {{failed}} · pending {{pending}} · skipped {{skipped}}', { total: rows.length, pushed: count('pushed'), failed: count('failed'), pending: count('pending'), skipped: count('skipped') })}
      </p>
      <StaticDataTable
        data={rows}
        getRowKey={(c) => c.id}
        emptyContent={t('No channels pushed to this site yet')}
        columns={[
          { id: 'name', header: t('Channel'), cell: (c) => <button type='button' className='font-medium hover:underline' onClick={() => setDetail({ id: c.id, name: c.name, type: c.type })}>{c.name}</button> },
          { id: 'owner', header: t('Owner user'), cell: (c) => c.owner_name },
          { id: 'type', header: t('Type'), cell: (c) => <ChannelTypeTag type={c.type} /> },
          { id: 'tpl', header: t('Applied template'), cell: (c) => c.push.template_name ?? props.site.templates?.find((x) => x.id === c.push.template_id)?.name ?? '-' },
          { id: 'remote', header: t('Remote channel ID'), cell: (c) => (c.push.remote_channel_id ? `#${c.push.remote_channel_id}` : '-') },
          { id: 'status', header: t('Push status'), cell: (c) => <span className='flex flex-col items-start gap-1'><PushBadge status={c.push.status} />{c.push.reason && <span className='text-muted-foreground max-w-72 font-mono text-xs break-all'>{c.push.reason}</span>}</span> },
          { id: 'at', header: t('Last push'), cell: (c) => <span className='text-muted-foreground text-xs'>{c.push.last_pushed_at ? formatTimestamp(c.push.last_pushed_at) : '-'}</span> },
        ]}
      />
      {detail && <PushDetailSheet open onOpenChange={(v) => !v && setDetail(null)} channelId={detail.id} channelName={detail.name} channelType={detail.type} />}
    </>
  )
}

// ---------------- 同步记录（定时任务 + 手动） ----------------
function SyncTab(props: { site: Site }) {
  const { t } = useTranslation()
  const logs = useQuery({ queryKey: ['kd-sites', props.site.id, 'sync-logs'], queryFn: () => getSyncLogs(props.site.id, { page_size: 20 }) })
  return (
    <div className='flex flex-col gap-2'>
      <p className='text-muted-foreground text-sm'>
        {t('A background job (gocron) {{schedule}} pulls channel status and used quota from the site; channels auto-disabled by the site are flagged on the overview page. Change the sync interval in "Edit site", or click "Sync now" at the top right.', { schedule: syncScheduleShort(props.site, t) })}
      </p>
      <StaticDataTable
        data={logs.data?.items ?? []}
        getRowKey={(l) => l.id}
        emptyContent={t('No sync records yet')}
        columns={[
          { id: 'at', header: t('Time'), cell: (l) => <span className='text-muted-foreground text-xs'>{formatTimestamp(l.created_at)}</span> },
          { id: 'trigger', header: t('Triggered by'), cell: (l) => <StatusBadge label={t(SYNC_TRIGGERS[l.trigger])} variant={l.trigger === 'scheduled' ? 'neutral' : 'blue'} size='sm' copyable={false} /> },
          { id: 'result', header: t('Result'), cell: (l) => (l.success ? <StatusBadge label={t('Success')} variant='success' copyable={false} /> : <StatusBadge label={t('Failed')} variant='danger' copyable={false} />) },
          { id: 'n', header: t('Synced channels'), cell: (l) => <span className='tabular-nums'>{l.channel_count}</span> },
          { id: 'dis', header: t('Disabled by site'), cell: (l) => (l.disabled_count ? <StatusBadge label={String(l.disabled_count)} variant='warning' copyable={false} /> : <span className='text-muted-foreground'>0</span>) },
          { id: 'quota', header: t('New used quota'), cell: (l) => <span className='tabular-nums text-xs'>{t('{{quota}} (${{usd}})', { quota: l.used_quota.toLocaleString(), usd: (l.used_quota / 500000).toFixed(2) })}</span> },
          { id: 'time', header: t('Duration'), cell: (l) => <span className='font-mono text-xs'>{l.duration_ms} ms</span> },
          { id: 'msg', header: t('Message'), cell: (l) => <span className='text-muted-foreground text-xs'>{l.message}</span> },
        ]}
      />
      <div className='text-right'>
        <Link to='/usage-logs/$section' params={{ section: 'push' }} className='text-primary text-sm hover:underline'>{t('Push logs (create / update / delete) are in the usage logs →')}</Link>
      </div>
    </div>
  )
}
