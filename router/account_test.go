package router

import (
	"bytes"
	"embed"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service"
	"github.com/touwaeriol/newapi-keyload/testutil"
)

var testDSN string

func TestMain(m *testing.M) {
	pg, err := testutil.StartPostgres()
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed to start embedded postgres:", err)
		os.Exit(1)
	}
	testDSN = pg.DSN
	code := m.Run()
	_ = pg.Stop()
	os.Exit(code)
}

type apiResponse struct {
	Success bool           `json:"success"`
	Message string         `json:"message"`
	Code    string         `json:"code"`
	Data    map[string]any `json:"data"`
}

type testClient struct {
	t      *testing.T
	engine *gin.Engine
}

func (tc testClient) do(method string, path string, token string, body any, cookies ...*http.Cookie) (*httptest.ResponseRecorder, apiResponse) {
	tc.t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := common.Marshal(body)
		require.NoError(tc.t, err)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	tc.engine.ServeHTTP(w, req)
	var resp apiResponse
	_ = common.Unmarshal(w.Body.Bytes(), &resp)
	return w, resp
}

// login returns the access token and the refresh cookie.
func (tc testClient) login(username string, password string) (string, *http.Cookie) {
	tc.t.Helper()
	w, resp := tc.do(http.MethodPost, "/api/user/login", "", map[string]string{"username": username, "password": password})
	require.Equal(tc.t, http.StatusOK, w.Code)
	require.True(tc.t, resp.Success, resp.Message)
	var refresh *http.Cookie
	hint := false
	for _, cookie := range w.Result().Cookies() {
		switch cookie.Name {
		case service.RefreshCookieName:
			refresh = cookie
			assert.True(tc.t, cookie.HttpOnly, "refresh cookie must be HttpOnly")
		case service.SessionHintCookieName:
			hint = true
		}
	}
	require.NotNil(tc.t, refresh)
	assert.True(tc.t, hint, "session hint cookie lets the frontend skip a doomed refresh")
	return resp.Data["access_token"].(string), refresh
}

func setupAccountTest(t *testing.T) testClient {
	t.Helper()
	common.AppConfig.SessionSecret = "test-session-secret"
	common.AppConfig.CryptoSecret = "test-crypto-secret"
	require.NoError(t, model.InitDB(testDSN))
	t.Cleanup(func() { _ = model.CloseDB() })
	for _, table := range []string{"user_sessions", "users", "options", "channels"} {
		require.NoError(t, model.DB.Exec("TRUNCATE TABLE "+table+" RESTART IDENTITY CASCADE").Error)
	}
	require.NoError(t, service.InitOptionMap())
	testutil.StartRedis(t)

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetRouter(engine, WebAssets{BuildFS: embed.FS{}})
	return testClient{t: t, engine: engine}
}

func TestInitialAdminIsIdempotent(t *testing.T) {
	setupAccountTest(t)

	require.NoError(t, service.EnsureInitialAdmin("", ""), "missing variables only log a hint")
	assert.Error(t, service.EnsureInitialAdmin("root", "short"), "weak initial password is refused")

	require.NoError(t, service.EnsureInitialAdmin("root", "root-password-1"))
	require.NoError(t, service.EnsureInitialAdmin("root", "root-password-1"))
	require.NoError(t, service.EnsureInitialAdmin("other", "other-password-1"), "ignored once an admin exists")

	var users []model.User
	require.NoError(t, model.DB.Find(&users).Error)
	require.Len(t, users, 1)
	assert.Equal(t, "root", users[0].Username)
	assert.Equal(t, constant.RoleAdmin, users[0].Role)
	assert.NotEqual(t, "root-password-1", users[0].Password, "password is stored as a bcrypt hash")
	assert.True(t, common.ValidatePasswordAndHash("root-password-1", users[0].Password))
}

func TestLoginRefreshLogout(t *testing.T) {
	tc := setupAccountTest(t)
	require.NoError(t, service.EnsureInitialAdmin("root", "root-password-1"))

	_, resp := tc.do(http.MethodPost, "/api/user/login", "", map[string]string{"username": "root", "password": "wrong-password"})
	assert.False(t, resp.Success)

	w, _ := tc.do(http.MethodGet, "/api/user/self", "", nil)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "no token")
	w, _ = tc.do(http.MethodGet, "/api/user/self", "not-a-token", nil)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "garbage token")

	token, refresh := tc.login("root", "root-password-1")
	w, resp = tc.do(http.MethodGet, "/api/user/self", token, nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "root", resp.Data["username"])
	assert.NotContains(t, resp.Data, "password")

	w, resp = tc.do(http.MethodPost, "/api/user/auth/refresh", "", nil, refresh)
	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, resp.Success)
	refreshed := resp.Data["access_token"].(string)
	assert.Equal(t, "root", resp.Data["user"].(map[string]any)["username"])
	w, _ = tc.do(http.MethodGet, "/api/user/self", refreshed, nil)
	assert.Equal(t, http.StatusOK, w.Code)

	w, resp = tc.do(http.MethodPost, "/api/user/auth/logout", refreshed, nil, refresh)
	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, resp.Success)
	w, _ = tc.do(http.MethodGet, "/api/user/self", token, nil)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "access tokens of a logged-out session stop working")
	w, _ = tc.do(http.MethodPost, "/api/user/auth/refresh", "", nil, refresh)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "refresh cookie of a logged-out session is dead")
}

