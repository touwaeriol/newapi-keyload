package baseurlrule

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/touwaeriol/newapi-keyload/common"
)

type ruleCheck struct {
	BaseURL *string `json:"base_url"`
	OK      bool    `json:"ok"`
}

type ruleCase struct {
	Name   string      `json:"name"`
	Rule   string      `json:"rule"`
	Error  string      `json:"error"`
	Checks []ruleCheck `json:"checks"`
}

// The case table is shared with the frontend (web/src/features/kd/__tests__/base-url-rule.test.ts)
// so both implementations accept, reject and match exactly the same way.
func TestSharedRuleCases(t *testing.T) {
	data, err := os.ReadFile("../../testdata/base_url_rule_cases.json")
	require.NoError(t, err)
	var table struct {
		Cases []ruleCase `json:"cases"`
	}
	require.NoError(t, common.Unmarshal(data, &table))
	require.NotEmpty(t, table.Cases)

	for _, tc := range table.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			rule, err := Parse(tc.Rule)
			if tc.Error != "" {
				require.Error(t, err)
				assert.Equal(t, tc.Error, err.Error())
				return
			}
			require.NoError(t, err)
			require.NotEmpty(t, tc.Checks)
			for _, check := range tc.Checks {
				desc := "<nil>"
				if check.BaseURL != nil {
					desc = *check.BaseURL
				}
				assert.Equal(t, check.OK, rule.Eval(check.BaseURL), "base_url=%q", desc)
			}
		})
	}
}

func TestEmptyRuleSource(t *testing.T) {
	rule, err := Parse("  ")
	require.NoError(t, err)
	assert.Equal(t, DefaultRule, rule.Source())
}
