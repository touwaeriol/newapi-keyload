package controller

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/model"
)

// Small endpoints the reused new-api frontend calls on every page. KeyDispatch has no setup
// wizard, no 2FA and no model prefill groups; these keep the pages from failing.

// GetSetup handles GET /api/setup: the platform is always set up (the first admin comes from
// INITIAL_ADMIN_USERNAME / INITIAL_ADMIN_PASSWORD).
func GetSetup(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"status": true, "root_init": true, "database_type": "postgres"})
}

// Get2FAStatus handles GET /api/user/2fa/status: two-factor login is not supported.
func Get2FAStatus(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"enabled": false, "locked": false, "backup_codes_remaining": 0})
}

// GetPrefillGroups handles GET /api/prefill_group: no prefill groups.
func GetPrefillGroups(c *gin.Context) {
	common.ApiSuccess(c, []any{})
}

// GetGroups handles GET /api/group/: channel groups in use (channels and templates) plus "default".
func GetGroups(c *gin.Context) {
	groups := []string{"default"}
	seen := map[string]struct{}{"default": {}}
	var channelGroups []string
	if err := model.DB.Model(&model.Channel{}).Distinct().Pluck(`"group"`, &channelGroups).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	for _, raw := range channelGroups {
		for _, g := range strings.Split(raw, ",") {
			g = strings.TrimSpace(g)
			if _, ok := seen[g]; !ok && g != "" {
				seen[g] = struct{}{}
				groups = append(groups, g)
			}
		}
	}
	common.ApiSuccess(c, groups)
}

// GetPasskeyStatus handles GET /api/user/passkey: passkeys are not supported.
func GetPasskeyStatus(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"enabled": false})
}

// GetChannelOps handles GET /api/channel/ops: KeyDispatch does not relay requests, so no retries.
func GetChannelOps(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"retry_times": 0})
}

// GetChannelModels handles GET /api/channel/models: model names used by channels and templates,
// offered as suggestions in the channel drawer.
func GetChannelModels(c *gin.Context) {
	var lists []string
	if err := model.DB.Model(&model.Channel{}).Distinct().Pluck("models", &lists).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	var templates []model.Template
	if err := model.DB.Select("attributes").Find(&templates).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	for _, t := range templates {
		var attrs struct {
			Models string `json:"models"`
		}
		if common.UnmarshalJsonStr(t.Attributes, &attrs) == nil {
			lists = append(lists, attrs.Models)
		}
	}
	seen := map[string]struct{}{}
	out := make([]gin.H, 0)
	for _, list := range lists {
		for _, m := range strings.Split(list, ",") {
			m = strings.TrimSpace(m)
			if _, ok := seen[m]; ok || m == "" {
				continue
			}
			seen[m] = struct{}{}
			out = append(out, gin.H{"id": m, "object": "model"})
		}
	}
	common.ApiSuccess(c, out)
}
