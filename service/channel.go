package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service/push"
	"github.com/touwaeriol/newapi-keyload/service/templatemerge"
	"gorm.io/gorm"
)

var (
	ErrChannelNotFound   = errors.New("渠道不存在")
	ErrInvalidChannel    = errors.New("渠道参数无效")
	ErrUnsupportedMode   = errors.New("不支持的添加模式")
	ErrInvalidStatus     = errors.New("状态只能是启用（1）或禁用（2）")
	ErrChannelKeyMissing = errors.New("请填写密钥")
	ErrChannelNameEmpty  = errors.New("请填写渠道名称")
	// ErrChannelModelsEmpty is answered with HTTP 400 (controller).
	ErrChannelModelsEmpty = errors.New("请填写模型")
)

// normalizeModels trims, de-duplicates and joins the models; empty → ErrChannelModelsEmpty.
func normalizeModels(raw string) (string, error) {
	models := templatemerge.SplitList(raw)
	if len(models) == 0 {
		return "", ErrChannelModelsEmpty
	}
	return strings.Join(models, ","), nil
}

// clearTemplateFields drops the fields that only site templates decide (group, model mapping,
// priority, weight, test model, auto disable, status code mapping, overrides, advanced settings):
// they are no longer part of the channel form and are ignored if a client still sends them.
func clearTemplateFields(ch *model.Channel) {
	ch.Group = ""
	ch.ModelMapping, ch.Priority, ch.Weight, ch.TestModel, ch.AutoBan = nil, nil, nil, nil, nil
	ch.StatusCodeMapping, ch.ParamOverride, ch.HeaderOverride, ch.Setting = nil, nil, nil, nil
	ch.OtherSettings = ""
}

// ChannelListQuery mirrors new-api's GET /api/channel/ and /api/channel/search parameters.
type ChannelListQuery struct {
	Keyword   string
	Model     string
	Group     string
	Status    string // "enabled" / "disabled" / "1" / "2" / ""
	Type      int
	Tag       string
	OwnerId   int // admin filter
	IdSort    bool
	SortBy    string
	SortOrder string
	Page      int
	PageSize  int
}

// ChannelPage is new-api's channel list payload.
type ChannelPage struct {
	Items      []model.Channel `json:"items"`
	Total      int64           `json:"total"`
	Page       int             `json:"page"`
	PageSize   int             `json:"page_size"`
	TypeCounts map[int]int64   `json:"type_counts"`
}

var channelSortColumns = map[string]string{
	"id": "id", "name": "name", "priority": "priority", "weight": "weight", "created_time": "created_time",
	"used_quota": "used_quota", "type": "type", "status": "status",
}

// ListChannels lists channels visible through scope.
func ListChannels(scope func(*gorm.DB) *gorm.DB, q ChannelListQuery) (*ChannelPage, error) {
	base := func(withType bool) *gorm.DB {
		db := model.DB.Model(&model.Channel{}).Scopes(scope)
		if q.OwnerId > 0 {
			db = db.Where("owner_id = ?", q.OwnerId)
		}
		if kw := strings.TrimSpace(q.Keyword); kw != "" {
			like := "%" + kw + "%"
			db = db.Where("name ILIKE ? OR tag ILIKE ? OR base_url ILIKE ? OR CAST(id AS TEXT) = ?", like, like, like, kw)
		}
		if m := strings.TrimSpace(q.Model); m != "" {
			db = db.Where("models ILIKE ?", "%"+m+"%")
		}
		if g := strings.TrimSpace(q.Group); g != "" {
			db = db.Where(`"group" ILIKE ?`, "%"+g+"%")
		}
		if q.Tag != "" {
			db = db.Where("tag = ?", q.Tag)
		}
		switch q.Status {
		case "enabled", "1":
			db = db.Where("status = ?", constant.StatusEnabled)
		case "disabled", "0", "2":
			db = db.Where("status <> ?", constant.StatusEnabled)
		}
		if withType && q.Type > 0 {
			db = db.Where("type = ?", q.Type)
		}
		return db
	}
	page := &ChannelPage{Page: q.Page, PageSize: q.PageSize, Items: []model.Channel{}, TypeCounts: map[int]int64{}}
	if err := base(true).Count(&page.Total).Error; err != nil {
		return nil, err
	}
	order := "id DESC"
	if col, ok := channelSortColumns[q.SortBy]; ok {
		dir := "DESC"
		if strings.EqualFold(q.SortOrder, "asc") {
			dir = "ASC"
		}
		order = col + " " + dir + ", id DESC"
	}
	if err := base(true).Order(order).Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&page.Items).Error; err != nil {
		return nil, err
	}
	for i := range page.Items {
		page.Items[i].Key = ""
	}
	type typeCount struct {
		Type int
		N    int64
	}
	var counts []typeCount
	if err := base(false).Select("type, COUNT(*) AS n").Group("type").Scan(&counts).Error; err != nil {
		return nil, err
	}
	for _, tc := range counts {
		page.TypeCounts[tc.Type] = tc.N
	}
	return page, nil
}

