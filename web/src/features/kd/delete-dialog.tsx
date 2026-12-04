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
import { AlertCircle, CheckCircle2, Loader2, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { cn } from '@/lib/utils'

import { deleteChannelOnSite, finishChannelDelete, startChannelDelete } from './api'

type Step = { site_id: number; site_name: string; remote_id: number; state: 'waiting' | 'running' | 'ok' | 'failed'; message: string }

/**
 * KeyDispatch delete: remote channels are deleted site by site first; the local channel is
 * deleted only when every remote channel is gone. Any failure keeps the local channel
 * (state 「部分失败」) so it can be retried later.
 */
export function KdDeleteChannelDialog(props: { open: boolean; onOpenChange: (v: boolean) => void; channelId: number; channelName: string; retry?: boolean }) {
  const qc = useQueryClient()
  const [phase, setPhase] = useState<'confirm' | 'running' | 'done'>('confirm')
  const [steps, setSteps] = useState<Step[]>([])
  const [result, setResult] = useState<{ deleted: boolean; reason: string } | null>(null)
  useEffect(() => {
    if (props.open) { setPhase('confirm'); setSteps([]); setResult(null) }
  }, [props.open])

  const run = async () => {
    setPhase('running')
    try {
      const targets = await startChannelDelete(props.channelId)
      let list: Step[] = targets.map((t) => ({ ...t, state: 'waiting', message: '' }))
      setSteps(list)
      const failures: string[] = []
      for (const t of targets) {
        list = list.map((x) => (x.site_id === t.site_id ? { ...x, state: 'running' } : x))
        setSteps(list)
        await new Promise((r) => setTimeout(r, 450))
        const r = await deleteChannelOnSite(props.channelId, t.site_id)
        if (!r.ok) failures.push(`${t.site_name}：${r.message}`)
        list = list.map((x) => (x.site_id === t.site_id ? { ...x, state: r.ok ? 'ok' : 'failed', message: r.message } : x))
        setSteps(list)
      }
      const fin = await finishChannelDelete(props.channelId, failures)
      setResult({ deleted: fin.deleted, reason: fin.deleting?.reason ?? '' })
      if (fin.deleted) toast.success('所有远程渠道已删除，本地渠道已删除')
      else toast.error('有站点删除失败，本地渠道已保留')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setPhase('done')
    }
  }
  // refresh lists only when the dialog closes, so the result stays visible even if the row disappears
  const close = () => {
    if (phase === 'done') {
      qc.invalidateQueries({ queryKey: ['channels'] })
      qc.invalidateQueries({ queryKey: ['kd-push-logs'] })
      qc.invalidateQueries({ queryKey: ['kd-sites'] })
      qc.invalidateQueries({ queryKey: ['kd-overview'] })
    }
    props.onOpenChange(false)
  }

  return (
    <Dialog open={props.open} onOpenChange={(v) => { if (!v && phase !== 'running') close() }}>
      <DialogContent className='sm:max-w-lg' data-testid='kd-delete-dialog'>
        <DialogHeader>
          <DialogTitle>{props.retry ? '重试删除' : '删除渠道'}「{props.channelName}」</DialogTitle>
          <DialogDescription>
            先逐个删除各站点上的远程渠道；全部删除成功后才删除本地渠道。任何一个站点删不掉（例如 mangoglow 不支持删除，只能禁用归档；归档不算删除，需要站点管理员在后台硬删除后再重试），本地渠道都会保留并标记「部分失败」，之后可以重试。
          </DialogDescription>
        </DialogHeader>
        {phase !== 'confirm' && (
          <div className='flex flex-col gap-2'>
            {steps.length === 0 && phase === 'running' && <div className='text-muted-foreground flex items-center gap-2 text-sm'><Loader2 className='size-4 animate-spin' />准备中…</div>}
            {steps.map((st) => (
              <div key={st.site_id} className={cn('border-border/60 rounded-lg border p-2.5 text-sm', st.state === 'failed' && 'border-destructive/40 bg-destructive/5')}>
                <div className='flex items-center gap-2'>
                  {st.state === 'running' && <Loader2 className='size-4 animate-spin' />}
                  {st.state === 'waiting' && <span className='bg-muted size-4 rounded-full' />}
                  {st.state === 'ok' && <CheckCircle2 className='text-success size-4' />}
                  {st.state === 'failed' && <AlertCircle className='text-destructive size-4' />}
                  <span className='font-medium'>{st.site_name}</span>
                  <span className='text-muted-foreground text-xs'>远程渠道 #{st.remote_id}</span>
                  <span className='flex-1' />
                  <span className='text-xs'>{{ waiting: '等待', running: '删除中…', ok: '已删除', failed: '失败' }[st.state]}</span>
                </div>
                {st.message && st.state !== 'ok' && <div className='text-destructive mt-1 text-xs'>{st.message}</div>}
              </div>
            ))}
            {phase === 'done' && steps.length === 0 && <div className='text-muted-foreground text-sm'>没有已推送的远程渠道。</div>}
            {result && (
              <div className={cn('rounded-md px-3 py-2 text-sm', result.deleted ? 'bg-success/10 text-success' : 'bg-destructive/10 text-destructive')} data-testid='kd-delete-result'>
                {result.deleted ? '远程渠道已全部删除，本地渠道已删除。' : `本地渠道已保留，状态「部分失败」：${result.reason}`}
              </div>
            )}
          </div>
        )}
        <DialogFooter>
          {phase === 'confirm' && (
            <>
              <Button variant='outline' onClick={close}>取消</Button>
              <Button variant='destructive' onClick={run}><Trash2 />{props.retry ? '重试删除' : '删除'}</Button>
            </>
          )}
          {phase === 'running' && <Button disabled><Loader2 className='animate-spin' />正在删除…</Button>}
          {phase === 'done' && <Button onClick={close}>关闭</Button>}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
