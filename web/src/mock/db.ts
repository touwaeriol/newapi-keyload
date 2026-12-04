/* Prototype-only fake data. No real keys. */
export type PushStatus = 'pending' | 'pushing' | 'pushed' | 'failed' | 'skipped'
export interface PushRecord {
  /** admin withdrew it: automatic pushes leave it alone until retried */
  withdrawn?: boolean
  site_id: number
  template_id: number | null
  status: PushStatus
  remote_id: number | null
  reason: string
  pushed_at: number
  /** pulled by the scheduled sync */
  remote_status?: 'enabled' | 'disabled_by_site' | 'archived'
  remote_status_reason?: string
  remote_used_quota?: number
  last_synced_at?: number
  /** channel was edited while the site was disabled: the remote copy is stale until the site is enabled again */
  pending_sync?: boolean
}
export interface SiteTemplate {
  id: number
  site_id: number
  name: string
  type: number
  is_default: boolean
  group: string
  models: string
  model_mapping: string
  priority: number
  weight: number
  tag: string
  auto_ban: number
  test_model: string
  name_rule: string
  base_url: string
  status_code_mapping: string
  param_override: string
  remark: string
}
export interface Site {
  id: number
  name: string
  site_type: string
  base_url: string
  auth_type: 'token' | 'password'
  credential_masked: string
  credential_user_id: string
  login_username: string
  password_masked: string
  sync_interval: number
  status: number // 1 enabled 2 disabled
  conn_status: 'ok' | 'fail' | 'unknown'
  latency: number
  sync_status: 'synced' | 'partial' | 'failed'
  last_sync_at: number
  remote_channel_count: number
  channel_types: number[]
  /** Base URL rule per accepted channel type; missing = DEFAULT_BASE_URL_RULE */
  type_rules: Record<number, string>
  remark: string
  created_at: number
}
export interface KdUser {
  id: number
  username: string
  display_name: string
  email: string
  role: number
  status: number
  group: string
  quota: number
  used_quota: number
  request_count: number
  created_at: number
  last_login_at: number
  remark: string
}
export interface KdChannel {
  id: number
  type: number
  name: string
  key: string
  status: number
  supplier_id: number
  group: string
  models: string
  /** null = left blank (the site template may fill it); 0 is a real value */
  priority: number | null
  weight: number | null
  tag: string
  used_quota: number
  balance: number
  created_time: number
  response_time: number
  test_time: number
  remark: string
  base_url: string
  multi_key_size: number
  /** set while the remote channels are being deleted; local delete waits for every site */
  deleting?: { state: 'deleting' | 'partial_failed'; reason: string; at: number }
  model_mapping?: string
  test_model?: string
  pushes: PushRecord[]
}
export interface SyncLog {
  id: number
  site_id: number
  created_at: number
  trigger: '定时' | '手动'
  success: boolean
  channels: number
  disabled: number
  used_quota: number
  use_time: number
  message: string
}
export interface PushLog {
  id: number
  created_at: number
  channel_id: number
  channel_name: string
  supplier_id: number
  site_id: number
  action: string
  trigger: string
  success: boolean
  use_time: number
  message: string
}

const NOW = Math.floor(Date.now() / 1000)
const H = 3600
const D = 86400

export const users: KdUser[] = [
  { id: 1, username: 'admin', display_name: '平台管理员', email: 'admin@example.com', role: 100, status: 1, group: 'default', quota: 0, used_quota: 0, request_count: 0, created_at: NOW - 90 * D, last_login_at: NOW - H, remark: '' },
  { id: 2, username: 'acme', display_name: '供应商 A · Acme', email: 'ops@acme.example', role: 1, status: 1, group: 'default', quota: 21000000, used_quota: 8044900, request_count: 32110, created_at: NOW - 80 * D, last_login_at: NOW - 2 * H, remark: '主力 Claude 供应商' },
  { id: 3, username: 'nova', display_name: '供应商 B · Nova', email: 'team@nova.example', role: 1, status: 1, group: 'default', quota: 13500000, used_quota: 3888900, request_count: 18820, created_at: NOW - 60 * D, last_login_at: NOW - 12 * H, remark: '' },
  { id: 4, username: 'zenith', display_name: '供应商 C · Zenith', email: 'hi@zenith.example', role: 1, status: 2, group: 'default', quota: 3500000, used_quota: 1520000, request_count: 4410, created_at: NOW - 45 * D, last_login_at: NOW - 16 * D, remark: '合作暂停' },
  { id: 5, username: 'orbit', display_name: '供应商 D · Orbit', email: 'api@orbit.example', role: 1, status: 1, group: 'default', quota: 2000000, used_quota: 0, request_count: 0, created_at: NOW - 6 * D, last_login_at: 0, remark: '新接入' },
]

