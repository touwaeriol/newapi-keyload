import { readFileSync } from 'node:fs'
import path from 'node:path'

import { describe, expect, test } from 'vitest'

import { checkBaseUrlRule, validateBaseUrlRule } from '../base-url-rule'

type RuleCase = {
  name: string
  rule: string
  error?: string // Go message
  error_key?: string // frontend i18n key
  error_params?: Record<string, string>
  checks?: { base_url: string | null; ok: boolean }[]
}

// Shared with the Go backend (service/baseurlrule) so both sides accept, reject and match identically.
// oxlint-disable-next-line unicorn/prefer-module -- jsdom gives import.meta.url an http scheme
const casesPath = path.resolve(__dirname, '../../../../../testdata/base_url_rule_cases.json')
const table = JSON.parse(readFileSync(casesPath, 'utf8')) as { cases: RuleCase[] }

describe('base_url rule (shared cases)', () => {
  test('case table is not empty', () => {
    expect(table.cases.length).toBeGreaterThan(0)
  })

  for (const tc of table.cases) {
    test(tc.name, () => {
      if (tc.error) {
        expect(validateBaseUrlRule(tc.rule)).toEqual({ key: tc.error_key, params: tc.error_params })
        return
      }
      expect(validateBaseUrlRule(tc.rule)).toBeNull()
      for (const check of tc.checks ?? []) {
        expect({ base_url: check.base_url, ok: checkBaseUrlRule(tc.rule, check.base_url).ok }).toEqual(check)
      }
    })
  }
})
