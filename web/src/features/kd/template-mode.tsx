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
import { LayoutTemplate } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SideDrawerSection, SideDrawerSectionHeader } from '@/components/drawer-layout'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import type { Channel } from '@/features/channels/types'

import type { SiteTemplate } from './api'

export type KdTemplateMode = {
  siteId: number
  siteName: string
  template?: SiteTemplate
  defaultType: number
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  onSubmit: (formValues: any) => Promise<void>
}

/** Extra template-only settings, read by the site page when saving. */
export const templateExtras = { name_rule: '{supplier}-{type}-{seq}' }

export function templateToChannelLike(mode: KdTemplateMode): Channel {
  const t = mode.template
  return {
    id: 0, type: t?.channel_type ?? mode.defaultType, key: '', openai_organization: '', test_model: t?.test_model ?? '', status: 1,
    name: t?.name ?? '', weight: t?.weight ?? 0, created_time: 0, test_time: 0, response_time: 0, base_url: t?.base_url ?? '',
    other: '', balance: 0, balance_updated_time: 0, models: t?.models ?? '', group: t?.group ?? 'default', used_quota: 0,
    model_mapping: t?.model_mapping ?? '', status_code_mapping: t?.status_code_mapping ?? '', priority: t?.priority ?? 0,
    auto_ban: t?.auto_ban ?? 1, other_info: '', tag: t?.tag ?? '', setting: '', param_override: t?.param_override ?? '',
    header_override: '', remark: t?.remark ?? '', max_input_tokens: 0,
    channel_info: { is_multi_key: false, multi_key_size: 0, multi_key_polling_index: 0, multi_key_mode: 'random' },
    settings: '{}',
  } as Channel
}

export function KdTemplateExtraSection(props: { mode: KdTemplateMode }) {
  const { t } = useTranslation()
  const [nameRule, setNameRule] = useState(props.mode.template?.name_rule ?? '{supplier}-{type}-{seq}')
  useEffect(() => {
    templateExtras.name_rule = nameRule
  }, [nameRule])
  return (
    <SideDrawerSection>
      <SideDrawerSectionHeader
        title={t('Template settings')}
        description={t('Templates are optional: at most one per channel type per site. When the platform pushes a channel of this type to this site, the fields below are used as the remote channel\'s defaults (the channel\'s own key and API address stay unchanged).')}
        icon={<LayoutTemplate className='h-4 w-4' aria-hidden='true' />}
        iconTone='success'
      />
      <div className='grid gap-2'>
        <Label>{t('Channel naming rule when pushing to the site')}</Label>
        <Input value={nameRule} onChange={(e) => setNameRule(e.target.value)} className='font-mono' />
        <p className='text-muted-foreground text-xs'>{t('Available variables:')}{'{supplier}'} {'{type}'} {'{seq}'} {'{date}'}</p>
      </div>
    </SideDrawerSection>
  )
}
