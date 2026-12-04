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
import { describe, expect, test } from 'vitest'

import {
  checkBaseUrlRule,
  DEFAULT_BASE_URL_RULE,
  validateBaseUrlRule,
} from '../base-url-rule'

type MatchCase = { rule: string; url: string | null; ok: boolean }

// Quick examples; the full cross-checked table shared with the Go backend is
// testdata/base_url_rule_cases.json (see base-url-rule-shared.test.ts).
const MATCH_CASES: MatchCase[] = [
  { rule: 'base_url == null', url: null, ok: true },
  { rule: 'base_url == null', url: '   ', ok: true },
  { rule: 'base_url == null', url: 'https://api.openai.com', ok: false },
  { rule: '', url: null, ok: true },
  { rule: '', url: 'https://api.openai.com', ok: false },
  { rule: 'base_url == "https://a.example"', url: 'https://a.example/', ok: true },
  { rule: 'base_url == "https://a.example"', url: ' https://a.example ', ok: true },
  { rule: 'base_url != "https://a.example"', url: 'https://b.example', ok: true },
  { rule: 'base_url != "https://a.example"', url: null, ok: true },
  { rule: 'base_url in ["https://a.example", "https://b.example"]', url: 'https://b.example', ok: true },
  { rule: 'base_url in ["https://a.example"]', url: null, ok: false },
  { rule: 'base_url not in ["https://a.example"]', url: 'https://c.example', ok: true },
  { rule: 'base_url not in ["https://a.example"]', url: null, ok: true },
  { rule: 'base_url matches "^https://relay\\.[a-z0-9-]+\\.example$"', url: 'https://relay.acme.example', ok: true },
  { rule: 'base_url matches "^https://"', url: null, ok: false },
  { rule: 'true', url: 'anything', ok: true },
  // && binds tighter than ||
  { rule: 'base_url == null || base_url == "https://a.example" && base_url == "https://b.example"', url: 'https://a.example', ok: false },
  { rule: 'base_url == null || base_url matches "^https://"', url: 'https://x.example', ok: true },
]

describe('checkBaseUrlRule', () => {
  test.each(MATCH_CASES)('rule "$rule" with url $url returns ok=$ok', (c) => {
    const result = checkBaseUrlRule(c.rule, c.url)

    expect(result.error).toBeUndefined()
    expect(result.ok).toBe(c.ok)
  })

  test('invalid rule returns ok=false with an i18n issue', () => {
    const result = checkBaseUrlRule('base_url ==', 'https://a.example')

    expect(result.ok).toBe(false)
    expect(result.error?.key).toBe('Missing comparison value')
  })
})

describe('validateBaseUrlRule', () => {
  test('default rule is valid', () => {
    expect(validateBaseUrlRule(DEFAULT_BASE_URL_RULE)).toBeNull()
  })

  test.each([
    ['base_url', 'Missing operator after base_url'],
    ['url == null', 'A condition must start with base_url'],
    ['base_url == "abc', 'String is missing its closing quote'],
    ['base_url ~= null', 'Unrecognized character "{{char}}"'],
    ['base_url matches "("', 'Invalid regular expression: {{pattern}}'],
    ['base_url == null extra', 'Unexpected content "{{token}}"'],
  ])('rule %s reports issue key %s', (rule, key) => {
    expect(validateBaseUrlRule(rule)?.key).toBe(key)
  })

  test('issue params carry the offending value', () => {
    expect(validateBaseUrlRule('base_url like "x"')).toEqual({
      key: 'Unsupported operator "{{op}}"',
      params: { op: 'like' },
    })
  })
})
