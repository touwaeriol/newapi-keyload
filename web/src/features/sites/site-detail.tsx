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
import { CheckCircle2, Edit, FlaskConical, Info, PlugZap, Plus, RefreshCw, Search, Trash2, XCircle } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable, type StaticDataTableColumn } from '@/components/data-table'
import { DataTableRowActionMenu } from '@/components/data-table/core/row-action-menu'
import { BadgeListCell } from '@/components/data-table/core/badge-list-cell'
import { SectionPageLayout } from '@/components/layout'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Breadcrumb, BreadcrumbItem, BreadcrumbLink, BreadcrumbList, BreadcrumbPage, BreadcrumbSeparator } from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { DropdownMenuItem, DropdownMenuSeparator, DropdownMenuShortcut } from '@/components/ui/dropdown-menu'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ChannelsProvider } from '@/features/channels/components/channels-provider'
import { ChannelMutateDrawer } from '@/features/channels/components/drawers/channel-mutate-drawer'
import { CHANNEL_TYPE_OPTIONS } from '@/features/channels/constants'
import { deleteTemplate, getSite, getSyncLogs, SITE_TYPE_CAN_DELETE, saveTemplate, type Site, type SiteTemplate, syncSite, testSite, updateSite } from '@/features/kd/api'
import { PushBadge, PushDetailSheet } from '@/features/kd/push-status'
import { BASE_URL_RULE_EXAMPLES, checkBaseUrlRule, DEFAULT_BASE_URL_RULE, validateBaseUrlRule } from '@/features/kd/base-url-rule'
import { type KdTemplateMode, templateExtras } from '@/features/kd/template-mode'
import { getChannelTypeIcon } from '@/features/channels/lib/channel-utils'
import { formatTimestamp } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { ChannelTypeTag, ConnBadge, POPULAR_TYPES, SyncBadge, typeLabel } from './shared'
import { SiteMutateDrawer } from './site-drawer'

const route = getRouteApi('/_authenticated/sites/$siteId')
type TabKey = 'templates' | 'types' | 'channels' | 'sync'

