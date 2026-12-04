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
import { CheckCircle2, Info, MinusCircle, Send } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { UseFormReturn } from 'react-hook-form'

import { SideDrawerSection, SideDrawerSectionHeader } from '@/components/drawer-layout'
import { CHANNEL_TYPES } from '@/features/channels/constants'
import type { ChannelFormValues } from '@/features/channels/lib/channel-form'
import { cn } from '@/lib/utils'

import { getPushPreview, kdKeys, useIsAdmin } from './api'
import { PushBadge, useKdMeta } from './push-status'

/**
 * KeyDispatch: read-only preview of the automatic push. The platform pushes a channel to
 * every enabled site that accepts its type and whose Base URL rule it satisfies, applying
 * that site's template for the type. Nothing to choose here.
 */
export function KdPushPreviewSection(props: { form: UseFormReturn<ChannelFormValues>; currentType: number; isEditing: boolean; channelId?: number }) {
  const baseUrlLive = props.form.watch('base_url') ?? ''
  const hasModels = Boolean((props.form.watch('models') ?? '').trim())
  const [baseUrl, setBaseUrl] = useState(baseUrlLive)
  useEffect(() => {
    const t = setTimeout(() => setBaseUrl(baseUrlLive), 300)
    return () => clearTimeout(t)
  }, [baseUrlLive])
  const typeLabel = CHANNEL_TYPES[props.currentType as keyof typeof CHANNEL_TYPES] ?? String(props.currentType)
  const preview = useQuery({
    queryKey: kdKeys.preview(props.currentType, baseUrl, props.channelId),
    queryFn: () => getPushPreview(props.currentType, baseUrl, props.channelId),
    placeholderData: (prev) => prev,
  })
  const meta = useKdMeta()
  const isAdmin = useIsAdmin()
  const existing = props.channelId ? meta.data?.[props.channelId] : undefined
  const items = preview.data ?? []
  const targets = items.filter((i) => i.eligible && !i.withdrawn)

  return (
    <SideDrawerSection>
      <SideDrawerSectionHeader
        title='自动推送'
        description={`按渠道类型自动推送到接收 ${typeLabel} 的站点，不需要手动选择。字段以你填写的为准，站点模板只补你留空的字段（填了 0 或分组 default 也算已填）。`}
        icon={<Send className='h-4 w-4' aria-hidden='true' />}
        iconTone='success'
      />
      <div className='border-border/60 bg-muted/30 rounded-lg border p-3 text-sm' data-testid='kd-push-preview'>
        <div className='font-medium'>
          {targets.length ? <>将自动推送到：{targets.map((t) => t.site_name).join('、')}</> : '目前不会推送到任何站点'}
        </div>
        <div className='mt-2 flex flex-col gap-1.5'>
          {items.map((it) => {
            const cur = existing?.pushes.find((p) => p.site_id === it.site_id)
            return (
              <div key={it.site_id} className={cn('flex items-start gap-2 text-xs', (!it.eligible || it.withdrawn) && 'text-muted-foreground')}>
                {it.eligible && !it.withdrawn ? <CheckCircle2 className='text-success mt-0.5 size-3.5 shrink-0' /> : <MinusCircle className='mt-0.5 size-3.5 shrink-0' />}
                <div className='min-w-0 flex-1'>
                  <span className='text-foreground font-medium'>{it.site_name}</span>
                  {it.withdrawn ? (
                    <span> · 已被管理员撤回，不会自动推送{isAdmin ? '（可在推送详情里重新推送）' : ''}</span>
                  ) : it.eligible ? (
                    it.template_name ? (
                      <span className='text-muted-foreground'> · 模板「{it.template_name}」补齐你没填的字段</span>
                    ) : hasModels ? (
                      <span className='text-muted-foreground'> · 无模板，按本渠道字段推送</span>
                    ) : (
                      <span className='text-warning'> · 该站点没有此类型的模板，请在下方填写模型，否则推送会失败</span>
                    )
                  ) : (
                    <span className='font-mono break-all'> · {it.reason}</span>
                  )}
                </div>
                {props.isEditing && cur && <PushBadge status={cur.status} />}
              </div>
            )
          })}
          {items.length === 0 && !preview.isLoading && (
            <div className='text-muted-foreground text-xs'>没有站点接收 {typeLabel}。渠道会先保存在平台，管理员给站点勾选该类型后自动推送。</div>
          )}
        </div>
      </div>
      <p className='text-muted-foreground flex items-start gap-1.5 text-xs'>
        <Info className='mt-0.5 size-3.5 shrink-0' />
        {props.isEditing
          ? '保存后会自动同步到已推送的站点；改了 API 地址（Base URL）会重新校验各站点规则，不再符合的站点会撤下远程渠道。'
          : '站点可能要求 API 地址（Base URL）符合规则，一般要求留空；修改上方「API 地址」时这里会实时更新。'}
      </p>
    </SideDrawerSection>
  )
}