export const sites: Site[] = [
  { id: 1, name: '主站 A', site_type: 'new-api', base_url: 'https://api.site-a.example', auth_type: 'token', credential_masked: 'nak-••••••••••••7Q2f', credential_user_id: '1', login_username: '', password_masked: '', sync_interval: 10, status: 1, conn_status: 'ok', latency: 142, sync_status: 'synced', last_sync_at: NOW - 600, remote_channel_count: 128, channel_types: [1, 14, 24, 33, 41, 43, 48], type_rules: {}, remark: '国内主力站点', created_at: NOW - 88 * D },
  { id: 2, name: '海外站 B', site_type: 'new-api', base_url: 'https://global.site-b.example', auth_type: 'password', credential_masked: '', credential_user_id: '', login_username: 'ops-admin', password_masked: '••••••••', sync_interval: 30, status: 1, conn_status: 'ok', latency: 318, sync_status: 'partial', last_sync_at: NOW - 1700, remote_channel_count: 64, channel_types: [1, 14, 20, 24], type_rules: { 1: 'base_url == null || base_url matches "^https://relay\\.[a-z0-9-]+\\.example$"', 20: 'true' }, remark: '允许 OpenAI 渠道使用供应商自有中转（relay.*.example）', created_at: NOW - 70 * D },
  { id: 4, name: '合作站 D', site_type: 'mangoglow', base_url: 'https://partner.mangoglow.example', auth_type: 'token', credential_masked: 'mg-••••••••••••41Ze', credential_user_id: '7', login_username: '', password_masked: '', sync_interval: 60, status: 1, conn_status: 'ok', latency: 205, sync_status: 'synced', last_sync_at: NOW - 1500, remote_channel_count: 22, channel_types: [14], type_rules: {}, remark: 'mangoglow 平台：渠道只能禁用并归档，不能删除', created_at: NOW - 20 * D },
  { id: 3, name: '测试站 C', site_type: 'new-api', base_url: 'https://staging.site-c.example', auth_type: 'token', credential_masked: 'nak-••••••••••••90aa', credential_user_id: '1', login_username: '', password_masked: '', sync_interval: 0, status: 2, conn_status: 'fail', latency: 0, sync_status: 'failed', last_sync_at: NOW - 2 * D, remote_channel_count: 12, channel_types: [1, 14, 43], type_rules: {}, remark: '仅内部测试，暂停推送', created_at: NOW - 30 * D },
]

