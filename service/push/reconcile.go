package push

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service/baseurlrule"
	"github.com/touwaeriol/newapi-keyload/service/siteadapter"
	"github.com/touwaeriol/newapi-keyload/service/templatemerge"
	"gorm.io/gorm"
)

// Skip / failure reasons shown to users.
const (
	ReasonSiteDisabled    = "站点已停用"
	ReasonWithdrawn       = "管理员已撤回"
	ReasonTypeNotAccepted = "站点不再接收该渠道类型"
	ReasonArchiveOnly     = "该站点不支持删除，远程渠道已禁用归档；需要站点管理员在后台硬删除后再重试"
)

// Skip reasons from the site template (same handling as a Base URL rule mismatch).
var (
	ReasonNoGroup          = templatemerge.ErrNoGroup.Error()          // 站点未配置分组
	ReasonNoAcceptedModels = templatemerge.ErrNoAcceptedModels.Error() // 没有该站点接收的模型
)

// templateSkip reports whether a merge error means "this site does not take the channel" rather
// than a push failure.
func templateSkip(err error) bool {
	return errors.Is(err, templatemerge.ErrNoGroup) || errors.Is(err, templatemerge.ErrNoAcceptedModels)
}

// RuleReason is the skip reason for a channel whose base_url does not satisfy the site rule.
func RuleReason(rule string) string {
	if strings.TrimSpace(rule) == "" {
		rule = baseurlrule.DefaultRule
	}
	return "不符合站点规则：" + rule
}

// remoteCallTimeout bounds one adapter operation (including 429 back-off and polling).
const remoteCallTimeout = 5 * time.Minute

// pairState is everything one reconcile step needs, loaded fresh from the database.
type pairState struct {
	channel *model.Channel
	site    *model.Site
	record  *model.PushRecord // nil when the pair has no record yet
	accept  *model.SiteChannelType
}

func loadPair(channelId, siteId int) (*pairState, error) {
	st := &pairState{channel: &model.Channel{}, site: &model.Site{}}
	if err := model.DB.First(st.channel, channelId).Error; err != nil {
		return nil, err
	}
	if err := model.DB.First(st.site, siteId).Error; err != nil {
		return nil, err
	}
	rec := &model.PushRecord{}
	found, err := findOne(model.DB.Where("channel_id = ? AND site_id = ?", channelId, siteId), rec)
	if err != nil {
		return nil, err
	}
	if found {
		st.record = rec
	}
	accept := &model.SiteChannelType{}
	found, err = findOne(model.DB.Where("site_id = ? AND channel_type = ?", siteId, st.channel.Type), accept)
	if err != nil {
		return nil, err
	}
	if found {
		st.accept = accept
	}
	return st, nil
}

// findOne loads at most one row without logging "record not found" for optional rows.
func findOne(query *gorm.DB, dest any) (bool, error) {
	res := query.Limit(1).Find(dest)
	return res.RowsAffected > 0, res.Error
}

func (st *pairState) ensureRecord() *model.PushRecord {
	if st.record == nil {
		now := common.GetTimestamp()
		st.record = &model.PushRecord{ChannelId: st.channel.Id, SiteId: st.site.Id, Status: constant.PushStatusPending, CreatedTime: now}
	}
	return st.record
}

func saveRecord(rec *model.PushRecord) error {
	rec.UpdatedTime = common.GetTimestamp()
	return model.DB.Save(rec).Error
}

// remoteActive reports whether the pair has a live (not archived) remote channel.
func remoteActive(rec *model.PushRecord) bool {
	return rec != nil && rec.RemoteChannelId > 0 && !rec.RemoteArchived
}

func (e *Engine) adapterFor(site *model.Site) (siteadapter.Adapter, error) {
	cfg, err := siteadapter.FromSite(site)
	if err != nil {
		return nil, err
	}
	return siteadapter.New(cfg, e.AdapterOptions)
}

