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
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { KeyRound, Loader2, PlugZap, RefreshCw, Server } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  SideDrawerSection,
  SideDrawerSectionHeader,
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
  sideDrawerSwitchItemClassName,
} from '@/components/drawer-layout'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Sheet, SheetClose, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { AUTH_TYPES, createSite, type Site, type SiteAuthType, SITE_TYPES, SYNC_INTERVALS, testSite, updateSite } from '@/features/kd/api'

export function SiteMutateDrawer(props: { open: boolean; onOpenChange: (v: boolean) => void; site?: Site | null }) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const editing = Boolean(props.site)
  const [name, setName] = useState('')
  const [siteType, setSiteType] = useState('new-api')
  const [baseUrl, setBaseUrl] = useState('')
  const [authType, setAuthType] = useState<SiteAuthType>('api_key')
  const [credential, setCredential] = useState('')
  const [userId, setUserId] = useState('1')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [syncInterval, setSyncInterval] = useState('10')
  const [enabled, setEnabled] = useState(true)
  const [remark, setRemark] = useState('')
  const [testState, setTestState] = useState<'idle' | 'testing' | 'ok' | 'fail'>('idle')
  const [testMsg, setTestMsg] = useState('')
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!props.open) return
    setName(props.site?.name ?? '')
    setSiteType(props.site?.type ?? 'new-api')
    setBaseUrl(props.site?.base_url ?? '')
    setAuthType(props.site?.auth_type ?? 'api_key')
    setCredential('')
    setUserId(String(props.site?.credential_user_id ?? 1))
    setUsername(props.site?.login_username ?? '')
    setPassword('')
    setSyncInterval(String(props.site?.sync_interval ?? 10))
    setEnabled(props.site ? props.site.status === 1 : true)
    setRemark(props.site?.remark ?? '')
    setTestState('idle')
  }, [props.open, props.site])

  const runTest = async () => {
    setTestState('testing')
    try {
      if (!editing && (authType === 'api_key' ? !credential.trim() || !userId.trim() : !username.trim() || !password)) throw new Error(authType === 'api_key' ? t('Please fill in the API Key and user ID first') : t('Please fill in the username and password first'))
      const r = await testSite(props.site?.id, { type: siteType, auth_type: authType, base_url: baseUrl, credential, credential_user_id: Number(userId) || 0, login_username: username, password })
      setTestState('ok')
      setTestMsg(authType === 'api_key'
        ? t('{{latency}}ms · {{siteType}} {{version}} · API Key has admin permission (New-Api-User: {{userId}}) · {{count}} channels on the remote site', { latency: r.latency, siteType, version: r.version, userId, count: r.remote_channel_count })
        : t('{{latency}}ms · {{siteType}} {{version}} · Account login succeeded, session obtained · {{count}} channels on the remote site', { latency: r.latency, siteType, version: r.version, count: r.remote_channel_count }))
    } catch (e) {
      setTestState('fail')
      setTestMsg((e as Error).message)
    }
  }

  const save = async () => {
    const missingCred = authType === 'api_key' ? !credential.trim() || !userId.trim() : !username.trim() || !password
    const switchedAuth = editing && props.site?.auth_type !== authType
    if (!name.trim() || !baseUrl.trim() || ((!editing || switchedAuth) && missingCred)) {
      toast.error(t('Please fill in the site name, Base URL and access credentials'))
      return
    }
    setSaving(true)
    try {
      const payload = { name, type: siteType, base_url: baseUrl, auth_type: authType, credential, credential_user_id: Number(userId) || 0, login_username: username, password, sync_interval: Number(syncInterval), status: enabled ? 1 : 2, remark }
      if (editing && props.site) {
        await updateSite({ id: props.site.id, ...payload })
        toast.success(t('Site saved'))
        props.onOpenChange(false)
      } else {
        const s = await createSite(payload)
        toast.success(t('Site created. Next: choose the accepted channel types'))
        props.onOpenChange(false)
        void navigate({ to: '/sites/$siteId', params: { siteId: String(s.id) }, search: { tab: 'types' } })
      }
      qc.invalidateQueries({ queryKey: ['kd-sites'] })
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-[600px]')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>{editing ? t('Edit site') : t('Add site')}</SheetTitle>
          <SheetDescription>{t("The platform uses these access credentials to call the remote site's admin API to create / update channels.")}</SheetDescription>
        </SheetHeader>
        <div className={sideDrawerFormClassName()}>
          <SideDrawerSection>
            <SideDrawerSectionHeader title={t('Basic information')} description={t('Name, site type and address')} icon={<Server className='h-4 w-4' />} iconTone='info' />
            <div className='grid gap-4 sm:grid-cols-2'>
              <div className='grid gap-2'>
                <Label>{t('Site name *')}</Label>
                <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={t('e.g. Main site A')} />
              </div>
              <div className='grid gap-2'>
                <Label>{t('Site type *')}</Label>
                <Select items={SITE_TYPES.map((o) => ({ value: o.value, label: t(o.label) }))} value={siteType} onValueChange={(v) => setSiteType(String(v))}>
                  <SelectTrigger className='w-full'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      {SITE_TYPES.map((o) => (
                        <SelectItem key={o.value} value={o.value} disabled={!o.enabled}>{t(o.label)}</SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <p className='text-muted-foreground text-xs'>{t('Decides which push adapter is used; reserved for other platforms')}</p>
              </div>
            </div>
            <div className='grid gap-2'>
              <Label>Base URL *</Label>
              <Input value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder='https://your-new-api.example' />
            </div>
            <div className={sideDrawerSwitchItemClassName()}>
              <div>
                <div className='text-sm font-medium'>{t('Enable site')}</div>
                <div className='text-muted-foreground text-xs'>{t('Disabling only pauses pushing and scheduled syncing for this site; remote channels already pushed stay unchanged. Pushing and syncing resume automatically after re-enabling')}</div>
              </div>
              <Switch checked={enabled} onCheckedChange={setEnabled} />
            </div>
          </SideDrawerSection>
          <SideDrawerSection>
            <SideDrawerSectionHeader title={t('Access credentials')} description={t("The platform uses these credentials to call the remote site's admin API. Stored encrypted; only masked values are shown.")} icon={<KeyRound className='h-4 w-4' />} iconTone='success' />
            <div className='grid gap-2'>
              <Label>{t('Authentication method *')}</Label>
              <Select items={AUTH_TYPES.map((o) => ({ value: o.value, label: t(o.label) }))} value={authType} onValueChange={(v) => { setAuthType(v as SiteAuthType); setTestState('idle') }}>
                <SelectTrigger className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {AUTH_TYPES.map((o) => (
                      <SelectItem key={o.value} value={o.value}>{t(o.label)}</SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
              <p className='text-muted-foreground text-xs'>{t(AUTH_TYPES.find((o) => o.value === authType)?.desc ?? '')}</p>
            </div>
            {authType === 'api_key' ? (
              <div className='grid gap-4 sm:grid-cols-3'>
                <div className='grid gap-2 sm:col-span-2'>
                  <Label>{t('API Key / access token')} {editing && props.site?.auth_type === 'api_key' ? '' : '*'}</Label>
                  <Input type='password' className='font-mono' value={credential} onChange={(e) => setCredential(e.target.value)} placeholder={editing && props.site?.auth_type === 'api_key' ? t('Set: {{masked}} (leave empty to keep)', { masked: props.site?.credential_masked }) : t('Generate it in new-api "Personal settings → System access token"')} />
                </div>
                <div className='grid gap-2'>
                  <Label>{t('User ID *')}</Label>
                  <Input value={userId} onChange={(e) => setUserId(e.target.value)} />
                </div>
              </div>
            ) : (
              <div className='grid gap-4 sm:grid-cols-2'>
                <div className='grid gap-2'>
                  <Label>{t('Username *')}</Label>
                  <Input value={username} onChange={(e) => setUsername(e.target.value)} placeholder={t('Admin username of the remote site')} autoComplete='off' />
                </div>
                <div className='grid gap-2'>
                  <Label>{t('Password')} {editing && props.site?.auth_type === 'password' ? '' : '*'}</Label>
                  <Input type='password' value={password} onChange={(e) => setPassword(e.target.value)} placeholder={editing && props.site?.auth_type === 'password' ? t('Set: {{masked}} (leave empty to keep)', { masked: props.site?.password_masked }) : t('The platform saves the session after login and signs in again when it expires')} autoComplete='new-password' />
                </div>
              </div>
            )}
            <div className='flex flex-wrap items-center gap-2'>
              <Button type='button' variant='outline' size='sm' onClick={runTest} disabled={testState === 'testing'}>
                {testState === 'testing' ? <Loader2 className='animate-spin' /> : <PlugZap />}
                {t('Test connection')}
              </Button>
              {testState === 'ok' && <StatusBadge label={t('Connected')} variant='success' showDot copyable={false} />}
              {testState === 'fail' && <StatusBadge label={t('Connection failed')} variant='danger' showDot copyable={false} />}
              {(testState === 'ok' || testState === 'fail') && <span className='text-muted-foreground text-xs'>{testMsg}</span>}
            </div>
          </SideDrawerSection>
          <SideDrawerSection>
            <SideDrawerSectionHeader title={t('Scheduled sync')} description={t('A background job pulls channel status and used quota from the site at this interval (channels auto-disabled by the site are flagged on the overview page).')} icon={<RefreshCw className='h-4 w-4' />} iconTone='info' />
            <div className='grid gap-2 sm:w-64'>
              <Label>{t('Sync interval')}</Label>
              <Select items={SYNC_INTERVALS.map((o) => ({ value: String(o.value), label: t(o.label) }))} value={syncInterval} onValueChange={(v) => setSyncInterval(String(v))}>
                <SelectTrigger className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {SYNC_INTERVALS.map((o) => (
                      <SelectItem key={o.value} value={String(o.value)}>{t(o.label)}</SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>
          </SideDrawerSection>
          <SideDrawerSection>
            <div className='grid gap-2'>
              <Label>{t('Remark')}</Label>
              <Textarea value={remark} onChange={(e) => setRemark(e.target.value)} placeholder={t('Visible only within the platform')} />
            </div>
          </SideDrawerSection>
        </div>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <SheetClose render={<Button variant='outline' />}>{t('Cancel')}</SheetClose>
          <Button onClick={save} disabled={saving}>
            {saving && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
            {editing ? t('Save') : t('Create and continue')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
