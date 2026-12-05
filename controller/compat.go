package controller

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/middleware"
	"github.com/touwaeriol/newapi-keyload/model"
)

// Small endpoints the reused new-api frontend calls on every page. KeyDispatch has no setup
// wizard, no 2FA and no model prefill groups; these keep the pages from failing.

// Get2FAStatus handles GET /api/user/2fa/status: two-factor login is not supported.
func Get2FAStatus(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"enabled": false, "locked": false, "backup_codes_remaining": 0})
}

// GetPrefillGroups handles GET /api/prefill_group: no prefill groups.
func GetPrefillGroups(c *gin.Context) {
	common.ApiSuccess(c, []any{})
}

// GetGroups handles GET /api/group/: "default" plus the groups used by the caller's channels;
// admins also get the groups of site templates (suppliers never see other suppliers' groups).
func GetGroups(c *gin.Context) {
	lists, err := ownedChannelValues(c, `"group"`, "group")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, splitDistinct(append([]string{"default"}, lists...)))
}

// GetPasskeyStatus handles GET /api/user/passkey: passkeys are not supported.
func GetPasskeyStatus(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"enabled": false})
}

// GetChannelOps handles GET /api/channel/ops: KeyDispatch does not relay requests, so no retries.
func GetChannelOps(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"retry_times": 0})
}

// GetChannelModels handles GET /api/channel/models: model names used by the caller's channels
// (admins: every channel and site template), offered as suggestions in the channel drawer.
func GetChannelModels(c *gin.Context) {
	lists, err := ownedChannelValues(c, "models", "models")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	names := splitDistinct(lists)
	out := make([]gin.H, 0, len(names))
	for _, m := range names {
		if strings.Contains(m, "*") {
			continue // a wildcard in a template's accepted list is not a model name
		}
		out = append(out, gin.H{"id": m, "object": "model"})
	}
	common.ApiSuccess(c, out)
}

// ownedChannelValues returns a comma-separated channel column of the channels the caller may see,
// plus (admins only) the same attribute of every site template.
func ownedChannelValues(c *gin.Context, column string, templateKey string) ([]string, error) {
	isAdmin := middleware.IsAdmin(c)
	var lists []string
	if err := model.DB.Model(&model.Channel{}).Scopes(model.ScopeOwnedBy(middleware.GetUserId(c), isAdmin)).
		Distinct().Pluck(column, &lists).Error; err != nil {
		return nil, err
	}
	if !isAdmin {
		return lists, nil
	}
	var templates []model.Template
	if err := model.DB.Select("attributes").Find(&templates).Error; err != nil {
		return nil, err
	}
	for _, t := range templates {
		var attrs map[string]any
		if common.UnmarshalJsonStr(t.Attributes, &attrs) != nil {
			continue
		}
		if v, ok := attrs[templateKey].(string); ok {
			lists = append(lists, v)
		}
	}
	return lists, nil
}

// splitDistinct splits comma-separated lists into trimmed, non-empty, first-seen-order values.
func splitDistinct(lists []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0)
	for _, list := range lists {
		for _, v := range strings.Split(list, ",") {
			v = strings.TrimSpace(v)
			if _, ok := seen[v]; ok || v == "" {
				continue
			}
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	return out
}
