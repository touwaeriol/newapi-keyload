package push

import (
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service/templatemerge"
)

// fieldLabels are i18n keys for the merged fields shown in the push detail.
var fieldLabels = map[string]string{
	"models":              "Models",
	"group":               "Group",
	"model_mapping":       "Model mapping",
	"priority":            "Priority",
	"weight":              "Weight",
	"tag":                 "Tag",
	"test_model":          "Test model",
	"auto_ban":            "Auto disable",
	"status_code_mapping": "Status code mapping",
	"param_override":      "Parameter override",
	"header_override":     "Header override",
}

// MergedFieldView is a merged field as the frontend expects it.
type MergedFieldView struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	Source string `json:"source"`
}

// PushRecordView is web/src/features/kd/api.ts PushRecord.
type PushRecordView struct {
	SiteId             int               `json:"site_id"`
	SiteName           string            `json:"site_name"`
	SiteType           string            `json:"site_type"`
	TemplateId         *int              `json:"template_id"`
	TemplateName       *string           `json:"template_name"`
	Withdrawn          bool              `json:"withdrawn"`
	RemoteStatus       string            `json:"remote_status,omitempty"` // enabled / disabled_by_site / archived
	RemoteStatusReason string            `json:"remote_status_reason,omitempty"`
	PendingSync        bool              `json:"pending_sync"`
	UsedQuota          int64             `json:"used_quota"`
	LastSyncedAt       int64             `json:"last_synced_at"`
	Fields             []MergedFieldView `json:"fields"`
	Status             string            `json:"status"`
	RemoteChannelId    *int              `json:"remote_channel_id"`
	Reason             string            `json:"reason"`
	LastPushedAt       int64             `json:"last_pushed_at"`
}

// lookup caches sites / templates / users for building views.
type lookup struct {
	sites     map[int]*model.Site
	templates map[int]*model.Template
	users     map[int]string
}

func newLookup() (*lookup, error) {
	l := &lookup{sites: map[int]*model.Site{}, templates: map[int]*model.Template{}, users: map[int]string{}}
	var sites []model.Site
	if err := model.DB.Find(&sites).Error; err != nil {
		return nil, err
	}
	for i := range sites {
		l.sites[sites[i].Id] = &sites[i]
	}
	var templates []model.Template
	if err := model.DB.Find(&templates).Error; err != nil {
		return nil, err
	}
	for i := range templates {
		l.templates[templates[i].Id] = &templates[i]
	}
	var users []model.User
	if err := model.DB.Select("id", "username", "display_name").Find(&users).Error; err != nil {
		return nil, err
	}
	for _, u := range users {
		name := u.DisplayName
		if name == "" {
			name = u.Username
		}
		l.users[u.Id] = name
	}
	return l, nil
}

func (l *lookup) siteName(id int) string {
	if s, ok := l.sites[id]; ok {
		return s.Name
	}
	return ""
}

func (l *lookup) recordView(r *model.PushRecord) PushRecordView {
	v := PushRecordView{
		SiteId: r.SiteId, SiteName: l.siteName(r.SiteId), Withdrawn: r.Withdrawn, PendingSync: r.PendingSync,
		UsedQuota: r.UsedQuota, LastSyncedAt: r.LastSyncedAt, Status: r.Status, Reason: r.Reason, LastPushedAt: r.LastPushedAt,
		Fields: []MergedFieldView{},
	}
	if s, ok := l.sites[r.SiteId]; ok {
		v.SiteType = s.Type
	}
	if t, ok := l.templates[r.TemplateId]; ok && r.TemplateId > 0 {
		id, name := t.Id, t.Name
		v.TemplateId, v.TemplateName = &id, &name
	}
	if r.RemoteChannelId > 0 {
		id := r.RemoteChannelId
		v.RemoteChannelId = &id
		switch {
		case r.RemoteArchived:
			v.RemoteStatus = "archived"
		case r.DisabledBySite:
			v.RemoteStatus, v.RemoteStatusReason = "disabled_by_site", r.RemoteStatusReason
		default:
			v.RemoteStatus = "enabled"
		}
	}
	var fields []templatemerge.MergedField
	if r.MergedFields != "" && common.UnmarshalJsonStr(r.MergedFields, &fields) == nil {
		for _, f := range fields {
			v.Fields = append(v.Fields, MergedFieldView{Key: f.Field, Label: fieldLabels[f.Field], Value: f.Value, Source: f.Source})
		}
	}
	return v
}

