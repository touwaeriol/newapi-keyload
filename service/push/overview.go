package push

import (
	"strconv"
	"time"

	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"gorm.io/gorm"
)

// QuotaPerUnit converts remote quota to dollars for display (500000 quota = $1).
const QuotaPerUnit = 500000

// overviewDays is the length of the push trend.
const overviewDays = 14

type OverviewSite struct {
	SiteView
	MyChannels int `json:"my_channels"`
}

type OverviewFailure struct {
	ChannelId   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	SiteId      int    `json:"site_id"`
	SiteName    string `json:"site_name"`
	Reason      string `json:"reason"`
}

type OverviewDeleting struct {
	ChannelId   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	State       string `json:"state"`
	Reason      string `json:"reason"`
}

type OverviewSiteDisabled struct {
	ChannelId   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	OwnerName   string `json:"owner_name"`
	SiteId      int    `json:"site_id"`
	SiteName    string `json:"site_name"`
	Reason      string `json:"reason"`
	SyncedAt    int64  `json:"synced_at"`
}

type SeriesKey struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Overview is the payload of GET /api/kd/overview.
type Overview struct {
	Channels     int                    `json:"channels"`
	Enabled      int                    `json:"enabled"`
	Suppliers    int                    `json:"suppliers"`
	Pushed       int                    `json:"pushed"`
	Failed       int                    `json:"failed"`
	Pending      int                    `json:"pending"`
	Used         int64                  `json:"used"`
	QuotaPerUnit int                    `json:"quota_per_unit"`
	LastSyncedAt int64                  `json:"last_synced_at"`
	Sites        []OverviewSite         `json:"sites"`
	Failures     []OverviewFailure      `json:"failures"`
	Deleting     []OverviewDeleting     `json:"deleting"`
	SiteDisabled []OverviewSiteDisabled `json:"site_disabled"`
	SiteSeries   []SeriesKey            `json:"site_series"`
	Days         []map[string]any       `json:"days"`
}

func siteSeriesKey(siteId int) string {
	return "s" + strconv.Itoa(siteId)
}

// BuildOverview computes the overview; scope limits it to one owner's channels (nil = all).
func BuildOverview(scope func(*gorm.DB) *gorm.DB, isAdmin bool) (*Overview, error) {
	l, err := newLookup()
	if err != nil {
		return nil, err
	}
	var channels []model.Channel
	if err := model.DB.Scopes(scope).Select("id", "name", "status", "owner_id", "used_quota", "delete_state", "delete_reason", "delete_at").Find(&channels).Error; err != nil {
		return nil, err
	}
	o := &Overview{QuotaPerUnit: QuotaPerUnit, Sites: []OverviewSite{}, Failures: []OverviewFailure{}, Deleting: []OverviewDeleting{},
		SiteDisabled: []OverviewSiteDisabled{}, SiteSeries: []SeriesKey{}, Days: []map[string]any{}}
	byId := make(map[int]*model.Channel, len(channels))
	owners := map[int]struct{}{}
	ids := make([]int, 0, len(channels))
	for i := range channels {
		c := &channels[i]
		byId[c.Id] = c
		ids = append(ids, c.Id)
		owners[c.OwnerId] = struct{}{}
		o.Channels++
		if c.Status == constant.StatusEnabled {
			o.Enabled++
		}
		o.Used += c.UsedQuota
		if st := DeletingStateOf(c); st != nil {
			o.Deleting = append(o.Deleting, OverviewDeleting{ChannelId: c.Id, ChannelName: c.Name, State: st.State, Reason: st.Reason})
		}
	}
	o.Suppliers = len(owners)

	var recs []model.PushRecord
	if len(ids) > 0 {
		if err := model.DB.Where("channel_id IN ?", ids).Order("updated_time DESC").Find(&recs).Error; err != nil {
			return nil, err
		}
	}
	myChannels := map[int]int{}
	for i := range recs {
		r := &recs[i]
		ch := byId[r.ChannelId]
		switch r.Status {
		case constant.PushStatusPushed:
			o.Pushed++
			myChannels[r.SiteId]++
		case constant.PushStatusFailed:
			o.Failed++
			if len(o.Failures) < 10 {
				o.Failures = append(o.Failures, OverviewFailure{ChannelId: r.ChannelId, ChannelName: ch.Name, SiteId: r.SiteId, SiteName: l.siteName(r.SiteId), Reason: r.Reason})
			}
		case constant.PushStatusPending, constant.PushStatusPushing:
			o.Pending++
		}
		if r.DisabledBySite && r.RemoteChannelId > 0 {
			o.SiteDisabled = append(o.SiteDisabled, OverviewSiteDisabled{ChannelId: r.ChannelId, ChannelName: ch.Name, OwnerName: l.users[ch.OwnerId],
				SiteId: r.SiteId, SiteName: l.siteName(r.SiteId), Reason: r.RemoteStatusReason, SyncedAt: r.LastSyncedAt})
		}
	}

	var sites []model.Site
	if err := model.DB.Order("id").Find(&sites).Error; err != nil {
		return nil, err
	}
	views, err := BuildSiteViews(sites)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if !isAdmin { // suppliers only see names and states
			v.CredentialMasked, v.PasswordMasked, v.LoginUsername, v.CredentialUserId, v.Config = "", "", "", 0, ""
		}
		o.Sites = append(o.Sites, OverviewSite{SiteView: v, MyChannels: myChannels[v.Id]})
		o.SiteSeries = append(o.SiteSeries, SeriesKey{Key: siteSeriesKey(v.Id), Name: v.Name})
		if v.LastSyncedAt > o.LastSyncedAt {
			o.LastSyncedAt = v.LastSyncedAt
		}
	}

	// push trend of the last days, from push logs
	start := time.Now().AddDate(0, 0, -(overviewDays - 1))
	start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, start.Location())
	days := make(map[string]map[string]any, overviewDays)
	order := make([]string, 0, overviewDays)
	for i := 0; i < overviewDays; i++ {
		d := start.AddDate(0, 0, i).Format("01-02")
		row := map[string]any{"date": d, "success": 0, "failed": 0}
		for _, s := range o.SiteSeries {
			row[s.Key] = 0
		}
		days[d] = row
		order = append(order, d)
	}
	var logs []model.PushLog
	if err := model.DB.Scopes(scope).Select("created_at", "success", "site_id").Where("created_at >= ?", start.Unix()).Find(&logs).Error; err != nil {
		return nil, err
	}
	for _, lg := range logs {
		row, ok := days[time.Unix(lg.CreatedAt, 0).Format("01-02")]
		if !ok {
			continue
		}
		if lg.Success {
			row["success"] = row["success"].(int) + 1
		} else {
			row["failed"] = row["failed"].(int) + 1
		}
		key := siteSeriesKey(lg.SiteId)
		if n, ok := row[key].(int); ok {
			row[key] = n + 1
		}
	}
	for _, d := range order {
		o.Days = append(o.Days, days[d])
	}
	return o, nil
}
