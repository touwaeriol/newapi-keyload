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
  const qc = useQueryClient()
  const navigate = useNavigate()
  const editing = Boolean(props.site)
  const [name, setName] = useState('')
  const [siteType, setSiteType] = useState('new-api')
  const [baseUrl, setBaseUrl] = useState('')
  const [authType, setAuthType] = useState<SiteAuthType>('token')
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
    setSiteType(props.site?.site_type ?? 'new-api')
    setBaseUrl(props.site?.base_url ?? '')
    setAuthType(props.site?.auth_type ?? 'token')
    setCredential('')
    setUserId(props.site?.credential_user_id ?? '1')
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
      if (!editing && (authType === 'token' ? !credential.trim() || !userId.trim() : !username.trim() || !password)) throw new Error(authType === 'token' ? '请先填写 API Key 和用户 ID' : '请先填写账号和密码')
      const r = await testSite(props.site?.id, { auth_type: authType, base_url: baseUrl })
      setTestState('ok')
      setTestMsg(authType === 'token'
        ? `${r.latency}ms · ${siteType} ${r.version} · API Key 有管理员权限（New-Api-User: ${userId}）· 远程现有 ${r.remote_channel_count} 个渠道`
        : `${r.latency}ms · ${siteType} ${r.version} · 账号登录成功，已获取 session · 远程现有 ${r.remote_channel_count} 个渠道`)
    } catch (e) {
      setTestState('fail')
      setTestMsg((e as Error).message)
    }
  }

  const save = async () => {
    const missingCred = authType === 'token' ? !credential.trim() || !userId.trim() : !username.trim() || !password
    const switchedAuth = editing && props.site?.auth_type !== authType
    if (!name.trim() || !baseUrl.trim() || ((!editing || switchedAuth) && missingCred)) {
      toast.error('请填写站点名称、Base URL 和访问凭据')
      return
    }
    setSaving(true)
    try {
      const payload = { name, site_type: siteType, base_url: baseUrl, auth_type: authType, credential, credential_user_id: userId, login_username: username, password, sync_interval: Number(syncInterval), status: enabled ? 1 : 2, remark }
      if (editing && props.site) {
        await updateSite({ id: props.site.id, ...payload })
        toast.success('站点已保存')
        props.onOpenChange(false)
      } else {
        const s = await createSite(payload)
        toast.success('站点已创建，下一步：选择可接收的渠道类型')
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
          <SheetTitle>{editing ? '编辑站点' : '新增站点'}</SheetTitle>
          <SheetDescription>平台使用这里的访问凭据调用远程站点的管理接口，创建 / 更新渠道。</SheetDescription>
        </SheetHeader>
        <div className={sideDrawerFormClassName()}>
          <SideDrawerSection>
            <SideDrawerSectionHeader title='基本信息' description='名称、站点类型与地址' icon={<Server className='h-4 w-4' />} iconTone='info' />
            <div className='grid gap-4 sm:grid-cols-2'>
              <div className='grid gap-2'>
                <Label>站点名称 *</Label>
                <Input value={name} onChange={(e) => setName(e.target.value)} placeholder='例如：主站 A' />
              </div>
              <div className='grid gap-2'>
                <Label>站点类型 *</Label>
                <Select items={SITE_TYPES.map((t) => ({ value: t.value, label: t.label }))} value={siteType} onValueChange={(v) => setSiteType(String(v))}>
                  <SelectTrigger className='w-full'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      {SITE_TYPES.map((t) => (
                        <SelectItem key={t.value} value={t.value} disabled={!t.enabled}>{t.label}</SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <p className='text-muted-foreground text-xs'>决定使用哪个推送适配器，预留其他平台</p>
              </div>
            </div>
            <div className='grid gap-2'>
              <Label>Base URL *</Label>
              <Input value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder='https://your-new-api.example' />
            </div>
            <div className={sideDrawerSwitchItemClassName()}>
              <div>
                <div className='text-sm font-medium'>启用站点</div>
                <div className='text-muted-foreground text-xs'>停用只暂停向该站点推送和定时同步，已推送的远程渠道保持不变；重新启用后自动补推和同步</div>
              </div>
              <Switch checked={enabled} onCheckedChange={setEnabled} />
            </div>
          </SideDrawerSection>
          <SideDrawerSection>
            <SideDrawerSectionHeader title='访问凭据' description='平台用这里的凭据调用远程站点的管理接口。加密存储，界面只显示掩码。' icon={<KeyRound className='h-4 w-4' />} iconTone='success' />
            <div className='grid gap-2'>
              <Label>认证方式 *</Label>
              <Select items={AUTH_TYPES.map((t) => ({ value: t.value, label: t.label }))} value={authType} onValueChange={(v) => { setAuthType(v as SiteAuthType); setTestState('idle') }}>
                <SelectTrigger className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {AUTH_TYPES.map((t) => (
                      <SelectItem key={t.value} value={t.value}>{t.label}</SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
              <p className='text-muted-foreground text-xs'>{AUTH_TYPES.find((t) => t.value === authType)?.desc}</p>
            </div>
            {authType === 'token' ? (
              <div className='grid gap-4 sm:grid-cols-3'>
                <div className='grid gap-2 sm:col-span-2'>
                  <Label>API Key / 访问令牌 {editing && props.site?.auth_type === 'token' ? '' : '*'}</Label>
                  <Input type='password' className='font-mono' value={credential} onChange={(e) => setCredential(e.target.value)} placeholder={editing && props.site?.auth_type === 'token' ? `已设置：${props.site?.credential_masked}（留空不修改）` : '在 new-api「个人设置 → 系统访问令牌」生成'} />
                </div>
                <div className='grid gap-2'>
                  <Label>用户 ID *</Label>
                  <Input value={userId} onChange={(e) => setUserId(e.target.value)} />
                </div>
              </div>
            ) : (
              <div className='grid gap-4 sm:grid-cols-2'>
                <div className='grid gap-2'>
                  <Label>账号 *</Label>
                  <Input value={username} onChange={(e) => setUsername(e.target.value)} placeholder='远程站点的管理员账号' autoComplete='off' />
                </div>
                <div className='grid gap-2'>
                  <Label>密码 {editing && props.site?.auth_type === 'password' ? '' : '*'}</Label>
                  <Input type='password' value={password} onChange={(e) => setPassword(e.target.value)} placeholder={editing && props.site?.auth_type === 'password' ? `已设置：${props.site?.password_masked}（留空不修改）` : '平台登录后保存 session，过期自动重新登录'} autoComplete='new-password' />
                </div>
              </div>
            )}
            <div className='flex flex-wrap items-center gap-2'>
              <Button type='button' variant='outline' size='sm' onClick={runTest} disabled={testState === 'testing'}>
                {testState === 'testing' ? <Loader2 className='animate-spin' /> : <PlugZap />}
                测试连接
              </Button>
              {testState === 'ok' && <StatusBadge label='连接成功' variant='success' showDot copyable={false} />}
              {testState === 'fail' && <StatusBadge label='连接失败' variant='danger' showDot copyable={false} />}
              {(testState === 'ok' || testState === 'fail') && <span className='text-muted-foreground text-xs'>{testMsg}</span>}
            </div>
          </SideDrawerSection>
          <SideDrawerSection>
            <SideDrawerSectionHeader title='定时同步' description='后台定时任务按这个间隔从站点回拉渠道状态和已用额度（被站点自动禁用的渠道会在概括页提示）。' icon={<RefreshCw className='h-4 w-4' />} iconTone='info' />
            <div className='grid gap-2 sm:w-64'>
              <Label>同步间隔</Label>
              <Select items={SYNC_INTERVALS.map((t) => ({ value: String(t.value), label: t.label }))} value={syncInterval} onValueChange={(v) => setSyncInterval(String(v))}>
                <SelectTrigger className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {SYNC_INTERVALS.map((t) => (
                      <SelectItem key={t.value} value={String(t.value)}>{t.label}</SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>
          </SideDrawerSection>
          <SideDrawerSection>
            <div className='grid gap-2'>
              <Label>备注</Label>
              <Textarea value={remark} onChange={(e) => setRemark(e.target.value)} placeholder='仅平台内可见' />
            </div>
          </SideDrawerSection>
        </div>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <SheetClose render={<Button variant='outline' />}>取消</SheetClose>
          <Button onClick={save} disabled={saving}>
            {saving && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
            {editing ? '保存' : '创建并继续配置'}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
