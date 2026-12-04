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
import { StatusBadge } from '@/components/status-badge'
import { CHANNEL_TYPES } from '@/features/channels/constants'
import { getChannelTypeIcon } from '@/features/channels/lib/channel-utils'
import type { Site } from '@/features/kd/api'
import { getLobeIcon } from '@/lib/lobe-icon'

export function typeLabel(type: number) {
  return CHANNEL_TYPES[type as keyof typeof CHANNEL_TYPES] ?? `未知(${type})`
}

export function ChannelTypeTag(props: { type: number; size?: number }) {
  return (
    <span className='inline-flex items-center gap-1.5'>
      <span className='inline-flex shrink-0'>{getLobeIcon(`${getChannelTypeIcon(props.type)}.Color`, props.size ?? 16)}</span>
      <span>{typeLabel(props.type)}</span>
    </span>
  )
}

export function ConnBadge(props: { site: Site; testing?: boolean }) {
  if (props.testing) return <StatusBadge label='测试中…' variant='info' pulse copyable={false} />
  if (props.site.status !== 1) return <StatusBadge label='已停用' variant='neutral' copyable={false} />
  if (props.site.conn_status === 'ok') return <StatusBadge label={`在线 · ${props.site.latency}ms`} variant='success' showDot copyable={false} />
  return <StatusBadge label='连接失败' variant='danger' showDot copyable={false} />
}

export function SyncBadge(props: { site: Site }) {
  const m = {
    synced: { label: '已同步', variant: 'success' as const },
    partial: { label: '部分失败', variant: 'warning' as const },
    failed: { label: '同步失败', variant: 'danger' as const },
  }[props.site.sync_status]
  return <StatusBadge label={m.label} variant={m.variant} copyable={false} />
}

export const POPULAR_TYPES = [1, 14, 24, 33, 41, 43, 3, 48]
