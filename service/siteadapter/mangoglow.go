package siteadapter

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
)

func init() {
	Register(constant.SiteTypeMangoglow, func(cfg Config, client *Client) (Adapter, error) {
		gateway, err := mangoglowGateway(cfg)
		if err != nil {
			return nil, err
		}
		return &MangoglowAdapter{client: client, gateway: gateway}, nil
	})
}

// DefaultMangoglowSecurityGateway is sent with every create unless the site config overrides
// individual keys (model.Site.Config: {"security_gateway": {...}}).
func DefaultMangoglowSecurityGateway() map[string]any {
	return map[string]any{
		"mode":           "random",
		"request_type":   "distill",
		"request_region": "intl",
		"proxy_address":  "",
		"static":         false,
		"timeline":       "SHORT",
	}
}

// MangoglowConfig is the mangoglow part of model.Site.Config.
type MangoglowConfig struct {
	SecurityGateway map[string]any `json:"security_gateway"`
}

func mangoglowGateway(cfg Config) (map[string]any, error) {
	gateway := DefaultMangoglowSecurityGateway()
	if len(cfg.Extra) == 0 {
		return gateway, nil
	}
	var extra MangoglowConfig
	if err := common.Unmarshal(cfg.Extra, &extra); err != nil {
		return nil, fmt.Errorf("站点扩展配置不是有效的 JSON：%w", err)
	}
	for k, v := range extra.SecurityGateway {
		gateway[k] = v
	}
	return gateway, nil
}

// MangoglowAdapter talks to mangoglow, a customised new-api:
//   - create requires security_gateway + request_id and is asynchronous (202 + batch_id);
//   - the status sent on create is ignored (new channels are enabled);
//   - sensitive fields are written with PUT /api/channel/:id/sensitive-config;
//   - status changes go through POST /api/channel/:id/lifecycle {action};
//   - there is no hard delete: deleting means disable + archive (status 4);
//   - keys read back as "" and many fields come back as null.
type MangoglowAdapter struct {
	client  *Client
	gateway map[string]any
}

func (a *MangoglowAdapter) Type() string    { return constant.SiteTypeMangoglow }
func (a *MangoglowAdapter) CanDelete() bool { return false }

func (a *MangoglowAdapter) TestConnection(ctx context.Context) (*ConnectionInfo, error) {
	return testConnection(ctx, a.client)
}

type mangoglowCreateBody struct {
	Mode            string         `json:"mode"`
	MultiKeyMode    string         `json:"multi_key_mode,omitempty"`
	Channel         ChannelPayload `json:"channel"`
	SecurityGateway map[string]any `json:"security_gateway"`
	RequestId       string         `json:"request_id"`
}

type mangoglowBatchItem struct {
	Index     int    `json:"index"`
	ChannelId int    `json:"channel_id"`
	Accepted  bool   `json:"accepted"`
	Rejected  bool   `json:"rejected"`
	Existing  bool   `json:"existing"`
	Status    string `json:"status"`
	Reason    string `json:"reason"`
	Message   string `json:"message"`
}

type mangoglowCreateData struct {
	BatchId string               `json:"batch_id"`
	Ids     []int                `json:"ids"`
	Items   []mangoglowBatchItem `json:"items"`
	Settled bool                 `json:"settled"`
}

type mangoglowBatchStatus struct {
	Items         []mangoglowBatchItem `json:"items"`
	TerminalCount int                  `json:"terminal_count"`
	Total         int                  `json:"total"`
}

func newRequestID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func rejectedError(items []mangoglowBatchItem) error {
	for _, it := range items {
		if it.Rejected {
			reason := it.Reason
			if reason == "" {
				reason = it.Message
			}
			if reason == "" {
				reason = "安全网关拒绝了该渠道"
			}
			return fmt.Errorf("远程站点拒绝创建渠道（第 %d 个）：%s", it.Index+1, reason)
		}
	}
	return nil
}

func acceptedIDs(items []mangoglowBatchItem) []int {
	ids := make([]int, 0, len(items))
	for _, it := range items {
		if it.ChannelId > 0 && !it.Rejected {
			ids = append(ids, it.ChannelId)
		}
	}
	return ids
}

