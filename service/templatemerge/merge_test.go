package templatemerge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/touwaeriol/newapi-keyload/model"
)

func ptr[T any](v T) *T { return &v }

func fieldsByName(fields []MergedField) map[string]MergedField {
	out := make(map[string]MergedField, len(fields))
	for _, f := range fields {
		out[f.Field] = f
	}
	return out
}

func TestMerge(t *testing.T) {
	fullTemplate := &Attributes{
		Models:            ptr("gpt-4o,gpt-4o-mini"),
		Group:             ptr("vip"),
		ModelMapping:      ptr(`{"a":"b"}`),
		Priority:          ptr(int64(5)),
		Weight:            ptr(uint(10)),
		Tag:               ptr("tpl-tag"),
		TestModel:         ptr("gpt-4o-mini"),
		AutoBan:           ptr(0),
		StatusCodeMapping: ptr(`{"400":"500"}`),
		ParamOverride:     ptr(`{"temperature":0}`),
		HeaderOverride:    ptr(`{"X-A":"1"}`),
	}

	cases := []struct {
		name     string
		channel  model.Channel
		tmpl     *Attributes
		wantErr  error
		expected map[string]MergedField // only the fields asserted
		check    func(t *testing.T, ch model.Channel)
	}{
		{
			name:    "template fills every empty field",
			channel: model.Channel{Name: "c", Key: "k"},
			tmpl:    fullTemplate,
			expected: map[string]MergedField{
				"models":   {Field: "models", Value: "gpt-4o,gpt-4o-mini", Source: SourceTemplate},
				"group":    {Field: "group", Value: "vip", Source: SourceTemplate},
				"priority": {Field: "priority", Value: "5", Source: SourceTemplate},
				"weight":   {Field: "weight", Value: "10", Source: SourceTemplate},
				"auto_ban": {Field: "auto_ban", Value: "0", Source: SourceTemplate},
				"tag":      {Field: "tag", Value: "tpl-tag", Source: SourceTemplate},
			},
			check: func(t *testing.T, ch model.Channel) {
				assert.Equal(t, "gpt-4o,gpt-4o-mini", ch.Models)
				assert.Equal(t, "vip", ch.Group)
				require.NotNil(t, ch.Priority)
				assert.Equal(t, int64(5), *ch.Priority)
				require.NotNil(t, ch.Weight)
				assert.Equal(t, uint(10), *ch.Weight)
				require.NotNil(t, ch.HeaderOverride)
				assert.Equal(t, `{"X-A":"1"}`, *ch.HeaderOverride)
			},
		},
		{
			name: "supplier values win, including 0 and group default",
			channel: model.Channel{
				Models: "claude-3", Group: "default", Priority: ptr(int64(0)), Weight: ptr(uint(0)),
				AutoBan: ptr(1), Tag: ptr("mine"), ModelMapping: ptr("{}"),
			},
			tmpl: fullTemplate,
			expected: map[string]MergedField{
				"models":        {Field: "models", Value: "claude-3", Source: SourceSupplier},
				"group":         {Field: "group", Value: "default", Source: SourceSupplier},
				"priority":      {Field: "priority", Value: "0", Source: SourceSupplier},
				"weight":        {Field: "weight", Value: "0", Source: SourceSupplier},
				"auto_ban":      {Field: "auto_ban", Value: "1", Source: SourceSupplier},
				"tag":           {Field: "tag", Value: "mine", Source: SourceSupplier},
				"model_mapping": {Field: "model_mapping", Value: "{}", Source: SourceSupplier},
				"test_model":    {Field: "test_model", Value: "gpt-4o-mini", Source: SourceTemplate},
			},
			check: func(t *testing.T, ch model.Channel) {
				assert.Equal(t, int64(0), *ch.Priority)
				assert.Equal(t, uint(0), *ch.Weight)
				assert.Equal(t, "default", ch.Group)
			},
		},
		{
			name:    "empty strings count as not filled",
			channel: model.Channel{Models: "m1", Tag: ptr(""), TestModel: ptr("")},
			tmpl:    &Attributes{Tag: ptr("t"), TestModel: ptr("")},
			expected: map[string]MergedField{
				"tag":        {Field: "tag", Value: "t", Source: SourceTemplate},
				"test_model": {Field: "test_model", Value: "", Source: SourceEmpty},
			},
		},
		{
			name:    "no template: empty fields stay empty, group defaults",
			channel: model.Channel{Models: "m1"},
			tmpl:    nil,
			expected: map[string]MergedField{
				"group":    {Field: "group", Value: "default", Source: SourceEmpty},
				"priority": {Field: "priority", Value: "", Source: SourceEmpty},
				"weight":   {Field: "weight", Value: "", Source: SourceEmpty},
			},
			check: func(t *testing.T, ch model.Channel) {
				assert.Equal(t, "default", ch.Group)
				assert.Nil(t, ch.Priority)
				assert.Nil(t, ch.Weight)
			},
		},
		{
			name:    "neither side has models",
			channel: model.Channel{Group: "g"},
			tmpl:    &Attributes{Tag: ptr("t"), Models: ptr("")},
			wantErr: ErrNoModels,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := tc.channel
			res, err := Merge(&tc.channel, tc.tmpl)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, original, tc.channel, "input channel must not be modified")
			got := fieldsByName(res.Fields)
			for name, want := range tc.expected {
				assert.Equal(t, want, got[name], name)
			}
			if tc.check != nil {
				tc.check(t, res.Channel)
			}
		})
	}
}

func TestParseAttributes(t *testing.T) {
	attrs, err := ParseAttributes(`{"models":"m","priority":0,"weight":null,"name_rule":"{supplier}-{seq}"}`)
	require.NoError(t, err)
	require.NotNil(t, attrs.Priority)
	assert.Equal(t, int64(0), *attrs.Priority, "explicit 0 in a template is a value")
	assert.Nil(t, attrs.Weight)

	empty, err := ParseAttributes("")
	require.NoError(t, err)
	assert.Nil(t, empty.Models)

	_, err = ParseAttributes("{bad")
	assert.Error(t, err)
}
