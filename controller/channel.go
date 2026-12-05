package controller

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/middleware"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service"
	"github.com/touwaeriol/newapi-keyload/service/push"
)

// bindWithPresence decodes the JSON body into v and also returns the raw keys that were sent,
// so partial updates can tell "not sent" from "sent as empty / null".
func bindWithPresence(c *gin.Context, v any) (map[string]any, error) {
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return nil, err
	}
	if err := common.Unmarshal(raw, v); err != nil {
		return nil, errors.New("无效的参数")
	}
	present := map[string]any{}
	if err := common.Unmarshal(raw, &present); err != nil {
		return nil, errors.New("无效的参数")
	}
	return present, nil
}

func channelListQuery(c *gin.Context) service.ChannelListQuery {
	page, pageSize := pageParams(c)
	typ, _ := strconv.Atoi(c.Query("type"))
	idSort, _ := strconv.ParseBool(c.Query("id_sort"))
	q := service.ChannelListQuery{
		Keyword: c.Query("keyword"), Model: c.Query("model"), Group: c.Query("group"), Status: c.Query("status"),
		Type: typ, Tag: c.Query("tag"), IdSort: idSort, SortBy: c.Query("sort_by"), SortOrder: c.Query("sort_order"),
		Page: page, PageSize: pageSize,
	}
	if middleware.IsAdmin(c) {
		q.OwnerId, _ = strconv.Atoi(c.Query("owner_id"))
	}
	return q
}

// GetAllChannels handles GET /api/channel/ and GET /api/channel/search.
func GetAllChannels(c *gin.Context) {
	data, err := service.ListChannels(middleware.OwnerScope(c), channelListQuery(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

func channelIdParam(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "无效的渠道 ID")
		return 0, false
	}
	return id, true
}

// visibleChannel loads the :id channel through the owner scope (writes the error response).
func visibleChannel(c *gin.Context) (*model.Channel, bool) {
	id, ok := channelIdParam(c)
	if !ok {
		return nil, false
	}
	ch, err := service.GetVisibleChannel(middleware.OwnerScope(c), id)
	if err != nil {
		common.ApiError(c, err)
		return nil, false
	}
	return ch, true
}

// GetChannel handles GET /api/channel/:id (the key is never returned).
func GetChannel(c *gin.Context) {
	ch, ok := visibleChannel(c)
	if !ok {
		return
	}
	ch.Key = ""
	common.ApiSuccess(c, ch)
}

// AddChannel handles POST /api/channel/ (mode single / batch / multi_to_single).
func AddChannel(c *gin.Context) {
	var req service.AddChannelRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	channels, err := service.CreateChannels(req, middleware.GetUserId(c))
	if err != nil {
		channelSaveError(c, err)
		return
	}
	ids := make([]int, 0, len(channels))
	for _, ch := range channels {
		ids = append(ids, ch.Id)
	}
	common.ApiSuccess(c, gin.H{"ids": ids})
}

// UpdateChannel handles PUT /api/channel/ (only the fields sent are changed; an empty key keeps it).
func UpdateChannel(c *gin.Context) {
	var patch service.ChannelPatch
	present, err := bindWithPresence(c, &patch)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	ch, err := service.UpdateChannel(middleware.OwnerScope(c), patch, present)
	if err != nil {
		channelSaveError(c, err)
		return
	}
	common.ApiSuccess(c, ch)
}

// channelSaveError answers a failed channel save; missing models is a client error (HTTP 400).
func channelSaveError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrChannelModelsEmpty) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	common.ApiError(c, err)
}

// UpdateChannelStatus handles POST /api/channel/:id/status {status}.
func UpdateChannelStatus(c *gin.Context) {
	id, ok := channelIdParam(c)
	if !ok {
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	changed, err := service.SetChannelStatus(middleware.OwnerScope(c), []int{id}, req.Status)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, changed > 0)
}

type channelIdsRequest struct {
	Ids    []int   `json:"ids"`
	Status int     `json:"status"`
	Tag    *string `json:"tag"`
}

// BatchUpdateChannelStatus handles POST /api/channel/status/batch {ids, status}.
func BatchUpdateChannelStatus(c *gin.Context) {
	var req channelIdsRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	changed, err := service.SetChannelStatus(middleware.OwnerScope(c), req.Ids, req.Status)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, changed)
}

// BatchSetChannelTag handles POST /api/channel/batch/tag {ids, tag}.
func BatchSetChannelTag(c *gin.Context) {
	var req channelIdsRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	if req.Tag != nil && strings.TrimSpace(*req.Tag) == "" {
		req.Tag = nil
	}
	n, err := service.SetChannelTag(middleware.OwnerScope(c), req.Ids, req.Tag)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, n)
}