const T = (o: Partial<SiteTemplate> & Pick<SiteTemplate, 'id' | 'site_id' | 'name' | 'type'>): SiteTemplate => ({
  is_default: true, group: 'default', models: '', model_mapping: '', priority: 0, weight: 0, tag: '', auto_ban: 1, test_model: '',
  name_rule: '{supplier}-{type}-{seq}', base_url: '', status_code_mapping: '', param_override: '', remark: '', ...o,
})
export const templates: SiteTemplate[] = [
  T({ id: 11, site_id: 1, name: 'Claude 标准', type: 14, group: 'default,vip', models: 'claude-opus-4-1,claude-sonnet-4-5,claude-haiku-4-5', model_mapping: '{\n  "claude-3-5-sonnet-latest": "claude-sonnet-4-5"\n}', priority: 10, weight: 100, tag: 'claude-pool', test_model: 'claude-haiku-4-5' }),
  T({ id: 13, site_id: 1, name: 'OpenAI 通用', type: 1, models: 'gpt-5,gpt-5-mini,gpt-4.1', priority: 5, weight: 50, tag: 'openai-pool', test_model: 'gpt-5-mini' }),
  T({ id: 14, site_id: 1, name: 'Gemini 通用', type: 24, group: 'default,vip', models: 'gemini-2.5-pro,gemini-2.5-flash', priority: 5, weight: 50, tag: 'gemini-pool', auto_ban: 0, test_model: 'gemini-2.5-flash' }),
  T({ id: 21, site_id: 2, name: 'Claude 海外', type: 14, models: 'claude-opus-4-1,claude-sonnet-4-5', weight: 100, tag: 'claude-global', test_model: 'claude-sonnet-4-5' }),
  T({ id: 23, site_id: 2, name: 'OpenAI 海外', type: 1, models: 'gpt-5,gpt-5-mini', priority: 5, weight: 30, tag: 'openai-global', test_model: 'gpt-5-mini' }),
  T({ id: 22, site_id: 2, name: 'OpenRouter 聚合', type: 20, models: 'openai/gpt-5,anthropic/claude-sonnet-4.5', weight: 20, tag: 'or', test_model: 'openai/gpt-5' }),
  T({ id: 31, site_id: 3, name: 'DeepSeek 测试', type: 43, group: 'test', models: 'deepseek-chat,deepseek-reasoner', weight: 1, tag: 'ds-test', auto_ban: 0, test_model: 'deepseek-chat' }),
]