func TestSupplierCannotUseAdminApis(t *testing.T) {
	tc := setupAccountTest(t)
	require.NoError(t, service.EnsureInitialAdmin("root", "root-password-1"))
	adminToken, _ := tc.login("root", "root-password-1")

	_, resp := tc.do(http.MethodPost, "/api/user/", adminToken, map[string]any{"username": "acme", "password": "acme-password-1", "role": constant.RoleSupplier})
	require.True(t, resp.Success, resp.Message)
	supplierToken, _ := tc.login("acme", "acme-password-1")

	w, resp := tc.do(http.MethodGet, "/api/user/self", supplierToken, nil)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, float64(constant.RoleSupplier), resp.Data["role"])

	for _, tcase := range []struct{ method, path string }{
		{http.MethodGet, "/api/user/"},
		{http.MethodGet, "/api/user/search?keyword=root"},
		{http.MethodPost, "/api/user/manage"},
		{http.MethodDelete, "/api/user/1/"},
		{http.MethodGet, "/api/option/"},
		{http.MethodPut, "/api/option/"},
	} {
		w, _ = tc.do(tcase.method, tcase.path, supplierToken, map[string]any{})
		assert.Equal(t, http.StatusForbidden, w.Code, tcase.method+" "+tcase.path)
	}

	w, resp = tc.do(http.MethodGet, "/api/user/search?keyword=acm", adminToken, nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, float64(1), resp.Data["total"])

	// No user payload may carry the bcrypt hash.
	for _, path := range []string{"/api/user/", "/api/user/search?keyword=acm", "/api/user/2", "/api/user/self"} {
		w, _ = tc.do(http.MethodGet, path, adminToken, nil)
		require.Equal(t, http.StatusOK, w.Code, path)
		assert.NotContains(t, w.Body.String(), `"password":`, path)
		assert.NotContains(t, w.Body.String(), "$2a$", path)
	}
	w, _ = tc.do(http.MethodPost, "/api/user/login", "", map[string]string{"username": "acme", "password": "acme-password-1"})
	assert.NotContains(t, w.Body.String(), `"password":`, "login bundle")
	w, _ = tc.do(http.MethodPut, "/api/user/", adminToken, map[string]any{"id": 2, "remark": "x", "password": "acme-password-2"})
	assert.NotContains(t, w.Body.String(), `"password":`, "update response")
	_, resp = tc.do(http.MethodPut, "/api/user/", adminToken, map[string]any{"id": 2, "password": "acme-password-1"})
	require.True(t, resp.Success, resp.Message)
	supplierToken, _ = tc.login("acme", "acme-password-1")

	// Disabling a user ends its sessions immediately.
	_, resp = tc.do(http.MethodPost, "/api/user/manage", adminToken, map[string]any{"id": 2, "action": "disable"})
	require.True(t, resp.Success, resp.Message)
	w, _ = tc.do(http.MethodGet, "/api/user/self", supplierToken, nil)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	_, resp = tc.do(http.MethodPost, "/api/user/login", "", map[string]string{"username": "acme", "password": "acme-password-1"})
	assert.False(t, resp.Success, "disabled users cannot sign in")
}