// reconcile brings one (channel, site) pair to its desired state. Caller holds the pair lock.
func (e *Engine) reconcile(job Job) error {
	st, err := loadPair(job.ChannelId, job.SiteId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil // channel or site deleted meanwhile
	}
	if err != nil {
		return err
	}
	if st.channel.Deleting() {
		return nil // frozen: only the delete flow touches it
	}
	rec := st.record
	if rec != nil && rec.Withdrawn {
		if !job.Repush {
			return nil
		}
		rec.Withdrawn = false
	}

	if st.accept == nil {
		if rec == nil {
			return nil
		}
		if remoteActive(rec) {
			return e.removeRemote(st, job.Trigger, ReasonTypeNotAccepted)
		}
		if rec.RemoteChannelId > 0 { // archived remote channel: keep the record so the ID is reused later
			rec.Status, rec.Reason = constant.PushStatusSkipped, ReasonTypeNotAccepted
			return saveRecord(rec)
		}
		return model.DB.Delete(rec).Error
	}

	if !st.site.Enabled() {
		rec = st.ensureRecord()
		if rec.RemoteChannelId > 0 && rec.Status == constant.PushStatusPushed {
			// the remote channel stays as it is; remember that it is outdated
			if job.ChannelChanged {
				rec.PendingSync = true
			}
			return saveRecord(rec)
		}
		rec.Status, rec.Reason = constant.PushStatusSkipped, ReasonSiteDisabled
		return saveRecord(rec)
	}

	ok, ruleErr := baseurlrule.Check(st.accept.BaseURLRule, st.channel.BaseURL)
	if ruleErr != nil || !ok {
		reason := RuleReason(st.accept.BaseURLRule)
		if ruleErr != nil {
			reason = "站点规则有误：" + ruleErr.Error()
		}
		return e.skipSite(st, job.Trigger, reason, nil)
	}

	merged, tmpl, err := mergeForSite(st.channel, st.site.Id)
	if templateSkip(err) {
		// no group configured / no accepted model: like a rule mismatch, the site does not take it
		return e.skipSite(st, job.Trigger, err.Error(), tmpl)
	}
	return e.pushToSite(st, job, merged, tmpl, err)
}

// skipSite marks the pair skipped; an active remote channel is deleted (archived on sites without
// delete, keeping the remote ID so it is reused when the channel matches again).
func (e *Engine) skipSite(st *pairState, trigger string, reason string, tmpl *model.Template) error {
	rec := st.ensureRecord()
	rec.TemplateId = 0
	if tmpl != nil {
		rec.TemplateId = tmpl.Id
	}
	rec.MergedFields = ""
	if remoteActive(rec) {
		return e.removeRemote(st, trigger, reason)
	}
	rec.Status, rec.Reason, rec.PendingSync = constant.PushStatusSkipped, reason, false
	return saveRecord(rec)
}