const P = (site_id: number, template_id: number | null, status: PushStatus, extra: Partial<PushRecord> = {}): PushRecord => ({
  site_id, template_id, status, remote_id: null, reason: '', pushed_at: 0, ...extra,
})
const C = (o: Partial<KdChannel> & Pick<KdChannel, 'id' | 'type' | 'name' | 'supplier_id' | 'key'>): KdChannel => ({
  status: 1, group: 'default', models: '', priority: null, weight: null, tag: '', used_quota: 0, balance: 0, created_time: NOW - 10 * D,
  response_time: 0, test_time: 0, remark: '', base_url: '', multi_key_size: 0, pushes: [], ...o,
})
export const channels: KdChannel[] = [
  C({ id: 1001, name: 'acme-claude-01', type: 14, supplier_id: 2, key: 'sk-ant-••••a1F3', group: 'default,vip', models: 'claude-opus-4-1,claude-sonnet-4-5,claude-haiku-4-5', priority: 10, weight: 100, used_quota: 1842300, balance: 31.6, created_time: NOW - 32 * D, response_time: 812, test_time: NOW - 2 * H, pushes: [P(1, 11, 'pushed', { remote_id: 3321, pushed_at: NOW - 32 * D }), P(2, 21, 'pushed', { remote_id: 812, pushed_at: NOW - 32 * D }), P(4, null, 'pushed', { remote_id: 77, pushed_at: NOW - 18 * D })] }),
  C({ id: 1002, name: 'acme-claude-02', type: 14, supplier_id: 2, key: 'sk-ant-••••7bC0', multi_key_size: 5, group: 'default,vip', models: 'claude-opus-4-1,claude-sonnet-4-5', priority: 10, weight: 100, used_quota: 932100, balance: 50.2, created_time: NOW - 19 * D, response_time: 954, test_time: NOW - 3 * H, pushes: [P(1, 11, 'pushed', { remote_id: 3410, pushed_at: NOW - 19 * D }), P(2, 21, 'failed', { reason: '远程返回 401：访问凭据无效或已过期', pushed_at: NOW - 19 * D })] }),
  C({ id: 1003, name: 'acme-oai-01', type: 1, supplier_id: 2, key: 'sk-••••Qm2x', base_url: 'https://relay.acme.example', models: 'gpt-5,gpt-5-mini,gpt-4.1', priority: 5, weight: 50, used_quota: 220400, balance: 12.3, created_time: NOW - 14 * D, response_time: 433, test_time: NOW - 5 * H, pushes: [P(2, null, 'pushed', { remote_id: 905, pushed_at: NOW - 14 * D })] }),
  C({ id: 1004, name: 'acme-gemini-01', type: 24, supplier_id: 2, key: 'AIza••••Zk9', group: 'default,vip', models: 'gemini-2.5-pro,gemini-2.5-flash', priority: 5, weight: 50, used_quota: 50300, created_time: NOW - 3 * D, pushes: [P(1, 14, 'pending'), P(2, null, 'pending')] }),
  C({ id: 1005, name: 'acme-claude-03', type: 14, supplier_id: 2, key: 'sk-ant-••••Lp4e', status: 2, models: 'claude-sonnet-4-5', weight: 10, used_quota: 4999800, created_time: NOW - 54 * D, pushes: [P(1, 11, 'pushed', { remote_id: 2988, pushed_at: NOW - 54 * D })] }),
  C({ id: 1006, name: 'acme-aws-01', type: 33, supplier_id: 2, key: 'AKIA••••|••••', created_time: NOW - 20 * H, pushes: [P(1, null, 'failed', { reason: '站点「主站 A」没有 AWS 类型的模板，且渠道未填写模型列表', pushed_at: NOW - 20 * H })] }),
  C({ id: 2001, name: 'nova-claude-01', type: 14, supplier_id: 3, key: 'sk-ant-••••9dQa', multi_key_size: 3, group: 'default,vip', models: 'claude-opus-4-1,claude-sonnet-4-5,claude-haiku-4-5', priority: 10, weight: 100, used_quota: 3120000, balance: 88, created_time: NOW - 57 * D, response_time: 702, test_time: NOW - H, pushes: [P(1, 11, 'pushed', { remote_id: 2801, pushed_at: NOW - 57 * D }), P(2, 21, 'pushed', { remote_id: 640, pushed_at: NOW - 57 * D }), P(3, null, 'skipped', { reason: '站点已停用' }), P(4, null, 'pushed', { remote_id: 61, pushed_at: NOW - 19 * D })] }),
  C({ id: 2002, name: 'nova-ds-01', type: 43, supplier_id: 3, key: 'sk-••••u7Rz', models: 'deepseek-chat,deepseek-reasoner', used_quota: 640000, balance: 9.9, created_time: NOW - 23 * D, response_time: 520, test_time: NOW - 9 * H, pushes: [P(1, null, 'pushed', { remote_id: 3380, pushed_at: NOW - 23 * D }), P(3, 31, 'failed', { reason: '连接超时（10s）：staging.site-c.example', pushed_at: NOW - 23 * D })] }),
  C({ id: 2003, name: 'nova-oai-01', type: 1, supplier_id: 3, key: 'sk-••••Hh31', models: 'gpt-5,gpt-5-mini', priority: 5, weight: 50, used_quota: 120900, created_time: NOW - 9 * D, response_time: 388, test_time: NOW - 6 * H, pushes: [P(1, 13, 'pushed', { remote_id: 3612, pushed_at: NOW - 9 * D }), P(2, null, 'pushed', { remote_id: 901, pushed_at: NOW - 9 * D })] }),
  C({ id: 2004, name: 'nova-xai-01', type: 48, supplier_id: 3, key: 'xai-••••T0pp', models: 'grok-4', used_quota: 8000, created_time: NOW - 2 * D, pushes: [P(1, null, 'pushed', { remote_id: 3700, pushed_at: NOW - 2 * D })] }),
  C({ id: 2005, name: 'nova-vertex-01', type: 41, supplier_id: 3, key: '{"type":"service_account",…}', created_time: NOW - 5 * H, pushes: [P(1, null, 'pending')] }),
  C({ id: 3001, name: 'zenith-claude-01', type: 14, supplier_id: 4, key: 'sk-ant-••••Ww8k', status: 2, multi_key_size: 2, models: 'claude-sonnet-4-5', used_quota: 1500000, created_time: NOW - 44 * D, pushes: [P(1, 11, 'pushed', { remote_id: 2850, pushed_at: NOW - 44 * D }), P(2, 21, 'pushed', { remote_id: 655, pushed_at: NOW - 44 * D })] }),
  C({ id: 3002, name: 'zenith-or-01', type: 20, supplier_id: 4, key: 'sk-or-••••3vVb', status: 2, used_quota: 20000, created_time: NOW - 43 * D, pushes: [P(2, 22, 'failed', { reason: '远程返回 500：internal error', pushed_at: NOW - 43 * D })] }),
  C({ id: 900, name: 'admin-gemini-self', type: 24, supplier_id: 1, key: 'AIza••••Ad01', models: 'gemini-2.5-flash', weight: 10, used_quota: 15000, created_time: NOW - 4 * D, remark: '管理员自有渠道', pushes: [P(1, 14, 'pushed', { remote_id: 3655, pushed_at: NOW - 4 * D }), P(2, null, 'pushed', { remote_id: 930, pushed_at: NOW - 4 * D })] }),
  C({ id: 4001, name: 'orbit-claude-01', type: 14, supplier_id: 5, key: 'sk-ant-••••Ee2m', created_time: NOW - 600, pushes: [P(1, 11, 'pending'), P(2, 21, 'pending')] }),
]

