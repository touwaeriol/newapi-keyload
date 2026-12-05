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
import { t } from 'i18next'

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
  /** remote used quota pulled by the scheduled sync */
  used_quota?: number
  last_synced_at?: number
  /** final fields sent to the site: models = supplier ∩ the site's accepted list, the rest from the template */
  fields?: MergedField[]
  template_id: number | null
  status: PushStatus
  remote_channel_id: number | null
  reason: string
  last_pushed_at: number
}
export interface MergedField {
  key: string
  label: string
  value: string
  source: 'supplier' | 'template' | 'intersect' | 'empty'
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
  used_quota: number
  pushes: PushRecord[]
}
export interface SyncLogRow {
  id: number
  site_id: number
  created_at: number
  trigger: SyncTrigger
  success: boolean
  channel_count: number
  disabled_count: number
  used_quota: number
  duration_ms: number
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
  /** the template's groups, comma separated ('' = not configured: the site is skipped) */
  group: string
  /** the site's accepted model list ('' = every model) */
  accept_models: string
  /** models that would be pushed: the channel's models accepted by the site */
  models: string[]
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
  channel_type: number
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
  /** site type: new-api / mangoglow */
  type: string
  base_url: string
  /** token: API Key / access token + user id (New-Api-User header); password: account login → session */
  auth_type: SiteAuthType
  credential_masked: string
  credential_user_id: number
  login_username: string
  password_masked: string
  /** minutes between scheduled syncs; 0 = off */
  sync_interval: number
  next_sync_at: number
  status: number
  conn_status: 'ok' | 'fail' | 'unknown'
  latency: number
  last_sync_status: 'synced' | 'partial' | 'failed' | ''
  last_synced_at: number
  remote_channel_count: number
  channel_types: number[]
  /** Base URL rule for each accepted type (server fills in the default) */
  type_rules: Record<number, string>
  /** write-only: template group(s) of each accepted type (required); names for newly created templates */
  type_groups?: Record<number, string>
  type_template_names?: Record<number, string>
  remark: string
  created_time: number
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
  owner_id: number
  owner_name: string
  site_id: number
  site_name: string
  operation: PushLogAction
  trigger: PushLogTrigger
  success: boolean
  duration_ms: number
  message: string
  /** request sent to the site (Key masked by the server) */
  request_summary?: string
  /** response from the site (secrets masked by the server) */
  response_summary?: string
}
type Resp<T> = { success: boolean; message?: string; data: T }
type Paged<T> = { items: T[]; total: number; page: number; page_size: number }

async function unwrap<T>(p: Promise<{ data: Resp<T> }>): Promise<T> {
  const res = await p
  if (!res.data.success) throw new Error(res.data.message || t('Request failed'))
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
  preview: (type: number, baseUrl: string, models: string, channelId?: number) => ['channels', 'kd-preview', type, baseUrl, models, channelId ?? 0] as const,
}

export const getKdMeta = () => unwrap<Record<number, ChannelKdMeta>>(api.get('/api/channel/kd_meta'))
export const getPushPreview = (type: number, baseUrl: string, models: string, channelId?: number) =>
  unwrap<PushPlanItem[]>(api.get('/api/channel/push_preview', { params: { type, base_url: baseUrl, models, channel_id: channelId } }))
/** Delete flow: remote channels site by site, then the local channel (only when every remote one is gone). */
export const startChannelDelete = (id: number) =>
  unwrap<{ site_id: number; site_name: string; remote_channel_id: number }[]>(api.post(`/api/channel/${id}/kd_delete/start`))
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
export const testSite = (id?: number, data?: { type?: string; auth_type?: SiteAuthType; base_url?: string; credential?: string; credential_user_id?: number; login_username?: string; password?: string }) => unwrap<{ latency: number; version: string; remote_channel_count: number }>(api.post(id ? `/api/site/${id}/test` : '/api/site/test', data))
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

/** api_key: API Key / access token + user id (New-Api-User header); password: account login → session */
export type SiteAuthType = 'api_key' | 'password'
/** Labels and descriptions are i18n keys: render them with t(). */
export const AUTH_TYPES: { value: SiteAuthType; label: string; desc: string }[] = [
  { value: 'api_key', label: 'API Key / access token + user ID', desc: 'Requests carry the Authorization: Bearer <token> and New-Api-User: <user ID> headers (recommended for new-api)' },
  { value: 'password', label: 'Username and password (session login)', desc: 'The platform signs in to the remote site with the username and password to get a session, and signs in again when it expires' },
]
export const SYNC_INTERVALS = [
  { value: 5, label: 'Every 5 minutes' },
  { value: 10, label: 'Every 10 minutes (default)' },
  { value: 30, label: 'Every 30 minutes' },
  { value: 60, label: 'Every hour' },
  { value: 0, label: 'Scheduled sync off' },
]
/** whether the site type can delete remote channels */
export const SITE_TYPE_CAN_DELETE: Record<string, boolean> = { 'new-api': true, mangoglow: false }
export const SITE_TYPES = [
  { value: 'new-api', label: 'new-api', enabled: true },
  { value: 'mangoglow', label: 'mangoglow (channels can only be disabled and archived, not deleted)', enabled: true },
  { value: 'one-api', label: 'one-api (planned)', enabled: false },
  { value: 'custom', label: 'Custom platform (planned)', enabled: false },
]

export const PUSH_STATUS_META: Record<PushStatus, { label: string; variant: 'success' | 'warning' | 'danger' | 'info' | 'neutral' }> = {
  pushed: { label: 'Pushed', variant: 'success' },
  pending: { label: 'Pending push', variant: 'warning' },
  pushing: { label: 'Pushing', variant: 'info' },
  failed: { label: 'Failed', variant: 'danger' },
  skipped: { label: 'Skipped', variant: 'neutral' },
}

/** One remote call per push log row (backend constant: create / update / delete / archive). */
export type PushLogAction = 'create' | 'update' | 'delete' | 'archive'
export const PUSH_LOG_ACTIONS: Record<PushLogAction, string> = {
  create: 'Create channel',
  update: 'Update channel',
  delete: 'Delete channel',
  archive: 'Disable and archive',
}
/** auto = channel / site change; manual_retry = retry button; admin_withdraw = admin withdrew it; user_delete = channel deleted (site by site) */
export type PushLogTrigger = 'auto' | 'manual_retry' | 'admin_withdraw' | 'user_delete'
export const PUSH_LOG_TRIGGERS: Record<PushLogTrigger, string> = {
  auto: 'Automatic',
  manual_retry: 'Manual retry',
  admin_withdraw: 'Withdrawn by admin',
  user_delete: 'Deleted by user',
}
export type SyncTrigger = 'scheduled' | 'manual'
export const SYNC_TRIGGERS: Record<SyncTrigger, string> = {
  scheduled: 'Scheduled',
  manual: 'Manual',
}