// GetVisibleChannel loads a channel through scope (suppliers only reach their own).
func GetVisibleChannel(scope func(*gorm.DB) *gorm.DB, id int) (*model.Channel, error) {
	ch := &model.Channel{}
	res := model.DB.Scopes(scope).Where("id = ?", id).Limit(1).Find(ch)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrChannelNotFound
	}
	return ch, nil
}

// AddChannelRequest is new-api's POST /api/channel/ body.
type AddChannelRequest struct {
	Mode                      string         `json:"mode"`
	MultiKeyMode              string         `json:"multi_key_mode"`
	BatchAddSetKeyPrefix2Name bool           `json:"batch_add_set_key_prefix_2_name"`
	Channel                   *model.Channel `json:"channel"`
}

func splitKeys(raw string) []string {
	keys := make([]string, 0)
	for _, k := range strings.Split(raw, "\n") {
		if k = strings.TrimSpace(k); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}

// CreateChannels creates one channel (single, multi_to_single) or one per key (batch), owned by
// ownerId, and schedules the automatic push.
func CreateChannels(req AddChannelRequest, ownerId int) ([]model.Channel, error) {
	src := req.Channel
	if src == nil || src.Type <= 0 {
		return nil, ErrInvalidChannel
	}
	if strings.TrimSpace(src.Name) == "" {
		return nil, ErrChannelNameEmpty
	}
	keys := splitKeys(src.Key)
	if len(keys) == 0 {
		return nil, ErrChannelKeyMissing
	}
	models, err := normalizeModels(src.Models)
	if err != nil {
		return nil, err
	}
	base := *src
	base.Models = models
	clearTemplateFields(&base)
	base.Id = 0
	base.OwnerId = ownerId
	base.CreatedTime = common.GetTimestamp()
	base.UpdatedTime = base.CreatedTime
	base.DeleteState, base.DeleteReason, base.DeleteAt = constant.ChannelDeleteNone, "", 0
	base.UsedQuota, base.Balance = 0, 0
	if base.Status != constant.StatusDisabled {
		base.Status = constant.StatusEnabled
	}
	channels := make([]model.Channel, 0, len(keys))
	switch req.Mode {
	case "", "single":
		base.Key = strings.Join(keys, "\n")
		base.ChannelInfo = model.ChannelInfo{}
		channels = append(channels, base)
	case "multi_to_single":
		base.Key = strings.Join(keys, "\n")
		mode := req.MultiKeyMode
		if mode == "" {
			mode = "random"
		}
		base.ChannelInfo = model.ChannelInfo{IsMultiKey: true, MultiKeySize: len(keys), MultiKeyMode: mode}
		channels = append(channels, base)
	case "batch":
		for _, k := range keys {
			ch := base
			ch.Key = k
			ch.ChannelInfo = model.ChannelInfo{}
			if req.BatchAddSetKeyPrefix2Name && len(keys) > 1 {
				prefix := k
				if len(prefix) > 8 {
					prefix = prefix[:8]
				}
				ch.Name = fmt.Sprintf("%s %s", base.Name, prefix)
			}
			channels = append(channels, ch)
		}
	default:
		return nil, ErrUnsupportedMode
	}
	if err := model.DB.Create(&channels).Error; err != nil {
		return nil, err
	}
	for i := range channels {
		if err := push.Default.ChannelSaved(&channels[i], true); err != nil {
			common.SysError("schedule push: " + err.Error())
		}
	}
	return channels, nil
}

// channelEditableFields are the JSON fields PUT /api/channel/ may change: the supplier form (type,
// name, base_url, models, tag, remark) plus the type-specific connection fields (other,
// openai_organization). Fields decided by site templates are ignored. Status, owner and delete
// state are managed elsewhere; used_quota / balance are server-managed.
var channelEditableFields = []string{"type", "openai_organization", "name", "base_url", "other", "models", "tag", "remark"}

// ChannelPatch is the PUT /api/channel/ body: a channel plus new-api's multi-key options.
type ChannelPatch struct {
	model.Channel
	KeyMode *string `json:"key_mode"` // multi-key channels: "append" adds keys, otherwise replace
}

// UpdateChannel applies the fields present in the request (raw JSON keys) and schedules the push.
func UpdateChannel(scope func(*gorm.DB) *gorm.DB, patch ChannelPatch, present map[string]any) (*model.Channel, error) {
	ch, err := GetVisibleChannel(scope, patch.Id)
	if err != nil {
		return nil, err
	}
	if ch.Deleting() {
		return nil, push.ErrChannelFrozen
	}
	columns := make([]string, 0, len(channelEditableFields)+3)
	src := patch.Channel
	for _, f := range channelEditableFields {
		if _, ok := present[f]; !ok {
			continue
		}
		columns = append(columns, f)
		switch f {
		case "type":
			ch.Type = src.Type
		case "openai_organization":
			ch.OpenAIOrganization = src.OpenAIOrganization
		case "name":
			ch.Name = src.Name
		case "base_url":
			ch.BaseURL = src.BaseURL
		case "other":
			ch.Other = src.Other
		case "models":
			models, err := normalizeModels(src.Models)
			if err != nil {
				return nil, err
			}
			ch.Models = models
		case "tag":
			ch.Tag = src.Tag
		case "remark":
			ch.Remark = src.Remark
		}
	}
	if ch.Type <= 0 || strings.TrimSpace(ch.Name) == "" {
		return nil, ErrInvalidChannel
	}
	if keys := splitKeys(src.Key); len(keys) > 0 {
		if ch.ChannelInfo.IsMultiKey {
			if patch.KeyMode != nil && *patch.KeyMode == "append" {
				keys = append(splitKeys(ch.Key), keys...)
			}
			ch.ChannelInfo.MultiKeySize = len(keys)
			columns = append(columns, "channel_info")
		}
		ch.Key = strings.Join(keys, "\n")
		columns = append(columns, "key")
	}
	ch.UpdatedTime = common.GetTimestamp()
	columns = append(columns, "updated_time")
	// Select writes NULL / zero values too (e.g. clearing base_url)
	if err := model.DB.Model(ch).Select(columns).Updates(ch).Error; err != nil {
		return nil, err
	}
	if err := push.Default.ChannelSaved(ch, true); err != nil {
		common.SysError("schedule push: " + err.Error())
	}
	ch.Key = ""
	return ch, nil
}

// SetChannelStatus enables (1) or disables (2) channels and syncs the remote status.
func SetChannelStatus(scope func(*gorm.DB) *gorm.DB, ids []int, status int) (int, error) {
	if status != constant.StatusEnabled && status != constant.StatusDisabled {
		return 0, ErrInvalidStatus
	}
	channels, err := frozenCheckedChannels(scope, ids)
	if err != nil {
		return 0, err
	}
	changed := 0
	for i := range channels {
		ch := &channels[i]
		if ch.Status == status {
			continue
		}
		ch.Status = status
		if err := model.DB.Model(ch).Updates(map[string]any{"status": status, "updated_time": common.GetTimestamp()}).Error; err != nil {
			return changed, err
		}
		changed++
		if err := push.Default.ChannelSaved(ch, true); err != nil {
			common.SysError("schedule push: " + err.Error())
		}
	}
	return changed, nil
}

// SetChannelTag sets (or clears, tag == nil) the tag of channels and syncs pushed sites.
func SetChannelTag(scope func(*gorm.DB) *gorm.DB, ids []int, tag *string) (int, error) {
	channels, err := frozenCheckedChannels(scope, ids)
	if err != nil {
		return 0, err
	}
	for i := range channels {
		ch := &channels[i]
		ch.Tag = tag
		if err := model.DB.Model(ch).Select("tag", "updated_time").Updates(&model.Channel{Tag: tag, UpdatedTime: common.GetTimestamp()}).Error; err != nil {
			return i, err
		}
		if err := push.Default.ChannelSaved(ch, true); err != nil {
			common.SysError("schedule push: " + err.Error())
		}
	}
	return len(channels), nil
}

// frozenCheckedChannels loads visible channels and refuses the whole batch when one is being deleted.
func frozenCheckedChannels(scope func(*gorm.DB) *gorm.DB, ids []int) ([]model.Channel, error) {
	if len(ids) == 0 {
		return nil, ErrInvalidChannel
	}
	var channels []model.Channel
	if err := model.DB.Scopes(scope).Where("id IN ?", ids).Find(&channels).Error; err != nil {
		return nil, err
	}
	if len(channels) == 0 {
		return nil, ErrChannelNotFound
	}
	for i := range channels {
		if channels[i].Deleting() {
			return nil, fmt.Errorf("渠道 %s：%w", channels[i].Name, push.ErrChannelFrozen)
		}
	}
	return channels, nil
}
