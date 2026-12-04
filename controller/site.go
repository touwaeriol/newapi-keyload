package controller

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/middleware"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service"
	"github.com/touwaeriol/newapi-keyload/service/push"
)

func siteIdParam(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "无效的站点 ID")
		return 0, false
	}
	return id, true
}

func loadSite(c *gin.Context) (*model.Site, bool) {
	id, ok := siteIdParam(c)
	if !ok {
		return nil, false
	}
	site := &model.Site{}
	if err := model.DB.First(site, id).Error; err != nil {
		common.ApiError(c, service.ErrSiteNotFound)
		return nil, false
	}
	return site, true
}

func siteDetailResponse(c *gin.Context, site *model.Site) {
	view, err := push.SiteDetail(site)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// GetSites handles GET /api/site/ (admin).
func GetSites(c *gin.Context) {
	page, pageSize := pageParams(c)
	var total int64
	if err := model.DB.Model(&model.Site{}).Count(&total).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	var sites []model.Site
	if err := model.DB.Order("id").Offset((page - 1) * pageSize).Limit(pageSize).Find(&sites).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	views, err := push.BuildSiteViews(sites)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": views, "total": total, "page": page, "page_size": pageSize})
}

// GetSite handles GET /api/site/:id (admin): site with templates and pushed channels.
func GetSite(c *gin.Context) {
	site, ok := loadSite(c)
	if !ok {
		return
	}
	siteDetailResponse(c, site)
}

// CreateSite handles POST /api/site/ (admin).
func CreateSite(c *gin.Context) {
	var in service.SiteInput
	if err := common.DecodeJson(c.Request.Body, &in); err != nil {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	if in.SyncInterval == 0 {
		in.SyncInterval = constant.DefaultSiteSyncInterval
	}
	site, err := service.CreateSite(in, middleware.GetUserId(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	siteDetailResponse(c, site)
}

// UpdateSite handles PUT /api/site/ (admin, partial: only the keys sent are changed).
func UpdateSite(c *gin.Context) {
	var in service.SiteInput
	present, err := bindWithPresence(c, &in)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	site, err := service.UpdateSite(in, present)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	siteDetailResponse(c, site)
}

// DeleteSite handles DELETE /api/site/:id (admin).
func DeleteSite(c *gin.Context) {
	id, ok := siteIdParam(c)
	if !ok {
		return
	}
	if err := service.DeleteSite(id); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// TestSite handles POST /api/site/test and POST /api/site/:id/test (admin).
func TestSite(c *gin.Context) {
	id := 0
	if c.Param("id") != "" {
		var ok bool
		if id, ok = siteIdParam(c); !ok {
			return
		}
	}
	var in service.SiteInput
	_ = common.DecodeJson(c.Request.Body, &in)
	info, err := service.TestSite(id, in)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"latency": info.LatencyMs, "version": info.Version, "remote_channel_count": info.RemoteChannelCount})
}

// SyncSite handles POST /api/site/:id/sync (admin): sync now.
func SyncSite(c *gin.Context) {
	site, ok := loadSite(c)
	if !ok {
		return
	}
	if _, err := push.Default.SyncSite(site.Id, constant.SyncTriggerManual); err != nil {
		common.ApiErrorMsg(c, "同步失败："+err.Error())
		return
	}
	if err := model.DB.First(site, site.Id).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	siteDetailResponse(c, site)
}

// GetSyncLogs handles GET /api/site/:id/sync_logs (admin).
func GetSyncLogs(c *gin.Context) {
	id, ok := siteIdParam(c)
	if !ok {
		return
	}
	page, pageSize := pageParams(c)
	data, err := service.ListSyncLogs(id, page, pageSize)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

// GetAllTemplates handles GET /api/site/templates (admin).
func GetAllTemplates(c *gin.Context) {
	data, err := service.AllTemplates()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

// SaveTemplate handles POST and PUT /api/site/:id/template (admin).
func SaveTemplate(c *gin.Context) {
	id, ok := siteIdParam(c)
	if !ok {
		return
	}
	var v push.TemplateView
	if err := common.DecodeJson(c.Request.Body, &v); err != nil {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	if c.Request.Method == "POST" {
		v.Id = 0
	}
	out, err := service.SaveTemplate(id, v)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, out)
}

// DeleteTemplate handles DELETE /api/site/:id/template/:tid (admin).
func DeleteTemplate(c *gin.Context) {
	id, ok := siteIdParam(c)
	if !ok {
		return
	}
	tid, err := strconv.Atoi(c.Param("tid"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的模板 ID")
		return
	}
	if err := service.DeleteTemplate(id, tid); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// GetSiteNames handles GET /api/kd/site_names (everyone: push log filter).
func GetSiteNames(c *gin.Context) {
	data, err := service.SiteNames()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

// GetOverview handles GET /api/kd/overview (suppliers: their own channels only).
func GetOverview(c *gin.Context) {
	data, err := push.BuildOverview(middleware.OwnerScope(c), middleware.IsAdmin(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

// GetPushLogs handles GET /api/push_log/ (suppliers: their own channels only).
func GetPushLogs(c *gin.Context) {
	page, pageSize := pageParams(c)
	siteId, _ := strconv.Atoi(c.Query("site_id"))
	start, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	end, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	q := service.PushLogQuery{
		Keyword: c.Query("keyword"), SiteId: siteId, Result: c.Query("result"), Operation: c.Query("operation"),
		Trigger: c.Query("trigger"), Start: start, End: end, Page: page, PageSize: pageSize,
	}
	if middleware.IsAdmin(c) {
		q.OwnerId, _ = strconv.Atoi(c.Query("owner_id"))
	}
	data, err := service.ListPushLogs(middleware.OwnerScope(c), q)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}
