package siteadapter

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/testutil"
	"github.com/touwaeriol/newapi-keyload/testutil/fakesite"
)

func ptr[T any](v T) *T { return &v }

type sleepLog struct{ waits []time.Duration }

func (s *sleepLog) sleep(_ context.Context, d time.Duration) error {
	s.waits = append(s.waits, d)
	return nil
}

func apiKeyConfig(siteType, baseURL string) Config {
	return Config{SiteID: 1, Type: siteType, BaseURL: baseURL, AuthType: constant.SiteAuthAPIKey, APIKey: fakesite.APIKey, UserID: fakesite.UserID}
}

func newTestAdapter(t *testing.T, cfg Config, sleeper *sleepLog) Adapter {
	t.Helper()
	if sleeper == nil {
		sleeper = &sleepLog{}
	}
	a, err := New(cfg, Options{Sessions: NewMemorySessionStore(), Sleep: sleeper.sleep, PollInterval: time.Millisecond})
	require.NoError(t, err)
	return a
}

func samplePayload(name, key string) ChannelPayload {
	return ChannelPayload{
		Type: 1, Name: name, Key: key, Models: "gpt-4o", Group: "default",
		Priority: ptr(int64(0)), Weight: ptr(uint(0)), Tag: ptr("supplier-a"),
	}
}

func TestRegistry(t *testing.T) {
	assert.Equal(t, []string{constant.SiteTypeMangoglow, constant.SiteTypeNewAPI}, SupportedTypes())
	_, err := New(Config{Type: "one-api", BaseURL: "http://x", AuthType: constant.SiteAuthAPIKey, APIKey: "k", UserID: 1}, Options{})
	assert.ErrorIs(t, err, ErrUnsupportedSiteType)
	_, err = New(Config{Type: constant.SiteTypeNewAPI, BaseURL: "http://x", AuthType: constant.SiteAuthAPIKey, APIKey: "k"}, Options{})
	assert.Error(t, err, "api_key auth needs a user id")
}

func TestFromSite(t *testing.T) {
	common.AppConfig.CryptoSecret = "test-secret"
	site := &model.Site{Id: 3, Type: constant.SiteTypeMangoglow, BaseURL: "https://m.example", AuthType: constant.SiteAuthAPIKey,
		CredentialUserId: 160, Config: `{"security_gateway":{"timeline":"LONG"}}`}
	require.NoError(t, site.SetCredential("sup_v1_secret"))
	cfg, err := FromSite(site)
	require.NoError(t, err)
	assert.Equal(t, "sup_v1_secret", cfg.APIKey)
	assert.Equal(t, 160, cfg.UserID)

	gateway, err := mangoglowGateway(cfg)
	require.NoError(t, err)
	assert.Equal(t, "LONG", gateway["timeline"], "site config overrides a default")
	assert.Equal(t, "distill", gateway["request_type"], "other defaults stay")
}