export function SiteDetail() {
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
        <SectionPageLayout.Title>站点不存在</SectionPageLayout.Title>
        <SectionPageLayout.Content>
          <Link to='/sites' className='text-primary text-sm hover:underline'>返回站点管理</Link>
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
                <BreadcrumbLink render={<Link to='/sites' />}>站点管理</BreadcrumbLink>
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
            {site && <StatusBadge label={site.site_type} variant='blue' type='badge' copyable={false} />}
            {site && site.status !== 1 && <StatusBadge label='已停用' variant='neutral' type='badge' copyable={false} />}
          </span>
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button variant='outline' size='sm' onClick={async () => { try { const r = await testSite(siteId); toast.success(`连通正常（${r.latency}ms）`) } catch (e) { toast.error((e as Error).message) } refresh() }}>
            <PlugZap />测试连通性
          </Button>
          <Button variant='outline' size='sm' onClick={async () => { try { await syncSite(siteId); toast.success('同步完成：已回拉渠道状态与用量') } catch (e) { toast.error((e as Error).message) } refresh() }}>
            <RefreshCw />立即同步
          </Button>
          <Button size='sm' onClick={() => setEditOpen(true)}>
            <Edit />编辑站点
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          {site && (
            <div className='flex flex-col gap-4'>
              <Card size='sm'>
                <CardContent className='grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2 lg:grid-cols-4'>
                  <Kv k='Base URL' v={<span className='font-mono text-xs'>{site.base_url}</span>} />
                  <Kv k='访问凭据' v={<span className='font-mono text-xs'>{site.auth_type === 'password' ? `账号密码 · ${site.login_username} / ${site.password_masked}` : `API Key ${site.credential_masked} · New-Api-User ${site.credential_user_id}`}</span>} />
                  <Kv k='连通性' v={<ConnBadge site={site} />} />
                  <Kv k='同步状态' v={<span className='flex items-center gap-2'><SyncBadge site={site} /><span className='text-muted-foreground text-xs'>{formatTimestamp(site.last_sync_at)}</span></span>} />
                  <Kv k='站点类型' v={<span className='text-xs'>{site.site_type}{SITE_TYPE_CAN_DELETE[site.site_type] === false ? ' · 渠道只能禁用并归档，不能删除' : ''}</span>} />
                  <Kv k='定时同步' v={<span className='text-xs'>{site.status !== 1 ? '站点已停用，同步已暂停' : site.sync_interval ? `每 ${site.sync_interval} 分钟 · 下次 ${formatTimestamp(site.next_sync_at).slice(11, 16)}` : '已关闭'}</span>} />
                </CardContent>
              </Card>
              <Tabs value={tab} onValueChange={(v) => navigate({ search: { tab: v as TabKey } })}>
                <TabsList>
                  <TabsTrigger value='templates'>模板 · {site.templates?.length ?? 0}</TabsTrigger>
                  <TabsTrigger value='types'>可接收渠道类型与规则 · {site.channel_types.length}</TabsTrigger>
                  <TabsTrigger value='channels'>推送渠道 · {site.channels?.length ?? 0}</TabsTrigger>
                  <TabsTrigger value='sync'>同步记录</TabsTrigger>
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
  const qc = useQueryClient()
  const [mode, setMode] = useState<KdTemplateMode | null>(null)
  const [toDelete, setToDelete] = useState<SiteTemplate | null>(null)
  const templates = props.site.templates ?? []
  const missing = props.site.channel_types.filter((t) => !templates.some((x) => x.type === t))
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
          toast.error(`本站点不接收 ${typeLabel(type)}，请先在「可接收渠道类型」中勾选`)
          return
        }
        if (templates.some((x) => x.type === type && x.id !== template?.id)) {
          toast.error(`${typeLabel(type)} 已有模板，每种类型只能有一个，请直接编辑现有模板`)
          return
        }
        await saveTemplate(props.site.id, {
          id: template?.id,
          name: v.name || `${typeLabel(type)} 模板`,
          type,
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
        toast.success(template ? '模板已保存' : '模板已创建')
        setMode(null)
        refresh()
      },
    })
  }

  const columns: StaticDataTableColumn<SiteTemplate>[] = [
    { id: 'name', header: '模板名称', cell: (t) => (
      <span className='flex items-center gap-2 font-medium'>
        {t.name}
        {!props.site.channel_types.includes(t.type) && <StatusBadge label='类型未接收' variant='neutral' type='badge' copyable={false} />}
      </span>
    ) },
    { id: 'type', header: '渠道类型', cell: (t) => <ChannelTypeTag type={t.type} /> },
    { id: 'group', header: '分组', cell: (t) => <BadgeListCell items={t.group.split(',').filter(Boolean).map((g) => <StatusBadge key={g} label={g} autoColor={g} size='sm' copyable={false} />)} /> },
    { id: 'models', header: '模型', cell: (t) => <BadgeListCell items={t.models.split(',').filter(Boolean).map((m) => <StatusBadge key={m} label={m} autoColor={m} size='sm' className='font-mono' copyable={false} />)} /> },
    { id: 'pw', header: '优先级 / 权重', cell: (t) => <span className='tabular-nums'>{t.priority} / {t.weight}</span> },
    { id: 'tag', header: '标签', cell: (t) => (t.tag ? <StatusBadge label={t.tag} autoColor={t.tag} size='sm' copyable={false} /> : <span className='text-muted-foreground'>-</span>) },
    { id: 'mapping', header: '模型映射', cell: (t) => (t.model_mapping ? `${Object.keys(safeJson(t.model_mapping)).length} 条` : '-') },
    { id: 'autoban', header: '自动禁用', cell: (t) => (t.auto_ban ? <StatusBadge label='开启' variant='success' copyable={false} /> : <StatusBadge label='关闭' variant='neutral' copyable={false} />) },
    { id: 'actions', header: '操作', cell: (t) => (
      <div className='-ml-1.5 flex items-center gap-1'>
        <Button variant='ghost' size='icon-sm' aria-label='编辑' onClick={() => open(t)}><Edit /></Button>
        <DataTableRowActionMenu ariaLabel='更多' modal={false}>
          <DropdownMenuItem onClick={() => toast.info('已排队：把模板属性同步到使用该模板的已推送渠道（Key 不变）')}>
            应用到已推送渠道<DropdownMenuShortcut><RefreshCw size={16} /></DropdownMenuShortcut>
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem variant='destructive' onClick={() => setToDelete(t)}>
            删除<DropdownMenuShortcut><Trash2 size={16} /></DropdownMenuShortcut>
          </DropdownMenuItem>
        </DataTableRowActionMenu>
      </div>
    ) },
  ]

  return (
    <div className='flex flex-col gap-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground text-sm'>模板可选；推送时自动套用。每种可接收的渠道类型最多一个模板。<strong className='text-foreground'>供应商优先：</strong>供应商填写了的字段用供应商的，模板只补供应商真正留空的字段（分组、模型、模型映射、优先级、权重、标签、测试模型）；供应商填了 0 或分组 default 也算已填。</p>
        <Button size='sm' disabled={!missing.length} onClick={() => open()}>
          <Plus />新增模板
        </Button>
      </div>
      {missing.length > 0 && (
        <Alert>
          <Info />
          <AlertDescription className='flex flex-wrap items-center gap-x-1'>
            以下可接收类型没有模板（可选），推送时直接使用渠道自身的字段：
            {missing.map((t) => (
              <Button key={t} variant='link' size='xs' className='h-auto px-1' onClick={() => open(undefined, t)}>{typeLabel(t)}</Button>
            ))}
          </AlertDescription>
        </Alert>
      )}
      <StaticDataTable columns={columns} data={templates} getRowKey={(t) => t.id} emptyContent='还没有模板' />
      {mode && (
        <ChannelMutateDrawer open onOpenChange={(v) => !v && setMode(null)} currentRow={null} kdTemplate={mode} />
      )}
      <ConfirmDialog
        open={Boolean(toDelete)}
        onOpenChange={(v) => !v && setToDelete(null)}
        destructive
        title={`删除模板「${toDelete?.name ?? ''}」？`}
        desc='已推送的远程渠道不受影响；之后推送该类型的渠道时直接使用渠道自身字段。'
        confirmText='删除'
        handleConfirm={async () => { if (toDelete) { await deleteTemplate(props.site.id, toDelete.id); toast.success('已删除'); setToDelete(null); refresh() } }}
      />
    </div>
  )
}

