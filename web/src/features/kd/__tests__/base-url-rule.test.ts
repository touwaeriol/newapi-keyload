import { readFileSync } from 'node:fs'
import path from 'node:path'

import { describe, expect, test } from 'vitest'

import zh from '@/i18n/locales/zh.json'

import { checkBaseUrlRule, DEFAULT_BASE_URL_RULE, validateBaseUrlRule } from '../base-url-rule'

type RuleCase = {
  name: string
  rule: string
  error?: string // Go message; must equal the zh translation of the issue
  error_key?: string // frontend i18n key
  error_params?: Record<string, string>
  checks?: { base_url: string | null; ok: boolean }[]
}

// Shared with the Go backend (service/baseurlrule) so both sides accept, reject, match and word errors identically.
// oxlint-disable-next-line unicorn/prefer-module -- jsdom gives import.meta.url an http scheme
const casesPath = path.resolve(__dirname, '../../../../../testdata/base_url_rule_cases.json')
const table = JSON.parse(readFileSync(casesPath, 'utf8')) as { cases: RuleCase[] }
const zhMessages = (zh as { translation: Record<string, string> }).translation

function renderZh(key: string, params?: Record<string, string>): string {
  const template = zhMessages[key] ?? key
  return template.replaceAll(/\{\{(\w+)\}\}/g, (_m, name: string) => params?.[name] ?? '')
}

describe('base_url rule (shared cases)', () => {
  test('case table is not empty', () => {
    expect(table.cases.length).toBeGreaterThan(0)
  })

  test('default rule is valid', () => {
    expect(validateBaseUrlRule(DEFAULT_BASE_URL_RULE)).toBeNull()
  })

  for (const tc of table.cases) {
    test(tc.name, () => {
      if (tc.error) {
        const issue = validateBaseUrlRule(tc.rule)
        expect(issue).toEqual({ key: tc.error_key, params: tc.error_params })
        expect(checkBaseUrlRule(tc.rule, 'https://a.example')).toEqual({ ok: false, error: issue })
        expect(renderZh(tc.error_key ?? '', tc.error_params)).toBe(tc.error)
        return
      }
      expect(validateBaseUrlRule(tc.rule)).toBeNull()
      for (const check of tc.checks ?? []) {
        expect({ base_url: check.base_url, ok: checkBaseUrlRule(tc.rule, check.base_url).ok }).toEqual(check)
      }
    })
  }
})