func TestNewAPIAdapterChannelLifecycle(t *testing.T) {
	site, srv := fakesite.New(t, "newapi")
	a := newTestAdapter(t, apiKeyConfig(constant.SiteTypeNewAPI, srv.URL+"/"), nil)
	ctx := context.Background()
	assert.True(t, a.CanDelete())

	info, err := a.TestConnection(ctx)
	require.NoError(t, err)
	assert.Equal(t, "v-fake", info.Version)

	// an older channel with the same name must not be mistaken for the new one
	oldID := site.AddChannel(map[string]any{"type": 1, "name": "acme-oai"})

	rec := NewRecorder()
	recCtx := WithRecorder(ctx, rec)
	single, err := a.CreateChannel(recCtx, CreateRequest{Mode: ModeSingle, Channel: samplePayload("acme-oai", "sk-supplier-secret-0001")})
	require.NoError(t, err)
	require.Len(t, single.RemoteIDs, 1)
	assert.NotEqual(t, oldID, single.RemoteIDs[0])
	assert.Empty(t, single.Warning)

	batch, err := a.CreateChannel(ctx, CreateRequest{Mode: ModeBatch, Channel: samplePayload("acme-batch", "sk-b1-aaaaaaaa\n\nsk-b2-bbbbbbbb\nsk-b3-cccccccc")})
	require.NoError(t, err)
	assert.Len(t, batch.RemoteIDs, 3)
	assert.Equal(t, "sk-b2-bbbbbbbb", site.Channel(batch.RemoteIDs[1])["key"])

	multi, err := a.CreateChannel(ctx, CreateRequest{Mode: ModeMultiToSingle, MultiKeyMode: "polling", Channel: samplePayload("acme-multi", "sk-m1-aaaaaaaa\nsk-m2-bbbbbbbb")})
	require.NoError(t, err)
	require.Len(t, multi.RemoteIDs, 1)
	assert.Equal(t, "sk-m1-aaaaaaaa\nsk-m2-bbbbbbbb", site.Channel(multi.RemoteIDs[0])["key"])

	id := single.RemoteIDs[0]
	update := samplePayload("acme-oai-renamed", "")
	update.Models = "gpt-4o,gpt-4o-mini"
	update.Status = 2
	require.NoError(t, a.UpdateChannel(ctx, id, update))
	got, err := a.GetChannel(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "acme-oai-renamed", got.Name)
	assert.Equal(t, "gpt-4o,gpt-4o-mini", got.Models)
	assert.Equal(t, "sk-supplier-secret-0001", site.Channel(id)["key"], "empty key keeps the remote key")
	assert.True(t, got.Enabled(), "update must not change status")

	require.NoError(t, a.DisableChannel(ctx, id))
	got, err = a.GetChannel(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, RemoteStatusManuallyDisabled, got.Status)
	require.NoError(t, a.EnableChannel(ctx, id))

	page, err := a.ListChannels(ctx, ListOptions{Page: 1, PageSize: 2})
	require.NoError(t, err)
	assert.Equal(t, 6, page.Total)
	assert.Len(t, page.Items, 2)

	outcome, err := a.DeleteChannel(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, DeleteOutcomeDeleted, outcome)
	_, err = a.GetChannel(ctx, id)
	assert.Error(t, err)

	// recorded calls are redacted
	calls := rec.Calls()
	require.NotEmpty(t, calls)
	var createCall *CallRecord
	for i := range calls {
		summary := calls[i].RequestSummary() + calls[i].ResponseSummary()
		assert.NotContains(t, summary, fakesite.APIKey)
		assert.NotContains(t, summary, "sk-supplier-secret-0001")
		if calls[i].Method == http.MethodPost && calls[i].Path == "/api/channel/" {
			createCall = &calls[i]
		}
	}
	require.NotNil(t, createCall)
	assert.Contains(t, createCall.RequestHeaders["Authorization"], "Bearer sk-s****")
	assert.Equal(t, "7", createCall.RequestHeaders["New-Api-User"])
	assert.Contains(t, createCall.RequestBody, `"key":"sk-s****0001"`)
}

func TestPasswordAuthLoginAndRelogin(t *testing.T) {
	for _, style := range []string{"cookie", "token"} {
		t.Run(style, func(t *testing.T) {
			site, srv := fakesite.New(t, "newapi")
			site.LoginStyle = style
			store := NewMemorySessionStore()
			cfg := Config{SiteID: 9, Type: constant.SiteTypeNewAPI, BaseURL: srv.URL, AuthType: constant.SiteAuthPassword, Username: fakesite.Username, Password: fakesite.Password}
			ctx := context.Background()

			a, err := New(cfg, Options{Sessions: store})
			require.NoError(t, err)
			_, err = a.ListChannels(ctx, ListOptions{})
			require.NoError(t, err)
			assert.Equal(t, 1, site.Logins)

			// a second adapter for the same site reuses the cached session
			b, err := New(cfg, Options{Sessions: store})
			require.NoError(t, err)
			_, err = b.ListChannels(ctx, ListOptions{})
			require.NoError(t, err)
			assert.Equal(t, 1, site.Logins)

			// the remote session expires: 401 triggers exactly one re-login and the call succeeds
			site.InvalidateSessions()
			rec := NewRecorder()
			_, err = b.ListChannels(WithRecorder(ctx, rec), ListOptions{})
			require.NoError(t, err)
			assert.Equal(t, 2, site.Logins)

			calls := rec.Calls()
			require.Len(t, calls, 3) // 401, login, retry
			assert.Equal(t, http.StatusUnauthorized, calls[0].StatusCode)
			assert.Equal(t, "/api/user/login", calls[1].Path)
			for _, c := range calls {
				summary := c.RequestSummary() + c.ResponseSummary()
				assert.NotContains(t, summary, fakesite.Password)
				assert.NotContains(t, summary, "sess-1-abcdef")
				assert.NotContains(t, summary, "sess-2-abcdef")
			}
		})
	}
}

func TestPasswordAuthWrongPassword(t *testing.T) {
	_, srv := fakesite.New(t, "newapi")
	a, err := New(Config{SiteID: 1, Type: constant.SiteTypeNewAPI, BaseURL: srv.URL, AuthType: constant.SiteAuthPassword, Username: fakesite.Username, Password: "wrong-pass"},
		Options{Sessions: NewMemorySessionStore()})
	require.NoError(t, err)
	_, err = a.TestConnection(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "登录远程站点失败")
}

