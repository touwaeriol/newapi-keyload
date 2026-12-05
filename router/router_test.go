package router

import (
	"embed"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/touwaeriol/newapi-keyload/common"
)

func TestRouterServesApiAndSpa(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetRouter(engine, WebAssets{BuildFS: embed.FS{}})

	cases := []struct {
		path        string
		status      int
		contentType string
	}{
		{"/api/status", http.StatusOK, "application/json"},
		{"/api/setup", http.StatusOK, "application/json"}, // frontend boot check; setup is done via env vars
		{"/api/unknown", http.StatusNotFound, "application/json"},
		{"/channels", http.StatusOK, "text/html"}, // SPA route falls back to index.html
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		assert.Equal(t, tc.status, w.Code, tc.path)
		assert.Contains(t, w.Header().Get("Content-Type"), tc.contentType, tc.path)
	}

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	var body struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(w.Body.Bytes(), &body))
	assert.True(t, body.Success)
	assert.Equal(t, false, body.Data["register_enabled"], "self sign-up is closed")
}
