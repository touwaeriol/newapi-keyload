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
import { LogIn } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { login } from '@/features/auth/api'
import { useAuthRedirect } from '@/features/auth/hooks/use-auth-redirect'
import { isAuthBundle } from '@/lib/api'
import { DEMO_PASSWORD } from '@/mock'

const ACCOUNTS = [
  { username: 'admin', role: '管理员', desc: '管理站点、模板、用户和系统设置；也能维护自己的渠道，查看所有渠道' },
  { username: 'acme', role: '供应商', desc: '上传自己的渠道，平台自动推送到站点' },
]

/** Prototype-only: the two demo accounts, with one-click sign-in. */
export function DemoAccounts(props: { redirectTo?: string }) {
  const { handleLoginSuccess } = useAuthRedirect()
  const [busy, setBusy] = useState<string | null>(null)
  return (
    <div className='border-border/60 bg-muted/30 rounded-lg border p-3' data-testid='demo-accounts'>
      <div className='text-sm font-medium'>原型演示账号</div>
      <p className='text-muted-foreground mt-0.5 text-xs'>
        两种账号相互独立，密码都是 <code className='bg-muted rounded px-1 font-mono'>{DEMO_PASSWORD}</code>。退出登录后可以换另一个账号登录。
      </p>
      <div className='mt-2 flex flex-col gap-2'>
        {ACCOUNTS.map((a) => (
          <div key={a.username} className='flex items-center gap-3 text-sm'>
            <div className='min-w-0 flex-1'>
              <div>
                <span className='font-mono font-medium'>{a.username}</span>
                <span className='text-muted-foreground'> / {DEMO_PASSWORD} · {a.role}</span>
              </div>
              <div className='text-muted-foreground truncate text-xs'>{a.desc}</div>
            </div>
            <Button
              type='button'
              size='sm'
              variant='outline'
              disabled={busy !== null}
              onClick={async () => {
                setBusy(a.username)
                try {
                  const res = await login({ username: a.username, password: DEMO_PASSWORD })
                  if (!res.success || !isAuthBundle(res.data)) throw new Error(res.message || '登录失败')
                  await handleLoginSuccess(res.data, props.redirectTo)
                  toast.success(`已登录：${a.username}`)
                } catch (e) {
                  toast.error((e as Error).message)
                } finally {
                  setBusy(null)
                }
              }}
            >
              <LogIn />
              以 {a.username} 登录
            </Button>
          </div>
        ))}
      </div>
    </div>
  )
}