function safeJson(s: string): Record<string, unknown> {
  try { return JSON.parse(s) as Record<string, unknown> } catch { return {} }
}

// ---------------- 可接收渠道类型 + Base URL 规则 ----------------
function TypesTab(props: { site: Site; onSaved: () => void }) {
  const [selected, setSelected] = useState<number[]>(props.site.channel_types)
  const [rules, setRules] = useState<Record<number, string>>(props.site.type_rules)
  const [q, setQ] = useState('')
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState<number | null>(null)
  useEffect(() => {
    setSelected(props.site.channel_types)
    setRules(props.site.type_rules)
  }, [props.site.channel_types, props.site.type_rules])
  const templates = props.site.templates ?? []
  const options = useMemo(() => CHANNEL_TYPE_OPTIONS.filter((o) => o.value > 0 && (!q || o.label.toLowerCase().includes(q.toLowerCase()))), [q])
  /** an empty input means the default rule */
  const ruleOf = (t: number) => (rules[t] ?? '').trim() || DEFAULT_BASE_URL_RULE
  const sortedSelected = selected.slice().sort((x, y) => x - y)
  const serialize = (types: number[], r: (t: number) => string) => JSON.stringify(types.slice().sort((x, y) => x - y).map((t) => [t, r(t)]))
  const dirty = serialize(selected, ruleOf) !== serialize(props.site.channel_types, (t) => props.site.type_rules[t] ?? DEFAULT_BASE_URL_RULE)
  const errors = Object.fromEntries(sortedSelected.map((t) => [t, validateBaseUrlRule(ruleOf(t))]))
  const hasError = Object.values(errors).some(Boolean)
  const toggle = (t: number) => setSelected((s) => (s.includes(t) ? s.filter((x) => x !== t) : [...s, t]))

  return (
    <div className='flex flex-col gap-4'>
      <Card size='sm'>
        <CardContent className='flex flex-col gap-4'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <div>
              <div className='text-sm font-semibold'>可接收的渠道类型</div>
              <div className='text-muted-foreground text-xs'>勾选的类型会被自动推送到本站点（还要满足下方的 Base URL 规则）。已选 {selected.length} / {CHANNEL_TYPE_OPTIONS.filter((o) => o.value > 0).length}</div>
            </div>
            <div className='flex flex-wrap items-center gap-2'>
              <div className='relative'>
                <Search className='text-muted-foreground absolute top-1/2 left-2.5 size-4 -translate-y-1/2' />
                <Input className='h-8 w-48 pl-8' placeholder='搜索类型' value={q} onChange={(e) => setQ(e.target.value)} />
              </div>
              <Button variant='outline' size='sm' onClick={() => setSelected([...new Set([...selected, ...POPULAR_TYPES])])}>选常用</Button>
              <Button variant='outline' size='sm' onClick={() => setSelected(CHANNEL_TYPE_OPTIONS.filter((o) => o.value > 0).map((o) => o.value))}>全选</Button>
              <Button variant='ghost' size='sm' onClick={() => setSelected([])}>清空</Button>
            </div>
          </div>
          <div className='grid max-h-72 gap-2 overflow-y-auto sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4'>
            {options.map((o) => {
              const on = selected.includes(o.value)
              const n = templates.filter((t) => t.type === o.value).length
              return (
                <label key={o.value} className={cn('border-border/60 hover:bg-muted/50 flex cursor-pointer items-center gap-2.5 rounded-lg border px-3 py-2 text-sm transition-colors', on && 'border-primary/35 bg-primary/5 ring-primary/20 ring-1')}>
                  <Checkbox checked={on} onCheckedChange={() => toggle(o.value)} />
                  <span className='inline-flex shrink-0'>{getLobeIcon(`${getChannelTypeIcon(o.value)}.Color`, 16)}</span>
                  <span className='min-w-0 flex-1 truncate'>{o.label}</span>
                  {n > 0 && <StatusBadge label='有模板' variant='blue' type='badge' size='sm' copyable={false} />}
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
              <div className='text-sm font-semibold'>Base URL 规则</div>
              <div className='text-muted-foreground text-xs'>渠道的 API 地址（base_url）必须满足所在类型的规则才会推送到本站点；不满足时跳过，并在渠道的推送状态里显示「不符合站点规则」。默认要求留空。</div>
            </div>
            {sortedSelected.length === 0 && <p className='text-muted-foreground text-sm'>先在上方勾选可接收的渠道类型</p>}
            {sortedSelected.map((t) => (
              <div key={t} className='border-border/60 grid gap-2 rounded-lg border p-3 md:grid-cols-[180px_minmax(0,1fr)_auto] md:items-start'>
                <div className='flex min-w-0 flex-col gap-1 pt-1'>
                  <ChannelTypeTag type={t} />
                  <span className='text-muted-foreground truncate text-xs'>模板：{templates.find((x) => x.type === t)?.name ?? '无'}</span>
                </div>
                <div className='flex min-w-0 flex-col gap-1'>
                  <Input
                    aria-label={`${typeLabel(t)} 的 Base URL 规则`}
                    className={cn('font-mono text-xs', errors[t] && 'border-destructive')}
                    value={rules[t] ?? DEFAULT_BASE_URL_RULE}
                    placeholder={DEFAULT_BASE_URL_RULE}
                    onChange={(e) => setRules({ ...rules, [t]: e.target.value })}
                  />
                  {errors[t] ? <span className='text-destructive text-xs'>{errors[t]}</span> : !(rules[t] ?? '').trim() ? <span className='text-muted-foreground text-xs'>留空按默认规则 base_url == null 处理（API 地址必须留空）</span> : ruleOf(t) === DEFAULT_BASE_URL_RULE ? <span className='text-muted-foreground text-xs'>默认：API 地址必须留空</span> : null}
                </div>
                <div className='flex gap-1'>
                  <Button variant='outline' size='sm' onClick={() => setTesting(t)}><FlaskConical />测试</Button>
                  {ruleOf(t) !== DEFAULT_BASE_URL_RULE && (
                    <Button variant='ghost' size='sm' onClick={() => setRules({ ...rules, [t]: DEFAULT_BASE_URL_RULE })}>恢复默认</Button>
                  )}
                </div>
              </div>
            ))}
          </CardContent>
        </Card>
        <RuleSyntaxCard />
      </div>

      <div className='flex flex-wrap items-center justify-between gap-2'>
        <span className='text-muted-foreground text-xs'>保存后平台会按新的类型和规则重新评估全部渠道：新符合条件的自动推送；不再符合的撤下远程渠道并标记「已跳过」。</span>
        <div className='flex gap-2'>
          <Button variant='outline' size='sm' disabled={!dirty} onClick={() => { setSelected(props.site.channel_types); setRules(props.site.type_rules) }}>还原</Button>
          <Button
            size='sm'
            disabled={!dirty || saving || hasError}
            onClick={async () => {
              setSaving(true)
              try {
                await updateSite({ id: props.site.id, channel_types: selected, type_rules: Object.fromEntries(selected.map((t) => [t, ruleOf(t)])) })
                toast.success('已保存，已按新的类型和规则重新评估渠道推送')
                props.onSaved()
              } catch (e) {
                toast.error((e as Error).message)
              } finally {
                setSaving(false)
              }
            }}
          >
            保存
          </Button>
        </div>
      </div>
      {testing != null && (
        <RuleTestDialog
          typeName={typeLabel(testing)}
          rule={ruleOf(testing)}
          onClose={() => setTesting(null)}
          onApply={(r) => { setRules({ ...rules, [testing]: r }); setTesting(null) }}
        />
      )}
    </div>
  )
}

function RuleSyntaxCard() {
  return (
    <Card size='sm'>
      <CardContent className='flex flex-col gap-2 text-xs'>
        <div className='text-sm font-semibold'>规则语法</div>
        <ul className='text-muted-foreground flex list-disc flex-col gap-1 pl-4'>
          <li><code className='bg-muted rounded px-1 font-mono'>base_url == null</code> 留空（空白也算空）</li>
          <li><code className='bg-muted rounded px-1 font-mono'>base_url == &quot;https://…&quot;</code> / <code className='bg-muted rounded px-1 font-mono'>!=</code> 等于 / 不等于</li>
          <li><code className='bg-muted rounded px-1 font-mono'>base_url in [&quot;a&quot;, &quot;b&quot;]</code> 是其中之一；<code className='bg-muted rounded px-1 font-mono'>not in</code> 不是其中任何一个</li>
          <li><code className='bg-muted rounded px-1 font-mono'>base_url matches &quot;正则&quot;</code> 符合正则表达式</li>
          <li><code className='bg-muted rounded px-1 font-mono'>&amp;&amp;</code> 并且、<code className='bg-muted rounded px-1 font-mono'>||</code> 或者（&amp;&amp; 优先，不支持括号）；<code className='bg-muted rounded px-1 font-mono'>true</code> 不限制</li>
        </ul>
        <div className='text-muted-foreground'>比较前会去掉首尾空格和末尾的「/」。</div>
        <div className='mt-1 text-sm font-semibold'>示例</div>
        <div className='flex flex-col gap-1.5'>
          {BASE_URL_RULE_EXAMPLES.map((e) => (
            <div key={e.rule}>
              <code className='bg-muted block rounded px-1.5 py-1 font-mono break-all'>{e.rule}</code>
              <span className='text-muted-foreground'>{e.desc}</span>
            </div>
          ))}
        </div>
      </CardContent>
    </Card>
  )
}

function RuleTestDialog(props: { typeName: string; rule: string; onClose: () => void; onApply: (rule: string) => void }) {
  const [rule, setRule] = useState(props.rule)
  const [urls, setUrls] = useState('\nhttps://api.openai.com\nhttps://relay.acme.example')
  const err = validateBaseUrlRule(rule)
  const lines = urls.split('\n')
  return (
    <Dialog open onOpenChange={(v) => !v && props.onClose()}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>测试 Base URL 规则 · {props.typeName}</DialogTitle>
          <DialogDescription>每行一个 API 地址，空行表示留空（null）。结果实时显示。</DialogDescription>
        </DialogHeader>
        <div className='flex flex-col gap-3'>
          <div className='grid gap-1.5'>
            <Label>规则</Label>
            <Input className={cn('font-mono text-xs', err && 'border-destructive')} value={rule} onChange={(e) => setRule(e.target.value)} />
            {err && <span className='text-destructive text-xs'>{err}</span>}
          </div>
          <div className='grid gap-1.5'>
            <Label>测试地址</Label>
            <Textarea className='font-mono text-xs' rows={4} value={urls} onChange={(e) => setUrls(e.target.value)} />
          </div>
          <div className='flex flex-col gap-1' data-testid='rule-test-results'>
            {lines.map((u, i) => {
              const r = checkBaseUrlRule(rule, u)
              return (
                <div key={i} className='flex items-center gap-2 text-xs'>
                  {r.ok ? <CheckCircle2 className='text-success size-3.5' /> : <XCircle className='text-destructive size-3.5' />}
                  <span className='font-mono'>{u.trim() || '（留空）'}</span>
                  <span className='text-muted-foreground'>{r.error ? '规则有误' : r.ok ? '符合，会推送' : '不符合，跳过'}</span>
                </div>
              )
            })}
          </div>
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={props.onClose}>关闭</Button>
          <Button disabled={Boolean(err) || rule === props.rule} onClick={() => props.onApply(rule)}>使用此规则</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

// ---------------- 推送渠道（列表与标签计数同一来源） ----------------
function ChannelsTab(props: { site: Site }) {
  const [detail, setDetail] = useState<{ id: number; name: string; type: number } | null>(null)
  const rows = props.site.channels ?? []
  const count = (st: string) => rows.filter((r) => r.push.status === st).length
  return (
    <>
      <p className='text-muted-foreground text-sm'>
        接收类型的渠道共 {rows.length} 个：已推送 {count('pushed')} · 失败 {count('failed')} · 待推送 {count('pending')} · 已跳过 {count('skipped')}
      </p>
      <StaticDataTable
        data={rows}
        getRowKey={(c) => c.id}
        emptyContent='暂无渠道推送到本站点'
        columns={[
          { id: 'name', header: '渠道', cell: (c) => <button type='button' className='font-medium hover:underline' onClick={() => setDetail({ id: c.id, name: c.name, type: c.type })}>{c.name}</button> },
          { id: 'owner', header: '所属用户', cell: (c) => c.owner_name },
          { id: 'type', header: '类型', cell: (c) => <ChannelTypeTag type={c.type} /> },
          { id: 'tpl', header: '套用模板', cell: (c) => c.push.template_name ?? props.site.templates?.find((t) => t.id === c.push.template_id)?.name ?? '-' },
          { id: 'remote', header: '远程渠道 ID', cell: (c) => (c.push.remote_id ? `#${c.push.remote_id}` : '-') },
          { id: 'status', header: '推送状态', cell: (c) => <span className='flex flex-col items-start gap-1'><PushBadge status={c.push.status} />{c.push.reason && <span className='text-muted-foreground max-w-72 font-mono text-xs break-all'>{c.push.reason}</span>}</span> },
          { id: 'at', header: '最近推送', cell: (c) => <span className='text-muted-foreground text-xs'>{c.push.pushed_at ? formatTimestamp(c.push.pushed_at) : '-'}</span> },
        ]}
      />
      {detail && <PushDetailSheet open onOpenChange={(v) => !v && setDetail(null)} channelId={detail.id} channelName={detail.name} channelType={detail.type} />}
    </>
  )
}

// ---------------- 同步记录（定时任务 + 手动） ----------------
function SyncTab(props: { site: Site }) {
  const logs = useQuery({ queryKey: ['kd-sites', props.site.id, 'sync-logs'], queryFn: () => getSyncLogs(props.site.id, { page_size: 20 }) })
  return (
    <div className='flex flex-col gap-2'>
      <p className='text-muted-foreground text-sm'>
        后台定时任务（gocron）{props.site.status !== 1 ? '已暂停（站点停用）' : props.site.sync_interval ? `每 ${props.site.sync_interval} 分钟` : '已关闭'}从站点回拉渠道状态和已用额度；被站点自动禁用的渠道会在概括页提示。同步间隔在「编辑站点」里修改，也可以点右上角「立即同步」。
      </p>
      <StaticDataTable
        data={logs.data?.items ?? []}
        getRowKey={(l) => l.id}
        emptyContent='暂无同步记录'
        columns={[
          { id: 'at', header: '时间', cell: (l) => <span className='text-muted-foreground text-xs'>{formatTimestamp(l.created_at)}</span> },
          { id: 'trigger', header: '触发', cell: (l) => <StatusBadge label={l.trigger} variant={l.trigger === '定时' ? 'neutral' : 'blue'} size='sm' copyable={false} /> },
          { id: 'result', header: '结果', cell: (l) => (l.success ? <StatusBadge label='成功' variant='success' copyable={false} /> : <StatusBadge label='失败' variant='danger' copyable={false} />) },
          { id: 'n', header: '同步渠道', cell: (l) => <span className='tabular-nums'>{l.channels}</span> },
          { id: 'dis', header: '被站点禁用', cell: (l) => (l.disabled ? <StatusBadge label={String(l.disabled)} variant='warning' copyable={false} /> : <span className='text-muted-foreground'>0</span>) },
          { id: 'quota', header: '新增已用额度', cell: (l) => <span className='tabular-nums text-xs'>{l.used_quota.toLocaleString()}（${(l.used_quota / 500000).toFixed(2)}）</span> },
          { id: 'time', header: '耗时', cell: (l) => <span className='font-mono text-xs'>{l.use_time} ms</span> },
          { id: 'msg', header: '信息', cell: (l) => <span className='text-muted-foreground text-xs'>{l.message}</span> },
        ]}
      />
      <div className='text-right'>
        <Link to='/usage-logs/$section' params={{ section: 'push' }} className='text-primary text-sm hover:underline'>推送日志（创建 / 更新 / 删除）在使用日志中查看 →</Link>
      </div>
    </div>
  )
}
