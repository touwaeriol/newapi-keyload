package push

import (
	"errors"
	"sort"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service/baseurlrule"
	"github.com/touwaeriol/newapi-keyload/service/templatemerge"
)

var (
	ErrChannelFrozen    = errors.New("渠道正在删除（或删除部分失败），只能重试删除")
	ErrWithdrawnByAdmin = errors.New("该站点已被管理员撤回，只有管理员能重新推送")
	ErrNoPushRecord     = errors.New("该渠道在这个站点上没有推送记录")
)

func uniqueSorted(ids []int) []int {
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

// ChannelSaved schedules pushes after a channel was created or edited: every site that accepts the
// channel type, plus every site that already has a record (to update or remove the remote channel).
// changed=false is used for status-only changes.
func (e *Engine) ChannelSaved(ch *model.Channel, changed bool) error {
	if ch.Deleting() {
		return nil
	}
	var acceptingSites []int
	if err := model.DB.Model(&model.SiteChannelType{}).Where("channel_type = ?", ch.Type).Pluck("site_id", &acceptingSites).Error; err != nil {
		return err
	}
	var recordSites []int
	if err := model.DB.Model(&model.PushRecord{}).Where("channel_id = ?", ch.Id).Pluck("site_id", &recordSites).Error; err != nil {
		return err
	}
	// show "pending" right away for sites the channel is new to
	known := make(map[int]struct{}, len(recordSites))
	for _, id := range recordSites {
		known[id] = struct{}{}
	}
	now := common.GetTimestamp()
	for _, siteId := range acceptingSites {
		if _, ok := known[siteId]; ok {
			continue
		}
		rec := model.PushRecord{ChannelId: ch.Id, SiteId: siteId, Status: constant.PushStatusPending, CreatedTime: now, UpdatedTime: now}
		if err := model.DB.Create(&rec).Error; err != nil {
			common.SysError("failed to create pending push record: " + err.Error())
		}
	}
	jobs := make([]Job, 0, len(acceptingSites)+len(recordSites))
	for _, siteId := range uniqueSorted(append(acceptingSites, recordSites...)) {
		jobs = append(jobs, Job{ChannelId: ch.Id, SiteId: siteId, Trigger: constant.PushTriggerAuto, ChannelChanged: changed})
	}
	e.Enqueue(jobs...)
	return nil
}

// SiteChanged re-evaluates every channel for a site after its status, accepted types or rules changed.
func (e *Engine) SiteChanged(siteId int) error {
	var types []int
	if err := model.DB.Model(&model.SiteChannelType{}).Where("site_id = ?", siteId).Pluck("channel_type", &types).Error; err != nil {
		return err
	}
	var channelIds []int
	if len(types) > 0 {
		if err := model.DB.Model(&model.Channel{}).Where("type IN ? AND delete_state = 0", types).Pluck("id", &channelIds).Error; err != nil {
			return err
		}
	}
	var recordChannels []int
	if err := model.DB.Model(&model.PushRecord{}).Where("site_id = ?", siteId).Pluck("channel_id", &recordChannels).Error; err != nil {
		return err
	}
	jobs := make([]Job, 0, len(channelIds)+len(recordChannels))
	for _, channelId := range uniqueSorted(append(channelIds, recordChannels...)) {
		jobs = append(jobs, Job{ChannelId: channelId, SiteId: siteId, Trigger: constant.PushTriggerAuto})
	}
	e.Enqueue(jobs...)
	return nil
}

// Recover re-queues records left pending / pushing (e.g. by a restart).
func (e *Engine) Recover() error {
	var recs []model.PushRecord
	if err := model.DB.Where("status IN ?", []string{constant.PushStatusPending, constant.PushStatusPushing}).Find(&recs).Error; err != nil {
		return err
	}
	jobs := make([]Job, 0, len(recs))
	for _, r := range recs {
		jobs = append(jobs, Job{ChannelId: r.ChannelId, SiteId: r.SiteId, Trigger: constant.PushTriggerAuto, Force: true})
	}
	e.Enqueue(jobs...)
	return nil
}

// Retry pushes one site (siteId > 0) or every record that is not pushed yet, synchronously.
// Only admins may re-push a withdrawn record.
func (e *Engine) Retry(ch *model.Channel, siteId int, isAdmin bool) error {
	if ch.Deleting() {
		return ErrChannelFrozen
	}
	if siteId > 0 {
		rec := &model.PushRecord{}
		found, err := findOne(model.DB.Where("channel_id = ? AND site_id = ?", ch.Id, siteId), rec)
		if err != nil {
			return err
		}
		repush := false
		if found && rec.Withdrawn {
			if !isAdmin {
				return ErrWithdrawnByAdmin
			}
			repush = true
		}
		return e.RunNow(Job{ChannelId: ch.Id, SiteId: siteId, Trigger: constant.PushTriggerRetry, Force: true, Repush: repush})
	}
	var recs []model.PushRecord
	if err := model.DB.Where("channel_id = ? AND status <> ? AND withdrawn = ?", ch.Id, constant.PushStatusPushed, false).Find(&recs).Error; err != nil {
		return err
	}
	var firstErr error
	for _, r := range recs {
		if err := e.RunNow(Job{ChannelId: ch.Id, SiteId: r.SiteId, Trigger: constant.PushTriggerRetry, Force: true}); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Withdraw (admin) removes the channel from one site and excludes it from automatic pushes.
func (e *Engine) Withdraw(ch *model.Channel, siteId int) error {
	if ch.Deleting() {
		return ErrChannelFrozen
	}
	unlock := e.lockPair(ch.Id, siteId)
	defer unlock()
	st, err := loadPair(ch.Id, siteId)
	if err != nil {
		return err
	}
	if st.record == nil {
		return ErrNoPushRecord
	}
	rec := st.record
	if remoteActive(rec) {
		adapter, err := e.adapterFor(st.site)
		if err != nil {
			return err
		}
		if _, err := e.deleteRemote(st, adapter, constant.PushTriggerWithdraw); err != nil {
			rec.Reason = "撤回失败：" + err.Error()
			_ = saveRecord(rec)
			return err
		}
	}
	rec.Withdrawn = true
	rec.Status, rec.Reason = constant.PushStatusSkipped, ReasonWithdrawn
	rec.PendingSync, rec.PayloadHash = false, ""
	return saveRecord(rec)
}

// PlanItem is one site in the "will be pushed to" preview.
type PlanItem struct {
	SiteId       int      `json:"site_id"`
	SiteName     string   `json:"site_name"`
	Eligible     bool     `json:"eligible"`
	Reason       string   `json:"reason"`
	TemplateId   *int     `json:"template_id"`
	TemplateName *string  `json:"template_name"`
	Rule         string   `json:"rule"`
	Group        string   `json:"group"`         // the template's groups ("" = not configured)
	AcceptModels string   `json:"accept_models"` // the site's accepted model list ("" = all)
	Models       []string `json:"models"`        // models that would be pushed (supplier ∩ accepted)
	Withdrawn    bool     `json:"withdrawn,omitempty"`
}

// Preview lists the sites accepting channelType and what a channel with baseURL and models would
// get on each: the pushed models and group, or the skip reason (same order of checks as reconcile).
func Preview(channelType int, baseURL *string, models string, channelId int) ([]PlanItem, error) {
	var accepts []model.SiteChannelType
	if err := model.DB.Where("channel_type = ?", channelType).Order("site_id").Find(&accepts).Error; err != nil {
		return nil, err
	}
	items := make([]PlanItem, 0, len(accepts))
	for _, a := range accepts {
		site := &model.Site{}
		if found, err := findOne(model.DB.Where("id = ?", a.SiteId), site); err != nil || !found {
			continue
		}
		rule := a.BaseURLRule
		if rule == "" {
			rule = baseurlrule.DefaultRule
		}
		item := PlanItem{SiteId: site.Id, SiteName: site.Name, Rule: rule, Models: []string{}}
		var attrs *templatemerge.Attributes
		tmpl := &model.Template{}
		if found, _ := findOne(model.DB.Where("site_id = ? AND channel_type = ?", site.Id, channelType), tmpl); found {
			item.TemplateId, item.TemplateName = &tmpl.Id, &tmpl.Name
			if parsed, err := templatemerge.ParseAttributes(tmpl.Attributes); err == nil {
				attrs = parsed
				item.Group = templatemerge.TemplateGroup(attrs)
				if attrs.Models != nil {
					item.AcceptModels = *attrs.Models
				}
			}
		}
		item.Models = templatemerge.AcceptedModels(models, item.AcceptModels)
		ok, err := baseurlrule.Check(a.BaseURLRule, baseURL)
		switch {
		case !site.Enabled():
			item.Reason = ReasonSiteDisabled
		case err != nil:
			item.Reason = "站点规则有误：" + err.Error()
		case !ok:
			item.Reason = RuleReason(a.BaseURLRule)
		case item.Group == "":
			item.Reason = ReasonNoGroup
		case len(templatemerge.SplitList(models)) > 0 && len(item.Models) == 0:
			item.Reason = ReasonNoAcceptedModels
		default:
			// no models typed yet: the site is eligible, the drawer asks for models
			item.Eligible = true
		}
		if channelId > 0 {
			var withdrawn int64
			model.DB.Model(&model.PushRecord{}).Where("channel_id = ? AND site_id = ? AND withdrawn = ?", channelId, site.Id, true).Count(&withdrawn)
			if withdrawn > 0 {
				item.Withdrawn, item.Eligible, item.Reason = true, false, ReasonWithdrawn
			}
		}
		items = append(items, item)
	}
	return items, nil
}