let seed = 7
const rnd = () => (seed = (seed * 9301 + 49297) % 233280) / 233280
const ERRS = ['远程返回 401：访问凭据无效或已过期', '连接超时（10s）', '远程返回 500：internal error']
export const pushLogs: PushLog[] = []
let logId = 90000
const addLog = (l: Omit<PushLog, 'id'>) => pushLogs.push({ id: logId--, ...l })
// 1) the initial automatic push of every channel to every target site
for (const ch of channels) {
  for (const p of ch.pushes) {
    if (!p.pushed_at) continue
    addLog({ created_at: p.pushed_at, channel_id: ch.id, channel_name: ch.name, supplier_id: ch.supplier_id, site_id: p.site_id, action: '创建渠道', trigger: '自动', success: p.status === 'pushed', use_time: Math.floor(120 + rnd() * 600), message: p.status === 'pushed' ? `OK，远程渠道 #${p.remote_id}` : p.reason })
  }
}
// 2) later automatic updates (supplier edited the channel) and manual retries of failures
for (let i = 0; i < 140; i++) {
  const ch = channels[Math.floor(rnd() * channels.length)]
  const p = ch.pushes[Math.floor(rnd() * ch.pushes.length)]
  if (!p || !p.pushed_at) continue
  const at = p.pushed_at + Math.floor(rnd() * Math.max(1, NOW - p.pushed_at))
  if (p.status === 'pushed') {
    const ok = rnd() < 0.92
    addLog({ created_at: at, channel_id: ch.id, channel_name: ch.name, supplier_id: ch.supplier_id, site_id: p.site_id, action: '更新渠道', trigger: '自动', success: ok, use_time: Math.floor(80 + rnd() * 500), message: ok ? `OK，远程渠道 #${p.remote_id}` : ERRS[Math.floor(rnd() * ERRS.length)] })
  } else if (p.status === 'failed') {
    addLog({ created_at: at, channel_id: ch.id, channel_name: ch.name, supplier_id: ch.supplier_id, site_id: p.site_id, action: '创建渠道', trigger: '手动重试', success: false, use_time: Math.floor(80 + rnd() * 900), message: p.reason })
  }
}
// 3) channels that suppliers deleted earlier: the remote channels were deleted automatically
;[['acme-claude-old', 2, 1], ['nova-oai-trial', 3, 2]].forEach(([name, sup, site], k) => {
  addLog({ created_at: NOW - (6 + k * 5) * D, channel_id: 990 + k, channel_name: String(name), supplier_id: Number(sup), site_id: Number(site), action: '删除渠道', trigger: '自动', success: true, use_time: 210, message: '渠道已被删除，已删除远程渠道' })
})
pushLogs.sort((a, b) => b.created_at - a.created_at)

