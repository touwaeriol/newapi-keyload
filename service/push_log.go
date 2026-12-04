package service

import (
	"strings"

	"github.com/touwaeriol/newapi-keyload/model"
	"gorm.io/gorm"
)

// PushLogQuery holds the push log filters (GET /api/push_log/).
type PushLogQuery struct {
	Keyword   string
	SiteId    int
	OwnerId   int    // admin filter
	Result    string // success / failed
	Operation string
	Trigger   string
	Start     int64
	End       int64
	Page      int
	PageSize  int
}

// PushLogRow adds display names to a push log.
type PushLogRow struct {
	model.PushLog
	OwnerName string `json:"owner_name"`
	SiteName  string `json:"site_name"`
}

type PushLogStats struct {
	Total   int64 `json:"total"`
	Success int64 `json:"success"`
}

type PushLogPage struct {
	Items    []PushLogRow `json:"items"`
	Total    int64        `json:"total"`
	Page     int          `json:"page"`
	PageSize int          `json:"page_size"`
	Stats    PushLogStats `json:"stats"`
}

// ListPushLogs lists push logs visible through scope, newest first.
func ListPushLogs(scope func(*gorm.DB) *gorm.DB, q PushLogQuery) (*PushLogPage, error) {
	filtered := func(withResult bool) *gorm.DB {
		db := model.DB.Model(&model.PushLog{}).Scopes(scope)
		if kw := strings.TrimSpace(q.Keyword); kw != "" {
			db = db.Where("channel_name ILIKE ? OR message ILIKE ?", "%"+kw+"%", "%"+kw+"%")
		}
		if q.SiteId > 0 {
			db = db.Where("site_id = ?", q.SiteId)
		}
		if q.OwnerId > 0 {
			db = db.Where("owner_id = ?", q.OwnerId)
		}
		if q.Operation != "" {
			db = db.Where("operation = ?", q.Operation)
		}
		if q.Trigger != "" {
			db = db.Where("trigger = ?", q.Trigger)
		}
		if q.Start > 0 {
			db = db.Where("created_at >= ?", q.Start)
		}
		if q.End > 0 {
			db = db.Where("created_at <= ?", q.End)
		}
		if withResult {
			switch q.Result {
			case "success", "true", "1":
				db = db.Where("success = ?", true)
			case "failed", "false", "0":
				db = db.Where("success = ?", false)
			}
		}
		return db
	}
	page := &PushLogPage{Page: q.Page, PageSize: q.PageSize, Items: []PushLogRow{}}
	if err := filtered(true).Count(&page.Total).Error; err != nil {
		return nil, err
	}
	var logs []model.PushLog
	if err := filtered(true).Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&logs).Error; err != nil {
		return nil, err
	}
	if err := filtered(false).Count(&page.Stats.Total).Error; err != nil {
		return nil, err
	}
	if err := filtered(false).Where("success = ?", true).Count(&page.Stats.Success).Error; err != nil {
		return nil, err
	}
	names, err := displayNames()
	if err != nil {
		return nil, err
	}
	sites := map[int]string{}
	var siteRows []model.Site
	if err := model.DB.Select("id", "name").Find(&siteRows).Error; err != nil {
		return nil, err
	}
	for _, s := range siteRows {
		sites[s.Id] = s.Name
	}
	for _, l := range logs {
		page.Items = append(page.Items, PushLogRow{PushLog: l, OwnerName: names[l.OwnerId], SiteName: sites[l.SiteId]})
	}
	return page, nil
}

// displayNames maps user id → display name (username when empty).
func displayNames() (map[int]string, error) {
	var users []model.User
	if err := model.DB.Unscoped().Select("id", "username", "display_name").Find(&users).Error; err != nil {
		return nil, err
	}
	out := make(map[int]string, len(users))
	for _, u := range users {
		out[u.Id] = u.DisplayName
		if out[u.Id] == "" {
			out[u.Id] = u.Username
		}
	}
	return out, nil
}

// SyncLogPage is the GET /api/site/:id/sync_logs payload.
type SyncLogPage struct {
	Items    []model.SyncLog `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}

func ListSyncLogs(siteId, page, pageSize int) (*SyncLogPage, error) {
	out := &SyncLogPage{Page: page, PageSize: pageSize, Items: []model.SyncLog{}}
	db := model.DB.Model(&model.SyncLog{}).Where("site_id = ?", siteId)
	if err := db.Count(&out.Total).Error; err != nil {
		return nil, err
	}
	if err := db.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&out.Items).Error; err != nil {
		return nil, err
	}
	return out, nil
}
