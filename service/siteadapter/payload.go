package siteadapter

import (
	"encoding/json"
	"strings"

	"github.com/touwaeriol/newapi-keyload/model"
)

// ChannelPayload is the channel body sent to a remote site; JSON names match new-api's model.Channel.
// Pointer fields marshal as null when unset.
type ChannelPayload struct {
	Type               int     `json:"type"`
	Name               string  `json:"name"`
	Key                string  `json:"key,omitempty"`
	BaseURL            *string `json:"base_url"`
	OpenAIOrganization *string `json:"openai_organization"`
	Models             string  `json:"models"`
	Group              string  `json:"group"`
	ModelMapping       *string `json:"model_mapping"`
	Priority           *int64  `json:"priority"`
	Weight             *uint   `json:"weight"`
	Tag                *string `json:"tag"`
	TestModel          *string `json:"test_model"`
	AutoBan            *int    `json:"auto_ban"`
	StatusCodeMapping  *string `json:"status_code_mapping"`
	ParamOverride      *string `json:"param_override"`
	HeaderOverride     *string `json:"header_override"`
	Setting            *string `json:"setting"`
	Settings           *string `json:"settings"`
	Other              *string `json:"other"`
	Remark             *string `json:"remark"`
	// Status is only used on create (1 enabled, 2 disabled); 0 = remote default (enabled).
	Status int `json:"status,omitempty"`
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// PayloadFromChannel converts a (template-merged) local channel to the remote payload.
func PayloadFromChannel(ch *model.Channel) ChannelPayload {
	return ChannelPayload{
		Type:               ch.Type,
		Name:               ch.Name,
		Key:                ch.Key,
		BaseURL:            ch.BaseURL,
		OpenAIOrganization: ch.OpenAIOrganization,
		Models:             ch.Models,
		Group:              ch.Group,
		ModelMapping:       ch.ModelMapping,
		Priority:           ch.Priority,
		Weight:             ch.Weight,
		Tag:                ch.Tag,
		TestModel:          ch.TestModel,
		AutoBan:            ch.AutoBan,
		StatusCodeMapping:  ch.StatusCodeMapping,
		ParamOverride:      ch.ParamOverride,
		HeaderOverride:     ch.HeaderOverride,
		Setting:            ch.Setting,
		Settings:           optionalString(ch.OtherSettings),
		Other:              optionalString(ch.Other),
		Remark:             ch.Remark,
		Status:             ch.Status,
	}
}

// expectedChannelCount is how many remote channels a create request produces
// (new-api splits batch keys on "\n" and skips empty lines).
func (r CreateRequest) expectedChannelCount() int {
	if r.Mode != ModeBatch {
		return 1
	}
	n := 0
	for _, k := range strings.Split(r.Channel.Key, "\n") {
		if k != "" {
			n++
		}
	}
	return n
}

// RemoteChannel is a channel read back from a site. Nullable remote fields are pointers;
// the key is never read back (sites return it empty).
type RemoteChannel struct {
	Id        int     `json:"id"`
	Type      int     `json:"type"`
	Name      string  `json:"name"`
	Status    int     `json:"status"`
	Models    string  `json:"models"`
	Group     string  `json:"group"`
	BaseURL   *string `json:"base_url"`
	Tag       *string `json:"tag"`
	Priority  *int64  `json:"priority"`
	Weight    *uint   `json:"weight"`
	UsedQuota int64   `json:"used_quota"`
	// Raw keeps the full remote object for fields this struct does not model.
	Raw json.RawMessage `json:"-"`
}

// Enabled reports whether the remote channel is serving traffic.
func (c *RemoteChannel) Enabled() bool {
	return c.Status == RemoteStatusEnabled
}

// Archived reports whether the remote channel is archived (mangoglow status 4).
func (c *RemoteChannel) Archived() bool {
	return c.Status == RemoteStatusArchived
}

// withClearedStrings turns unset string fields into "" for updates: new-api applies PUT bodies
// with GORM Updates, which skips nulls, so a field the supplier cleared would otherwise keep its
// old remote value.
func (p ChannelPayload) withClearedStrings() ChannelPayload {
	empty := func(v *string) *string {
		if v != nil {
			return v
		}
		s := ""
		return &s
	}
	p.BaseURL = empty(p.BaseURL)
	p.OpenAIOrganization = empty(p.OpenAIOrganization)
	p.ModelMapping = empty(p.ModelMapping)
	p.Tag = empty(p.Tag)
	p.TestModel = empty(p.TestModel)
	p.StatusCodeMapping = empty(p.StatusCodeMapping)
	p.ParamOverride = empty(p.ParamOverride)
	p.HeaderOverride = empty(p.HeaderOverride)
	p.Remark = empty(p.Remark)
	return p
}
