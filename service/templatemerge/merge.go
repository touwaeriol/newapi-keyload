// Package templatemerge merges a supplier channel with the site template of its channel type.
//
// Supplier first: every field the supplier filled in wins, including the number 0 and the group
// "default". The template only fills fields that are really empty: nil pointers and empty strings.
// Priority, weight and auto_ban are pointers on model.Channel; nil means "not filled".
package templatemerge

import (
	"errors"
	"strconv"
	"strings"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/model"
)

// Field sources.
const (
	SourceSupplier = "supplier"
	SourceTemplate = "template"
	SourceEmpty    = "empty" // neither side filled it; the remote default applies
)

// DefaultGroup is what new-api uses when no group is given.
const DefaultGroup = "default"

// ErrNoModels is returned when neither the channel nor the template has models.
var ErrNoModels = errors.New("渠道和模板都没有配置模型，无法推送")

// Attributes are the template's default channel fields (model.Template.Attributes JSON).
// Keys match new-api channel JSON fields. Unknown keys (e.g. name_rule) are ignored here.
type Attributes struct {
	Models            *string `json:"models"`
	Group             *string `json:"group"`
	ModelMapping      *string `json:"model_mapping"`
	Priority          *int64  `json:"priority"`
	Weight            *uint   `json:"weight"`
	Tag               *string `json:"tag"`
	TestModel         *string `json:"test_model"`
	AutoBan           *int    `json:"auto_ban"`
	StatusCodeMapping *string `json:"status_code_mapping"`
	ParamOverride     *string `json:"param_override"`
	HeaderOverride    *string `json:"header_override"`
}

// ParseAttributes decodes model.Template.Attributes; an empty string means no attributes.
func ParseAttributes(raw string) (*Attributes, error) {
	attrs := &Attributes{}
	if strings.TrimSpace(raw) == "" {
		return attrs, nil
	}
	if err := common.UnmarshalJsonStr(raw, attrs); err != nil {
		return nil, errors.New("模板属性不是有效的 JSON：" + err.Error())
	}
	return attrs, nil
}

// MergedField is one merged field with its final value (as text, for display) and source.
type MergedField struct {
	Field  string `json:"field"`
	Value  string `json:"value"`
	Source string `json:"source"`
}

// Result is the channel as it will be pushed plus the per-field provenance.
type Result struct {
	Channel model.Channel `json:"-"`
	Fields  []MergedField `json:"fields"`
}

// FieldsJSON serialises Fields for PushRecord.MergedFields.
func (r *Result) FieldsJSON() (string, error) {
	b, err := common.Marshal(r.Fields)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Merge returns a copy of ch with empty mergeable fields filled from the template.
// tmpl may be nil (no template for this site + type).
func Merge(ch *model.Channel, tmpl *Attributes) (*Result, error) {
	if tmpl == nil {
		tmpl = &Attributes{}
	}
	out := *ch
	res := &Result{}

	res.Fields = append(res.Fields, mergeString("models", &out.Models, tmpl.Models))
	groupField := mergeString("group", &out.Group, tmpl.Group)
	if groupField.Source == SourceEmpty {
		groupField.Value = DefaultGroup
	}
	res.Fields = append(res.Fields,
		groupField,
		mergeStringPtr("model_mapping", &out.ModelMapping, tmpl.ModelMapping),
		mergeNumberPtr("priority", &out.Priority, tmpl.Priority, func(v int64) string { return strconv.FormatInt(v, 10) }),
		mergeNumberPtr("weight", &out.Weight, tmpl.Weight, func(v uint) string { return strconv.FormatUint(uint64(v), 10) }),
		mergeStringPtr("tag", &out.Tag, tmpl.Tag),
		mergeStringPtr("test_model", &out.TestModel, tmpl.TestModel),
		mergeNumberPtr("auto_ban", &out.AutoBan, tmpl.AutoBan, strconv.Itoa),
		mergeStringPtr("status_code_mapping", &out.StatusCodeMapping, tmpl.StatusCodeMapping),
		mergeStringPtr("param_override", &out.ParamOverride, tmpl.ParamOverride),
		mergeStringPtr("header_override", &out.HeaderOverride, tmpl.HeaderOverride),
	)
	if out.Group == "" {
		out.Group = DefaultGroup
	}
	if strings.TrimSpace(out.Models) == "" {
		return nil, ErrNoModels
	}
	res.Channel = out
	return res, nil
}

func isEmptyString(v *string) bool {
	return v == nil || *v == ""
}

func mergeString(field string, dst *string, tmpl *string) MergedField {
	if *dst != "" {
		return MergedField{Field: field, Value: *dst, Source: SourceSupplier}
	}
	if !isEmptyString(tmpl) {
		*dst = *tmpl
		return MergedField{Field: field, Value: *tmpl, Source: SourceTemplate}
	}
	return MergedField{Field: field, Source: SourceEmpty}
}

func mergeStringPtr(field string, dst **string, tmpl *string) MergedField {
	if !isEmptyString(*dst) {
		return MergedField{Field: field, Value: **dst, Source: SourceSupplier}
	}
	if !isEmptyString(tmpl) {
		v := *tmpl
		*dst = &v
		return MergedField{Field: field, Value: v, Source: SourceTemplate}
	}
	return MergedField{Field: field, Source: SourceEmpty}
}

func mergeNumberPtr[T int | int64 | uint](field string, dst **T, tmpl *T, format func(T) string) MergedField {
	if *dst != nil {
		return MergedField{Field: field, Value: format(**dst), Source: SourceSupplier}
	}
	if tmpl != nil {
		v := *tmpl
		*dst = &v
		return MergedField{Field: field, Value: format(v), Source: SourceTemplate}
	}
	return MergedField{Field: field, Source: SourceEmpty}
}
