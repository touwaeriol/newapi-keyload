package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service"
	"github.com/touwaeriol/newapi-keyload/service/authz"
	"github.com/touwaeriol/newapi-keyload/service/push"
	"github.com/touwaeriol/newapi-keyload/service/siteadapter"
	"github.com/touwaeriol/newapi-keyload/testutil/fakesite"
)

type envelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// pushEnv is a logged-in admin plus two suppliers against fake remote sites.
type pushEnv struct {
	t        *testing.T
	tc       testClient
	admin    string
	acme     string // supplier, user id 2
	bob      string // supplier, user id 3
	acmeId   int
	bobId    int
	adminId  int
	siteURLs map[int]string
}

func setupPushTest(t *testing.T) *pushEnv {
	tc := setupAccountTest(t)
	for _, table := range []string{"sites", "site_channel_types", "templates", "push_records", "push_logs", "sync_logs"} {
		require.NoError(t, model.DB.Exec("TRUNCATE TABLE "+table+" RESTART IDENTITY CASCADE").Error)
	}
	push.Default.AdapterOptions = siteadapter.Options{Sessions: siteadapter.NewMemorySessionStore()}
	t.Cleanup(push.Default.Flush)
	require.NoError(t, service.EnsureInitialAdmin("root", "root-password-1"))
	env := &pushEnv{t: t, tc: tc, adminId: 1, acmeId: 2, bobId: 3}
	env.admin, _ = tc.login("root", "root-password-1")
	for _, name := range []string{"acme", "bob"} {
		_, resp := tc.do(http.MethodPost, "/api/user/", env.admin, map[string]any{"username": name, "password": name + "-password-1", "role": constant.RoleSupplier})
		require.True(t, resp.Success, resp.Message)
	}
	env.acme, _ = tc.login("acme", "acme-password-1")
	env.bob, _ = tc.login("bob", "bob-password-1")
	return env
}

// call sends a request, waits for the push engine and decodes the envelope data into out.
func (e *pushEnv) call(method, path, token string, body any, out any) envelope {
	e.t.Helper()
	w, _ := e.tc.do(method, path, token, body)
	push.Default.Flush()
	var env envelope
	require.NoError(e.t, common.Unmarshal(w.Body.Bytes(), &env), "%s %s: %s", method, path, w.Body.String())
	if out != nil && env.Success {
		require.NoError(e.t, common.Unmarshal(env.Data, out), "%s %s", method, path)
	}
	return env
}

func (e *pushEnv) mustCall(method, path, token string, body any, out any) {
	e.t.Helper()
	resp := e.call(method, path, token, body, out)
	require.True(e.t, resp.Success, "%s %s: %s", method, path, resp.Message)
}

func (e *pushEnv) status(method, path, token string, body any) int {
	w, _ := e.tc.do(method, path, token, body)
	return w.Code
}

func (e *pushEnv) createSite(name, siteType string, srv *httptest.Server, types []int, rules map[int]string, status int) int {
	var site push.SiteView
	e.mustCall(http.MethodPost, "/api/site/", e.admin, map[string]any{
		"name": name, "type": siteType, "base_url": srv.URL, "auth_type": "api_key",
		"credential": pushFakeAPIKey, "credential_user_id": pushFakeUserID, "sync_interval": 10, "status": status,
		"channel_types": types, "type_rules": rules, "type_groups": defaultTypeGroups(types),
	}, &site)
	return site.Id
}

// defaultTypeGroups gives every accepted type the group "default" (a group is required).
func defaultTypeGroups(types []int) map[int]string {
	groups := make(map[int]string, len(types))
	for _, t := range types {
		groups[t] = "default"
	}
	return groups
}

// setTemplate updates the template of an accepted type (it exists since the type was checked).
func (e *pushEnv) setTemplate(siteId, channelType int, fields map[string]any) envelope {
	e.t.Helper()
	var site push.SiteView
	e.mustCall(http.MethodGet, "/api/site/"+strconv.Itoa(siteId), e.admin, nil, &site)
	for _, tmpl := range site.Templates {
		if tmpl.ChannelType == channelType {
			body := map[string]any{"id": tmpl.Id, "name": tmpl.Name, "channel_type": channelType, "group": tmpl.Group}
			for k, v := range fields {
				body[k] = v
			}
			return e.call(http.MethodPut, "/api/site/"+strconv.Itoa(siteId)+"/template", e.admin, body, nil)
		}
	}
	e.t.Fatalf("site %d has no template for type %d", siteId, channelType)
	return envelope{}
}

func (e *pushEnv) createChannel(token string, body map[string]any) int {
	var res struct {
		Ids []int `json:"ids"`
	}
	e.mustCall(http.MethodPost, "/api/channel", token, map[string]any{"mode": "single", "channel": body}, &res)
	require.Len(e.t, res.Ids, 1)
	return res.Ids[0]
}

func (e *pushEnv) meta(token string) map[int]push.ChannelMeta {
	out := map[int]push.ChannelMeta{}
	e.mustCall(http.MethodGet, "/api/channel/kd_meta", token, nil, &out)
	return out
}

func (e *pushEnv) record(token string, channelId, siteId int) push.PushRecordView {
	e.t.Helper()
	for _, p := range e.meta(token)[channelId].Pushes {
		if p.SiteId == siteId {
			return p
		}
	}
	e.t.Fatalf("no push record for channel %d on site %d", channelId, siteId)
	return push.PushRecordView{}
}