func TestRateLimitBackoff(t *testing.T) {
	site, srv := fakesite.New(t, "newapi")
	sleeper := &sleepLog{}
	a := newTestAdapter(t, apiKeyConfig(constant.SiteTypeNewAPI, srv.URL), sleeper)
	ctx := context.Background()

	site.RateLimitNext, site.RetryAfter = 2, "61"
	_, err := a.ListChannels(ctx, ListOptions{})
	require.NoError(t, err)
	assert.Equal(t, []time.Duration{61 * time.Second, 61 * time.Second}, sleeper.waits)

	sleeper.waits = nil
	site.RateLimitNext, site.RetryAfter = 10, ""
	_, err = a.ListChannels(ctx, ListOptions{})
	require.Error(t, err)
	assert.True(t, IsRemoteStatus(err, http.StatusTooManyRequests))
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}, sleeper.waits, "exponential backoff without Retry-After")
}

func TestMangoglowCreateWithSecurityGateway(t *testing.T) {
	site, srv := fakesite.New(t, "mangoglow")
	cfg := apiKeyConfig(constant.SiteTypeMangoglow, srv.URL)
	cfg.Extra = []byte(`{"security_gateway":{"timeline":"LONG","country":"US"}}`)
	a := newTestAdapter(t, cfg, nil)
	ctx := context.Background()
	assert.False(t, a.CanDelete())

	payload := samplePayload("acme-mg", "sk-mg-secret-0001")
	payload.Status = 2
	res, err := a.CreateChannel(ctx, CreateRequest{Channel: payload})
	require.NoError(t, err)
	require.Len(t, res.RemoteIDs, 1)

	creates := site.RequestsTo(http.MethodPost, "/api/channel/")
	require.Len(t, creates, 1)
	gateway, _ := creates[0].Body["security_gateway"].(map[string]any)
	assert.Equal(t, "LONG", gateway["timeline"])
	assert.Equal(t, "US", gateway["country"])
	assert.Equal(t, "random", gateway["mode"])
	assert.NotEmpty(t, creates[0].Body["request_id"])

	// the site ignores status on create, so the adapter disables afterwards
	got, err := a.GetChannel(ctx, res.RemoteIDs[0])
	require.NoError(t, err)
	assert.Equal(t, RemoteStatusManuallyDisabled, got.Status)
}

func TestMangoglowCreatePollsAsyncBatch(t *testing.T) {
	site, srv := fakesite.New(t, "mangoglow")
	site.AsyncCreate, site.PollsUntilDone = true, 2
	a := newTestAdapter(t, apiKeyConfig(constant.SiteTypeMangoglow, srv.URL), nil)

	res, err := a.CreateChannel(context.Background(), CreateRequest{Mode: ModeBatch, Channel: samplePayload("acme-mg", "sk-1-aaaaaaaa\nsk-2-bbbbbbbb")})
	require.NoError(t, err)
	assert.Len(t, res.RemoteIDs, 2)
	assert.Len(t, site.RequestsTo(http.MethodGet, "/api/channel/security_gateway/batch/sgb-101"), 3)
}

func TestMangoglowCreateErrorCarriesCode(t *testing.T) {
	_, srv := fakesite.New(t, "mangoglow")
	// a plain new-api adapter against mangoglow omits the security gateway
	a := newTestAdapter(t, apiKeyConfig(constant.SiteTypeNewAPI, srv.URL), nil)
	_, err := a.CreateChannel(context.Background(), CreateRequest{Channel: samplePayload("x", "sk-x-aaaaaaaa")})
	require.Error(t, err)
	var re *RemoteError
	require.ErrorAs(t, err, &re)
	assert.Equal(t, http.StatusConflict, re.StatusCode)
	assert.Equal(t, "SECURITY_GATEWAY_REQUIRED", re.Code)
}

