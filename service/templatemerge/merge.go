// Package templatemerge builds the channel pushed to a site from a supplier channel and the site's
// template for that channel type.
//
// Division of work:
//   - the supplier provides the connection (type, name, key, base_url, type-specific "other" /
//     openai_organization), the models it offers, tag and remark;
//   - the site template provides everything else: group (required), model mapping, priority, weight,
//     test model, auto disable, status code mapping, parameter / header override. Values the channel
//     still carries from older versions for these fields are ignored;
//   - the template's models are the site's accepted model list: the pushed models are the supplier's
//     models that the list accepts (in the supplier's order, without duplicates). An empty list
//     accepts every model; an entry ending in "*" is a prefix wildcard ("gpt-4o-*"); anything else
//     must match exactly. Matching is case-sensitive like new-api model names.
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
	SourceSupplier  = "supplier"
	SourceTemplate  = "template"
	SourceIntersect = "intersect" // supplier models ∩ the site's accepted models
	SourceEmpty     = "empty"     // the template leaves it empty; the remote default applies
)

var (
	// ErrNoModels: the channel has no models (only possible for channels saved by older versions).
	ErrNoModels = errors.New("渠道没有填写模型，无法推送")
	// ErrNoGroup: the site has no template (or no group) for the channel type.
	ErrNoGroup = errors.New("站点未配置分组")
	// ErrNoAcceptedModels: none of the channel's models is accepted by the site.
	ErrNoAcceptedModels = errors.New("没有该站点接收的模型")
)

// Attributes are the template fields (model.Template.Attributes JSON). Keys match new-api channel
// JSON fields. Unknown keys (e.g. name_rule) are ignored here.
type Attributes struct {
	Models            *string `json:"models"` // accepted model list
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

// SplitList splits a comma (or newline) separated list into trimmed, non-empty values in order,
// without duplicates.
func SplitList(raw string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0)
	for _, v := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' }) {
		v = strings.TrimSpace(v)
		if _, ok := seen[v]; ok || v == "" {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// ValidateAcceptedModels checks the accepted model list syntax: "*" is only allowed as the last
// character of an entry.
func ValidateAcceptedModels(list string) error {
	for _, p := range SplitList(list) {
		if i := strings.Index(p, "*"); i >= 0 && i != len(p)-1 {
			return errors.New("接收模型「" + p + "」写法有误：只支持末尾的 * 前缀通配，例如 gpt-4o-*")
		}
	}
	return nil
}

// modelAccepted reports whether name matches one of the patterns (empty patterns accept all).
func modelAccepted(name string, patterns []string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, p := range patterns {
		if prefix, ok := strings.CutSuffix(p, "*"); ok {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		} else if name == p {
			return true
		}
	}
	return false
}

// AcceptedModels returns the supplier models accepted by the site's list, in supplier order.
func AcceptedModels(supplierModels string, acceptList string) []string {
	patterns := SplitList(acceptList)
	out := make([]string, 0)
	for _, m := range SplitList(supplierModels) {
		if modelAccepted(m, patterns) {
			out = append(out, m)
		}
	}
	return out
}

// TemplateGroup returns the template's groups joined with "," (empty when none).
func TemplateGroup(tmpl *Attributes) string {
	if tmpl == nil || tmpl.Group == nil {
		return ""
	}
	return strings.Join(SplitList(*tmpl.Group), ",")
}

// MergedField is one pushed field with its value (as text, for display) and source.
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

// Merge returns the channel to push to a site whose template for the channel type is tmpl
// (nil = no template). Errors: ErrNoGroup, ErrNoModels, ErrNoAcceptedModels.
func Merge(ch *model.Channel, tmpl *Attributes) (*Result, error) {
	group := TemplateGroup(tmpl)
	if group == "" {
		return nil, ErrNoGroup
	}
	if len(SplitList(ch.Models)) == 0 {
		return nil, ErrNoModels
	}
	accepted := ""
	if tmpl.Models != nil {
		accepted = *tmpl.Models
	}
	models := AcceptedModels(ch.Models, accepted)
	if len(models) == 0 {
		return nil, ErrNoAcceptedModels
	}

	out := *ch
	out.Models = strings.Join(models, ",")
	out.Group = group
	// channel-level advanced settings are not part of the supplier form any more
	out.Setting, out.OtherSettings = nil, ""
	res := &Result{Fields: []MergedField{
		{Field: "models", Value: out.Models, Source: SourceIntersect},
		{Field: "group", Value: group, Source: SourceTemplate},
		templateString("model_mapping", &out.ModelMapping, tmpl.ModelMapping),
		templateNumber("priority", &out.Priority, tmpl.Priority, func(v int64) string { return strconv.FormatInt(v, 10) }),
		templateNumber("weight", &out.Weight, tmpl.Weight, func(v uint) string { return strconv.FormatUint(uint64(v), 10) }),
		mergeTag(&out.Tag, tmpl.Tag),
		templateString("test_model", &out.TestModel, tmpl.TestModel),
		templateNumber("auto_ban", &out.AutoBan, tmpl.AutoBan, strconv.Itoa),
		templateString("status_code_mapping", &out.StatusCodeMapping, tmpl.StatusCodeMapping),
		templateString("param_override", &out.ParamOverride, tmpl.ParamOverride),
		templateString("header_override", &out.HeaderOverride, tmpl.HeaderOverride),
	}}
	res.Channel = out
	return res, nil
}

func isEmptyString(v *string) bool {
	return v == nil || *v == ""
}

// templateString sets *dst to the template value (nil when the template leaves it empty).
func templateString(field string, dst **string, tmpl *string) MergedField {
	if isEmptyString(tmpl) {
		*dst = nil
		return MergedField{Field: field, Source: SourceEmpty}
	}
	v := *tmpl
	*dst = &v
	return MergedField{Field: field, Value: v, Source: SourceTemplate}
}

func templateNumber[T int | int64 | uint](field string, dst **T, tmpl *T, format func(T) string) MergedField {
	if tmpl == nil {
		*dst = nil
		return MergedField{Field: field, Source: SourceEmpty}
	}
	v := *tmpl
	*dst = &v
	return MergedField{Field: field, Value: format(v), Source: SourceTemplate}
}

// mergeTag keeps the supplier's tag (part of the supplier form); the template only fills an empty one.
func mergeTag(dst **string, tmpl *string) MergedField {
	if !isEmptyString(*dst) {
		return MergedField{Field: "tag", Value: **dst, Source: SourceSupplier}
	}
	return templateString("tag", dst, tmpl)
}
