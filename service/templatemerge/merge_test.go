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

func TestAcceptedModels(t *testing.T) {
	cases := []struct {
		name     string
		supplier string
		accept   string
		want     []string
	}{
		{"empty list accepts every model", "gpt-4o, claude-3 ,gpt-4o", "", []string{"gpt-4o", "claude-3"}},
		{"exact match keeps supplier order", "c,b,a", "a,b", []string{"b", "a"}},
		{"prefix wildcard", "gpt-4o,gpt-4o-mini,gpt-4.1,o1", "gpt-4o*,o1", []string{"gpt-4o", "gpt-4o-mini", "o1"}},
		{"dash prefix wildcard", "gpt-4o,gpt-4o-mini,gpt-4o-2024", "gpt-4o-*", []string{"gpt-4o-mini", "gpt-4o-2024"}},
		{"case sensitive like new-api", "GPT-4o,gpt-4o", "gpt-4o", []string{"gpt-4o"}},
		{"lone star accepts all", "a,b", "*", []string{"a", "b"}},
		{"no overlap", "a,b", "c,d-*", []string{}},
		{"duplicates and blanks dropped", "a,,a, b ,\nb", "a,b", []string{"a", "b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, AcceptedModels(tc.supplier, tc.accept))
		})
	}
}

func TestValidateAcceptedModels(t *testing.T) {
	require.NoError(t, ValidateAcceptedModels(""))
	require.NoError(t, ValidateAcceptedModels("gpt-4o, gpt-4o-*, *"))
	assert.ErrorContains(t, ValidateAcceptedModels("gpt-*-mini"), "只支持末尾的 *")
	assert.Error(t, ValidateAcceptedModels("*gpt"))
}

func TestMerge(t *testing.T) {
	fullTemplate := &Attributes{
		Models:            ptr("gpt-4o-*,o1"),
		Group:             ptr(" vip , default ,vip"),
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

	t.Run("template decides every advanced field; channel leftovers are ignored", func(t *testing.T) {
		ch := model.Channel{
			Name: "c", Key: "k", Models: "o1,gpt-4o-mini,claude,gpt-4o-mini", Group: "supplier-grp",
			Priority: ptr(int64(99)), Weight: ptr(uint(1)), TestModel: ptr("x"), AutoBan: ptr(1),
			ModelMapping: ptr(`{"x":"y"}`), Setting: ptr(`{"proxy":"http://p"}`), OtherSettings: `{"a":1}`,
		}
		res, err := Merge(&ch, fullTemplate)
		require.NoError(t, err)
		out := res.Channel
		assert.Equal(t, "o1,gpt-4o-mini", out.Models, "intersection in supplier order without duplicates")
		assert.Equal(t, "vip,default", out.Group)
		require.NotNil(t, out.Priority)
		assert.Equal(t, int64(5), *out.Priority)
		require.NotNil(t, out.Weight)
		assert.Equal(t, uint(10), *out.Weight)
		require.NotNil(t, out.AutoBan)
		assert.Equal(t, 0, *out.AutoBan)
		assert.Equal(t, `{"a":"b"}`, *out.ModelMapping, "the mapping is pushed as is")
		assert.Equal(t, "gpt-4o-mini", *out.TestModel)
		assert.Equal(t, "tpl-tag", *out.Tag, "an empty supplier tag is filled from the template")
		assert.Nil(t, out.Setting)
		assert.Empty(t, out.OtherSettings)
		assert.Equal(t, "supplier-grp", ch.Group, "the input channel is not modified")

		fields := fieldsByName(res.Fields)
		assert.Equal(t, MergedField{Field: "models", Value: "o1,gpt-4o-mini", Source: SourceIntersect}, fields["models"])
		assert.Equal(t, MergedField{Field: "group", Value: "vip,default", Source: SourceTemplate}, fields["group"])
		assert.Equal(t, MergedField{Field: "priority", Value: "5", Source: SourceTemplate}, fields["priority"])
		assert.Equal(t, SourceTemplate, fields["tag"].Source)
	})

	t.Run("supplier tag wins; template gaps clear channel values", func(t *testing.T) {
		ch := model.Channel{Models: "m1", Tag: ptr("mine"), Priority: ptr(int64(3)), ModelMapping: ptr(`{"x":"y"}`)}
		res, err := Merge(&ch, &Attributes{Group: ptr("g")})
		require.NoError(t, err)
		assert.Equal(t, "mine", *res.Channel.Tag)
		assert.Nil(t, res.Channel.Priority)
		assert.Nil(t, res.Channel.ModelMapping)
		fields := fieldsByName(res.Fields)
		assert.Equal(t, SourceSupplier, fields["tag"].Source)
		assert.Equal(t, SourceEmpty, fields["priority"].Source)
		assert.Equal(t, "m1", res.Channel.Models, "an empty accepted list takes every model")
	})

	t.Run("errors", func(t *testing.T) {
		_, err := Merge(&model.Channel{Models: "m1"}, nil)
		assert.ErrorIs(t, err, ErrNoGroup)
		_, err = Merge(&model.Channel{Models: "m1"}, &Attributes{Group: ptr(" , ")})
		assert.ErrorIs(t, err, ErrNoGroup)
		_, err = Merge(&model.Channel{Models: " "}, &Attributes{Group: ptr("g")})
		assert.ErrorIs(t, err, ErrNoModels)
		_, err = Merge(&model.Channel{Models: "claude"}, fullTemplate)
		assert.ErrorIs(t, err, ErrNoAcceptedModels)
	})
}

func TestParseAttributes(t *testing.T) {
	attrs, err := ParseAttributes("")
	require.NoError(t, err)
	assert.Nil(t, attrs.Group)
	attrs, err = ParseAttributes(`{"group":"vip","models":"a-*","name_rule":"x"}`)
	require.NoError(t, err)
	assert.Equal(t, "vip", *attrs.Group)
	assert.Equal(t, "a-*", *attrs.Models)
	_, err = ParseAttributes("{")
	assert.Error(t, err)
}
