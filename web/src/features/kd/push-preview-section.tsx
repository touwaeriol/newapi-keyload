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
import { useTranslation } from 'react-i18next'

import { SideDrawerSection, SideDrawerSectionHeader } from '@/components/drawer-layout'
import { CHANNEL_TYPES } from '@/features/channels/constants'
import type { ChannelFormValues } from '@/features/channels/lib/channel-form'
import { cn } from '@/lib/utils'

import { getPushPreview, kdKeys, type PushPlanItem, useIsAdmin } from './api'
import { useKdMeta } from './hooks'
import { PushBadge } from './push-status'

/** Why a site is (not) a push target; for a target, the models and group it gets. */
function PlanItemNote(props: { item: PushPlanItem; isAdmin: boolean; hasModels: boolean }) {
  const { t } = useTranslation()
  const it = props.item
  if (it.withdrawn) {
    return (
      <span>
        {' · '}
        {props.isAdmin
          ? t('Withdrawn by an admin, not pushed automatically (you can push it again in the push details)')
          : t('Withdrawn by an admin, not pushed automatically')}
      </span>
    )
  }
  if (!it.eligible) return <span className='font-mono break-all'> · {it.reason}</span>
  return (
    <span className='text-muted-foreground'>
      {' · '}
      {props.hasModels
        ? t('Models: {{models}}', { models: it.models.join(', ') })
        : t('Fill in the models below')}
      {' · '}
      {t('Group: {{group}}', { group: it.group })}
    </span>
  )
}

/**
 * KeyDispatch: read-only preview of the automatic push. The platform pushes a channel to
 * every enabled site that accepts its type, whose Base URL rule it satisfies and that accepts at
 * least one of its models; each site gets the accepted models and its template's group and fields.
 */
export function KdPushPreviewSection(props: { form: UseFormReturn<ChannelFormValues>; currentType: number; isEditing: boolean; channelId?: number }) {
  const { t } = useTranslation()
  const baseUrlLive = props.form.watch('base_url') ?? ''
  const modelsLive = props.form.watch('models') ?? ''
  const hasModels = Boolean(modelsLive.trim())
  const [baseUrl, setBaseUrl] = useState(baseUrlLive)
  const [models, setModels] = useState(modelsLive)
  useEffect(() => {
    const timer = setTimeout(() => {
      setBaseUrl(baseUrlLive)
      setModels(modelsLive)
    }, 300)
    return () => clearTimeout(timer)
  }, [baseUrlLive, modelsLive])
  const typeLabel = CHANNEL_TYPES[props.currentType as keyof typeof CHANNEL_TYPES] ?? String(props.currentType)
  const preview = useQuery({
    queryKey: kdKeys.preview(props.currentType, baseUrl, models, props.channelId),
    queryFn: () => getPushPreview(props.currentType, baseUrl, models, props.channelId),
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
        title={t('Auto push')}
        description={t('Pushed automatically by channel type to sites that accept {{type}}, no manual selection needed. Each site only gets the models it accepts; group, priority and the other settings come from the site template.', { type: typeLabel })}
        icon={<Send className='h-4 w-4' aria-hidden='true' />}
        iconTone='success'
      />
      <div className='border-border/60 bg-muted/30 rounded-lg border p-3 text-sm' data-testid='kd-push-preview'>
        <div className='font-medium'>
          {targets.length ? <>{t('Will be pushed automatically to: {{sites}}', { sites: targets.map((x) => x.site_name).join(t(', ')) })}</> : t('Currently not pushed to any site')}
        </div>
        <div className='mt-2 flex flex-col gap-1.5'>
          {items.map((it) => {
            const cur = existing?.pushes.find((p) => p.site_id === it.site_id)
            return (
              <div key={it.site_id} className={cn('flex items-start gap-2 text-xs', (!it.eligible || it.withdrawn) && 'text-muted-foreground')}>
                {it.eligible && !it.withdrawn ? <CheckCircle2 className='text-success mt-0.5 size-3.5 shrink-0' /> : <MinusCircle className='mt-0.5 size-3.5 shrink-0' />}
                <div className='min-w-0 flex-1'>
                  <span className='text-foreground font-medium'>{it.site_name}</span>
                  <PlanItemNote item={it} isAdmin={isAdmin} hasModels={hasModels} />
                </div>
                {props.isEditing && cur && <PushBadge status={cur.status} />}
              </div>
            )
          })}
          {items.length === 0 && !preview.isLoading && (
            <div className='text-muted-foreground text-xs'>{t('No site accepts {{type}}. The channel is stored on the platform first and pushed automatically once an admin enables this type for a site.', { type: typeLabel })}</div>
          )}
        </div>
      </div>
      <p className='text-muted-foreground flex items-start gap-1.5 text-xs'>
        <Info className='mt-0.5 size-3.5 shrink-0' />
        {props.isEditing
          ? t('After saving, changes sync automatically to the sites already pushed to; changing the API address (Base URL) re-checks each site\'s rules, and sites no longer matched withdraw the remote channel.')
          : t('Sites may require the API address (Base URL) to match their rules, usually left empty; this updates live when you edit "API address" above.')}
      </p>
    </SideDrawerSection>
  )
}