func TestLastAdminAndOwnedChannelsAreProtected(t *testing.T) {
	tc := setupAccountTest(t)
	require.NoError(t, service.EnsureInitialAdmin("root", "root-password-1"))
	adminToken, _ := tc.login("root", "root-password-1")

	for _, action := range []string{"demote", "disable", "delete"} {
		_, resp := tc.do(http.MethodPost, "/api/user/manage", adminToken, map[string]any{"id": 1, "action": action})
		assert.False(t, resp.Success, "the only admin cannot "+action+" itself")
	}
	_, resp := tc.do(http.MethodPut, "/api/user/", adminToken, map[string]any{"id": 1, "role": constant.RoleSupplier})
	assert.False(t, resp.Success)

	// The model-level guard also holds when the caller is not the target (e.g. concurrent demotions).
	assert.ErrorIs(t, model.UpdateUserGuarded(1, false, map[string]any{"role": constant.RoleSupplier}), model.ErrLastAdmin)
	assert.ErrorIs(t, model.DeleteUserGuarded(1), model.ErrLastAdmin)

	_, resp = tc.do(http.MethodPost, "/api/user/", adminToken, map[string]any{"username": "second", "password": "second-password-1", "role": constant.RoleAdmin})
	require.True(t, resp.Success, resp.Message)
	require.NoError(t, model.UpdateUserGuarded(2, false, map[string]any{"role": constant.RoleSupplier}), "fine while another admin remains")

	require.NoError(t, model.DB.Create(&model.Channel{Type: 1, Key: "sk-test", Name: "c1", OwnerId: 2}).Error)
	w, resp := tc.do(http.MethodDelete, "/api/user/2/", adminToken, nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.False(t, resp.Success)
	assert.Contains(t, resp.Message, "1 个渠道")

	require.NoError(t, model.DB.Where("owner_id = ?", 2).Delete(&model.Channel{}).Error)
	_, resp = tc.do(http.MethodDelete, "/api/user/2/", adminToken, nil)
	assert.True(t, resp.Success, resp.Message)
	_, resp = tc.do(http.MethodPost, "/api/user/", adminToken, map[string]any{"username": "second", "password": "second-password-1"})
	assert.True(t, resp.Success, "a deleted username can be used again")
}

func TestPasswordChangeRotatesSessions(t *testing.T) {
	tc := setupAccountTest(t)
	require.NoError(t, service.EnsureInitialAdmin("root", "root-password-1"))
	token, _ := tc.login("root", "root-password-1")
	otherToken, otherRefresh := tc.login("root", "root-password-1")

	_, resp := tc.do(http.MethodPut, "/api/user/self", token, map[string]string{"original_password": "wrong-password", "password": "new-password-1"})
	assert.False(t, resp.Success)

	_, resp = tc.do(http.MethodPut, "/api/user/self", token, map[string]string{"original_password": "root-password-1", "password": "new-password-1"})
	require.True(t, resp.Success, resp.Message)
	rotated := resp.Data["access_token"].(string)
	assert.Equal(t, true, resp.Data["session"].(map[string]any)["current"])

	w, _ := tc.do(http.MethodGet, "/api/user/self", rotated, nil)
	assert.Equal(t, http.StatusOK, w.Code, "current session continues with the rotated token")
	w, _ = tc.do(http.MethodGet, "/api/user/self", token, nil)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "tokens issued before the change stop working")
	w, _ = tc.do(http.MethodGet, "/api/user/self", otherToken, nil)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	w, _ = tc.do(http.MethodPost, "/api/user/auth/refresh", "", nil, otherRefresh)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "other sessions are signed out")

	_, resp = tc.do(http.MethodPost, "/api/user/login", "", map[string]string{"username": "root", "password": "root-password-1"})
	assert.False(t, resp.Success)
	tc.login("root", "new-password-1")
}

func TestLoginFailureLimitAndOptions(t *testing.T) {
	tc := setupAccountTest(t)
	require.NoError(t, service.EnsureInitialAdmin("root", "root-password-1"))
	adminToken, _ := tc.login("root", "root-password-1")

	_, resp := tc.do(http.MethodPut, "/api/option/", adminToken, map[string]any{"key": service.OptionLoginFailLimitCount, "value": 3})
	require.True(t, resp.Success, resp.Message)
	_, resp = tc.do(http.MethodPut, "/api/option/", adminToken, map[string]any{"key": service.OptionPasswordLoginEnabled, "value": false})
	assert.False(t, resp.Success, "password login is the only way in")
	_, resp = tc.do(http.MethodPut, "/api/option/", adminToken, map[string]any{"key": "GitHubOAuthEnabled", "value": true})
	assert.False(t, resp.Success, "keys outside the kept settings are rejected")
	_, resp = tc.do(http.MethodPut, "/api/option/", adminToken, map[string]any{"key": service.OptionSystemName, "value": "My Dispatch"})
	require.True(t, resp.Success, resp.Message)

	w, _ := tc.do(http.MethodGet, "/api/option/", adminToken, nil)
	var options struct {
		Data []map[string]string `json:"data"`
	}
	require.NoError(t, common.Unmarshal(w.Body.Bytes(), &options))
	values := map[string]string{}
	for _, option := range options.Data {
		values[option["key"]] = option["value"]
	}
	assert.Equal(t, "3", values[service.OptionLoginFailLimitCount])
	assert.Equal(t, "true", values[service.OptionPasswordLoginEnabled])
	_, resp = tc.do(http.MethodGet, "/api/status", "", nil)
	assert.Equal(t, "My Dispatch", resp.Data["system_name"])
	assert.Equal(t, false, resp.Data["register_enabled"])

	for range 3 {
		_, resp = tc.do(http.MethodPost, "/api/user/login", "", map[string]string{"username": "root", "password": "wrong-password"})
		assert.False(t, resp.Success)
	}
	_, resp = tc.do(http.MethodPost, "/api/user/login", "", map[string]string{"username": "root", "password": "root-password-1"})
	assert.False(t, resp.Success, "locked after 3 failures even with the right password")
	assert.Equal(t, service.ErrLoginLocked.Error(), resp.Message)

	_, resp = tc.do(http.MethodPost, "/api/user/register", "", map[string]string{"username": "x", "password": "x-password-1"})
	assert.False(t, resp.Success, "there is no sign-up endpoint")
}
