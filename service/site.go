package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service/baseurlrule"
	"github.com/touwaeriol/newapi-keyload/service/push"
	"github.com/touwaeriol/newapi-keyload/service/siteadapter"
	"github.com/touwaeriol/newapi-keyload/service/templatemerge"
	"gorm.io/gorm"
)

var (
	ErrSiteNotFound       = errors.New("站点不存在")
	ErrTemplateNotFound   = errors.New("模板不存在")
	ErrTemplateDuplicated = errors.New("该渠道类型已有模板，每种类型只能有一个模板，请直接编辑")
	ErrTemplateTypeNotIn  = errors.New("站点不接收该渠道类型，请先在「可接收渠道类型」里勾选")
	ErrTemplateGroupEmpty = errors.New("请为模板选择分组")
	ErrTemplateBound      = errors.New("模板随可接收类型存在，取消勾选该类型即可删除")
)

// SiteInput is the POST / PUT /api/site/ body. On update only the JSON keys present are applied;
// an empty credential / password keeps the stored one.
type SiteInput struct {
	Id               int            `json:"id"`
	Name             string         `json:"name"`
	Type             string         `json:"type"`
	BaseURL          string         `json:"base_url"`
	AuthType         string         `json:"auth_type"`
	Credential       string         `json:"credential"` // api_key auth: the key
	CredentialUserId int            `json:"credential_user_id"`
	LoginUsername    string         `json:"login_username"`
	Password         string         `json:"password"` // password auth
	SyncInterval     int            `json:"sync_interval"`
	Status           int            `json:"status"`
	Remark           string         `json:"remark"`
	Config           string         `json:"config"`
	ChannelTypes     []int          `json:"channel_types"`
	TypeRules        map[int]string `json:"type_rules"`
	// TypeGroups sets the template group(s) (comma separated) of accepted types; every accepted
	// type must have a group. TypeTemplateNames names templates created for newly accepted types.
	TypeGroups        map[int]string `json:"type_groups"`
	TypeTemplateNames map[int]string `json:"type_template_names"`
}

func validSiteType(t string) bool {
	for _, s := range siteadapter.SupportedTypes() {
		if s == t {
			return true
		}
	}
	return false
}

// secret returns the plain credential matching the auth type.
func (in *SiteInput) secret() string {
	if in.AuthType == constant.SiteAuthPassword {
		return in.Password
	}
	return in.Credential
}

func validateSite(site *model.Site) error {
	if strings.TrimSpace(site.Name) == "" {
		return errors.New("请填写站点名称")
	}
	if !validSiteType(site.Type) {
		return fmt.Errorf("不支持的站点类型：%s", site.Type)
	}
	if !strings.HasPrefix(site.BaseURL, "http://") && !strings.HasPrefix(site.BaseURL, "https://") {
		return errors.New("Base URL 必须以 http:// 或 https:// 开头")
	}
	switch site.AuthType {
	case constant.SiteAuthAPIKey:
		if site.CredentialUserId <= 0 {
			return errors.New("API Key 认证需要填写用户 ID")
		}
	case constant.SiteAuthPassword:
		if strings.TrimSpace(site.LoginUsername) == "" {
			return errors.New("账号密码认证需要填写用户名")
		}
	default:
		return errors.New("认证方式只能是 api_key 或 password")
	}
	if site.Credential == "" {
		return errors.New("请填写访问凭据")
	}
	if site.SyncInterval < 0 {
		return errors.New("同步间隔不能为负数")
	}
	if site.Status != constant.StatusEnabled && site.Status != constant.StatusDisabled {
		return errors.New("站点状态只能是启用（1）或停用（2）")
	}
	if strings.TrimSpace(site.Config) != "" {
		var probe map[string]any
		if err := common.UnmarshalJsonStr(site.Config, &probe); err != nil {
			return errors.New("扩展配置必须是 JSON 对象")
		}
	}
	return nil
}

// validateTypeRules checks every rule's syntax before anything is saved.
func validateTypeRules(types []int, rules map[int]string) error {
	for _, t := range types {
		if t <= 0 {
			return fmt.Errorf("无效的渠道类型：%d", t)
		}
		if err := baseurlrule.Validate(rules[t]); err != nil {
			return fmt.Errorf("类型 %d 的 Base URL 规则有误：%w", t, err)
		}
	}
	return nil
}

// replaceSiteTypes stores exactly the given accepted types with their rules.
func replaceSiteTypes(tx *gorm.DB, siteId int, types []int, rules map[int]string, groups map[int]string, names map[int]string) error {
	if err := replaceSiteTypeRules(tx, siteId, types, rules); err != nil {
		return err
	}
	return syncTypeTemplates(tx, siteId, types, groups, names)
}