func fieldSource(p push.PushRecordView, key string) (string, string) {
	for _, f := range p.Fields {
		if f.Key == key {
			return f.Value, f.Source
		}
	}
	return "", ""
}

func remoteId(p push.PushRecordView) int {
	if p.RemoteChannelId == nil {
		return 0
	}
	return *p.RemoteChannelId
}

// design-notes §4: automatic push, skip reasons, edit sync, base_url re-evaluation, rule changes,
// archive-only sites and "pending sync" while a site is disabled.
func TestPushStateMachine(t *testing.T) {
	e := setupPushTest(t)
	fakeA, srvA := newPushFakeSite(t, "newapi")
	fakeB, srvB := newPushFakeSite(t, "newapi")
	_, srvC := newPushFakeSite(t, "newapi")
	fakeD, srvD := newPushFakeSite(t, "mangoglow")

	siteA := e.createSite("主站 A", constant.SiteTypeNewAPI, srvA, []int{1}, nil, constant.StatusEnabled)
	siteB := e.createSite("海外站 B", constant.SiteTypeNewAPI, srvB, []int{1}, map[int]string{1: `base_url == null || base_url matches "^https://relay\."`}, constant.StatusEnabled)
	siteC := e.createSite("停用站 C", constant.SiteTypeNewAPI, srvC, []int{1}, nil, constant.StatusDisabled)
	siteD := e.createSite("合作站 D", constant.SiteTypeMangoglow, srvD, []int{1}, map[int]string{1: "true"}, constant.StatusEnabled)
	require.True(t, e.setTemplate(siteA, 1, map[string]any{"models": "", "group": "vip", "priority": 5}).Success)

	resp := e.call(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": siteA, "channel_types": []int{1}, "type_rules": map[int]string{1: "base_url ="}}, nil)
	assert.False(t, resp.Success)
	assert.Contains(t, resp.Message, "Base URL 规则有误")

	// the preview shown in the channel drawer matches what the engine will do
	var plan []push.PlanItem
	e.mustCall(http.MethodGet, "/api/channel/push_preview?type=1&base_url=https://relay.acme.example", e.acme, nil, &plan)
	require.Len(t, plan, 4)
	eligible := map[int]bool{}
	for _, p := range plan {
		eligible[p.SiteId] = p.Eligible
	}
	assert.Equal(t, map[int]bool{siteA: false, siteB: true, siteC: false, siteD: true}, eligible)

	chId := e.createChannel(e.acme, map[string]any{"type": 1, "name": "acme-oai-01", "key": "sk-acme-secret-0001", "base_url": "https://relay.acme.example", "models": "m1"})
	recA := e.record(e.acme, chId, siteA)
	assert.Equal(t, constant.PushStatusSkipped, recA.Status)
	assert.Equal(t, push.RuleReason(""), recA.Reason)
	recB := e.record(e.acme, chId, siteB)
	require.Equal(t, constant.PushStatusPushed, recB.Status, recB.Reason)
	assert.Equal(t, "sk-acme-secret-0001", fakeB.Channel(remoteId(recB))["key"])
	recC := e.record(e.acme, chId, siteC)
	assert.Equal(t, constant.PushStatusSkipped, recC.Status)
	assert.Equal(t, push.ReasonSiteDisabled, recC.Reason)
	recD := e.record(e.acme, chId, siteD)
	require.Equal(t, constant.PushStatusPushed, recD.Status, recD.Reason)

	// every remote call is logged with the key masked
	var logs service.PushLogPage
	e.mustCall(http.MethodGet, "/api/push_log/?p=1&page_size=100&operation=create", e.acme, nil, &logs)
	require.NotEmpty(t, logs.Items)
	for _, l := range logs.Items {
		assert.Equal(t, constant.PushTriggerAuto, l.Trigger)
		assert.NotContains(t, l.RequestSummary, "sk-acme-secret-0001")
		assert.NotContains(t, l.RequestSummary, pushFakeAPIKey)
	}

	// base_url cleared: A becomes eligible (pushed with the template's fields), B and D are updated
	e.mustCall(http.MethodPut, "/api/channel/", e.acme, map[string]any{"id": chId, "base_url": nil}, nil)
	recA = e.record(e.acme, chId, siteA)
	require.Equal(t, constant.PushStatusPushed, recA.Status, recA.Reason)
	value, source := fieldSource(recA, "group")
	assert.Equal(t, [2]string{"vip", templatemergeTemplate}, [2]string{value, source})
	value, source = fieldSource(recA, "models")
	assert.Equal(t, [2]string{"m1", "intersect"}, [2]string{value, source}, "an empty accepted list takes every model")
	assert.Equal(t, "vip", fakeA.Channel(remoteId(recA))["group"])
	assert.Equal(t, "sk-acme-secret-0001", fakeA.Channel(remoteId(recA))["key"])
	assert.Equal(t, "", fakeB.Channel(remoteId(recB))["base_url"], "a cleared base_url is cleared remotely")

	// base_url no longer allowed on A / B: the new-api remote channels are deleted
	e.mustCall(http.MethodPut, "/api/channel/", e.acme, map[string]any{"id": chId, "base_url": "https://other.example"}, nil)
	removedA := remoteId(recA)
	recA = e.record(e.acme, chId, siteA)
	assert.Equal(t, constant.PushStatusSkipped, recA.Status)
	assert.Zero(t, remoteId(recA))
	assert.Nil(t, fakeA.Channel(removedA))
	assert.Equal(t, constant.PushStatusSkipped, e.record(e.acme, chId, siteB).Status)
	assert.Nil(t, fakeB.Channel(remoteId(recB)))
	assert.Equal(t, constant.PushStatusPushed, e.record(e.acme, chId, siteD).Status)

	// stricter rule on the archive-only site: disable + archive, keep the remote ID
	e.mustCall(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": siteD, "channel_types": []int{1}, "type_rules": map[int]string{1: "base_url == null"}}, nil)
	archived := e.record(e.acme, chId, siteD)
	assert.Equal(t, constant.PushStatusSkipped, archived.Status)
	assert.Equal(t, "archived", archived.RemoteStatus)
	assert.Equal(t, remoteId(recD), remoteId(archived))
	assert.EqualValues(t, siteadapter.RemoteStatusArchived, fakeD.Channel(remoteId(recD))["status"])

	// eligible again: the archived remote channel is restored and updated, not re-created
	e.mustCall(http.MethodPut, "/api/channel/", e.acme, map[string]any{"id": chId, "base_url": ""}, nil)
	restored := e.record(e.acme, chId, siteD)
	require.Equal(t, constant.PushStatusPushed, restored.Status, restored.Reason)
	assert.Equal(t, remoteId(recD), remoteId(restored))
	assert.Equal(t, "enabled", restored.RemoteStatus)
	assert.EqualValues(t, siteadapter.RemoteStatusEnabled, fakeD.Channel(remoteId(recD))["status"])
	assert.Len(t, fakeD.ChannelIds(), 1)

	// site disabled: edits are not pushed but flagged "pending sync"; re-enabling syncs them
	recB = e.record(e.acme, chId, siteB)
	require.Equal(t, constant.PushStatusPushed, recB.Status, recB.Reason)
	e.mustCall(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": siteB, "status": constant.StatusDisabled}, nil)
	e.mustCall(http.MethodPut, "/api/channel/", e.acme, map[string]any{"id": chId, "name": "acme-oai-renamed"}, nil)
	pending := e.record(e.acme, chId, siteB)
	assert.True(t, pending.PendingSync)
	assert.Equal(t, constant.PushStatusPushed, pending.Status)
	assert.Equal(t, "acme-oai-01", fakeB.Channel(remoteId(recB))["name"], "remote keeps the old config while disabled")
	e.mustCall(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": siteB, "status": constant.StatusEnabled}, nil)
	synced := e.record(e.acme, chId, siteB)
	assert.False(t, synced.PendingSync)
	assert.Equal(t, "acme-oai-renamed", fakeB.Channel(remoteId(recB))["name"])

	// local disable is mirrored remotely
	e.mustCall(http.MethodPost, "/api/channel/"+strconv.Itoa(chId)+"/status", e.acme, map[string]any{"status": constant.StatusDisabled}, nil)
	assert.EqualValues(t, siteadapter.RemoteStatusManuallyDisabled, fakeB.Channel(remoteId(recB))["status"])

	// scheduled sync: the site disabled the channel by itself and reports used quota
	e.mustCall(http.MethodPost, "/api/channel/"+strconv.Itoa(chId)+"/status", e.acme, map[string]any{"status": constant.StatusEnabled}, nil)
	fakeB.SetChannelFields(remoteId(recB), map[string]any{"status": siteadapter.RemoteStatusAutoDisabled})
	fakeB.SetChannelFields(remoteId(recB), map[string]any{"used_quota": 750000})
	require.NoError(t, model.DB.Model(&model.Site{}).Where("id <> ?", siteB).Update("sync_interval", 0).Error)
	require.NoError(t, model.DB.Model(&model.Site{}).Where("id = ?", siteB).Update("last_synced_at", 0).Error)
	push.Default.SyncDueSites()
	flagged := e.record(e.acme, chId, siteB)
	assert.Equal(t, "disabled_by_site", flagged.RemoteStatus)
	assert.Equal(t, int64(750000), flagged.UsedQuota)
	var syncLogs service.SyncLogPage
	e.mustCall(http.MethodGet, "/api/site/"+strconv.Itoa(siteB)+"/sync_logs", e.admin, nil, &syncLogs)
	require.NotEmpty(t, syncLogs.Items)
	assert.Equal(t, constant.SyncTriggerScheduled, syncLogs.Items[0].Trigger)
	assert.Equal(t, 1, syncLogs.Items[0].DisabledCount)
	var overview push.Overview
	e.mustCall(http.MethodGet, "/api/kd/overview", e.acme, nil, &overview)
	assert.Equal(t, int64(750000), overview.Used)
	require.Len(t, overview.SiteDisabled, 1)
	assert.Equal(t, siteB, overview.SiteDisabled[0].SiteId)

	resp = e.call(http.MethodPost, "/api/site/"+strconv.Itoa(siteC)+"/sync", e.admin, nil, nil)
	assert.False(t, resp.Success, "a disabled site is not synced")
}

const templatemergeTemplate = "template"

// Withdraw / re-push (admin only), the delete flow with frozen channels, and supplier isolation.
func TestWithdrawDeleteAndIsolation(t *testing.T) {
	e := setupPushTest(t)
	fakeA, srvA := newPushFakeSite(t, "newapi")
	fakeD, srvD := newPushFakeSite(t, "mangoglow")
	siteA := e.createSite("主站 A", constant.SiteTypeNewAPI, srvA, []int{1, 14}, map[int]string{1: "true", 14: "true"}, constant.StatusEnabled)
	siteD := e.createSite("合作站 D", constant.SiteTypeMangoglow, srvD, []int{1}, map[int]string{1: "true"}, constant.StatusEnabled)

	acmeCh := e.createChannel(e.acme, map[string]any{"type": 1, "name": "acme-oai", "key": "sk-acme-key-00001", "models": "m1"})
	bobCh := e.createChannel(e.bob, map[string]any{"type": 14, "name": "bob-claude", "key": "sk-bob-key-000001", "models": "claude"})
	require.Equal(t, constant.PushStatusPushed, e.record(e.acme, acmeCh, siteA).Status)
	require.Equal(t, constant.PushStatusPushed, e.record(e.bob, bobCh, siteA).Status)

	// suppliers only see their own channels, push state and logs
	var page service.ChannelPage
	e.mustCall(http.MethodGet, "/api/channel/?p=1&page_size=10", e.acme, nil, &page)
	require.Equal(t, int64(1), page.Total)
	assert.Equal(t, acmeCh, page.Items[0].Id)
	assert.Empty(t, page.Items[0].Key, "keys are never listed")
	assert.False(t, e.call(http.MethodGet, "/api/channel/"+strconv.Itoa(bobCh), e.acme, nil, nil).Success)
	assert.NotContains(t, e.meta(e.acme), bobCh)
	assert.False(t, e.call(http.MethodPut, "/api/channel/", e.acme, map[string]any{"id": bobCh, "name": "x"}, nil).Success)
	var logs service.PushLogPage
	e.mustCall(http.MethodGet, "/api/push_log/?p=1&page_size=100&owner_id=3", e.acme, nil, &logs)
	require.NotEmpty(t, logs.Items)
	for _, l := range logs.Items {
		assert.Equal(t, e.acmeId, l.OwnerId, "owner filter is ignored for suppliers")
	}
	e.mustCall(http.MethodGet, "/api/channel/?p=1&page_size=10&owner_id=3", e.admin, nil, &page)
	require.Equal(t, int64(1), page.Total, "admins can filter by owner")
	assert.Equal(t, bobCh, page.Items[0].Id)

	// admin-only routes
	withdrawPath := "/api/channel/" + strconv.Itoa(acmeCh) + "/push/" + strconv.Itoa(siteA)
	assert.Equal(t, http.StatusForbidden, e.status(http.MethodDelete, withdrawPath, e.acme, nil))
	assert.Equal(t, http.StatusForbidden, e.status(http.MethodGet, "/api/site/", e.acme, nil))
	assert.Equal(t, http.StatusForbidden, e.status(http.MethodPost, "/api/site/"+strconv.Itoa(siteA)+"/template", e.acme, map[string]any{}))

	// withdraw: remote channel removed, excluded from auto pushes, only admins re-push
	remoteA := remoteId(e.record(e.acme, acmeCh, siteA))
	e.mustCall(http.MethodDelete, withdrawPath, e.admin, nil, nil)
	withdrawn := e.record(e.acme, acmeCh, siteA)
	assert.True(t, withdrawn.Withdrawn)
	assert.Equal(t, constant.PushStatusSkipped, withdrawn.Status)
	assert.Nil(t, fakeA.Channel(remoteA))
	e.mustCall(http.MethodPut, "/api/channel/", e.acme, map[string]any{"id": acmeCh, "models": "m1,m2"}, nil)
	assert.True(t, e.record(e.acme, acmeCh, siteA).Withdrawn, "edits do not undo a withdrawal")
	resp := e.call(http.MethodPost, "/api/channel/"+strconv.Itoa(acmeCh)+"/push", e.acme, map[string]any{"site_id": siteA}, nil)
	assert.False(t, resp.Success)
	assert.Equal(t, push.ErrWithdrawnByAdmin.Error(), resp.Message)
	var pushes []push.PushRecordView
	e.mustCall(http.MethodPost, "/api/channel/"+strconv.Itoa(acmeCh)+"/push", e.admin, map[string]any{"site_id": siteA}, &pushes)
	repushed := e.record(e.acme, acmeCh, siteA)
	assert.False(t, repushed.Withdrawn)
	require.Equal(t, constant.PushStatusPushed, repushed.Status, repushed.Reason)
	e.mustCall(http.MethodGet, "/api/push_log/?p=1&page_size=100&trigger=admin_withdraw", e.admin, nil, &logs)
	assert.NotEmpty(t, logs.Items)

	// delete flow: new-api deletes, mangoglow can only archive → partial failure, local kept and frozen
	base := "/api/channel/" + strconv.Itoa(acmeCh) + "/kd_delete/"
	var targets []push.DeleteTarget
	e.mustCall(http.MethodPost, base+"start", e.acme, nil, &targets)
	require.Len(t, targets, 2)
	var step struct {
		Ok      bool   `json:"ok"`
		Message string `json:"message"`
	}
	e.mustCall(http.MethodPost, base+"site", e.acme, map[string]any{"site_id": siteA}, &step)
	assert.True(t, step.Ok, step.Message)
	e.mustCall(http.MethodPost, base+"site", e.acme, map[string]any{"site_id": siteD}, &step)
	assert.False(t, step.Ok)
	assert.Equal(t, push.ReasonArchiveOnly, step.Message)
	var fin struct {
		Deleted  bool                `json:"deleted"`
		Deleting *push.DeletingState `json:"deleting"`
	}
	e.mustCall(http.MethodPost, base+"finish", e.acme, map[string]any{"failures": []string{"合作站 D：" + step.Message}}, &fin)
	assert.False(t, fin.Deleted)
	require.NotNil(t, fin.Deleting)
	assert.Equal(t, "partial_failed", fin.Deleting.State)
	assert.Len(t, fakeA.ChannelIds(), 1, "only bob's channel is left on A")
	assert.EqualValues(t, siteadapter.RemoteStatusArchived, fakeD.Channel(fakeD.ChannelIds()[0])["status"])

	frozenCalls := []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/channel/", map[string]any{"id": acmeCh, "name": "x"}},
		{http.MethodPost, "/api/channel/" + strconv.Itoa(acmeCh) + "/status", map[string]any{"status": 2}},
		{http.MethodPost, "/api/channel/" + strconv.Itoa(acmeCh) + "/push", map[string]any{}},
		{http.MethodPost, "/api/channel/batch/tag", map[string]any{"ids": []int{acmeCh}, "tag": "t"}},
	}
	for _, fc := range frozenCalls {
		resp := e.call(fc.method, fc.path, e.acme, fc.body, nil)
		assert.False(t, resp.Success, fc.method+" "+fc.path)
		assert.Contains(t, resp.Message, push.ErrChannelFrozen.Error(), fc.method+" "+fc.path)
	}
	// site changes do not touch frozen channels
	e.mustCall(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": siteA, "channel_types": []int{14}, "type_rules": map[int]string{14: "true"}}, nil)
	assert.Len(t, fakeA.ChannelIds(), 1)
	resp = e.call(http.MethodDelete, "/api/channel/"+strconv.Itoa(acmeCh), e.acme, nil, nil)
	assert.False(t, resp.Success, "archiving is not deleting: the local channel stays")
	var stillThere model.Channel
	require.NoError(t, model.DB.First(&stillThere, acmeCh).Error)
	assert.Equal(t, constant.ChannelDeletePartialFailed, stillThere.DeleteState)

	// DELETE with a site down keeps the channel; once the site is back it is deleted everywhere
	fakeA.SetDown(true)
	resp = e.call(http.MethodDelete, "/api/channel/"+strconv.Itoa(bobCh), e.bob, nil, nil)
	assert.False(t, resp.Success)
	require.NoError(t, model.DB.First(&model.Channel{}, bobCh).Error)
	fakeA.SetDown(false)
	e.mustCall(http.MethodDelete, "/api/channel/"+strconv.Itoa(bobCh), e.bob, nil, nil)
	assert.Error(t, model.DB.First(&model.Channel{}, bobCh).Error)
	assert.Empty(t, fakeA.ChannelIds())
}

// Changing a password site's credentials drops the cached remote session, and "test connection"
// always signs in afresh, so a wrong new password is noticed at once.
func TestSiteCredentialChangeDropsSession(t *testing.T) {
	e := setupPushTest(t)
	fake := fakesite.New(fakesite.Config{Variant: "mangoglow", Username: "mgadmin", Password: "mg-password-01", UserID: 5, LoginStyle: fakesite.LoginStyleToken})
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	var site push.SiteView
	e.mustCall(http.MethodPost, "/api/site/", e.admin, map[string]any{
		"name": "mango", "type": constant.SiteTypeMangoglow, "base_url": srv.URL, "auth_type": "password",
		"login_username": "mgadmin", "password": "mg-password-01", "sync_interval": 10, "status": constant.StatusEnabled,
		"channel_types": []int{1}, "type_rules": map[int]string{1: "true"}, "type_groups": map[int]string{1: "default"},
	}, &site)
	assert.Equal(t, "********", site.PasswordMasked, "a password is never partly shown")

	first := e.createChannel(e.acme, map[string]any{"type": 1, "name": "c1", "key": "sk-acme-key-00001", "models": "m1"})
	require.Equal(t, constant.PushStatusPushed, e.record(e.acme, first, site.Id).Status)
	require.Equal(t, 1, fake.Logins())
	var logs service.PushLogPage
	e.mustCall(http.MethodGet, "/api/push_log/?p=1&page_size=100", e.admin, nil, &logs)
	for _, l := range logs.Items {
		assert.NotContains(t, l.RequestSummary, "mg-password-01")
		assert.NotContains(t, l.RequestSummary, "mg-p")
	}

	// test connection with an unsaved wrong password fails although a valid session is cached
	resp := e.call(http.MethodPost, "/api/site/"+strconv.Itoa(site.Id)+"/test", e.admin, map[string]any{"auth_type": "password", "password": "wrong-password-1"}, nil)
	assert.False(t, resp.Success)

	// saving the wrong password drops the cached session: the next push signs in again and fails
	e.mustCall(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": site.Id, "auth_type": "password", "password": "wrong-password-1"}, nil)
	second := e.createChannel(e.acme, map[string]any{"type": 1, "name": "c2", "key": "sk-acme-key-00002", "models": "m1"})
	assert.Equal(t, constant.PushStatusFailed, e.record(e.acme, second, site.Id).Status)

	// fixed password + manual retry
	e.mustCall(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": site.Id, "auth_type": "password", "password": "mg-password-01"}, nil)
	e.mustCall(http.MethodPost, "/api/channel/"+strconv.Itoa(second)+"/push", e.acme, map[string]any{}, nil)
	assert.Equal(t, constant.PushStatusPushed, e.record(e.acme, second, site.Id).Status)
}

const (
	pushFakeAPIKey = "sk-site-admin-key-123456"
	pushFakeUserID = 7
)

// newPushFakeSite starts a fake remote site (testutil/fakesite) accepting the test admin key.
func newPushFakeSite(t *testing.T, variant string) (*fakesite.Site, *httptest.Server) {
	t.Helper()
	site := fakesite.New(fakesite.Config{Variant: variant, APIKey: pushFakeAPIKey, UserID: pushFakeUserID})
	srv := httptest.NewServer(site)
	t.Cleanup(srv.Close)
	return site, srv
}

// The read-only endpoints kept for the reused new-api frontend have their own policy lines (they
// must not rely on /api/channel/:id matching) and only expose the caller's own groups and models.
func TestCompatEndpointsScopedToOwner(t *testing.T) {
	e := setupPushTest(t)
	_, srv := newPushFakeSite(t, "newapi")
	siteId := e.createSite("主站 A", constant.SiteTypeNewAPI, srv, []int{1}, nil, constant.StatusEnabled)
	require.True(t, e.setTemplate(siteId, 1, map[string]any{"models": "tpl-model,tpl-*", "group": "tpl-grp"}).Success)
	e.createChannel(e.acme, map[string]any{"type": 1, "name": "acme-oai", "key": "sk-acme-key-00001", "models": "acme-model", "group": "acme-grp"})
	e.createChannel(e.bob, map[string]any{"type": 1, "name": "bob-oai", "key": "sk-bob-key-000001", "models": "bob-model", "group": "bob-grp,vip"})

	paths := []string{"/api/channel/models", "/api/channel/ops", "/api/group/", "/api/prefill_group", "/api/user/2fa/status", "/api/user/passkey"}
	for _, path := range paths {
		assert.Equal(t, http.StatusOK, e.status(http.MethodGet, path, e.acme, nil), path)
		assert.Equal(t, http.StatusUnauthorized, e.status(http.MethodGet, path, "", nil), path)
	}
	enforcer, err := authz.Enforcer()
	require.NoError(t, err)
	for _, path := range paths {
		has, err := enforcer.HasPolicy("supplier", path, "^GET$")
		require.NoError(t, err)
		assert.True(t, has, "%s needs its own policy line, not a /api/channel/:id side effect", path)
	}

	modelIds := func(token string) []string {
		var models []struct {
			Id string `json:"id"`
		}
		e.mustCall(http.MethodGet, "/api/channel/models", token, nil, &models)
		ids := make([]string, 0, len(models))
		for _, m := range models {
			ids = append(ids, m.Id)
		}
		return ids
	}
	groups := func(token string) []string {
		var out []string
		e.mustCall(http.MethodGet, "/api/group/", token, nil, &out)
		return out
	}
	assert.ElementsMatch(t, []string{"acme-model"}, modelIds(e.acme), "suppliers see neither other suppliers' nor template models")
	assert.ElementsMatch(t, []string{"default"}, groups(e.acme), "channels carry no group any more (the template decides it)")
	assert.ElementsMatch(t, []string{"bob-model"}, modelIds(e.bob))
	assert.ElementsMatch(t, []string{"default"}, groups(e.bob))
	assert.ElementsMatch(t, []string{"acme-model", "bob-model", "tpl-model"}, modelIds(e.admin))
	assert.ElementsMatch(t, []string{"default", "tpl-grp"}, groups(e.admin))
}

// Testing a draft (unsaved address or credential) reports the result but leaves the saved site's
// connection status alone; only a test of the saved settings updates it.
func TestSiteDraftTestKeepsSavedStatus(t *testing.T) {
	e := setupPushTest(t)
	_, srv := newPushFakeSite(t, "newapi")
	siteId := e.createSite("主站 A", constant.SiteTypeNewAPI, srv, []int{1}, nil, constant.StatusEnabled)
	testPath := "/api/site/" + strconv.Itoa(siteId) + "/test"
	connStatus := func() string {
		var site push.SiteView
		e.mustCall(http.MethodGet, "/api/site/"+strconv.Itoa(siteId), e.admin, nil, &site)
		return site.ConnStatus
	}
	require.Equal(t, "unknown", connStatus())

	e.mustCall(http.MethodPost, testPath, e.admin, map[string]any{}, nil)
	require.Equal(t, "ok", connStatus(), "a test of the saved settings updates the site")

	// the drawer always resends the saved fields; only an unsaved credential makes it a draft
	resp := e.call(http.MethodPost, testPath, e.admin, map[string]any{"type": constant.SiteTypeNewAPI, "auth_type": "api_key", "base_url": srv.URL, "credential_user_id": pushFakeUserID, "credential": "sk-wrong-draft-key-0001"}, nil)
	assert.False(t, resp.Success)
	assert.Equal(t, "ok", connStatus(), "a failed draft test must not mark the saved site as failed")

	resp = e.call(http.MethodPost, testPath, e.admin, map[string]any{"base_url": "http://127.0.0.1:1"}, nil)
	assert.False(t, resp.Success)
	assert.Equal(t, "ok", connStatus(), "an unsaved address is a draft too")

	resp = e.call(http.MethodPost, testPath, e.admin, map[string]any{"type": constant.SiteTypeNewAPI, "auth_type": "api_key", "base_url": srv.URL, "credential_user_id": pushFakeUserID}, nil)
	assert.True(t, resp.Success, resp.Message)
	assert.Equal(t, "ok", connStatus())
}

// Template rules: the supplier only fills type / name / key / base_url / models / tag / remark; the
// site template decides group (required) and every other pushed field; the pushed models are the
// supplier's models ∩ the site's accepted list, and an empty intersection or a missing group skips
// the site exactly like a Base URL rule mismatch.
func TestTemplateRules(t *testing.T) {
	e := setupPushTest(t)
	fakeA, srvA := newPushFakeSite(t, "newapi")
	fakeD, srvD := newPushFakeSite(t, "mangoglow")

	// a group is required for every accepted type
	resp := e.call(http.MethodPost, "/api/site/", e.admin, map[string]any{
		"name": "无分组", "type": constant.SiteTypeNewAPI, "base_url": srvA.URL, "auth_type": "api_key",
		"credential": pushFakeAPIKey, "credential_user_id": pushFakeUserID, "channel_types": []int{1}, "type_groups": map[int]string{1: " , "},
	}, nil)
	assert.False(t, resp.Success)
	assert.Contains(t, resp.Message, "分组")

	siteA := e.createSite("主站 A", constant.SiteTypeNewAPI, srvA, []int{1}, nil, constant.StatusEnabled)
	siteD := e.createSite("合作站 D", constant.SiteTypeMangoglow, srvD, []int{1}, nil, constant.StatusEnabled)
	e.mustCall(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": siteA, "type_groups": map[int]string{1: "vip, svip"}}, nil)
	assert.False(t, e.setTemplate(siteA, 1, map[string]any{"models": "gpt-*-mini"}).Success, "* only at the end")
	assert.False(t, e.setTemplate(siteA, 1, map[string]any{"group": ""}).Success, "a template needs a group")
	require.True(t, e.setTemplate(siteA, 1, map[string]any{"models": "gpt-4o-*, o1", "group": "vip,svip", "priority": 7, "model_mapping": `{"o1":"o1-2024"}`}).Success)
	require.True(t, e.setTemplate(siteD, 1, map[string]any{"models": "gpt-4o-*"}).Success)
	var siteView push.SiteView
	e.mustCall(http.MethodGet, "/api/site/"+strconv.Itoa(siteA), e.admin, nil, &siteView)
	require.Len(t, siteView.Templates, 1)
	assert.False(t, e.call(http.MethodDelete, "/api/site/"+strconv.Itoa(siteA)+"/template/"+strconv.Itoa(siteView.Templates[0].Id), e.admin, nil, nil).Success,
		"a template lives as long as its accepted type")

	// models are required (HTTP 400)
	assert.Equal(t, http.StatusBadRequest, e.status(http.MethodPost, "/api/channel", e.acme,
		map[string]any{"mode": "single", "channel": map[string]any{"type": 1, "name": "x", "key": "sk-x-0000000001", "models": " , "}}))

	// the preview shows the intersection, the group or the skip reason per site
	var plan []push.PlanItem
	e.mustCall(http.MethodGet, "/api/channel/push_preview?type=1&models=o1,gpt-4o-mini,claude", e.acme, nil, &plan)
	require.Len(t, plan, 2)
	byPlan := map[int]push.PlanItem{}
	for _, p := range plan {
		byPlan[p.SiteId] = p
	}
	assert.True(t, byPlan[siteA].Eligible)
	assert.Equal(t, []string{"o1", "gpt-4o-mini"}, byPlan[siteA].Models)
	assert.Equal(t, "vip,svip", byPlan[siteA].Group)
	assert.Equal(t, []string{"gpt-4o-mini"}, byPlan[siteD].Models)
	e.mustCall(http.MethodGet, "/api/channel/push_preview?type=1&models=claude", e.acme, nil, &plan)
	for _, p := range plan {
		assert.False(t, p.Eligible)
		assert.Equal(t, push.ReasonNoAcceptedModels, p.Reason)
	}

	// group / priority / mapping sent by a client are ignored; the template decides them
	chId := e.createChannel(e.acme, map[string]any{"type": 1, "name": "acme-oai", "key": "sk-acme-secret-0001",
		"models": "o1,gpt-4o-mini,claude,o1", "group": "supplier-grp", "priority": 99, "model_mapping": `{"x":"y"}`})
	stored := &model.Channel{}
	require.NoError(t, model.DB.First(stored, chId).Error)
	assert.Equal(t, "o1,gpt-4o-mini,claude", stored.Models)
	assert.Empty(t, stored.Group)
	assert.Nil(t, stored.Priority)
	recA := e.record(e.acme, chId, siteA)
	require.Equal(t, constant.PushStatusPushed, recA.Status, recA.Reason)
	remoteA := fakeA.Channel(remoteId(recA))
	assert.Equal(t, "o1,gpt-4o-mini", remoteA["models"], "supplier models ∩ accepted list, supplier order")
	assert.Equal(t, "vip,svip", remoteA["group"])
	assert.EqualValues(t, 7, remoteA["priority"])
	assert.Equal(t, `{"o1":"o1-2024"}`, remoteA["model_mapping"], "the template mapping is pushed as is")
	value, source := fieldSource(recA, "models")
	assert.Equal(t, [2]string{"o1,gpt-4o-mini", "intersect"}, [2]string{value, source})
	value, source = fieldSource(recA, "priority")
	assert.Equal(t, [2]string{"7", "template"}, [2]string{value, source})
	recD := e.record(e.acme, chId, siteD)
	require.Equal(t, constant.PushStatusPushed, recD.Status, recD.Reason)
	assert.Equal(t, "gpt-4o-mini", fakeD.Channel(remoteId(recD))["models"])
	assert.Equal(t, "default", fakeD.Channel(remoteId(recD))["group"])

	// values left on the channel by older versions are ignored when pushing
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", chId).Updates(map[string]any{"group": "legacy", "priority": 99}).Error)
	e.mustCall(http.MethodPut, "/api/channel/", e.acme, map[string]any{"id": chId, "name": "acme-oai-2"}, nil)
	assert.Equal(t, "vip,svip", fakeA.Channel(remoteId(recA))["group"])
	assert.EqualValues(t, 7, fakeA.Channel(remoteId(recA))["priority"])
	assert.Equal(t, "acme-oai-2", fakeA.Channel(remoteId(recA))["name"])
	assert.Equal(t, http.StatusBadRequest, e.status(http.MethodPut, "/api/channel/", e.acme, map[string]any{"id": chId, "models": ""}))

	// the admin narrows the accepted list: no accepted model left → remote removed (archived on D)
	require.True(t, e.setTemplate(siteA, 1, map[string]any{"models": "gemini-*"}).Success)
	require.True(t, e.setTemplate(siteD, 1, map[string]any{"models": "gemini-*"}).Success)
	push.Default.Flush()
	skippedA := e.record(e.acme, chId, siteA)
	assert.Equal(t, constant.PushStatusSkipped, skippedA.Status)
	assert.Equal(t, push.ReasonNoAcceptedModels, skippedA.Reason)
	assert.Nil(t, fakeA.Channel(remoteId(recA)), "new-api: remote channel deleted")
	skippedD := e.record(e.acme, chId, siteD)
	assert.Equal(t, constant.PushStatusSkipped, skippedD.Status)
	assert.Equal(t, push.ReasonNoAcceptedModels, skippedD.Reason)
	assert.Equal(t, remoteId(recD), remoteId(skippedD), "archive-only site keeps the remote ID")
	assert.EqualValues(t, siteadapter.RemoteStatusArchived, fakeD.Channel(remoteId(recD))["status"])

	// the supplier adds an accepted model: pushed again (A re-created, D restored with the same ID)
	e.mustCall(http.MethodPut, "/api/channel/", e.acme, map[string]any{"id": chId, "models": "claude,gemini-pro"}, nil)
	recA = e.record(e.acme, chId, siteA)
	require.Equal(t, constant.PushStatusPushed, recA.Status, recA.Reason)
	assert.Equal(t, "gemini-pro", fakeA.Channel(remoteId(recA))["models"])
	restored := e.record(e.acme, chId, siteD)
	require.Equal(t, constant.PushStatusPushed, restored.Status, restored.Reason)
	assert.Equal(t, remoteId(recD), remoteId(restored))
	assert.EqualValues(t, siteadapter.RemoteStatusEnabled, fakeD.Channel(remoteId(recD))["status"])
	assert.Len(t, fakeD.ChannelIds(), 1)

	// an accepted type without a group (data from older versions): skipped until the admin sets one
	require.NoError(t, model.DB.Where("site_id = ?", siteD).Delete(&model.Template{}).Error)
	require.NoError(t, push.Default.SiteChanged(siteD))
	push.Default.Flush()
	noGroup := e.record(e.acme, chId, siteD)
	assert.Equal(t, constant.PushStatusSkipped, noGroup.Status)
	assert.Equal(t, push.ReasonNoGroup, noGroup.Reason)
	assert.EqualValues(t, siteadapter.RemoteStatusArchived, fakeD.Channel(remoteId(recD))["status"])
	e.mustCall(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": siteD, "type_groups": map[int]string{1: "g2"}}, nil)
	back := e.record(e.acme, chId, siteD)
	require.Equal(t, constant.PushStatusPushed, back.Status, back.Reason)
	assert.Equal(t, "g2", fakeD.Channel(remoteId(recD))["group"])
	assert.Equal(t, "claude,gemini-pro", fakeD.Channel(remoteId(recD))["models"], "the new template accepts every model")

	// unchecking the type removes its template
	e.mustCall(http.MethodPut, "/api/site/", e.admin, map[string]any{"id": siteD, "channel_types": []int{}}, nil)
	var count int64
	require.NoError(t, model.DB.Model(&model.Template{}).Where("site_id = ?", siteD).Count(&count).Error)
	assert.Zero(t, count)
}
