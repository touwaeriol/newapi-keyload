package push

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/go-co-op/gocron/v2"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service/siteadapter"
)

// ErrSiteDisabled is returned when syncing a disabled site.
var ErrSiteDisabled = errors.New("站点已停用，同步已暂停")

// ReasonDisabledBySite explains a remote channel the site disabled by itself.
const ReasonDisabledBySite = "站点自动禁用了该渠道"

const syncPageSize = 100

// SyncSite pulls remote channel status and used quota for one site and writes a SyncLog.
func (e *Engine) SyncSite(siteId int, trigger string) (*model.SyncLog, error) {
	v, _ := e.syncMu.LoadOrStore(siteId, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	site := &model.Site{}
	if err := model.DB.First(site, siteId).Error; err != nil {
		return nil, err
	}
	if !site.Enabled() {
		return nil, ErrSiteDisabled
	}
	start := time.Now()
	log := &model.SyncLog{SiteId: site.Id, Trigger: trigger, CreatedAt: start.Unix()}
	remote, err := e.fetchRemoteChannels(site)
	if err != nil {
		log.Message = "同步失败：" + err.Error()
		log.DurationMs = int(time.Since(start).Milliseconds())
		_ = model.DB.Create(log).Error
		_ = model.DB.Model(site).Updates(map[string]any{"last_synced_at": log.CreatedAt, "last_sync_status": "failed", "conn_status": "fail"}).Error
		return log, err
	}

	var recs []model.PushRecord
	if err := model.DB.Where("site_id = ? AND remote_channel_id > 0", site.Id).Find(&recs).Error; err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	missing := 0
	touched := make(map[int]struct{}, len(recs))
	for i := range recs {
		rec := &recs[i]
		rc, ok := remote[rec.RemoteChannelId]
		if !ok {
			missing++
			rec.RemoteStatus = 0
			rec.RemoteStatusReason = "远程渠道已不存在"
			rec.DisabledBySite = false
		} else {
			log.ChannelCount++
			rec.RemoteStatus = rc.Status
			rec.UsedQuota = rc.UsedQuota
			log.UsedQuota += rc.UsedQuota
			// disabled remotely although the platform wants it enabled (and did not archive it)
			disabledBySite := !rec.RemoteArchived && rec.PushedStatus == siteadapter.RemoteStatusEnabled && rc.Status != siteadapter.RemoteStatusEnabled
			rec.DisabledBySite = disabledBySite
			rec.RemoteStatusReason = ""
			if disabledBySite {
				log.DisabledCount++
				rec.RemoteStatusReason = ReasonDisabledBySite + "（远程状态 " + strconv.Itoa(rc.Status) + "）"
			}
		}
		rec.LastSyncedAt = now
		if err := model.DB.Model(rec).Select("remote_status", "remote_status_reason", "disabled_by_site", "used_quota", "last_synced_at").Updates(rec).Error; err != nil {
			return nil, err
		}
		touched[rec.ChannelId] = struct{}{}
	}
	for channelId := range touched {
		var total int64
		model.DB.Model(&model.PushRecord{}).Where("channel_id = ?", channelId).Select("COALESCE(SUM(used_quota), 0)").Scan(&total)
		model.DB.Model(&model.Channel{}).Where("id = ?", channelId).Update("used_quota", total)
	}

	log.Success = true
	status := "synced"
	switch {
	case missing > 0:
		status = "partial"
		log.Message = fmt.Sprintf("已回拉渠道状态和已用额度；%d 个远程渠道已不存在", missing)
	case log.DisabledCount > 0:
		log.Message = fmt.Sprintf("已回拉渠道状态和已用额度；有 %d 个渠道被站点禁用", log.DisabledCount)
	default:
		log.Message = "已回拉渠道状态和已用额度"
	}
	log.DurationMs = int(time.Since(start).Milliseconds())
	if err := model.DB.Create(log).Error; err != nil {
		return nil, err
	}
	err = model.DB.Model(site).Updates(map[string]any{
		"last_synced_at": log.CreatedAt, "last_sync_status": status, "conn_status": "ok", "remote_channel_count": len(remote),
	}).Error
	return log, err
}

func (e *Engine) fetchRemoteChannels(site *model.Site) (map[int]siteadapter.RemoteChannel, error) {
	adapter, err := e.adapterFor(site)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), remoteCallTimeout)
	defer cancel()
	out := map[int]siteadapter.RemoteChannel{}
	for page := 1; ; page++ {
		res, err := adapter.ListChannels(ctx, siteadapter.ListOptions{Page: page, PageSize: syncPageSize})
		if err != nil {
			return nil, err
		}
		for _, c := range res.Items {
			out[c.Id] = c
		}
		if len(res.Items) < syncPageSize || len(out) >= res.Total {
			return out, nil
		}
	}
}

// SyncDueSites runs the scheduled sync for every enabled site whose interval elapsed.
func (e *Engine) SyncDueSites() {
	var sites []model.Site
	if err := model.DB.Where("status = ? AND sync_interval > 0", constant.StatusEnabled).Find(&sites).Error; err != nil {
		common.SysError("scheduled sync: " + err.Error())
		return
	}
	now := common.GetTimestamp()
	for _, s := range sites {
		if s.LastSyncedAt+int64(s.SyncInterval)*60 > now {
			continue
		}
		if _, err := e.SyncSite(s.Id, constant.SyncTriggerScheduled); err != nil {
			common.SysErrorf("scheduled sync of site %d: %v", s.Id, err)
		}
	}
}

// StartScheduler checks every minute which sites are due for a sync (each site has its own interval).
func (e *Engine) StartScheduler() (gocron.Scheduler, error) {
	s, err := gocron.NewScheduler()
	if err != nil {
		return nil, err
	}
	_, err = s.NewJob(gocron.DurationJob(time.Minute), gocron.NewTask(e.SyncDueSites), gocron.WithSingletonMode(gocron.LimitModeReschedule))
	if err != nil {
		return nil, err
	}
	s.Start()
	return s, nil
}