// syncTypeTemplates keeps exactly one template per accepted type: templates of types no longer
// accepted are removed, groups[type] replaces the template group, a newly accepted type gets a
// template. Every accepted type must end up with a group.
func syncTypeTemplates(tx *gorm.DB, siteId int, types []int, groups map[int]string, names map[int]string) error {
	var existing []model.Template
	if err := tx.Where("site_id = ?", siteId).Find(&existing).Error; err != nil {
		return err
	}
	accepted := make(map[int]struct{}, len(types))
	for _, t := range types {
		accepted[t] = struct{}{}
	}
	byType := make(map[int]*model.Template, len(existing))
	for i := range existing {
		t := &existing[i]
		if _, ok := accepted[t.ChannelType]; !ok {
			if err := tx.Delete(t).Error; err != nil {
				return err
			}
			continue
		}
		byType[t.ChannelType] = t
	}
	now := common.GetTimestamp()
	for ct := range accepted {
		tmpl, found := byType[ct]
		fields := push.TemplateFields{}
		if found && tmpl.Attributes != "" {
			if err := common.UnmarshalJsonStr(tmpl.Attributes, &fields); err != nil {
				return err
			}
		}
		if g, given := groups[ct]; given {
			fields.Group = strings.Join(templatemerge.SplitList(g), ",")
		}
		if fields.Group == "" {
			return fmt.Errorf("请为每个可接收类型选择分组（渠道类型 %d 没有分组）", ct)
		}
		if !found {
			name := strings.TrimSpace(names[ct])
			if name == "" {
				name = fmt.Sprintf("渠道类型 %d 模板", ct)
			}
			tmpl = &model.Template{SiteId: siteId, ChannelType: ct, Name: name, CreatedTime: now}
		}
		attrs, err := push.EncodeTemplateFields(fields)
		if err != nil {
			return err
		}
		tmpl.Attributes, tmpl.UpdatedTime = attrs, now
		if err := tx.Save(tmpl).Error; err != nil {
			return err
		}
	}
	return nil
}

func replaceSiteTypeRules(tx *gorm.DB, siteId int, types []int, rules map[int]string) error {
	if err := tx.Where("site_id = ?", siteId).Delete(&model.SiteChannelType{}).Error; err != nil {
		return err
	}
	seen := map[int]struct{}{}
	now := common.GetTimestamp()
	for _, t := range types {
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		rule := strings.TrimSpace(rules[t])
		if rule == baseurlrule.DefaultRule {
			rule = "" // store the default as empty so a future default change applies
		}
		if err := tx.Create(&model.SiteChannelType{SiteId: siteId, ChannelType: t, BaseURLRule: rule, CreatedTime: now}).Error; err != nil {
			return err
		}
	}
	return nil
}

// CreateSite creates a site and pushes the channels it accepts.
func CreateSite(in SiteInput, userId int) (*model.Site, error) {
	site := &model.Site{
		Name: strings.TrimSpace(in.Name), Type: in.Type, BaseURL: strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"),
		AuthType: in.AuthType, CredentialUserId: in.CredentialUserId, LoginUsername: strings.TrimSpace(in.LoginUsername),
		UserId: userId, Status: in.Status, SyncInterval: in.SyncInterval, Remark: in.Remark, Config: in.Config,
		CreatedTime: common.GetTimestamp(),
	}
	site.UpdatedTime = site.CreatedTime
	if site.Status == 0 {
		site.Status = constant.StatusEnabled
	}
	if site.Type == "" {
		site.Type = constant.SiteTypeNewAPI
	}
	if secret := in.secret(); secret != "" {
		if err := site.SetCredential(secret); err != nil {
			return nil, err
		}
	}
	if err := validateSite(site); err != nil {
		return nil, err
	}
	if err := validateTypeRules(in.ChannelTypes, in.TypeRules); err != nil {
		return nil, err
	}
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(site).Error; err != nil {
			return err
		}
		return replaceSiteTypes(tx, site.Id, in.ChannelTypes, in.TypeRules, in.TypeGroups, in.TypeTemplateNames)
	})
	if err != nil {
		return nil, err
	}
	if err := push.Default.SiteChanged(site.Id); err != nil {
		common.SysError("schedule site push: " + err.Error())
	}
	return site, nil
}