// CreateChannel creates through the security gateway and resolves the channel IDs, polling the
// batch when the 202 response does not carry them yet. A requested disabled status is applied
// afterwards with lifecycle disable, because the site ignores it on create.
func (a *MangoglowAdapter) CreateChannel(ctx context.Context, req CreateRequest) (*CreateResult, error) {
	mode, err := normalizeMode(req.Mode)
	if err != nil {
		return nil, err
	}
	body := mangoglowCreateBody{
		Mode:            mode,
		Channel:         req.Channel,
		SecurityGateway: a.gateway,
		RequestId:       newRequestID(), // stays the same across 429 retries (idempotent create)
	}
	if mode == ModeMultiToSingle {
		body.MultiKeyMode = req.MultiKeyMode
	}
	resp, err := a.client.do(ctx, http.MethodPost, "/api/channel/", nil, body, callOptions{})
	if err != nil {
		return nil, err
	}
	var data mangoglowCreateData
	if err := resp.decodeData(&data); err != nil {
		return nil, err
	}
	if err := rejectedError(data.Items); err != nil {
		return nil, err
	}
	ids := data.Ids
	if len(ids) == 0 {
		ids = acceptedIDs(data.Items)
	}
	if len(ids) == 0 {
		if data.BatchId == "" {
			return nil, errors.New("远程站点没有返回渠道 ID 或批次 ID")
		}
		ids, err = a.waitBatch(ctx, data.BatchId)
		if err != nil {
			return nil, err
		}
	}
	result := &CreateResult{RemoteIDs: ids}
	if want := req.expectedChannelCount(); len(ids) != want {
		result.Warning = fmt.Sprintf("预期创建 %d 个远程渠道，站点返回 %d 个", want, len(ids))
	}
	if req.Channel.Status == RemoteStatusManuallyDisabled {
		for _, id := range ids {
			if err := a.lifecycle(ctx, id, "disable"); err != nil {
				return result, fmt.Errorf("远程渠道已创建，但禁用失败：%w", err)
			}
		}
	}
	return result, nil
}

func (a *MangoglowAdapter) waitBatch(ctx context.Context, batchID string) ([]int, error) {
	deadline := time.Now().Add(a.client.pollTimeout)
	for {
		resp, err := a.client.do(ctx, http.MethodGet, "/api/channel/security_gateway/batch/"+batchID, nil, nil, callOptions{})
		if err != nil {
			return nil, err
		}
		var status mangoglowBatchStatus
		if err := resp.decodeData(&status); err != nil {
			return nil, err
		}
		if err := rejectedError(status.Items); err != nil {
			return nil, err
		}
		if status.Total > 0 && status.TerminalCount >= status.Total {
			ids := acceptedIDs(status.Items)
			if len(ids) == 0 {
				return nil, fmt.Errorf("安全网关批次 %s 已结束，但没有可用的渠道 ID", batchID)
			}
			return ids, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("等待安全网关批次 %s 超时", batchID)
		}
		if err := a.client.sleep(ctx, a.client.pollInterval); err != nil {
			return nil, err
		}
	}
}

// mangoglowPlainUpdate holds the fields edited through the ordinary PUT /api/channel/.
type mangoglowPlainUpdate struct {
	Id                int     `json:"id"`
	Name              string  `json:"name"`
	BaseURL           *string `json:"base_url"`
	Models            string  `json:"models"`
	Group             string  `json:"group"`
	ModelMapping      *string `json:"model_mapping"`
	Priority          *int64  `json:"priority"`
	Weight            *uint   `json:"weight"`
	Tag               *string `json:"tag"`
	TestModel         *string `json:"test_model"`
	AutoBan           *int    `json:"auto_ban"`
	StatusCodeMapping *string `json:"status_code_mapping"`
	Remark            *string `json:"remark"`
}

