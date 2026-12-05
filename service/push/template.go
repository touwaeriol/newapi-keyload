package push

import (
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/model"
)

// TemplateFields are the default channel fields of a template, stored as model.Template.Attributes.
// Keys match new-api channel fields so templatemerge.ParseAttributes can read them; base_url,
// name_rule and remark are kept for display only (a template never changes base_url).
type TemplateFields struct {
	Group             string `json:"group"`
	Models            string `json:"models"`
	ModelMapping      string `json:"model_mapping"`
	Priority          *int64 `json:"priority"`
	Weight            *uint  `json:"weight"`
	Tag               string `json:"tag"`
	AutoBan           *int   `json:"auto_ban"`
	TestModel         string `json:"test_model"`
	StatusCodeMapping string `json:"status_code_mapping"`
	ParamOverride     string `json:"param_override"`
	HeaderOverride    string `json:"header_override"`
	NameRule          string `json:"name_rule"`
	BaseURL           string `json:"base_url"`
	Remark            string `json:"remark"`
}

// TemplateView is web/src/features/kd/api.ts SiteTemplate (one template per site + channel type).
type TemplateView struct {
	Id          int    `json:"id"`
	SiteId      int    `json:"site_id"`
	Name        string `json:"name"`
	ChannelType int    `json:"channel_type"`
	IsDefault   bool   `json:"is_default"`
	TemplateFields
}

func NewTemplateView(t *model.Template) TemplateView {
	v := TemplateView{Id: t.Id, SiteId: t.SiteId, Name: t.Name, ChannelType: t.ChannelType, IsDefault: true}
	if t.Attributes != "" {
		_ = common.UnmarshalJsonStr(t.Attributes, &v.TemplateFields)
	}
	return v
}

// EncodeTemplateFields serialises the fields for model.Template.Attributes.
func EncodeTemplateFields(f TemplateFields) (string, error) {
	b, err := common.Marshal(f)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
