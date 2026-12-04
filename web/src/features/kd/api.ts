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
import { api } from '@/lib/http-client'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

/** Admins are a superset of suppliers: they own channels too and see everyone's. */
export function useIsAdmin() {
  return (useAuthStore((s) => s.auth.user?.role) ?? 0) >= ROLE.ADMIN
}

export type PushStatus = 'pending' | 'pushing' | 'pushed' | 'failed' | 'skipped'
export interface PushRecord {
  site_id: number
  site_name?: string
  site_type?: string
  template_name?: string | null
  withdrawn?: boolean
  /** pulled by the scheduled sync */
  remote_status?: 'enabled' | 'disabled_by_site' | 'archived'
  remote_status_reason?: string
  pending_sync?: boolean
  remote_used_quota?: number
  last_synced_at?: number
  /** final fields sent to the site: supplier first, template fills the empty ones */
  fields?: MergedField[]
  template_id: number | null
  status: PushStatus
  remote_id: number | null
  reason: string
  pushed_at: number
}
export interface MergedField {
  key: string
  label: string
  value: string
  source: 'supplier' | 'template' | 'empty'
}
export interface DeletingState {
  state: 'deleting' | 'partial_failed'
  reason: string
  at: number
}
export interface ChannelKdMeta {
  owner_id: number
  owner_name: string
  key_masked: string
  base_url: string
  deleting: DeletingState | null
  last_synced_at: number | null
  remote_used_quota: number
  pushes: PushRecord[]
}
export interface SyncLogRow {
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
export interface PushPlanItem {
  site_id: number
  site_name: string
  eligible: boolean
  reason: string
  template_id: number | null
  template_name: string | null
  rule: string
  withdrawn?: boolean
}
export interface SiteChannelRow {
  id: number
  name: string
  type: number
  owner_id: number
  owner_name: string
  push: PushRecord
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
  /** token: API Key / access token + user id (New-Api-User header); password: account login → session */
  auth_type: SiteAuthType
  credential_masked: string
  credential_user_id: string
  login_username: string
  password_masked: string
  /** minutes between scheduled syncs; 0 = off */
  sync_interval: number
  next_sync_at: number
  status: number
  conn_status: 'ok' | 'fail' | 'unknown'
  latency: number
  sync_status: 'synced' | 'partial' | 'failed'
  last_sync_at: number
  remote_channel_count: number
  channel_types: number[]
  /** Base URL rule for each accepted type (server fills in the default) */
  type_rules: Record<number, string>
  remark: string
  created_at: number
  template_count: number
  pushed_channels: number
  target_channels: number
  templates?: SiteTemplate[]
  channels?: SiteChannelRow[]
}
export interface PushLogRow {
  id: number
  created_at: number
  channel_id: number
  channel_name: string
  supplier_id: number
  supplier_name: string
  site_id: number
  site_name: string
  action: string
  trigger: string
  success: boolean
  use_time: number
  message: string
}
type Resp<T> = { success: boolean; message?: string; data: T }
type Paged<T> = { items: T[]; total: number; page: number; page_size: number }

async function unwrap<T>(p: Promise<{ data: Resp<T> }>): Promise<T> {
  const res = await p
  if (!res.data.success) throw new Error(res.data.message || '请求失败')
  return res.data.data
}

export const kdKeys = {
  meta: ['channels', 'list', 'kd-meta'] as const,
  sites: ['kd-sites'] as const,
  site: (id: number) => ['kd-sites', id] as const,
  templates: ['kd-sites', 'templates'] as const,
  overview: ['kd-overview'] as const,
  pushLogs: (p: Record<string, unknown>) => ['kd-push-logs', p] as const,
  siteNames: ['kd-site-names'] as const,
  preview: (type: number, baseUrl: string, channelId?: number) => ['channels', 'kd-preview', type, baseUrl, channelId ?? 0] as const,
}

export const getKdMeta = () => unwrap<Record<number, ChannelKdMeta>>(api.get('/api/channel/kd_meta'))
export const getPushPreview = (type: number, baseUrl: string, channelId?: number) =>
  unwrap<PushPlanItem[]>(api.get('/api/channel/push_preview', { params: { type, base_url: baseUrl, channel_id: channelId } }))
/** Delete flow: remote channels site by site, then the local channel (only when every remote one is gone). */
export const startChannelDelete = (id: number) =>
  unwrap<{ site_id: number; site_name: string; remote_id: number }[]>(api.post(`/api/channel/${id}/kd_delete/start`))
export const deleteChannelOnSite = (id: number, siteId: number) =>
  unwrap<{ ok: boolean; message: string }>(api.post(`/api/channel/${id}/kd_delete/site`, { site_id: siteId }))
export const finishChannelDelete = (id: number, failures: string[]) =>
  unwrap<{ deleted: boolean; deleting: DeletingState | null }>(api.post(`/api/channel/${id}/kd_delete/finish`, { failures }))
export const getSyncLogs = (siteId: number, params: Record<string, unknown> = {}) =>
  unwrap<Paged<SyncLogRow>>(api.get(`/api/site/${siteId}/sync_logs`, { params: { page_size: 20, ...params } }))
export const getSiteNames = () => unwrap<{ id: number; name: string }[]>(api.get('/api/kd/site_names'))
/** Manual retry: one site, or every record that is not pushed yet. */
export const pushChannel = (id: number, siteId?: number) =>
  unwrap<PushRecord[]>(api.post(`/api/channel/${id}/push`, { site_id: siteId }))
export const removePush = (id: number, siteId: number) => unwrap<null>(api.delete(`/api/channel/${id}/push/${siteId}`))

export const getSites = (params: Record<string, unknown> = {}) =>
  unwrap<Paged<Site>>(api.get('/api/site/', { params: { page_size: 100, ...params } }))
export const getSite = (id: number) => unwrap<Site>(api.get(`/api/site/${id}`))
export const getAllTemplates = () => unwrap<SiteTemplate[]>(api.get('/api/site/templates'))
export const createSite = (data: Partial<Site> & { credential?: string }) => unwrap<Site>(api.post('/api/site/', data))
export const updateSite = (data: Partial<Site> & { id: number; credential?: string }) => unwrap<Site>(api.put('/api/site/', data))
export const deleteSite = (id: number) => unwrap<null>(api.delete(`/api/site/${id}`))
export const testSite = (id?: number, data?: { auth_type?: SiteAuthType; base_url?: string }) => unwrap<{ latency: number; version: string; remote_channel_count: number }>(api.post(id ? `/api/site/${id}/test` : '/api/site/test', data))
export const syncSite = (id: number) => unwrap<Site>(api.post(`/api/site/${id}/sync`))
export const saveTemplate = (siteId: number, data: Partial<SiteTemplate>) =>
  unwrap<SiteTemplate>(data.id ? api.put(`/api/site/${siteId}/template`, data) : api.post(`/api/site/${siteId}/template`, data))
export const deleteTemplate = (siteId: number, id: number) => unwrap<null>(api.delete(`/api/site/${siteId}/template/${id}`))

export const getOverview = () => unwrap<{
  channels: number; enabled: number; suppliers: number; pushed: number; failed: number; pending: number
  /** used quota pulled from the sites (display only) */
  used: number; quota_per_unit: number; last_synced_at: number
  sites: (Site & { my_channels: number })[]
  failures: { channel_id: number; channel_name: string; site_id: number; site_name: string; reason: string }[]
  deleting: { channel_id: number; channel_name: string; state: DeletingState['state']; reason: string }[]
  site_disabled: { channel_id: number; channel_name: string; owner_name: string; site_id: number; site_name: string; reason: string; synced_at: number }[]
  site_series: { key: string; name: string }[]
  days: ({ date: string; success: number; failed: number } & Record<string, number | string>)[]
}>(api.get('/api/kd/overview'))
export const getPushLogs = (params: Record<string, unknown>) =>
  unwrap<Paged<PushLogRow> & { stats: { total: number; success: number } }>(api.get('/api/push_log/', { params }))

export type SiteAuthType = 'token' | 'password'
export const AUTH_TYPES: { value: SiteAuthType; label: string; desc: string }[] = [
  { value: 'token', label: 'API Key / 访问令牌 + 用户 ID', desc: '请求时带 Authorization: Bearer <令牌> 和 New-Api-User: <用户 ID> 请求头（new-api 推荐）' },
  { value: 'password', label: '账号密码（登录获取 session）', desc: '平台用账号密码登录远程站点拿到 session，过期后自动重新登录' },
]
export const SYNC_INTERVALS = [
  { value: 5, label: '每 5 分钟' },
  { value: 10, label: '每 10 分钟（默认）' },
  { value: 30, label: '每 30 分钟' },
  { value: 60, label: '每小时' },
  { value: 0, label: '关闭定时同步' },
]
/** whether the site type can delete remote channels */
export const SITE_TYPE_CAN_DELETE: Record<string, boolean> = { 'new-api': true, mangoglow: false }
export const SITE_TYPES = [
  { value: 'new-api', label: 'new-api', enabled: true },
  { value: 'mangoglow', label: 'mangoglow（渠道只能禁用并归档，不能删除）', enabled: true },
  { value: 'one-api', label: 'one-api（规划中）', enabled: false },
  { value: 'custom', label: '自定义平台（规划中）', enabled: false },
]

export const PUSH_STATUS_META: Record<PushStatus, { label: string; variant: 'success' | 'warning' | 'danger' | 'info' | 'neutral' }> = {
  pushed: { label: '已推送', variant: 'success' },
  pending: { label: '待推送', variant: 'warning' },
  pushing: { label: '推送中', variant: 'info' },
  failed: { label: '失败', variant: 'danger' },
  skipped: { label: '已跳过', variant: 'neutral' },
}