const MODELS: Record<number, string[]> = { 14: ['claude-sonnet-4-5', 'claude-opus-4-1', 'claude-haiku-4-5'], 1: ['gpt-5', 'gpt-5-mini'], 24: ['gemini-2.5-pro', 'gemini-2.5-flash'], 43: ['deepseek-chat'], 48: ['grok-4'], 20: ['openai/gpt-5'] }
export interface UsageLogRow { id: number; user_id: number; created_at: number; type: number; content: string; username: string; token_name: string; model_name: string; quota: number; prompt_tokens: number; completion_tokens: number; use_time: number; is_stream: boolean; channel: number; channel_name: string; token_id: number; group: string; ip: string; other: string; request_id: string; upstream_request_id: string }
export const usageLogs: UsageLogRow[] = []
for (let i = 0; i < 240; i++) {
  const ch = channels[Math.floor(rnd() * 11)]
  const pushed = ch.pushes.filter((p) => p.status === 'pushed')
  if (!pushed.length) continue
  const pick = pushed[Math.floor(rnd() * pushed.length)].site_id
  const site = sites.find((s) => s.id === pick)!
  const ms = MODELS[ch.type] || ['model']
  const pin = Math.floor(200 + rnd() * 8000)
  const pout = Math.floor(50 + rnd() * 2000)
  const owner = users.find((u) => u.id === ch.supplier_id)!
  usageLogs.push({
    id: 50000 - i, user_id: owner.id, created_at: NOW - Math.floor(i * (0.3 + rnd()) * 900), type: 2, content: '', username: owner.username,
    token_name: site.name, model_name: ms[Math.floor(rnd() * ms.length)], quota: Math.round((pin * 3 + pout * 15) / 10), prompt_tokens: pin,
    completion_tokens: pout, use_time: Math.floor(1 + rnd() * 20), is_stream: rnd() < 0.7, channel: ch.id, channel_name: ch.name, token_id: site.id,
    group: 'default', ip: '', other: '', request_id: 'req_' + (50000 - i), upstream_request_id: '',
  })
}
usageLogs.sort((a, b) => b.created_at - a.created_at)

export const days = Array.from({ length: 14 }, (_, k) => {
  const i = 13 - k
  const total = Math.floor(18 + rnd() * 40)
  const failed = Math.floor(total * (0.04 + rnd() * 0.14))
  const d = new Date((NOW - i * D) * 1000)
  return {
    date: `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`,
    success: total - failed,
    failed,
    s1: Math.floor(120 + rnd() * 80 + k * 6),
    s2: Math.floor(60 + rnd() * 50 + k * 3),
    s3: i > 2 ? Math.floor(5 + rnd() * 15) : 0,
  }
})

// ---- scheduled sync (status + used quota pulled from the sites) ----
export const syncLogs: SyncLog[] = []
let syncId = 70000
for (const site of sites) {
  if (!site.sync_interval) continue
  for (let t = NOW - 6 * H; t <= NOW; t += site.sync_interval * 60) {
    const ok = site.conn_status === 'ok' && !(site.id === 2 && rnd() < 0.15)
    syncLogs.push({ id: syncId++, site_id: site.id, created_at: t - Math.floor(rnd() * 40), trigger: '定时', success: ok, channels: ok ? Math.floor(4 + rnd() * 6) : 0, disabled: 0, used_quota: ok ? Math.floor(2000 + rnd() * 30000) : 0, use_time: Math.floor(300 + rnd() * 1500), message: ok ? '已回拉渠道状态和已用额度' : '远程返回 502：bad gateway，下次定时同步重试' })
  }
  site.last_sync_at = syncLogs.filter((l) => l.site_id === site.id).reduce((a, l) => Math.max(a, l.created_at), 0) || site.last_sync_at
}
syncLogs.sort((a, b) => b.created_at - a.created_at)
for (const ch of channels) {
  for (const p of ch.pushes) {
    if (p.status !== 'pushed') continue
    const site = sites.find((x) => x.id === p.site_id)
    p.remote_status = 'enabled'
    p.last_synced_at = site?.last_sync_at ?? NOW - H
    p.remote_used_quota = Math.floor(ch.used_quota * (p.site_id === 1 ? 0.6 : 0.4))
  }
}
// channels the remote sites disabled automatically (shown on the overview page)
const markDisabled = (chId: number, siteId: number, reason: string) => {
  const p = channels.find((c) => c.id === chId)?.pushes.find((x) => x.site_id === siteId)
  if (p) { p.remote_status = 'disabled_by_site'; p.remote_status_reason = reason }
  const l = syncLogs.find((x) => x.site_id === siteId && x.success)
  if (l) { l.disabled += 1; l.message = `已回拉渠道状态和已用额度；发现 1 个渠道被站点自动禁用` }
}
markDisabled(1001, 2, '站点自动禁用：上游连续返回 401（Key 失效？）')
markDisabled(2001, 1, '站点自动禁用：上游连续返回 429，额度可能已耗尽')

export const ids = { channel: 5000, site: 10, template: 100, user: 10, log: 100000, sync: 80000 }
export { NOW }