// ChannelMeta is web/src/features/kd/api.ts ChannelKdMeta.
type ChannelMeta struct {
	OwnerId      int              `json:"owner_id"`
	OwnerName    string           `json:"owner_name"`
	KeyMasked    string           `json:"key_masked"`
	BaseURL      string           `json:"base_url"`
	Deleting     *DeletingState   `json:"deleting"`
	LastSyncedAt *int64           `json:"last_synced_at"`
	UsedQuota    int64            `json:"used_quota"`
	Pushes       []PushRecordView `json:"pushes"`
}

// MaskKey masks every key of a (multi-key) channel.
func MaskKey(key string) string {
	if key == "" {
		return ""
	}
	return common.MaskSecret(key)
}

// ChannelMetas builds kd_meta for the given channels.
func ChannelMetas(channels []model.Channel) (map[int]ChannelMeta, error) {
	l, err := newLookup()
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(channels))
	for _, c := range channels {
		ids = append(ids, c.Id)
	}
	var recs []model.PushRecord
	if len(ids) > 0 {
		if err := model.DB.Where("channel_id IN ?", ids).Order("site_id").Find(&recs).Error; err != nil {
			return nil, err
		}
	}
	byChannel := map[int][]model.PushRecord{}
	for _, r := range recs {
		byChannel[r.ChannelId] = append(byChannel[r.ChannelId], r)
	}
	out := make(map[int]ChannelMeta, len(channels))
	for i := range channels {
		c := &channels[i]
		m := ChannelMeta{OwnerId: c.OwnerId, OwnerName: l.users[c.OwnerId], KeyMasked: MaskKey(c.Key), Deleting: DeletingStateOf(c), UsedQuota: c.UsedQuota, Pushes: []PushRecordView{}}
		if c.BaseURL != nil {
			m.BaseURL = *c.BaseURL
		}
		for j := range byChannel[c.Id] {
			r := &byChannel[c.Id][j]
			m.Pushes = append(m.Pushes, l.recordView(r))
			if r.LastSyncedAt > 0 && (m.LastSyncedAt == nil || r.LastSyncedAt > *m.LastSyncedAt) {
				ts := r.LastSyncedAt
				m.LastSyncedAt = &ts
			}
		}
		out[c.Id] = m
	}
	return out, nil
}

// SiteView is web/src/features/kd/api.ts Site (credentials masked).
type SiteView struct {
	Id                 int              `json:"id"`
	Name               string           `json:"name"`
	Type               string           `json:"type"`
	BaseURL            string           `json:"base_url"`
	AuthType           string           `json:"auth_type"`
	CredentialMasked   string           `json:"credential_masked"`
	CredentialUserId   int              `json:"credential_user_id"`
	LoginUsername      string           `json:"login_username"`
	PasswordMasked     string           `json:"password_masked"`
	SyncInterval       int              `json:"sync_interval"`
	NextSyncAt         int64            `json:"next_sync_at"`
	Status             int              `json:"status"`
	ConnStatus         string           `json:"conn_status"`
	Latency            int64            `json:"latency"`
	LastSyncStatus     string           `json:"last_sync_status"`
	LastSyncedAt       int64            `json:"last_synced_at"`
	RemoteChannelCount int              `json:"remote_channel_count"`
	ChannelTypes       []int            `json:"channel_types"`
	TypeRules          map[int]string   `json:"type_rules"`
	Remark             string           `json:"remark"`
	Config             string           `json:"config"`
	CreatedTime        int64            `json:"created_time"`
	TemplateCount      int              `json:"template_count"`
	PushedChannels     int              `json:"pushed_channels"`
	TargetChannels     int              `json:"target_channels"`
	Templates          []TemplateView   `json:"templates,omitempty"`
	Channels           []SiteChannelRow `json:"channels,omitempty"`
}

// SiteChannelRow is a channel row of the site detail page.
type SiteChannelRow struct {
	Id        int            `json:"id"`
	Name      string         `json:"name"`
	Type      int            `json:"type"`
	OwnerId   int            `json:"owner_id"`
	OwnerName string         `json:"owner_name"`
	Push      PushRecordView `json:"push"`
}

