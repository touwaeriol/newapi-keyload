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
import { useTranslation } from 'react-i18next'

import { Switch } from '@/components/ui/switch'

import {
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsSection } from '../components/settings-section'

// KeyDispatch: username + password is the only way to sign in and self sign-up is closed
// (accounts are created by admins in User Management), so there is nothing to configure here.
// The backend refuses to turn PasswordLoginEnabled off; the switch is shown read-only.
export function BasicAuthSection() {
  const { t } = useTranslation()

  return (
    <SettingsSection title={t('Basic Authentication')}>
      <SettingsSwitchItem>
        <SettingsSwitchContent>
          <span className='text-sm font-medium'>{t('Password Login')}</span>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Username + password is the only sign-in method and cannot be turned off. Self sign-up is closed: admins create accounts in User Management.'
            )}
          </p>
        </SettingsSwitchContent>
        <Switch
          checked
          disabled
          aria-label={t('Password Login')}
        />
      </SettingsSwitchItem>
    </SettingsSection>
  )
}
