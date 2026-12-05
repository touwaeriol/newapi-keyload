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
import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

// Backed by service/option.go: LoginFailLimitCount / LoginFailLimitWindowMinutes (1–100000).
const MAX_LIMIT_VALUE = 100000

type LoginLimitFormValues = {
  LoginFailLimitCount: number
  LoginFailLimitWindowMinutes: number
}

type LoginLimitSectionProps = {
  defaultValues: LoginLimitFormValues
}

export function LoginLimitSection(props: LoginLimitSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const schema = z.object({
    LoginFailLimitCount: z
      .number()
      .int()
      .min(1, { error: () => t('Enter an integer between 1 and 100000') })
      .max(MAX_LIMIT_VALUE, { error: () => t('Enter an integer between 1 and 100000') }),
    LoginFailLimitWindowMinutes: z
      .number()
      .int()
      .min(1, { error: () => t('Enter an integer between 1 and 100000') })
      .max(MAX_LIMIT_VALUE, { error: () => t('Enter an integer between 1 and 100000') }),
  })

  const form = useForm<LoginLimitFormValues>({
    resolver: zodResolver(schema),
    mode: 'onChange',
    defaultValues: props.defaultValues,
  })

  useEffect(() => {
    form.reset(props.defaultValues)
  }, [props.defaultValues, form])

  const onSubmit = async (values: LoginLimitFormValues) => {
    for (const key of Object.keys(values) as Array<keyof LoginLimitFormValues>) {
      if (values[key] !== props.defaultValues[key]) {
        await updateOption.mutateAsync({ key, value: values[key] })
      }
    }
  }

  return (
    <SettingsSection title={t('Login Failure Limit')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
          />
          <p className='text-muted-foreground text-sm'>
            {t(
              'After this many failed sign-ins for one username within the window, that username is locked until the window ends. One IP address may fail 4 times as often.'
            )}
          </p>
          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='LoginFailLimitCount'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Failed attempts before lock')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={MAX_LIMIT_VALUE}
                      step={1}
                      {...field}
                      onChange={(e) => field.onChange(Number.parseInt(e.target.value, 10) || 0)}
                    />
                  </FormControl>
                  <FormDescription>{t('Default: 5')}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='LoginFailLimitWindowMinutes'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Lock window (minutes)')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={MAX_LIMIT_VALUE}
                      step={1}
                      {...field}
                      onChange={(e) => field.onChange(Number.parseInt(e.target.value, 10) || 0)}
                    />
                  </FormControl>
                  <FormDescription>{t('Default: 15')}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
