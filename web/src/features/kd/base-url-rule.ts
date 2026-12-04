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
/**
 * KeyDispatch: Base URL rule expressions.
 *
 * Grammar (no parentheses; && binds tighter than ||):
 *   rule    := or
 *   or      := and ( "||" and )*
 *   and     := cond ( "&&" cond )*
 *   cond    := "base_url" ( "==" | "!=" ) ( "null" | STRING )
 *            | "base_url" "not"? "in" "[" STRING ( "," STRING )* "]"
 *            | "base_url" "matches" STRING          (JavaScript RegExp)
 *            | "true"
 * STRING is double-quoted. An empty / whitespace base_url counts as null.
 * URLs are compared after trimming and dropping a trailing slash.
 * An empty rule means DEFAULT_BASE_URL_RULE.
 * The Go backend (service/baseurlrule) implements the same language; both run
 * testdata/base_url_rule_cases.json at the repository root.
 */

export const DEFAULT_BASE_URL_RULE = 'base_url == null'

export const BASE_URL_RULE_EXAMPLES: { rule: string; desc: string }[] = [
  { rule: 'base_url == null', desc: '必须留空（使用渠道类型的官方地址），默认值' },
  { rule: 'base_url in ["https://api.openai.com", "https://api.anthropic.com"]', desc: '只能是列出的地址之一' },
  { rule: 'base_url matches "^https://[a-z0-9-]+\\.example\\.com$"', desc: '符合正则表达式' },
  { rule: 'base_url == null || base_url matches "^https://"', desc: '留空，或者是任意 https 地址' },
  { rule: 'true', desc: '不限制' },
]

type Tok = { t: 'id' | 'str' | 'op' | 'punct'; v: string }

function tokenize(src: string): Tok[] {
  const out: Tok[] = []
  let i = 0
  while (i < src.length) {
    const c = src[i]
    if (/\s/.test(c)) { i++; continue }
    if (c === '"') {
      let j = i + 1
      let s = ''
      while (j < src.length && src[j] !== '"') {
        if (src[j] === '\\' && j + 1 < src.length) { s += src[j] + src[j + 1]; j += 2; continue }
        s += src[j]; j++
      }
      if (j >= src.length) throw new Error('字符串缺少结束引号')
      out.push({ t: 'str', v: s.replaceAll('\\"', '"') })
      i = j + 1
      continue
    }
    const two = src.slice(i, i + 2)
    if (['==', '!=', '&&', '||'].includes(two)) { out.push({ t: 'op', v: two }); i += 2; continue }
    if ('[],'.includes(c)) { out.push({ t: 'punct', v: c }); i++; continue }
    const m = /^[A-Za-z_][A-Za-z0-9_]*/.exec(src.slice(i))
    if (m) { out.push({ t: 'id', v: m[0] }); i += m[0].length; continue }
    throw new Error(`无法识别的字符「${c}」`)
  }
  return out
}

type Cond = (v: string | null) => boolean

function parse(src: string): Cond {
  const toks = tokenize(src)
  let p = 0
  const peek = () => toks[p]
  const take = () => toks[p++]
  const expect = (t: Tok['t'], v?: string) => {
    const k = take()
    if (!k || k.t !== t || (v && k.v !== v)) throw new Error(`此处应为 ${v ?? (t === 'str' ? '带引号的字符串' : t)}`)
    return k
  }
  const strList = () => {
    expect('punct', '[')
    const list: string[] = [norm(expect('str').v) ?? '']
    while (peek()?.t === 'punct' && peek()?.v === ',') { take(); list.push(norm(expect('str').v) ?? '') }
    expect('punct', ']')
    return list
  }
  const cond = (): Cond => {
    const k = take()
    if (!k) throw new Error('表达式不完整')
    if (k.t === 'id' && k.v === 'true') return () => true
    if (k.t !== 'id' || k.v !== 'base_url') throw new Error('条件必须以 base_url 开头')
    const op = take()
    if (!op) throw new Error('base_url 后面缺少运算符')
    if (op.v === '==' || op.v === '!=') {
      const r = take()
      if (!r) throw new Error('缺少比较值')
      let eq: Cond
      if (r.t === 'id' && r.v === 'null') eq = (v) => v === null
      else if (r.t === 'str') { const s = norm(r.v); eq = (v) => v === s }
      else throw new Error('比较值应为 null 或带引号的字符串')
      return op.v === '==' ? eq : (v) => !eq(v)
    }
    if (op.t === 'id' && op.v === 'not') {
      expect('id', 'in')
      const list = strList()
      return (v) => v === null || !list.includes(v)
    }
    if (op.t === 'id' && op.v === 'in') {
      const list = strList()
      return (v) => v !== null && list.includes(v)
    }
    if (op.t === 'id' && op.v === 'matches') {
      const s = expect('str').v
      let re: RegExp
      try { re = new RegExp(s) } catch { throw new Error(`正则表达式无效：${s}`) }
      return (v) => v !== null && re.test(v)
    }
    throw new Error(`不支持的运算符「${op.v}」`)
  }
  const and = (): Cond => {
    const parts = [cond()]
    while (peek()?.t === 'op' && peek()?.v === '&&') { take(); parts.push(cond()) }
    return (v) => parts.every((f) => f(v))
  }
  const parts = [and()]
  while (peek()?.t === 'op' && peek()?.v === '||') { take(); parts.push(and()) }
  if (p < toks.length) throw new Error(`多余的内容「${toks[p].v}」`)
  return (v) => parts.some((f) => f(v))
}

export function norm(v: string | null | undefined): string | null {
  const s = (v ?? '').trim().replace(/\/+$/, '')
  return s ? s : null
}

/** Throws a readable error when the rule is invalid. An empty rule means DEFAULT_BASE_URL_RULE (same as the Go backend). */
export function compileBaseUrlRule(rule: string): Cond {
  const src = rule.trim()
  return parse(src || DEFAULT_BASE_URL_RULE)
}

export function checkBaseUrlRule(rule: string, baseUrl: string | null | undefined): { ok: boolean; error?: string } {
  try {
    return { ok: compileBaseUrlRule(rule)(norm(baseUrl)) }
  } catch (e) {
    return { ok: false, error: (e as Error).message }
  }
}

export function validateBaseUrlRule(rule: string): string | null {
  try { compileBaseUrlRule(rule); return null } catch (e) { return (e as Error).message }
}