// UpdateSite applies the keys present in the request. Changing status, accepted types or rules
// re-evaluates every channel for the site (design-notes §4.5).
func UpdateSite(in SiteInput, present map[string]any) (*model.Site, error) {
	site := &model.Site{}
	if err := model.DB.First(site, in.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSiteNotFound
		}
		return nil, err
	}
	has := func(k string) bool { _, ok := present[k]; return ok }
	if has("name") {
		site.Name = strings.TrimSpace(in.Name)
	}
	if has("type") {
		site.Type = in.Type
	}
	if has("base_url") {
		site.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	}
	authChanged := has("auth_type") && in.AuthType != site.AuthType
	if has("auth_type") {
		site.AuthType = in.AuthType
	}
	if has("credential_user_id") {
		site.CredentialUserId = in.CredentialUserId
	}
	if has("login_username") {
		site.LoginUsername = strings.TrimSpace(in.LoginUsername)
	}
	if secret := in.secret(); secret != "" {
		if err := site.SetCredential(secret); err != nil {
			return nil, err
		}
	} else if authChanged {
		return nil, errors.New("切换认证方式时需要重新填写访问凭据")
	}
	if has("sync_interval") {
		site.SyncInterval = in.SyncInterval
	}
	statusChanged := has("status") && in.Status != site.Status
	if has("status") {
		site.Status = in.Status
	}
	if has("remark") {
		site.Remark = in.Remark
	}
	if has("config") {
		site.Config = in.Config
	}
	if err := validateSite(site); err != nil {
		return nil, err
	}
	typesChanged := has("channel_types") || has("type_rules") || has("type_groups")
	types := in.ChannelTypes
	rules := in.TypeRules
	if typesChanged {
		if !has("channel_types") { // rules / groups only: keep the accepted types
			if err := model.DB.Model(&model.SiteChannelType{}).Where("site_id = ?", site.Id).Pluck("channel_type", &types).Error; err != nil {
				return nil, err
			}
		}
		if !has("type_rules") { // types / groups only: keep the stored rules
			var stored []model.SiteChannelType
			if err := model.DB.Where("site_id = ?", site.Id).Find(&stored).Error; err != nil {
				return nil, err
			}
			rules = make(map[int]string, len(stored))
			for _, a := range stored {
				rules[a.ChannelType] = a.BaseURLRule
			}
		}
		if err := validateTypeRules(types, rules); err != nil {
			return nil, err
		}
	}
	site.UpdatedTime = common.GetTimestamp()
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(site).Error; err != nil {
			return err
		}
		if typesChanged {
			return replaceSiteTypes(tx, site.Id, types, rules, in.TypeGroups, in.TypeTemplateNames)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if authChanged || has("base_url") || has("login_username") || in.secret() != "" {
		// the cached remote login session belongs to the old address / account
		dropSiteSession(site.Id)
	}
	if statusChanged || typesChanged || authChanged || has("base_url") {
		if err := push.Default.SiteChanged(site.Id); err != nil {
			common.SysError("schedule site push: " + err.Error())
		}
	}
	return site, nil
}