// DeleteChannel handles DELETE /api/channel/:id: remote channels first, the local one only when
// every remote channel is gone.
func DeleteChannel(c *gin.Context) {
	ch, ok := visibleChannel(c)
	if !ok {
		return
	}
	deleted, state, err := push.Default.DeleteChannel(ch)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !deleted {
		common.ApiErrorMsg(c, "部分站点删除失败，本地渠道已保留："+state.Reason)
		return
	}
	common.ApiSuccess(c, nil)
}

// DeleteChannelBatch handles POST /api/channel/batch {ids}.
func DeleteChannelBatch(c *gin.Context) {
	var req channelIdsRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil || len(req.Ids) == 0 {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	var channels []model.Channel
	if err := model.DB.Scopes(middleware.OwnerScope(c)).Where("id IN ?", req.Ids).Find(&channels).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	deletedCount := 0
	failures := make([]string, 0)
	for i := range channels {
		deleted, state, err := push.Default.DeleteChannel(&channels[i])
		switch {
		case err != nil:
			failures = append(failures, channels[i].Name+"："+err.Error())
		case !deleted:
			failures = append(failures, channels[i].Name+"："+state.Reason)
		default:
			deletedCount++
		}
	}
	if len(failures) > 0 {
		common.ApiErrorMsg(c, "已删除 "+strconv.Itoa(deletedCount)+" 个渠道；以下渠道删除失败，本地已保留："+strings.Join(failures, "；"))
		return
	}
	common.ApiSuccess(c, deletedCount)
}

// GetChannelsKdMeta handles GET /api/channel/kd_meta: push state of every visible channel.
func GetChannelsKdMeta(c *gin.Context) {
	var channels []model.Channel
	if err := model.DB.Scopes(middleware.OwnerScope(c)).Find(&channels).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	data, err := push.ChannelMetas(channels)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

// GetPushPreview handles GET /api/channel/push_preview?type=&base_url=&channel_id=.
func GetPushPreview(c *gin.Context) {
	typ, _ := strconv.Atoi(c.Query("type"))
	channelId, _ := strconv.Atoi(c.Query("channel_id"))
	if channelId > 0 {
		if _, err := service.GetVisibleChannel(middleware.OwnerScope(c), channelId); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	baseURL := c.Query("base_url")
	items, err := push.Preview(typ, &baseURL, c.Query("models"), channelId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, items)
}

func pushRecordViews(ch *model.Channel) ([]push.PushRecordView, error) {
	metas, err := push.ChannelMetas([]model.Channel{*ch})
	if err != nil {
		return nil, err
	}
	return metas[ch.Id].Pushes, nil
}

// PushChannel handles POST /api/channel/:id/push {site_id?}: manual retry (synchronous).
func PushChannel(c *gin.Context) {
	ch, ok := visibleChannel(c)
	if !ok {
		return
	}
	var req struct {
		SiteId int `json:"site_id"`
	}
	_ = common.DecodeJson(c.Request.Body, &req)
	if err := push.Default.Retry(ch, req.SiteId, middleware.IsAdmin(c)); err != nil && (errors.Is(err, push.ErrChannelFrozen) || errors.Is(err, push.ErrWithdrawnByAdmin)) {
		common.ApiError(c, err)
		return
	}
	views, err := pushRecordViews(ch)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, views)
}

// WithdrawChannelPush handles DELETE /api/channel/:id/push/:siteId (admin).
func WithdrawChannelPush(c *gin.Context) {
	ch, ok := visibleChannel(c)
	if !ok {
		return
	}
	siteId, err := strconv.Atoi(c.Param("siteId"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的站点 ID")
		return
	}
	if err := push.Default.Withdraw(ch, siteId); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// ChannelDeleteStep handles POST /api/channel/:id/kd_delete/{start,site,finish}.
func ChannelDeleteStep(c *gin.Context) {
	ch, ok := visibleChannel(c)
	if !ok {
		return
	}
	switch c.Param("step") {
	case "start":
		targets, err := push.StartDelete(ch)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		common.ApiSuccess(c, targets)
	case "site":
		var req struct {
			SiteId int `json:"site_id"`
		}
		if err := common.DecodeJson(c.Request.Body, &req); err != nil || req.SiteId <= 0 {
			common.ApiErrorMsg(c, "无效的参数")
			return
		}
		if !ch.Deleting() {
			common.ApiErrorMsg(c, "请先开始删除")
			return
		}
		okSite, msg := push.Default.DeleteOnSite(ch, req.SiteId)
		common.ApiSuccess(c, gin.H{"ok": okSite, "message": msg})
	case "finish":
		var req struct {
			Failures []string `json:"failures"`
		}
		_ = common.DecodeJson(c.Request.Body, &req)
		if !ch.Deleting() {
			common.ApiErrorMsg(c, "请先开始删除")
			return
		}
		deleted, state, err := push.FinishDelete(ch, req.Failures)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		common.ApiSuccess(c, gin.H{"deleted": deleted, "deleting": state})
	default:
		common.ApiErrorMsg(c, "不支持的删除步骤")
	}
}
