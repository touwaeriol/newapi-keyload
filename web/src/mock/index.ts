/* Prototype-only: in-browser fake backend for the KeyDispatch UI prototype. */
import axios, { AxiosError, type AxiosAdapter, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'


import * as db from './db'

import { checkBaseUrlRule, DEFAULT_BASE_URL_RULE, validateBaseUrlRule } from '@/features/kd/base-url-rule'

/** Demo accounts shown on the sign-in page. Every seeded user can sign in with DEMO_PASSWORD. */
export const DEMO_PASSWORD = 'demo123'
const SESSION_KEY = 'kd-proto-session'
const sessionUserId = () => Number(localStorage.getItem(SESSION_KEY) || 0)
const me = () => db.users.find((u) => u.id === sessionUserId())
const myId = () => me()?.id ?? 0
const isAdmin = () => (me()?.role ?? 0) >= 10
const setSessionCookie = (on: boolean) => {
  document.cookie = on ? 'new_api_has_session=1; path=/' : 'new_api_has_session=; path=/; max-age=0'
}

setSessionCookie(Boolean(me()))
if (!localStorage.getItem('channels:view-mode')) localStorage.setItem('channels:view-mode', 'table')

const now = () => Math.floor(Date.now() / 1000)
const ok = (data: unknown, extra: Record<string, unknown> = {}) => ({ success: true, message: '', data, ...extra })
const fail = (message: string) => ({ success: false, message })
const httpError = (status: number, message: string) => ({ __status: status, body: { success: false, message } })
const page = <T,>(list: T[], q: URLSearchParams, sizeKey = 'page_size') => {
  const p = Number(q.get('p') || q.get('page') || 1)
  const size = Number(q.get(sizeKey) || q.get('size') || 20)
  return { items: list.slice((p - 1) * size, p * size), total: list.length, page: p, page_size: size }
}
const body = (cfg: InternalAxiosRequestConfig) => {
  if (!cfg.data) return {}
  if (typeof cfg.data === 'string') { try { return JSON.parse(cfg.data) } catch { return {} } }
  return cfg.data
}

function authUser() {
  const u = me()!
  return { id: u.id, username: u.username, display_name: u.display_name, email: u.email, role: u.role, status: 1, group: 'default', quota: u.quota, used_quota: u.used_quota, request_count: u.request_count, permissions: { /* prototype: suppliers reuse the channel page for their own channels */ admin_permissions: { channel: { read: true, operate: true, write: true, sensitive_write: true, secret_view: false } } } }
}

export function supplierName(id: number) {
  return db.users.find((u) => u.id === id)?.display_name ?? `#${id}（已删除）`
}
export function siteName(id: number) {
  return db.sites.find((s) => s.id === id)?.name ?? `#${id}（已删除站点）`
}

/** empty input (null / '' / undefined) = the supplier left it blank; 0 is a real value */
const numOrNull = (v: unknown) => (v == null || v === '' ? null : Number(v))

function toChannel(c: db.KdChannel) {
  return {
    id: c.id, type: c.type, key: '', openai_organization: '', test_model: c.test_model ?? '', status: c.status, name: c.name, weight: c.weight,
    created_time: c.created_time, test_time: c.test_time, response_time: c.response_time, base_url: c.base_url, other: '', balance: c.balance,
    balance_updated_time: now(), models: c.models, group: c.group, used_quota: c.used_quota, model_mapping: c.model_mapping ?? '', status_code_mapping: '',
    priority: c.priority, auto_ban: 1, other_info: '', tag: c.tag, setting: '', param_override: '', header_override: '', remark: c.remark,
    max_input_tokens: 0, settings: '{}',
    channel_info: { is_multi_key: c.multi_key_size > 1, multi_key_size: c.multi_key_size, multi_key_polling_index: 0, multi_key_mode: 'random' },
  }
}
const visibleChannels = () => (isAdmin() ? db.channels : db.channels.filter((c) => c.supplier_id === myId()))
const canSee = (c: db.KdChannel) => isAdmin() || c.supplier_id === myId()

// ---------- automatic push planning ----------
const SITE_DISABLED = '站点已停用（暂停推送和同步，已推送的远程渠道保留）'
/** empty rule = the default rule */
export const ruleOf = (s: db.Site, type: number) => (s.type_rules[type] ?? '').trim() || DEFAULT_BASE_URL_RULE
const templateFor = (siteId: number, type: number) => db.templates.find((t) => t.site_id === siteId && t.type === type) ?? null

export interface PlanItem { site_id: number; site_name: string; eligible: boolean; reason: string; template_id: number | null; template_name: string | null; rule: string }
/** Every site that accepts the channel type is a target; ineligible ones carry the reason. */
export function planPush(type: number, baseUrl: string): PlanItem[] {
  return db.sites
    .filter((s) => s.channel_types.includes(type))
    .map((s) => {
      const rule = ruleOf(s, type)
      const tpl = templateFor(s.id, type)
      let reason = ''
      if (s.status !== 1) reason = SITE_DISABLED
      else {
        const r = checkBaseUrlRule(rule, baseUrl)
        if (r.error) reason = `站点规则有误：${r.error}`
        else if (!r.ok) reason = `不符合站点规则：${rule}`
      }
      return { site_id: s.id, site_name: s.name, eligible: !reason, reason, template_id: tpl?.id ?? null, template_name: tpl?.name ?? null, rule }
    })
}

// ---------- field merge: supplier first, the template only fills empty fields ----------
const MERGE_FIELDS: [keyof db.SiteTemplate & keyof db.KdChannel | 'model_mapping' | 'test_model', string][] = [
  ['models', '模型'], ['group', '分组'], ['model_mapping', '模型映射'], ['priority', '优先级'], ['weight', '权重'], ['tag', '标签'], ['test_model', '测试模型'],
]
// supplier first: anything the supplier filled in wins, 0 and the group `default` included; the template only fills null / empty strings
const isEmptyField = (_k: string, v: unknown) => v == null || v === ''
export function mergeFields(c: db.KdChannel, tpl: db.SiteTemplate | null) {
  return MERGE_FIELDS.map(([k, label]) => {
    const mine = (c as unknown as Record<string, unknown>)[k]
    const theirs = tpl ? (tpl as unknown as Record<string, unknown>)[k] : undefined
    if (!isEmptyField(k, mine)) return { key: k, label, value: String(mine), source: 'supplier' as const }
    if (!isEmptyField(k, theirs)) return { key: k, label, value: String(theirs), source: 'template' as const }
    return { key: k, label, value: k === 'group' ? 'default' : '', source: 'empty' as const }
  })
}

function pushOut(c: db.KdChannel, p: db.PushRecord) {
  const tpl = db.templates.find((t) => t.id === p.template_id) ?? null
  return { ...p, site_name: siteName(p.site_id), site_type: db.sites.find((x) => x.id === p.site_id)?.site_type ?? 'new-api', template_name: tpl?.name ?? null, fields: mergeFields(c, tpl) }
}

const logPush = (c: db.KdChannel, siteId: number, action: string, trigger: string, success: boolean, message: string) =>
  db.pushLogs.unshift({ id: db.ids.log++, created_at: now(), channel_id: c.id, channel_name: c.name, supplier_id: c.supplier_id, site_id: siteId, action, trigger, success, use_time: 180 + Math.floor(Math.random() * 400), message })

/** Push one record to its site (create when there is no remote channel yet, else update). */
function doPush(c: db.KdChannel, p: db.PushRecord, trigger: '自动' | '手动重试') {
  const s = db.sites.find((x) => x.id === p.site_id)
  const action = p.remote_id ? '更新渠道' : '创建渠道'
  p.reason = ''
  p.withdrawn = false
  p.pending_sync = false
  p.template_id = templateFor(p.site_id, c.type)?.id ?? null
  if (!s) return
  if (s.conn_status !== 'ok') { p.status = 'failed'; p.reason = `连接超时（10s）：${s.base_url.replace('https://', '')}` }
  else if (!c.models && !templateFor(p.site_id, c.type)?.models) { p.status = 'failed'; p.reason = `站点「${s.name}」该类型的模板没有模型，且渠道未填写模型列表` }
  else { p.status = 'pushed'; p.remote_id = p.remote_id ?? 3800 + Math.floor(Math.random() * 200); p.remote_status = 'enabled'; p.last_synced_at = now() }
  p.pushed_at = now()
  logPush(c, p.site_id, action, trigger, p.status === 'pushed', p.status === 'pushed' ? `OK，远程渠道 #${p.remote_id}` : p.reason)
}

const siteTypeOf = (siteId: number) => db.sites.find((x) => x.id === siteId)?.site_type ?? 'new-api'
const canDeleteRemote = (siteType: string) => siteType !== 'mangoglow'
const DELETING_MSG = '渠道正在删除（或删除部分失败），不能推送、编辑或重试；请先在推送详情里「重试删除」'

/**
 * Take the remote channel of a record down (rule no longer met / site stopped accepting the type / admin withdrew it).
 * Sites that cannot delete channels (mangoglow) get the remote channel disabled + archived instead: remote_id is kept.
 */
function removeRemote(c: db.KdChannel, p: db.PushRecord, trigger: string, why: string) {
  if (!p.remote_id) return
  p.pending_sync = false
  if (!canDeleteRemote(siteTypeOf(p.site_id))) {
    if (p.remote_status === 'archived') return
    p.remote_status = 'archived'
    logPush(c, p.site_id, '禁用并归档', trigger, true, `${why}；${siteTypeOf(p.site_id)} 不支持删除渠道，已禁用并归档远程渠道 #${p.remote_id}`)
    return
  }
  logPush(c, p.site_id, '删除渠道', trigger, true, `${why}，已删除远程渠道 #${p.remote_id}`)
  p.remote_id = null; p.remote_status = undefined; p.remote_status_reason = undefined
}

/**
 * Re-evaluate one channel against all sites: new eligible sites get pushed, records that
 * are no longer eligible become "skipped" (remote channel deleted, or archived on mangoglow). Withdrawn records stay.
 * `pushAll` also re-pushes already pushed records (used after the channel itself changed).
 * Channels that are being deleted are never touched.
 */
function syncChannel(c: db.KdChannel, opts: { pushAll: boolean }) {
  if (c.deleting) return
  const plan = planPush(c.type, c.base_url)
  const next: db.PushRecord[] = []
  for (const it of plan) {
    const existing = c.pushes.find((x) => x.site_id === it.site_id)
    const p = existing ?? { site_id: it.site_id, template_id: it.template_id, status: 'pending' as const, remote_id: null, reason: '', pushed_at: 0 }
    next.push(p)
    if (p.withdrawn) continue
    if (!it.eligible) {
      // a disabled site only pauses pushing: remote channels already there stay untouched;
      // edits made meanwhile are marked "待同步" and pushed once the site is enabled again
      if (it.reason === SITE_DISABLED && p.remote_id) { if (opts.pushAll) p.pending_sync = true; continue }
      removeRemote(c, p, '自动', it.reason)
      p.status = 'skipped'; p.reason = it.reason; p.template_id = it.template_id
      continue
    }
    // channel changed: push everywhere; site changed: sites that just became eligible + pending / stale ones
    const becameEligible = !existing || existing.status === 'skipped' || existing.status === 'pending' || Boolean(existing.pending_sync)
    if (opts.pushAll || becameEligible) doPush(c, p, '自动')
  }
  // sites that stopped accepting this type: delete remote channels (archived ones on mangoglow keep their record)
  c.pushes.filter((p) => !next.includes(p)).forEach((p) => {
    removeRemote(c, p, '自动', '站点不再接收该渠道类型')
    if (p.remote_id) { p.status = 'skipped'; p.reason = '站点不再接收该渠道类型（远程已禁用归档）'; next.push(p) }
  })
  c.pushes = next
}

// Seed normalisation: make the seeded push records match the planning rules (no remote calls).
for (const c of db.channels) {
  const plan = planPush(c.type, c.base_url)
  c.pushes = plan.map((it) => {
    const p = c.pushes.find((x) => x.site_id === it.site_id) ?? { site_id: it.site_id, template_id: it.template_id, status: 'pending' as const, remote_id: null, reason: '', pushed_at: 0 }
    p.template_id = it.template_id
    if (!it.eligible && !(it.reason === SITE_DISABLED && p.remote_id)) { p.status = 'skipped'; p.reason = it.reason; p.remote_id = null }
    return p
  })
}

type Handler = (m: RegExpMatchArray, q: URLSearchParams, cfg: InternalAxiosRequestConfig) => unknown
const routes: [string, RegExp, Handler][] = []
const on = (method: string, re: RegExp, h: Handler) => routes.push([method, re, h])

// ---------- auth / status ----------
const bundle = () => {
  const t = now()
  return { access_token: 'proto-' + myId(), token_type: 'Bearer', access_expires_at: t + 86400, user: authUser(), session: { sid: 'proto-' + myId(), current: true, login_method: 'password', ip: '127.0.0.1', user_agent: 'proto', created_at: t, last_active_at: t, expires_at: t + 86400 } }
}
on('post', /^\/api\/user\/auth\/refresh$/, () => (me() ? ok(bundle()) : httpError(401, '未登录')))
on('post', /^\/api\/user\/login$/, (_m, _q, cfg) => {
  const b = body(cfg) as { username?: string; password?: string }
  const u = db.users.find((x) => x.username === String(b.username || '').trim())
  if (!u || b.password !== DEMO_PASSWORD) return fail('用户名或密码错误（演示账号：admin 或 acme，密码 ' + DEMO_PASSWORD + '）')
  if (u.status !== 1) return fail('账号已被禁用')
  localStorage.setItem(SESSION_KEY, String(u.id))
  setSessionCookie(true)
  u.last_login_at = now()
  return ok(bundle())
})
on('post', /^\/api\/user\/auth\/logout$/, () => { localStorage.removeItem(SESSION_KEY); setSessionCookie(false); return ok(null) })
on('get', /^\/api\/user\/logout$/, () => { localStorage.removeItem(SESSION_KEY); setSessionCookie(false); return ok(null) })
on('get', /^\/api\/status$/, () => ok({ system_name: 'KeyDispatch', version: '原型 v3', logo: 'logo.png', setup: true, quota_per_unit: 500000, display_in_currency: false, quota_display_type: 'TOKENS', enable_task: false, enable_drawing: false, chats: [], HeaderNavModules: JSON.stringify({ home: false, console: false, pricing: { enabled: false }, rankings: false, docs: false, about: false }), SidebarModulesAdmin: '', docs_link: '', self_use_mode_enabled: true, register_enabled: false, password_login_encryption_enabled: false, passkey_login: false, wechat_login: false, github_oauth: false, demo_site_enabled: false }))
on('get', /^\/api\/setup/, () => ok({ status: true }))
on('get', /^\/api\/user\/self$/, () => ok(authUser()))
on('put', /^\/api\/user\/self$/, () => ok(null))
on('get', /^\/api\/notice$/, () => ok(''))
on('get', /^\/api\/user\/self\/groups$/, () => ok({ default: { desc: '默认分组', ratio: 1 } }))
on('get', /^\/api\/group\/?$/, () => ok(['default', 'vip', 'svip', 'test']))
on('get', /^\/api\/user\/models$/, () => ok([]))
on('get', /^\/api\/perf-metrics/, () => ok({ models: [], groups: [], summary: {} }))
on('get', /^\/api\/uptime/, () => ok([]))
on('get', /^\/api\/token\/?/, (_m, q) => ok(page([], q)))
on('get', /^\/api\/user\/sessions$/, () => ok([]))
on('get', /^\/api\/user\/2fa\/status$/, () => ok({ enabled: false, locked: false, backup_codes_remaining: 0 }))
on('get', /^\/api\/user\/passkey$/, () => ok(null))
on('get', /^\/api\/user\/oauth\/bindings$/, () => ok([]))
on('get', /^\/api\/user\/token$/, () => ok('kd-DEMO-not-a-real-access-token-0000'))

// ---------- channels ----------
on('get', /^\/api\/channel(\/search)?\/?$/, (_m, q) => {
  let list = visibleChannels()
  const kw = q.get('keyword') || ''
  if (kw) list = list.filter((c) => c.name.includes(kw) || String(c.id) === kw || supplierName(c.supplier_id).includes(kw))
  const owner = q.get('owner_id'); if (owner && isAdmin()) list = list.filter((c) => String(c.supplier_id) === owner)
  const type = q.get('type'); if (type) list = list.filter((c) => String(c.type) === type)
  const status = q.get('status')
  if (status === 'enabled' || status === '1') list = list.filter((c) => c.status === 1)
  if (status === 'disabled' || status === '0') list = list.filter((c) => c.status !== 1)
  const group = q.get('group'); if (group) list = list.filter((c) => c.group.split(',').includes(group))
  const type_counts: Record<string, number> = {}
  visibleChannels().forEach((c) => { type_counts[c.type] = (type_counts[c.type] || 0) + 1 })
  return ok({ ...page(list.map(toChannel), q), type_counts })
})
on('get', /^\/api\/channel\/kd_meta$/, () => {
  const out: Record<number, unknown> = {}
  visibleChannels().forEach((c) => { out[c.id] = { owner_id: c.supplier_id, owner_name: supplierName(c.supplier_id), key_masked: c.key, base_url: c.base_url, deleting: c.deleting ?? null, last_synced_at: c.pushes.reduce((a, p) => Math.max(a, p.last_synced_at ?? 0), 0) || null, remote_used_quota: c.pushes.reduce((a, p) => a + (p.remote_used_quota ?? 0), 0), pushes: c.pushes.map((p) => pushOut(c, p)) } })
  return ok(out)
})
// live preview for the channel drawer (with the withdrawn flags of an existing channel): which sites this channel would be pushed to
on('get', /^\/api\/channel\/push_preview$/, (_m, q) => {
  const c = db.channels.find((x) => x.id === Number(q.get('channel_id') || 0))
  return ok(planPush(Number(q.get('type') || 0), q.get('base_url') || '').map((it) => ({ ...it, withdrawn: Boolean(c?.pushes.find((p) => p.site_id === it.site_id)?.withdrawn) })))
})
// manual retry (one site, or every record that is not pushed yet)
on('post', /^\/api\/channel\/(\d+)\/push$/, (m, _q, cfg) => {
  const c = db.channels.find((x) => x.id === Number(m[1])); if (!c || !canSee(c)) return fail('渠道不存在')
  if (c.deleting) return fail(DELETING_MSG)
  const b = body(cfg) as { site_id?: number }
  const plan = planPush(c.type, c.base_url)
  const targets = b.site_id ? c.pushes.filter((p) => p.site_id === b.site_id) : c.pushes.filter((p) => p.status !== 'pushed' && !p.withdrawn)
  if (b.site_id && targets.some((p) => p.withdrawn) && !isAdmin()) return fail('已被管理员撤回，只有管理员可以重新推送')
  for (const p of targets) {
    if (p.withdrawn && !isAdmin()) continue
    const it = plan.find((x) => x.site_id === p.site_id)
    if (it && !it.eligible) { p.status = 'skipped'; p.reason = it.reason; continue }
    doPush(c, p, '手动重试')
  }
  return ok(c.pushes)
})
// admin only: withdraw the channel from one site (deletes the remote channel)
on('delete', /^\/api\/channel\/(\d+)\/push\/(\d+)$/, (m) => {
  if (!isAdmin()) return fail('只有管理员可以撤回')
  const c = db.channels.find((x) => x.id === Number(m[1])); if (!c) return fail('渠道不存在')
  const p = c.pushes.find((x) => x.site_id === Number(m[2])); if (!p) return fail('没有该站点的推送记录')
  if (c.deleting) return fail(DELETING_MSG)
  removeRemote(c, p, '管理员撤回', '管理员撤回')
  p.status = 'skipped'; p.reason = p.remote_id ? '管理员已撤回，远程已禁用归档（点「重新推送」可恢复）' : '管理员已撤回（点「重新推送」可恢复）'; p.withdrawn = true
  return ok(null)
})
on('get', /^\/api\/channel\/(\d+)$/, (m) => { const c = db.channels.find((x) => x.id === Number(m[1])); return c && canSee(c) ? ok({ ...toChannel(c), key: '' }) : fail('渠道不存在') })
// create: new-api's three key modes — single / batch (one channel per key) / multi_to_single (one channel, many keys)
on('post', /^\/api\/channel\/?$/, (_m, _q, cfg) => {
  const b = body(cfg) as Record<string, unknown> & { channel?: Record<string, unknown>; mode?: string }
  const ch = (b.channel || b) as Record<string, unknown>
  const mode = String(b.mode || 'single')
  const keys = String(ch.key || '').split('\n').map((k) => k.trim()).filter(Boolean)
  const owner = me()!
  const mask = (k?: string) => (k ? k.slice(0, 6) + '••••' + k.slice(-4) : 'sk-••••NEW1')
  const make = (key: string | undefined, multi: number): db.KdChannel => ({
    id: db.ids.channel++, type: Number(ch.type || 1), name: String(ch.name || `${owner.username}-${db.ids.channel}`), key: mask(key),
    status: 1, supplier_id: owner.id, group: Array.isArray(ch.group) ? ch.group.join(',') : String(ch.group || 'default'), models: String(ch.models || ''),
    priority: numOrNull(ch.priority), weight: numOrNull(ch.weight), tag: String(ch.tag || ''), used_quota: 0, balance: 0, created_time: now(), response_time: 0,
    test_time: 0, remark: String(ch.remark || ''), base_url: String(ch.base_url || ''), multi_key_size: multi, model_mapping: String(ch.model_mapping || ''), test_model: String(ch.test_model || ''), pushes: [],
  })
  const created = mode === 'batch' ? keys.map((k) => make(k, 0)) : [make(keys[0], mode === 'multi_to_single' && keys.length > 1 ? keys.length : 0)]
  created.forEach((c) => { db.channels.unshift(c); syncChannel(c, { pushAll: true }) })
  return ok(created.length === 1 ? toChannel(created[0]) : created.map(toChannel))
})
on('put', /^\/api\/channel\/?$/, (_m, _q, cfg) => {
  const b = body(cfg) as Record<string, unknown>
  const c = db.channels.find((x) => x.id === Number(b.id)); if (!c || !canSee(c)) return fail('渠道不存在')
  if (c.deleting) return fail(DELETING_MSG)
  for (const k of ['name', 'group', 'models', 'tag', 'remark', 'base_url', 'model_mapping', 'test_model'] as const) if (typeof b[k] === 'string') (c as unknown as Record<string, unknown>)[k] = b[k]
  if (Array.isArray(b.group)) c.group = (b.group as string[]).join(',')
  for (const k of ['priority', 'weight'] as const) if (k in b) c[k] = numOrNull(b[k])
  for (const k of ['status', 'type'] as const) if (b[k] != null) (c as unknown as Record<string, unknown>)[k] = Number(b[k])
  syncChannel(c, { pushAll: true })
  return ok(toChannel(c))
})
// ---------- delete: remote first, site by site; local only after every remote channel is gone ----------
/** Try to delete the remote channel on one site. */
function deleteRemoteOn(c: db.KdChannel, p: db.PushRecord): { ok: boolean; message: string } {
  if (!p.remote_id) return { ok: true, message: '该站点没有远程渠道，无需删除' }
  const s = db.sites.find((x) => x.id === p.site_id)
  if (!s) { p.remote_id = null; return { ok: true, message: '站点已删除' } }
  if (s.conn_status !== 'ok') {
    logPush(c, p.site_id, '删除渠道', '用户删除', false, `连接超时（10s）：${s.base_url.replace('https://', '')}`)
    return { ok: false, message: `连接超时（10s），远程渠道 #${p.remote_id} 未删除，可稍后重试` }
  }
  if (!canDeleteRemote(s.site_type)) {
    p.remote_status = 'archived'
    logPush(c, p.site_id, '删除渠道', '用户删除', false, `${s.site_type} 不支持删除渠道，已改为禁用并归档远程渠道 #${p.remote_id}`)
    return { ok: false, message: `该站点不支持删除，远程渠道 #${p.remote_id} 已禁用归档；需要站点管理员在后台硬删除后再重试` }
  }
  logPush(c, p.site_id, '删除渠道', '用户删除', true, `渠道删除，已删除远程渠道 #${p.remote_id}`)
  p.remote_id = null; p.remote_status = undefined; p.remote_status_reason = undefined; p.status = 'skipped'; p.reason = '远程渠道已删除（等待删除本地渠道）'
  return { ok: true, message: '已删除远程渠道' }
}
function finishDelete(c: db.KdChannel, failures: string[]) {
  const left = c.pushes.filter((p) => p.remote_id)
  if (!left.length) { db.channels.splice(db.channels.indexOf(c), 1); return true }
  c.deleting = { state: 'partial_failed', reason: failures.length ? failures.join('；') : `还有 ${left.length} 个站点的远程渠道未删除：${left.map((p) => siteName(p.site_id)).join('、')}`, at: now() }
  return false
}
const deleteChannel = (id: number): { deleted: boolean; message: string } => {
  const c = db.channels.find((x) => x.id === id)
  if (!c || !canSee(c)) return { deleted: false, message: '渠道不存在' }
  c.deleting = { state: 'deleting', reason: '', at: now() }
  const failures: string[] = []
  c.pushes.filter((p) => p.remote_id).forEach((p) => { const r = deleteRemoteOn(c, p); if (!r.ok) failures.push(`${siteName(p.site_id)}：${r.message}`) })
  const deleted = finishDelete(c, failures)
  return { deleted, message: deleted ? '' : `部分站点删除失败，本地渠道已保留：${failures.join('；')}` }
}
on('post', /^\/api\/channel\/(\d+)\/kd_delete\/start$/, (m) => {
  const c = db.channels.find((x) => x.id === Number(m[1])); if (!c || !canSee(c)) return fail('渠道不存在')
  c.deleting = { state: 'deleting', reason: '', at: now() }
  return ok(c.pushes.filter((p) => p.remote_id).map((p) => ({ site_id: p.site_id, site_name: siteName(p.site_id), remote_id: p.remote_id })))
})
on('post', /^\/api\/channel\/(\d+)\/kd_delete\/site$/, (m, _q, cfg) => {
  const c = db.channels.find((x) => x.id === Number(m[1])); if (!c || !canSee(c)) return fail('渠道不存在')
  const p = c.pushes.find((x) => x.site_id === Number((body(cfg) as { site_id?: number }).site_id))
  if (!p) return ok({ ok: true, message: '没有推送记录' })
  return ok(deleteRemoteOn(c, p))
})
on('post', /^\/api\/channel\/(\d+)\/kd_delete\/finish$/, (m, _q, cfg) => {
  const c = db.channels.find((x) => x.id === Number(m[1])); if (!c || !canSee(c)) return fail('渠道不存在')
  const deleted = finishDelete(c, ((body(cfg) as { failures?: string[] }).failures) ?? [])
  return ok({ deleted, deleting: c.deleting ?? null })
})
on('delete', /^\/api\/channel\/(\d+)\/?$/, (m) => { const r = deleteChannel(Number(m[1])); return r.deleted ? ok(null) : fail(r.message) })
// batch set tag: only touches `tag` (synced to the sites like any edit); channels being deleted are refused
on('post', /^\/api\/channel\/batch\/tag\/?$/, (_m, _q, cfg) => {
  const b = body(cfg) as { ids?: number[]; tag?: string | null }
  const chs = (b.ids || []).map((id) => db.channels.find((x) => x.id === Number(id))).filter((c): c is db.KdChannel => Boolean(c && canSee(c)))
  const frozen = chs.filter((c) => c.deleting)
  if (frozen.length) return fail(`${frozen.map((c) => c.name).join('、')}：${DELETING_MSG}`)
  chs.forEach((c) => { c.tag = String(b.tag ?? ''); syncChannel(c, { pushAll: true }) })
  return ok(chs.length)
})
on('post', /^\/api\/channel\/batch\/?$/, (_m, _q, cfg) => { const b = body(cfg) as { ids?: number[] }; const rs = (b.ids || []).map(deleteChannel); const n = rs.filter((r) => r.deleted).length; return n === rs.length ? ok(n) : fail(`已删除 ${n} 个；${rs.length - n} 个渠道有站点删除失败，本地已保留并标记「部分失败」，可在推送详情里重试删除`) })
on('get', /^\/api\/channel\/test\/(\d+)/, () => ok(null, { time: 0.8 }))
on('get', /^\/api\/channel\/update_balance\/(\d+)/, () => ok(null, { balance: 12.3 }))
on('get', /^\/api\/channel\/ops$/, () => ok({ retry_times: 2 }))
on('get', /^\/api\/channel\/models(_enabled)?$/, () => ok([]))
on('get', /^\/api\/channel\/tag\/models/, () => ok(''))
on('get', /^\/api\/prefill_group/, () => ok([]))

// ---------- users ----------
const toUser = (u: db.KdUser) => ({ ...u, aff_code: '', aff_count: 0, aff_quota: 0, aff_history_quota: 0, inviter_id: 0, updated_at: u.created_at })
on('get', /^\/api\/user\/(search)?\/?$/, (_m, q) => {
  if (!isAdmin()) return fail('无权访问')
  let list = db.users
  const kw = q.get('keyword') || ''
  if (kw) list = list.filter((u) => u.username.includes(kw) || u.display_name.includes(kw) || u.email.includes(kw))
  const role = q.get('role'); if (role) list = list.filter((u) => String(u.role) === role)
  const status = q.get('status'); if (status) list = list.filter((u) => String(u.status) === status)
  return ok(page(list.map(toUser), q))
})
on('get', /^\/api\/user\/(\d+)$/, (m) => { const u = db.users.find((x) => x.id === Number(m[1])); return u ? ok(toUser(u)) : fail('用户不存在') })
on('get', /^\/api\/user\/(\d+)\/oauth\/bindings$/, () => ok([]))
on('post', /^\/api\/user\/?$/, (_m, _q, cfg) => {
  const b = body(cfg) as Record<string, unknown>
  db.users.push({ id: db.ids.user++, username: String(b.username || 'new'), display_name: String(b.display_name || b.username || '新供应商'), email: '', role: Number(b.role || 1), status: 1, group: 'default', quota: 0, used_quota: 0, request_count: 0, created_at: now(), last_login_at: 0, remark: String(b.remark || '') })
  return ok(null)
})
on('put', /^\/api\/user\/?$/, (_m, _q, cfg) => {
  const b = body(cfg) as Record<string, unknown>
  const u = db.users.find((x) => x.id === Number(b.id)); if (!u) return fail('用户不存在')
  if (typeof b.display_name === 'string') u.display_name = b.display_name
  if (typeof b.remark === 'string') u.remark = b.remark
  if (b.role != null) u.role = Number(b.role)
  return ok(null)
})
on('delete', /^\/api\/user\/(\d+)\/?$/, (m) => {
  const id = Number(m[1])
  if (id === 1 || id === 2) return fail('原型演示账号不能删除')
  const i = db.users.findIndex((x) => x.id === id); if (i >= 0) db.users.splice(i, 1)
  return ok(null)
})
on('post', /^\/api\/user\/manage$/, (_m, _q, cfg) => {
  const b = body(cfg) as { id: number; action: string }
  const u = db.users.find((x) => x.id === b.id); if (!u) return fail('用户不存在')
  if (b.action === 'disable') u.status = 2
  if (b.action === 'enable') u.status = 1
  if (b.action === 'promote') u.role = 10
  if (b.action === 'demote') u.role = 1
  if (b.action === 'delete') { if (u.id === 1 || u.id === 2) return fail('原型演示账号不能删除'); db.users.splice(db.users.indexOf(u), 1) }
  return ok(toUser(u))
})
const options: Record<string, string> = { SystemName: 'KeyDispatch', Logo: 'logo.png', ServerAddress: 'https://keydispatch.example', Footer: '', Notice: '', PasswordLoginEnabled: 'true', PasswordRegisterEnabled: 'false', RegisterEnabled: 'false', EmailVerificationEnabled: 'false', TurnstileCheckEnabled: 'false', SelfUseModeEnabled: 'true', DemoSiteEnabled: 'false' }
on('get', /^\/api\/option\/?$/, () => ok(Object.entries(options).map(([key, value]) => ({ key, value }))))
on('put', /^\/api\/option\/?$/, (_m, _q, cfg) => { const b = body(cfg) as { key?: string; value?: unknown }; if (b.key) options[b.key] = String(b.value ?? ''); return ok(null) })
on('get', /^\/api\/authz\/catalog$/, () => ok({ resources: [] }))

// ---------- usage logs (from sites) ----------
const visibleUsage = () => (isAdmin() ? db.usageLogs : db.usageLogs.filter((l) => l.user_id === myId()))
function filterUsage(q: URLSearchParams) {
  let list = visibleUsage()
  const st = Number(q.get('start_timestamp') || 0); const et = Number(q.get('end_timestamp') || 0)
  if (st) list = list.filter((l) => l.created_at >= st)
  if (et) list = list.filter((l) => l.created_at <= et)
  const model = q.get('model_name'); if (model) list = list.filter((l) => l.model_name.includes(model))
  const ch = q.get('channel'); if (ch) list = list.filter((l) => String(l.channel) === ch)
  const un = q.get('username'); if (un) list = list.filter((l) => l.username.includes(un))
  const tk = q.get('token_name'); if (tk) list = list.filter((l) => l.token_name.includes(tk))
  return list
}
on('get', /^\/api\/log(\/self)?\/stat/, (_m, q) => { const list = filterUsage(q); return ok({ quota: list.reduce((a, l) => a + l.quota, 0), rpm: 12, tpm: 18230 }) })
on('get', /^\/api\/log(\/self)?\/?$/, (_m, q) => ok(page(filterUsage(q), q)))
on('get', /^\/api\/(mj|task)(\/self)?/, (_m, q) => ok(page([], q)))
on('get', /^\/api\/data/, () => ok([]))

// ---------- KeyDispatch: push logs ----------
on('get', /^\/api\/push_log\/?$/, (_m, q) => {
  let list = isAdmin() ? db.pushLogs : db.pushLogs.filter((l) => l.supplier_id === myId())
  const st = Number(q.get('start_timestamp') || 0); const et = Number(q.get('end_timestamp') || 0)
  if (st) list = list.filter((l) => l.created_at >= st)
  if (et) list = list.filter((l) => l.created_at <= et)
  const kw = q.get('keyword'); if (kw) list = list.filter((l) => l.channel_name.includes(kw))
  const site = q.get('site_id'); if (site) list = list.filter((l) => String(l.site_id) === site)
  const sup = q.get('supplier_id'); if (sup) list = list.filter((l) => String(l.supplier_id) === sup)
  const action = q.get('action'); if (action) list = list.filter((l) => l.action === action)
  const trigger = q.get('trigger'); if (trigger) list = list.filter((l) => l.trigger === trigger)
  const result = q.get('result'); if (result) list = list.filter((l) => (result === 'success') === l.success)
  return ok({ ...page(list.map((l) => ({ ...l, site_name: siteName(l.site_id), supplier_name: supplierName(l.supplier_id) })), q), stats: { total: list.length, success: list.filter((l) => l.success).length } })
})

// ---------- KeyDispatch: overview ----------
on('get', /^\/api\/kd\/overview$/, () => {
  const chs = visibleChannels()
  const pushes = chs.flatMap((c) => c.pushes)
  const factor = isAdmin() ? 1 : 0.38
  return ok({
    channels: chs.length, enabled: chs.filter((c) => c.status === 1).length, suppliers: db.users.filter((u) => u.role === 1).length,
    pushed: pushes.filter((p) => p.status === 'pushed').length, failed: pushes.filter((p) => p.status === 'failed').length,
    pending: pushes.filter((p) => p.status === 'pending').length,
    // used quota pulled from the sites by the scheduled sync (display only: no limits, no auto-disable)
    used: pushes.reduce((a, p) => a + (p.remote_used_quota ?? 0), 0), quota_per_unit: 500000,
    last_synced_at: pushes.reduce((a, p) => Math.max(a, p.last_synced_at ?? 0), 0),
    deleting: chs.filter((c) => c.deleting).map((c) => ({ channel_id: c.id, channel_name: c.name, state: c.deleting!.state, reason: c.deleting!.reason })),
    site_disabled: chs.flatMap((c) => c.pushes.filter((p) => p.remote_status === 'disabled_by_site').map((p) => ({ channel_id: c.id, channel_name: c.name, owner_name: supplierName(c.supplier_id), site_id: p.site_id, site_name: siteName(p.site_id), reason: p.remote_status_reason ?? '站点自动禁用', synced_at: p.last_synced_at ?? 0 }))),
    sites: db.sites.filter((s) => isAdmin() || chs.some((c) => c.pushes.some((p) => p.site_id === s.id && p.status === 'pushed'))).map((s) => ({ ...siteOut(s), my_channels: chs.filter((c) => c.pushes.some((p) => p.site_id === s.id && p.status === 'pushed')).length })),
    failures: chs.flatMap((c) => c.pushes.filter((p) => p.status === 'failed').map((p) => ({ channel_id: c.id, channel_name: c.name, site_id: p.site_id, site_name: siteName(p.site_id), reason: p.reason }))),
    // one series per site that still exists (legend comes from the data, not hard-coded)
    site_series: db.sites.filter((s) => isAdmin() || chs.some((c) => c.pushes.some((p) => p.site_id === s.id && p.status === 'pushed'))).map((s) => ({ key: `s${s.id}`, name: s.name })),
    days: db.days.map((d) => {
      const per: Record<string, number> = {}
      db.sites.forEach((s) => { const base = ({ 1: d.s1, 2: d.s2, 3: d.s3 } as Record<number, number>)[s.id] ?? Math.round(d.s1 * 0.18); per[`s${s.id}`] = Math.round(base * factor) })
      return { date: d.date, success: Math.round(d.success * factor), failed: Math.round(d.failed * factor), ...per }
    }),
  })
})

// ---------- KeyDispatch: sites & templates ----------
const siteChannels = (s: db.Site) =>
  db.channels.filter((c) => c.pushes.some((p) => p.site_id === s.id)).map((c) => {
    const p = c.pushes.find((x) => x.site_id === s.id)!
    return { id: c.id, name: c.name, type: c.type, owner_id: c.supplier_id, owner_name: supplierName(c.supplier_id), push: { ...p, site_name: s.name } }
  })
const siteOut = (s: db.Site) => {
  const chs = siteChannels(s)
  return { ...s, next_sync_at: s.status === 1 && s.sync_interval ? s.last_sync_at + s.sync_interval * 60 : 0, type_rules: Object.fromEntries(s.channel_types.map((t) => [t, ruleOf(s, t)])), template_count: db.templates.filter((t) => t.site_id === s.id).length, pushed_channels: chs.filter((c) => c.push.status === 'pushed').length, target_channels: chs.length }
}
on('get', /^\/api\/kd\/site_names$/, () => ok(db.sites.map((s) => ({ id: s.id, name: s.name }))))
on('get', /^\/api\/site\/?$/, (_m, q) => {
  // suppliers may read the minimal list (for push target selection)
  let list = db.sites
  const kw = q.get('keyword'); if (kw) list = list.filter((s) => s.name.includes(kw) || s.base_url.includes(kw))
  const status = q.get('status'); if (status) list = list.filter((s) => String(s.status) === status)
  return ok(page(list.map(siteOut), q))
})
on('get', /^\/api\/site\/templates$/, () => ok(db.templates))
on('get', /^\/api\/site\/(\d+)$/, (m) => { const s = db.sites.find((x) => x.id === Number(m[1])); return s ? ok({ ...siteOut(s), templates: db.templates.filter((t) => t.site_id === s.id), channels: siteChannels(s) }) : fail('站点不存在') })
on('post', /^\/api\/site\/?$/, (_m, _q, cfg) => {
  const b = body(cfg) as Record<string, unknown>
  const pw = b.auth_type === 'password'
  const s: db.Site = { id: db.ids.site++, name: String(b.name || '新站点'), site_type: String(b.site_type || 'new-api'), base_url: String(b.base_url || ''), auth_type: pw ? 'password' : 'token', credential_masked: pw ? '' : 'nak-••••••••••••' + String(b.credential || 'xxxx').slice(-4), credential_user_id: pw ? '' : String(b.credential_user_id || '1'), login_username: pw ? String(b.login_username || '') : '', password_masked: pw ? '••••••••' : '', sync_interval: Number(b.sync_interval ?? 10), status: b.status === 2 ? 2 : 1, conn_status: 'ok', latency: 120, sync_status: 'synced', last_sync_at: now(), remote_channel_count: 0, channel_types: [], type_rules: {}, remark: String(b.remark || ''), created_at: now() }
  db.sites.push(s)
  return ok(siteOut(s))
})
on('put', /^\/api\/site\/?$/, (_m, _q, cfg) => {
  const b = body(cfg) as Record<string, unknown>
  const s = db.sites.find((x) => x.id === Number(b.id)); if (!s) return fail('站点不存在')
  // snapshot BEFORE applying any change (status included), so enabling / disabling re-evaluates too
  const before = JSON.stringify([s.status, s.channel_types, s.type_rules])
  for (const k of ['name', 'base_url', 'remark', 'credential_user_id', 'site_type', 'login_username'] as const) if (typeof b[k] === 'string') (s as unknown as Record<string, unknown>)[k] = b[k]
  if (b.status != null) s.status = Number(b.status)
  if (b.sync_interval != null) s.sync_interval = Number(b.sync_interval)
  if (b.auth_type === 'token' || b.auth_type === 'password') {
    if (b.auth_type !== s.auth_type) { s.credential_masked = ''; s.password_masked = '' }
    s.auth_type = b.auth_type
  }
  if (s.auth_type === 'password' && typeof b.password === 'string' && b.password) s.password_masked = '••••••••'
  if (Array.isArray(b.channel_types)) s.channel_types = (b.channel_types as number[]).map(Number)
  if (b.type_rules && typeof b.type_rules === 'object') {
    const rules = b.type_rules as Record<string, string>
    for (const [k, v] of Object.entries(rules)) { const err = validateBaseUrlRule(v); if (err) return fail(`${k} 的 Base URL 规则有误：${err}`) }
    s.type_rules = Object.fromEntries(Object.entries(rules).map(([k, v]) => [Number(k), v]))
  }
  if (s.auth_type === 'token' && typeof b.credential === 'string' && b.credential) s.credential_masked = 'nak-••••••••••••' + b.credential.slice(-4)
  // accepted types / rules / status changed: re-evaluate every channel (automatic push).
  // Disabling only pauses pushing + syncing (remote channels stay); enabling pushes the pending ones.
  if (before !== JSON.stringify([s.status, s.channel_types, s.type_rules])) db.channels.forEach((c) => syncChannel(c, { pushAll: false }))
  return ok(siteOut(s))
})
on('delete', /^\/api\/site\/(\d+)$/, (m) => {
  const id = Number(m[1])
  const i = db.sites.findIndex((x) => x.id === id); if (i >= 0) db.sites.splice(i, 1)
  for (let k = db.templates.length - 1; k >= 0; k--) if (db.templates[k].site_id === id) db.templates.splice(k, 1)
  db.channels.forEach((c) => { c.pushes = c.pushes.filter((p) => p.site_id !== id) })
  for (let k = db.pushLogs.length - 1; k >= 0; k--) if (db.pushLogs[k].site_id === id) db.pushLogs.splice(k, 1)
  return ok(null)
})
on('post', /^\/api\/site\/(\d+)\/test$/, (m) => {
  const s = db.sites.find((x) => x.id === Number(m[1])); if (!s) return fail('站点不存在')
  // token: GET /api/status + an admin API with Authorization + New-Api-User; password: POST /api/user/login → session
  const good = s.id !== 3
  s.conn_status = good ? 'ok' : 'fail'; s.latency = good ? 100 + Math.floor(Math.random() * 300) : 0
  return good ? ok({ latency: s.latency, version: 'v0.9.x', remote_channel_count: s.remote_channel_count }) : fail('连接超时（10s）')
})
on('post', /^\/api\/site\/test$/, () => ok({ latency: 142, version: 'v0.9.x', remote_channel_count: 128 }))
/** One sync run (the scheduled gocron job does the same every sync_interval minutes). */
function runSync(s: db.Site, trigger: '定时' | '手动') {
  const t = now()
  const okConn = s.conn_status === 'ok'
  const recs = db.channels.flatMap((c) => c.pushes.filter((p) => p.site_id === s.id && p.remote_id).map((p) => ({ c, p })))
  let used = 0
  if (okConn) recs.forEach(({ p }) => { const d = Math.floor(Math.random() * 4000); p.remote_used_quota = (p.remote_used_quota ?? 0) + d; used += d; p.last_synced_at = t })
  const disabled = recs.filter(({ p }) => p.remote_status === 'disabled_by_site').length
  db.syncLogs.unshift({ id: db.ids.sync++, site_id: s.id, created_at: t, trigger, success: okConn, channels: okConn ? recs.length : 0, disabled: okConn ? disabled : 0, used_quota: used, use_time: 300 + Math.floor(Math.random() * 900), message: okConn ? (disabled ? `已回拉渠道状态和已用额度；有 ${disabled} 个渠道被站点禁用` : '已回拉渠道状态和已用额度') : '连接超时（10s），下次定时同步重试' })
  s.last_sync_at = t; s.sync_status = okConn ? 'synced' : 'failed'
  return okConn
}
on('post', /^\/api\/site\/(\d+)\/sync$/, (m) => {
  const s = db.sites.find((x) => x.id === Number(m[1])); if (!s) return fail('站点不存在')
  if (s.status !== 1) return fail('站点已停用，同步已暂停')
  return runSync(s, '手动') ? ok(siteOut(s)) : fail('同步失败：站点无法连接')
})
on('get', /^\/api\/site\/(\d+)\/sync_logs$/, (m, q) => ok(page(db.syncLogs.filter((l) => l.site_id === Number(m[1])), q)))
on('post', /^\/api\/site\/(\d+)\/template$/, (m, _q, cfg) => {
  const b = body(cfg) as Partial<db.SiteTemplate>
  if (db.templates.some((x) => x.site_id === Number(m[1]) && x.type === Number(b.type))) return fail('该渠道类型已有模板，每种类型只能有一个模板，请直接编辑')
  const t = { ...b, id: db.ids.template++, site_id: Number(m[1]), is_default: true } as db.SiteTemplate
  db.templates.push(t)
  return ok(t)
})
on('put', /^\/api\/site\/(\d+)\/template$/, (_m, _q, cfg) => {
  const b = body(cfg) as Partial<db.SiteTemplate>
  const t = db.templates.find((x) => x.id === Number(b.id)); if (!t) return fail('模板不存在')
  if (b.type != null && Number(b.type) !== t.type && db.templates.some((x) => x.site_id === t.site_id && x.type === Number(b.type))) return fail('该渠道类型已有模板')
  Object.assign(t, b, { is_default: true })
  return ok(t)
})
on('delete', /^\/api\/site\/(\d+)\/template\/(\d+)$/, (m) => {
  const i = db.templates.findIndex((x) => x.id === Number(m[2])); if (i >= 0) db.templates.splice(i, 1)
  db.channels.forEach((c) => c.pushes.forEach((p) => { if (p.template_id === Number(m[2])) p.template_id = null }))
  return ok(null)
})

const mockAdapter: AxiosAdapter = async (cfg) => {
  const url = new URL(cfg.url || '', 'http://proto.local')
  const q = new URLSearchParams(url.search)
  if (cfg.params) Object.entries(cfg.params as Record<string, unknown>).forEach(([k, v]) => { if (v != null && v !== '') q.set(k, String(v)) })
  const method = (cfg.method || 'get').toLowerCase()
  let data: unknown = ok(null)
  let matched = false
  const adminOnly = /^\/api\/(site|option)(\/|$)/.test(url.pathname) || (/^\/api\/user\/(\d+|search|manage)?\/?$/.test(url.pathname) && !/^\/api\/user\/(self|login|logout)/.test(url.pathname))
  if (adminOnly && !isAdmin()) { matched = true; data = fail('无权访问：仅管理员可用') }
  for (const [m, re, h] of routes) {
    if (matched) break
    if (m !== method) continue
    const match = url.pathname.match(re)
    if (match) { data = h(match, q, cfg); matched = true; break }
  }
  if (!matched && method === 'get') data = ok(null)
  await new Promise((r) => setTimeout(r, 120))
  if (data && typeof data === 'object' && '__status' in data) {
    const d = data as { __status: number; body: unknown }
    const response = { data: d.body, status: d.__status, statusText: 'Error', headers: {}, config: cfg, request: {} } as AxiosResponse
    throw new AxiosError(`Request failed with status code ${d.__status}`, 'ERR_BAD_REQUEST', cfg, {}, response)
  }
  return { data: JSON.parse(JSON.stringify(data)), status: 200, statusText: 'OK', headers: {}, config: cfg, request: {} }
}
axios.defaults.adapter = mockAdapter

const realFetch = window.fetch.bind(window)
window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
  const raw = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
  const u = new URL(raw, window.location.href)
  if (u.pathname.startsWith('/api/') || u.pathname.includes('/api/')) {
    const path = u.pathname.slice(u.pathname.indexOf('/api/'))
    try {
      const res = await mockAdapter({ url: path + u.search, method: init?.method || 'get', data: init?.body, headers: {} } as unknown as InternalAxiosRequestConfig)
      return new Response(JSON.stringify(res.data), { status: 200, headers: { 'content-type': 'application/json' } })
    } catch (e) {
      const r = (e as AxiosError).response
      return new Response(JSON.stringify(r?.data ?? {}), { status: r?.status ?? 500, headers: { 'content-type': 'application/json' } })
    }
  }
  return realFetch(input, init)
}
