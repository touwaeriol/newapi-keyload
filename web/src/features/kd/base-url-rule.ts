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
 * An empty rule means the default rule (`base_url == null`).
 * The Go backend (service/baseurlrule) implements the same language; both run
 * testdata/base_url_rule_cases.json at the repository root.
 *
 * Pure functions only (no i18n / DOM): errors are returned as an i18n key plus
 * interpolation params, the UI renders them with t(issue.key, issue.params).
 */

export const DEFAULT_BASE_URL_RULE = 'base_url == null'

/** `desc` is an i18n key. */
export const BASE_URL_RULE_EXAMPLES: { rule: string; desc: string }[] = [
  { rule: 'base_url == null', desc: 'Must be empty (use the official address of the channel type); the default' },
  { rule: 'base_url in ["https://api.openai.com", "https://api.anthropic.com"]', desc: 'Must be one of the listed addresses' },
  { rule: 'base_url matches "^https://[a-z0-9-]+\\.example\\.com$"', desc: 'Must match the regular expression' },
  { rule: 'base_url == null || base_url matches "^https://"', desc: 'Empty, or any https address' },
  { rule: 'true', desc: 'Unrestricted' },
]

/** A rule syntax error: `key` is an i18n key, `params` its interpolation values. */
export interface BaseUrlRuleIssue {
  key: string
  params?: Record<string, string>
}

export class BaseUrlRuleError extends Error {
  readonly issue: BaseUrlRuleIssue
  constructor(key: string, params?: Record<string, string>) {
    super(key.replaceAll(/\{\{(\w+)\}\}/g, (_m, k: string) => params?.[k] ?? ''))
    this.name = 'BaseUrlRuleError'
    this.issue = { key, params }
  }
}

function fail(key: string, params?: Record<string, string>): never {
  throw new BaseUrlRuleError(key, params)
}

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
      if (j >= src.length) fail('String is missing its closing quote')
      out.push({ t: 'str', v: s.replaceAll('\\"', '"') })
      i = j + 1
      continue
    }
    const two = src.slice(i, i + 2)
    if (['==', '!=', '&&', '||'].includes(two)) { out.push({ t: 'op', v: two }); i += 2; continue }
    if ('[],'.includes(c)) { out.push({ t: 'punct', v: c }); i++; continue }
    const m = /^[A-Za-z_][A-Za-z0-9_]*/.exec(src.slice(i))
    if (m) { out.push({ t: 'id', v: m[0] }); i += m[0].length; continue }
    fail('Unrecognized character "{{char}}"', { char: c })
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
    if (!k || k.t !== t || (v && k.v !== v)) {
      if (v) fail('Expected "{{token}}" here', { token: v })
      if (t === 'str') fail('Expected a quoted string here')
      fail('Expected {{token}} here', { token: t })
    }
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
    if (!k) return fail('Incomplete expression')
    if (k.t === 'id' && k.v === 'true') return () => true
    if (k.t !== 'id' || k.v !== 'base_url') fail('A condition must start with base_url')
    const op = take()
    if (!op) return fail('Missing operator after base_url')
    if (op.v === '==' || op.v === '!=') {
      const r = take()
      if (!r) return fail('Missing comparison value')
      let eq: Cond
      if (r.t === 'id' && r.v === 'null') eq = (v) => v === null
      else if (r.t === 'str') { const s = norm(r.v); eq = (v) => v === s }
      else return fail('The comparison value must be null or a quoted string')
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
      try { re = new RegExp(s) } catch { return fail('Invalid regular expression: {{pattern}}', { pattern: s }) }
      return (v) => v !== null && re.test(v)
    }
    return fail('Unsupported operator "{{op}}"', { op: op.v })
  }
  const and = (): Cond => {
    const parts = [cond()]
    while (peek()?.t === 'op' && peek()?.v === '&&') { take(); parts.push(cond()) }
    return (v) => parts.every((f) => f(v))
  }
  const parts = [and()]
  while (peek()?.t === 'op' && peek()?.v === '||') { take(); parts.push(and()) }
  if (p < toks.length) fail('Unexpected content "{{token}}"', { token: toks[p].v })
  return (v) => parts.some((f) => f(v))
}

export function norm(v: string | null | undefined): string | null {
  const s = (v ?? '').trim().replace(/\/+$/, '')
  return s ? s : null
}

/** Throws a readable error when the rule is invalid. */
export function compileBaseUrlRule(rule: string): Cond {
  return parse(rule.trim() || DEFAULT_BASE_URL_RULE)
}

function toIssue(e: unknown): BaseUrlRuleIssue {
  if (e instanceof BaseUrlRuleError) return e.issue
  return { key: 'Invalid rule: {{message}}', params: { message: e instanceof Error ? e.message : String(e) } }
}

export function checkBaseUrlRule(rule: string, baseUrl: string | null | undefined): { ok: boolean; error?: BaseUrlRuleIssue } {
  try {
    return { ok: compileBaseUrlRule(rule)(norm(baseUrl)) }
  } catch (e) {
    return { ok: false, error: toIssue(e) }
  }
}

/** null when the rule is valid. */
export function validateBaseUrlRule(rule: string): BaseUrlRuleIssue | null {
  try {
    compileBaseUrlRule(rule)
    return null
  } catch (e) {
    return toIssue(e)
  }
}
