package push

import (
	"errors"
	"strings"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service/siteadapter"
	"gorm.io/gorm"
)

// DeleteTarget is a site that still holds a remote channel of the channel being deleted.
type DeleteTarget struct {
	SiteId          int    `json:"site_id"`
	SiteName        string `json:"site_name"`
	RemoteChannelId int    `json:"remote_channel_id"`
}

// DeletingState is the frozen state shown while a delete is unfinished.
type DeletingState struct {
	State  string `json:"state"` // deleting / partial_failed
	Reason string `json:"reason"`
	At     int64  `json:"at"`
}

// DeletingStateOf returns nil for channels that are not being deleted.
func DeletingStateOf(ch *model.Channel) *DeletingState {
	switch ch.DeleteState {
	case constant.ChannelDeleteInProgress:
		return &DeletingState{State: "deleting", Reason: ch.DeleteReason, At: ch.DeleteAt}
	case constant.ChannelDeletePartialFailed:
		return &DeletingState{State: "partial_failed", Reason: ch.DeleteReason, At: ch.DeleteAt}
	}
	return nil
}

// StartDelete freezes the channel and lists the sites whose remote channels must be deleted.
// Records without a remote channel are dropped right away.
func StartDelete(ch *model.Channel) ([]DeleteTarget, error) {
	ch.DeleteState, ch.DeleteReason, ch.DeleteAt = constant.ChannelDeleteInProgress, "", common.GetTimestamp()
	if err := model.DB.Model(ch).Updates(map[string]any{"delete_state": ch.DeleteState, "delete_reason": "", "delete_at": ch.DeleteAt}).Error; err != nil {
		return nil, err
	}
	if err := model.DB.Where("channel_id = ? AND remote_channel_id = 0", ch.Id).Delete(&model.PushRecord{}).Error; err != nil {
		return nil, err
	}
	var recs []model.PushRecord
	if err := model.DB.Where("channel_id = ?", ch.Id).Order("site_id").Find(&recs).Error; err != nil {
		return nil, err
	}
	targets := make([]DeleteTarget, 0, len(recs))
	for _, r := range recs {
		site := &model.Site{}
		name := ""
		if model.DB.First(site, r.SiteId).Error == nil {
			name = site.Name
		}
		targets = append(targets, DeleteTarget{SiteId: r.SiteId, SiteName: name, RemoteChannelId: r.RemoteChannelId})
	}
	return targets, nil
}

// DeleteOnSite deletes the channel's remote channel on one site. ok=false with a message when the
// site failed or could only archive the channel (archiving is not deleting).
func (e *Engine) DeleteOnSite(ch *model.Channel, siteId int) (bool, string) {
	unlock := e.lockPair(ch.Id, siteId)
	defer unlock()
	st, err := loadPair(ch.Id, siteId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// site deleted: its records went with it
		return true, ""
	}
	if err != nil {
		return false, err.Error()
	}
	if st.record == nil || st.record.RemoteChannelId == 0 {
		if st.record != nil {
			_ = model.DB.Delete(st.record).Error
		}
		return true, ""
	}
	adapter, err := e.adapterFor(st.site)
	if err != nil {
		return false, err.Error()
	}
	outcome, err := e.deleteRemote(st, adapter, constant.PushTriggerDelete)
	if err != nil {
		st.record.Reason = "删除远程渠道失败：" + err.Error()
		_ = saveRecord(st.record)
		return false, err.Error()
	}
	if outcome == siteadapter.DeleteOutcomeDeleted {
		if err := model.DB.Delete(st.record).Error; err != nil {
			return false, err.Error()
		}
		return true, ""
	}
	st.record.Status, st.record.Reason = constant.PushStatusSkipped, ReasonArchiveOnly
	_ = saveRecord(st.record)
	return false, ReasonArchiveOnly
}

// FinishDelete deletes the local channel when no remote channel is left; otherwise the channel
// stays frozen as "partially failed" with the failures as reason.
func FinishDelete(ch *model.Channel, failures []string) (bool, *DeletingState, error) {
	var remaining int64
	if err := model.DB.Model(&model.PushRecord{}).Where("channel_id = ? AND remote_channel_id > 0", ch.Id).Count(&remaining).Error; err != nil {
		return false, nil, err
	}
	if remaining == 0 {
		err := model.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("channel_id = ?", ch.Id).Delete(&model.PushRecord{}).Error; err != nil {
				return err
			}
			return tx.Delete(&model.Channel{}, ch.Id).Error
		})
		return err == nil, nil, err
	}
	reason := strings.Join(failures, "；")
	if reason == "" {
		reason = "仍有站点的远程渠道没有删除，请重试删除"
	}
	ch.DeleteState, ch.DeleteReason = constant.ChannelDeletePartialFailed, reason
	if err := model.DB.Model(ch).Updates(map[string]any{"delete_state": ch.DeleteState, "delete_reason": reason}).Error; err != nil {
		return false, nil, err
	}
	return false, DeletingStateOf(ch), nil
}

// DeleteChannel runs the whole delete flow (used by DELETE /api/channel/:id and batch delete).
func (e *Engine) DeleteChannel(ch *model.Channel) (bool, *DeletingState, error) {
	targets, err := StartDelete(ch)
	if err != nil {
		return false, nil, err
	}
	failures := make([]string, 0)
	for _, t := range targets {
		if ok, msg := e.DeleteOnSite(ch, t.SiteId); !ok {
			failures = append(failures, t.SiteName+"："+msg)
		}
	}
	return FinishDelete(ch, failures)
}
