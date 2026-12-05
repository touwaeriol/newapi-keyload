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

import { type KdTemplateMode, templateExtras } from './lib/template'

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
        description={t('One template per accepted channel type. When a channel of this type is pushed to this site, the group (required), model mapping, priority, weight and other settings below are used; the models pushed are the channel\'s models that the accepted list takes. The channel\'s key and API address stay unchanged.')}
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