// payloadHash fingerprints what the remote channel should look like.
func payloadHash(payload siteadapter.ChannelPayload) string {
	b, _ := common.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func desiredRemoteStatus(ch *model.Channel) int {
	if ch.Status == constant.StatusEnabled {
		return siteadapter.RemoteStatusEnabled
	}
	return siteadapter.RemoteStatusManuallyDisabled
}

// mergeForSite applies the site's template for the channel type.
func mergeForSite(ch *model.Channel, siteId int) (*templatemerge.Result, *model.Template, error) {
	tmpl := &model.Template{}
	found, err := findOne(model.DB.Where("site_id = ? AND channel_type = ?", siteId, ch.Type), tmpl)
	if err != nil {
		return nil, nil, err
	}
	if !found {
		tmpl = nil
	}
	var attrs *templatemerge.Attributes
	if tmpl != nil {
		if attrs, err = templatemerge.ParseAttributes(tmpl.Attributes); err != nil {
			return nil, tmpl, err
		}
	}
	res, err := templatemerge.Merge(ch, attrs)
	return res, tmpl, err
}

func (e *Engine) pushToSite(st *pairState, job Job, merged *templatemerge.Result, tmpl *model.Template, err error) error {
	rec := st.ensureRecord()
	ch := st.channel
	rec.TemplateId = 0
	if tmpl != nil {
		rec.TemplateId = tmpl.Id
	}
	if err != nil {
		rec.Status, rec.Reason = constant.PushStatusFailed, err.Error()
		return saveRecord(rec)
	}
	payload := siteadapter.PayloadFromChannel(&merged.Channel)
	payload.Status = desiredRemoteStatus(ch)
	hash := payloadHash(payload)
	if rec.MergedFields, err = merged.FieldsJSON(); err != nil {
		return err
	}

	upToDate := rec.Status == constant.PushStatusPushed && remoteActive(rec) && rec.PayloadHash == hash && !rec.PendingSync
	if upToDate && !job.Force {
		return saveRecord(rec) // keep merged fields / template in sync for display
	}

	adapter, err := e.adapterFor(st.site)
	if err != nil {
		rec.Status, rec.Reason = constant.PushStatusFailed, err.Error()
		return saveRecord(rec)
	}
	rec.Status, rec.Reason = constant.PushStatusPushing, ""
	if err := saveRecord(rec); err != nil {
		return err
	}

	if rec.RemoteChannelId > 0 {
		err = e.updateRemote(st, adapter, payload, job.Trigger)
	} else {
		err = e.createRemote(st, adapter, payload, job.Trigger)
	}
	if err != nil {
		rec.Status, rec.Reason = constant.PushStatusFailed, err.Error()
		return saveRecord(rec)
	}
	rec.Status = constant.PushStatusPushed
	rec.PayloadHash = hash
	rec.PushedStatus = payload.Status
	rec.PendingSync = false
	rec.LastPushedAt = common.GetTimestamp()
	return saveRecord(rec)
}

func (e *Engine) createRemote(st *pairState, adapter siteadapter.Adapter, payload siteadapter.ChannelPayload, trigger string) error {
	req := siteadapter.CreateRequest{Mode: siteadapter.ModeSingle, Channel: payload}
	if st.channel.ChannelInfo.IsMultiKey {
		req.Mode = siteadapter.ModeMultiToSingle
		req.MultiKeyMode = st.channel.ChannelInfo.MultiKeyMode
	}
	var result *siteadapter.CreateResult
	err := e.call(st, constant.PushOpCreate, trigger, func(ctx context.Context) error {
		var err error
		result, err = adapter.CreateChannel(ctx, req)
		// set the remote ID before call() writes the push logs, so they carry it
		if result != nil && len(result.RemoteIDs) > 0 {
			st.record.RemoteChannelId = result.RemoteIDs[0]
			st.record.RemoteArchived = false
			st.record.Reason = result.Warning
		}
		return err
	})
	return err
}

func (e *Engine) updateRemote(st *pairState, adapter siteadapter.Adapter, payload siteadapter.ChannelPayload, trigger string) error {
	rec := st.record
	remoteId := rec.RemoteChannelId
	if rec.RemoteArchived {
		// eligible again: bring the archived remote channel back
		if err := e.call(st, constant.PushOpUpdate, trigger, func(ctx context.Context) error {
			return adapter.EnableChannel(ctx, remoteId)
		}); err != nil {
			return err
		}
		rec.RemoteArchived = false
		rec.PushedStatus = siteadapter.RemoteStatusEnabled
	}
	if err := e.call(st, constant.PushOpUpdate, trigger, func(ctx context.Context) error {
		return adapter.UpdateChannel(ctx, remoteId, payload)
	}); err != nil {
		return err
	}
	if rec.PushedStatus == payload.Status {
		return nil
	}
	return e.call(st, constant.PushOpUpdate, trigger, func(ctx context.Context) error {
		if payload.Status == siteadapter.RemoteStatusEnabled {
			return adapter.EnableChannel(ctx, remoteId)
		}
		return adapter.DisableChannel(ctx, remoteId)
	})
}

// removeRemote deletes (or, on sites without delete, disables + archives) the remote channel and
// marks the record skipped with reason.
func (e *Engine) removeRemote(st *pairState, trigger string, reason string) error {
	rec := st.record
	adapter, err := e.adapterFor(st.site)
	if err == nil {
		_, err = e.deleteRemote(st, adapter, trigger)
	}
	if err != nil {
		rec.Status, rec.Reason = constant.PushStatusFailed, "删除远程渠道失败："+err.Error()
		return saveRecord(rec)
	}
	rec.Status, rec.Reason, rec.PendingSync = constant.PushStatusSkipped, reason, false
	rec.PayloadHash = ""
	return saveRecord(rec)
}

// deleteRemote removes the remote channel and updates the record fields (not saved).
func (e *Engine) deleteRemote(st *pairState, adapter siteadapter.Adapter, trigger string) (siteadapter.DeleteOutcome, error) {
	rec := st.record
	op := constant.PushOpDelete
	if !adapter.CanDelete() {
		op = constant.PushOpArchive
	}
	var outcome siteadapter.DeleteOutcome
	err := e.call(st, op, trigger, func(ctx context.Context) error {
		var err error
		outcome, err = adapter.DeleteChannel(ctx, rec.RemoteChannelId)
		return err
	})
	if err != nil {
		return "", err
	}
	if outcome == siteadapter.DeleteOutcomeDeleted {
		rec.RemoteChannelId = 0
		rec.RemoteArchived = false
	} else {
		rec.RemoteArchived = true
	}
	rec.PushedStatus = 0
	return outcome, nil
}

// call runs one adapter operation and writes one push log row per remote HTTP call.
func (e *Engine) call(st *pairState, op string, trigger string, fn func(ctx context.Context) error) error {
	recorder := siteadapter.NewRecorder()
	ctx, cancel := context.WithTimeout(context.Background(), remoteCallTimeout)
	defer cancel()
	err := fn(siteadapter.WithRecorder(ctx, recorder))
	writePushLogs(st, op, trigger, recorder.Calls(), err)
	return err
}

func writePushLogs(st *pairState, op string, trigger string, calls []siteadapter.CallRecord, opErr error) {
	now := common.GetTimestamp()
	remoteId := 0
	if st.record != nil {
		remoteId = st.record.RemoteChannelId
	}
	base := model.PushLog{
		ChannelId: st.channel.Id, ChannelName: st.channel.Name, SiteId: st.site.Id, OwnerId: st.channel.OwnerId,
		Operation: op, Trigger: trigger, RemoteChannelId: remoteId, CreatedAt: now,
	}
	logs := make([]model.PushLog, 0, len(calls)+1)
	for i, c := range calls {
		row := base
		row.Success = c.StatusCode >= 200 && c.StatusCode < 300 && c.Error == ""
		row.RequestSummary = c.RequestSummary()
		row.ResponseSummary = c.ResponseSummary()
		row.DurationMs = int(c.DurationMs)
		if !row.Success {
			row.Message = "HTTP " + strconv.Itoa(c.StatusCode)
			if c.Error != "" {
				row.Message = c.Error
			}
		}
		if i == len(calls)-1 && opErr != nil {
			row.Success = false
			row.Message = opErr.Error()
		}
		logs = append(logs, row)
	}
	if len(logs) == 0 && opErr != nil {
		row := base
		row.Message = opErr.Error()
		logs = append(logs, row)
	}
	if len(logs) == 0 {
		return
	}
	if err := model.DB.Create(&logs).Error; err != nil {
		common.SysError(fmt.Sprintf("failed to write push logs: %v", err))
	}
}