// DeleteSite removes the site with its templates, push records, push logs and sync logs.
// Remote channels on the site are left untouched.
func DeleteSite(id int) error {
	defer dropSiteSession(id)
	return model.DB.Transaction(func(tx *gorm.DB) error {
		for _, m := range []any{&model.SiteChannelType{}, &model.Template{}, &model.PushRecord{}, &model.PushLog{}, &model.SyncLog{}} {
			if err := tx.Where("site_id = ?", id).Delete(m).Error; err != nil {
				return err
			}
		}
		res := tx.Delete(&model.Site{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrSiteNotFound
		}
		return nil
	})
}

// TestSite checks the connection with the stored site (id > 0, unsaved fields in `in` override it)
// or with the credentials in `in` only. Without credentials only reachability is checked.
func TestSite(id int, in SiteInput) (*siteadapter.ConnectionInfo, error) {
	site := &model.Site{Type: constant.SiteTypeNewAPI}
	if id > 0 {
		if err := model.DB.First(site, id).Error; err != nil {
			return nil, ErrSiteNotFound
		}
	}
	saved := *site
	if in.BaseURL != "" {
		site.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	}
	if in.Type != "" {
		site.Type = in.Type
	}
	if in.AuthType != "" && in.AuthType != site.AuthType {
		site.AuthType = in.AuthType
		site.Credential = ""
	}
	if in.CredentialUserId > 0 {
		site.CredentialUserId = in.CredentialUserId
	}
	if in.LoginUsername != "" {
		site.LoginUsername = in.LoginUsername
	}
	if secret := in.secret(); secret != "" {
		if err := site.SetCredential(secret); err != nil {
			return nil, err
		}
	}
	var info *siteadapter.ConnectionInfo
	var err error
	if site.Credential == "" {
		info, err = siteadapter.Ping(context.Background(), site.BaseURL)
	} else {
		info, err = testWithAdapter(site)
	}
	// only a test of the saved site with its saved settings says something about the site; a draft
	// (unsaved address, account or credential typed into the drawer) must not overwrite its status
	draft := in.secret() != "" || site.BaseURL != saved.BaseURL || site.Type != saved.Type ||
		site.AuthType != saved.AuthType || site.CredentialUserId != saved.CredentialUserId || site.LoginUsername != saved.LoginUsername
	if id > 0 && !draft {
		updates := map[string]any{"conn_status": "fail", "latency": int64(0)}
		if err == nil {
			updates = map[string]any{"conn_status": "ok", "latency": info.LatencyMs, "remote_channel_count": info.RemoteChannelCount}
		}
		model.DB.Model(&model.Site{}).Where("id = ?", id).Updates(updates)
	}
	return info, err
}

func testWithAdapter(site *model.Site) (*siteadapter.ConnectionInfo, error) {
	cfg, err := siteadapter.FromSite(site)
	if err != nil {
		return nil, err
	}
	// always sign in afresh: a cached session would hide a wrong (or unsaved new) password
	opts := push.Default.AdapterOptions
	opts.Sessions = siteadapter.NewMemorySessionStore()
	adapter, err := siteadapter.New(cfg, opts)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return adapter.TestConnection(ctx)
}

// SaveTemplate creates (id == 0) or updates a template; one per site + channel type.
func SaveTemplate(siteId int, v push.TemplateView) (*push.TemplateView, error) {
	tmpl := &model.Template{}
	if v.Id > 0 {
		if err := model.DB.Where("id = ? AND site_id = ?", v.Id, siteId).First(tmpl).Error; err != nil {
			return nil, ErrTemplateNotFound
		}
		v.ChannelType = tmpl.ChannelType // a template belongs to its accepted type
	}
	var accepted int64
	if err := model.DB.Model(&model.SiteChannelType{}).Where("site_id = ? AND channel_type = ?", siteId, v.ChannelType).Count(&accepted).Error; err != nil {
		return nil, err
	}
	if accepted == 0 {
		return nil, ErrTemplateTypeNotIn
	}
	var dup int64
	if err := model.DB.Model(&model.Template{}).Where("site_id = ? AND channel_type = ? AND id <> ?", siteId, v.ChannelType, v.Id).Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, ErrTemplateDuplicated
	}
	v.Group = strings.Join(templatemerge.SplitList(v.Group), ",")
	if v.Group == "" {
		return nil, ErrTemplateGroupEmpty
	}
	if err := templatemerge.ValidateAcceptedModels(v.Models); err != nil {
		return nil, err
	}
	v.Models = strings.Join(templatemerge.SplitList(v.Models), ",")
	attrs, err := push.EncodeTemplateFields(v.TemplateFields)
	if err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	tmpl.SiteId, tmpl.ChannelType, tmpl.Name, tmpl.Attributes, tmpl.UpdatedTime = siteId, v.ChannelType, strings.TrimSpace(v.Name), attrs, now
	if tmpl.CreatedTime == 0 {
		tmpl.CreatedTime = now
	}
	if err := model.DB.Save(tmpl).Error; err != nil {
		return nil, err
	}
	// the template decides group, accepted models and the other pushed fields: re-evaluate
	if err := push.Default.SiteChanged(siteId); err != nil {
		common.SysError("schedule site push: " + err.Error())
	}
	out := push.NewTemplateView(tmpl)
	return &out, nil
}

// DeleteTemplate is refused: a template exists exactly as long as its accepted type (it holds the
// required group); unchecking the type removes it.
func DeleteTemplate(siteId, id int) error {
	var n int64
	if err := model.DB.Model(&model.Template{}).Where("id = ? AND site_id = ?", id, siteId).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return ErrTemplateNotFound
	}
	return ErrTemplateBound
}

// AllTemplates lists every template (used by the channel drawer's push preview).
func AllTemplates() ([]push.TemplateView, error) {
	var templates []model.Template
	if err := model.DB.Order("site_id, channel_type").Find(&templates).Error; err != nil {
		return nil, err
	}
	out := make([]push.TemplateView, 0, len(templates))
	for i := range templates {
		out = append(out, push.NewTemplateView(&templates[i]))
	}
	return out, nil
}

// SiteNames is the id + name list used by filters.
func SiteNames() ([]map[string]any, error) {
	var sites []model.Site
	if err := model.DB.Select("id", "name").Order("id").Find(&sites).Error; err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(sites))
	for _, s := range sites {
		out = append(out, map[string]any{"id": s.Id, "name": s.Name})
	}
	return out, nil
}

// dropSiteSession forgets the cached remote login session of a site.
func dropSiteSession(siteId int) {
	store := push.Default.AdapterOptions.Sessions
	if store == nil {
		store = siteadapter.DefaultSessionStore()
	}
	if err := store.Delete(context.Background(), siteId); err != nil {
		common.SysError("drop site session: " + err.Error())
	}
}