func TestMangoglowUpdate(t *testing.T) {
	site, srv := fakesite.New(t, "mangoglow")
	a := newTestAdapter(t, apiKeyConfig(constant.SiteTypeMangoglow, srv.URL), nil)
	ctx := context.Background()
	res, err := a.CreateChannel(ctx, CreateRequest{Channel: samplePayload("acme-mg", "sk-old-aaaaaaaa")})
	require.NoError(t, err)
	id := res.RemoteIDs[0]

	update := samplePayload("acme-mg-2", "sk-new-bbbbbbbb")
	update.ParamOverride = ptr(`{"temperature":0}`)
	require.NoError(t, a.UpdateChannel(ctx, id, update))
	sensitive := site.RequestsTo(http.MethodPut, "/api/channel/"+strconv.Itoa(id)+"/sensitive-config")
	require.Len(t, sensitive, 1)
	assert.Equal(t, "sk-new-bbbbbbbb", sensitive[0].Body["key"])
	assert.Equal(t, `{"temperature":0}`, sensitive[0].Body["param_override"])
	assert.NotContains(t, sensitive[0].Body, "models")
	plain := site.RequestsTo(http.MethodPut, "/api/channel/")
	require.Len(t, plain, 1)
	assert.NotContains(t, plain[0].Body, "key")
	assert.NotContains(t, plain[0].Body, "status")
	assert.Equal(t, "acme-mg-2", site.Channel(id)["name"])

	// the ordinary PUT is known to be rejected by the real site; the error must be recognisable
	site.PlainPutReject = true
	err = a.UpdateChannel(ctx, id, samplePayload("acme-mg-3", ""))
	require.Error(t, err)
	assert.True(t, IsInvalidParams(err))
	assert.Len(t, site.RequestsTo(http.MethodPut, "/api/channel/"+strconv.Itoa(id)+"/sensitive-config"), 2)
	assert.NotContains(t, site.RequestsTo(http.MethodPut, "/api/channel/"+strconv.Itoa(id)+"/sensitive-config")[1].Body, "key", "empty key is not sent")
}

func TestMangoglowDeleteArchivesAndEnableRestores(t *testing.T) {
	site, srv := fakesite.New(t, "mangoglow")
	a := newTestAdapter(t, apiKeyConfig(constant.SiteTypeMangoglow, srv.URL), nil)
	ctx := context.Background()
	res, err := a.CreateChannel(ctx, CreateRequest{Channel: samplePayload("acme-mg", "sk-old-aaaaaaaa")})
	require.NoError(t, err)
	id := res.RemoteIDs[0]
	lifecyclePath := "/api/channel/" + strconv.Itoa(id) + "/lifecycle"

	outcome, err := a.DeleteChannel(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, DeleteOutcomeArchived, outcome)
	actions := lifecycleActions(site.RequestsTo(http.MethodPost, lifecyclePath))
	assert.Equal(t, []string{"disable", "archive"}, actions)
	got, err := a.GetChannel(ctx, id)
	require.NoError(t, err)
	assert.True(t, got.Archived())
	assert.Equal(t, "", site.ReadBack(site.Channel(id))["key"])

	// deleting again is a no-op that still reports archived
	outcome, err = a.DeleteChannel(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, DeleteOutcomeArchived, outcome)
	assert.Len(t, site.RequestsTo(http.MethodPost, lifecyclePath), 2)
	assert.Empty(t, site.RequestsTo(http.MethodDelete, "/api/channel/"+strconv.Itoa(id)), "mangoglow has no hard delete")

	require.NoError(t, a.EnableChannel(ctx, id))
	assert.Equal(t, []string{"disable", "archive", "restore", "enable"}, lifecycleActions(site.RequestsTo(http.MethodPost, lifecyclePath)))
	got, err = a.GetChannel(ctx, id)
	require.NoError(t, err)
	assert.True(t, got.Enabled())
}

func lifecycleActions(reqs []fakesite.Request) []string {
	out := make([]string, 0, len(reqs))
	for _, r := range reqs {
		out = append(out, r.Body["action"].(string))
	}
	return out
}

func TestRedisSessionStore(t *testing.T) {
	common.AppConfig.CryptoSecret = "test-secret"
	mr := testutil.StartRedis(t)
	store := DefaultSessionStore()
	require.IsType(t, RedisSessionStore{}, store)
	ctx := context.Background()

	missing, err := store.Get(ctx, 5)
	require.NoError(t, err)
	assert.Nil(t, missing)

	s := &Session{UserID: 7, AccessToken: "sess-token-abcdef", ExpiresAt: time.Now().Add(time.Hour).Unix()}
	require.NoError(t, store.Set(ctx, 5, s))
	raw, err := mr.Get(redisSessionKey(5))
	require.NoError(t, err)
	assert.NotContains(t, raw, "sess-token-abcdef", "sessions are encrypted in Redis")
	assert.Greater(t, mr.TTL(redisSessionKey(5)), 50*time.Minute)

	got, err := store.Get(ctx, 5)
	require.NoError(t, err)
	assert.Equal(t, s, got)
	require.NoError(t, store.Delete(ctx, 5))
	got, err = store.Get(ctx, 5)
	require.NoError(t, err)
	assert.Nil(t, got)
}