// BuildSiteViews renders sites with their accepted types, rules and counters.
func BuildSiteViews(sites []model.Site) ([]SiteView, error) {
	ids := make([]int, 0, len(sites))
	for _, s := range sites {
		ids = append(ids, s.Id)
	}
	var accepts []model.SiteChannelType
	var templates []model.Template
	type count struct {
		SiteId int
		Status string
		N      int
	}
	var counts []count
	if len(ids) > 0 {
		if err := model.DB.Where("site_id IN ?", ids).Order("channel_type").Find(&accepts).Error; err != nil {
			return nil, err
		}
		if err := model.DB.Where("site_id IN ?", ids).Find(&templates).Error; err != nil {
			return nil, err
		}
		if err := model.DB.Model(&model.PushRecord{}).Select("site_id, status, COUNT(*) AS n").Where("site_id IN ?", ids).Group("site_id, status").Scan(&counts).Error; err != nil {
			return nil, err
		}
	}
	views := make([]SiteView, 0, len(sites))
	for i := range sites {
		s := &sites[i]
		v := SiteView{
			Id: s.Id, Name: s.Name, Type: s.Type, BaseURL: s.BaseURL, AuthType: s.AuthType, CredentialUserId: s.CredentialUserId,
			LoginUsername: s.LoginUsername, SyncInterval: s.SyncInterval, Status: s.Status, ConnStatus: s.ConnStatus, Latency: s.Latency,
			LastSyncStatus: s.LastSyncStatus, LastSyncedAt: s.LastSyncedAt, RemoteChannelCount: s.RemoteChannelCount,
			ChannelTypes: []int{}, TypeRules: map[int]string{}, Remark: s.Remark, Config: s.Config, CreatedTime: s.CreatedTime,
		}
		if v.ConnStatus == "" {
			v.ConnStatus = "unknown"
		}
		masked := s.MaskedCredential()
		if s.AuthType == constant.SiteAuthPassword {
			v.PasswordMasked = masked
		} else {
			v.CredentialMasked = masked
		}
		if s.SyncInterval > 0 && s.Enabled() {
			// a never-synced (or overdue) site is picked up by the next scheduler tick
			v.NextSyncAt = max(s.LastSyncedAt+int64(s.SyncInterval)*60, common.GetTimestamp())
		}
		for _, a := range accepts {
			if a.SiteId == s.Id {
				v.ChannelTypes = append(v.ChannelTypes, a.ChannelType)
				rule := a.BaseURLRule
				if rule == "" {
					rule = constant.DefaultBaseURLRule
				}
				v.TypeRules[a.ChannelType] = rule
			}
		}
		for _, t := range templates {
			if t.SiteId == s.Id {
				v.TemplateCount++
			}
		}
		for _, c := range counts {
			if c.SiteId != s.Id {
				continue
			}
			v.TargetChannels += c.N
			if c.Status == constant.PushStatusPushed {
				v.PushedChannels += c.N
			}
		}
		views = append(views, v)
	}
	return views, nil
}

// SiteDetail adds templates and per-channel push rows.
func SiteDetail(site *model.Site) (*SiteView, error) {
	views, err := BuildSiteViews([]model.Site{*site})
	if err != nil {
		return nil, err
	}
	v := views[0]
	var templates []model.Template
	if err := model.DB.Where("site_id = ?", site.Id).Order("channel_type").Find(&templates).Error; err != nil {
		return nil, err
	}
	v.Templates = make([]TemplateView, 0, len(templates))
	for i := range templates {
		v.Templates = append(v.Templates, NewTemplateView(&templates[i]))
	}
	l, err := newLookup()
	if err != nil {
		return nil, err
	}
	var recs []model.PushRecord
	if err := model.DB.Where("site_id = ?", site.Id).Order("channel_id").Find(&recs).Error; err != nil {
		return nil, err
	}
	v.Channels = make([]SiteChannelRow, 0, len(recs))
	for i := range recs {
		ch := &model.Channel{}
		if model.DB.Select("id", "name", "type", "owner_id").First(ch, recs[i].ChannelId).Error != nil {
			continue
		}
		v.Channels = append(v.Channels, SiteChannelRow{Id: ch.Id, Name: ch.Name, Type: ch.Type, OwnerId: ch.OwnerId, OwnerName: l.users[ch.OwnerId], Push: l.recordView(&recs[i])})
	}
	return &v, nil
}