// sensitiveConfig builds the PUT /:id/sensitive-config body: only fields that are set, and the
// key only when a new one is given.
func sensitiveConfig(ch ChannelPayload) map[string]any {
	body := map[string]any{"type": ch.Type}
	if ch.Key != "" {
		body["key"] = ch.Key
	}
	optional := map[string]*string{
		"openai_organization": ch.OpenAIOrganization,
		"param_override":      ch.ParamOverride,
		"header_override":     ch.HeaderOverride,
		"setting":             ch.Setting,
		"settings":            ch.Settings,
		"other":               ch.Other,
	}
	for k, v := range optional {
		if v != nil {
			body[k] = *v
		}
	}
	return body
}

// UpdateChannel writes sensitive fields via sensitive-config, then the rest via PUT /api/channel/.
func (a *MangoglowAdapter) UpdateChannel(ctx context.Context, remoteID int, ch ChannelPayload) error {
	path := "/api/channel/" + strconv.Itoa(remoteID) + "/sensitive-config"
	if _, err := a.client.do(ctx, http.MethodPut, path, nil, sensitiveConfig(ch), callOptions{}); err != nil {
		return err
	}
	ch = ch.withClearedStrings()
	plain := mangoglowPlainUpdate{
		Id: remoteID, Name: ch.Name, BaseURL: ch.BaseURL, Models: ch.Models, Group: ch.Group,
		ModelMapping: ch.ModelMapping, Priority: ch.Priority, Weight: ch.Weight, Tag: ch.Tag,
		TestModel: ch.TestModel, AutoBan: ch.AutoBan, StatusCodeMapping: ch.StatusCodeMapping, Remark: ch.Remark,
	}
	_, err := a.client.do(ctx, http.MethodPut, "/api/channel/", nil, plain, callOptions{})
	return err
}

func (a *MangoglowAdapter) lifecycle(ctx context.Context, remoteID int, action string) error {
	_, err := a.client.do(ctx, http.MethodPost, "/api/channel/"+strconv.Itoa(remoteID)+"/lifecycle", nil,
		map[string]string{"action": action}, callOptions{})
	return err
}

// DeleteChannel disables and archives the remote channel (the site has no hard delete).
func (a *MangoglowAdapter) DeleteChannel(ctx context.Context, remoteID int) (DeleteOutcome, error) {
	ch, err := a.GetChannel(ctx, remoteID)
	if err != nil {
		return "", err
	}
	if ch.Archived() {
		return DeleteOutcomeArchived, nil
	}
	if ch.Enabled() {
		if err := a.lifecycle(ctx, remoteID, "disable"); err != nil {
			return "", err
		}
	}
	if err := a.lifecycle(ctx, remoteID, "archive"); err != nil {
		return "", err
	}
	return DeleteOutcomeArchived, nil
}

// EnableChannel restores an archived channel first, then enables it.
func (a *MangoglowAdapter) EnableChannel(ctx context.Context, remoteID int) error {
	ch, err := a.GetChannel(ctx, remoteID)
	if err != nil {
		return err
	}
	if ch.Enabled() {
		return nil
	}
	if ch.Archived() {
		if err := a.lifecycle(ctx, remoteID, "restore"); err != nil {
			return err
		}
		if ch, err = a.GetChannel(ctx, remoteID); err != nil {
			return err
		}
		if ch.Enabled() {
			return nil
		}
	}
	return a.lifecycle(ctx, remoteID, "enable")
}

func (a *MangoglowAdapter) DisableChannel(ctx context.Context, remoteID int) error {
	ch, err := a.GetChannel(ctx, remoteID)
	if err != nil {
		return err
	}
	if !ch.Enabled() {
		return nil
	}
	return a.lifecycle(ctx, remoteID, "disable")
}

func (a *MangoglowAdapter) GetChannel(ctx context.Context, remoteID int) (*RemoteChannel, error) {
	return getChannel(ctx, a.client, remoteID)
}

func (a *MangoglowAdapter) ListChannels(ctx context.Context, opts ListOptions) (*ChannelPage, error) {
	return listChannels(ctx, a.client, opts)
}

// IsInvalidParams reports the generic "Invalid parameters" rejection (seen on mangoglow's plain PUT).
func IsInvalidParams(err error) bool {
	var re *RemoteError
	return errors.As(err, &re) && strings.Contains(strings.ToLower(re.Message), "invalid parameters")
}
