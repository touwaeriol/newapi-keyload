package siteadapter

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/touwaeriol/newapi-keyload/constant"
)

func init() {
	Register(constant.SiteTypeNewAPI, func(cfg Config, client *Client) (Adapter, error) {
		return &NewAPIAdapter{client: client}, nil
	})
}

// NewAPIAdapter talks to the original QuantumNous/new-api admin API (/api/channel/*).
type NewAPIAdapter struct {
	client *Client
}

func (a *NewAPIAdapter) Type() string    { return constant.SiteTypeNewAPI }
func (a *NewAPIAdapter) CanDelete() bool { return true }

// TestConnection reads /api/status (version) and one page of channels (proves admin access).
func (a *NewAPIAdapter) TestConnection(ctx context.Context) (*ConnectionInfo, error) {
	return testConnection(ctx, a.client)
}

func testConnection(ctx context.Context, client *Client) (*ConnectionInfo, error) {
	start := time.Now()
	info := &ConnectionInfo{}
	if resp, err := client.do(ctx, http.MethodGet, "/api/status", nil, nil, callOptions{noAuth: true}); err == nil {
		var status struct {
			Version string `json:"version"`
		}
		if resp.decodeData(&status) == nil {
			info.Version = status.Version
		}
	}
	page, err := listChannels(ctx, client, ListOptions{Page: 1, PageSize: 1})
	if err != nil {
		return nil, err
	}
	info.RemoteChannelCount = page.Total
	info.LatencyMs = time.Since(start).Milliseconds()
	return info, nil
}

type addChannelBody struct {
	Mode         string         `json:"mode"`
	MultiKeyMode string         `json:"multi_key_mode,omitempty"`
	Channel      ChannelPayload `json:"channel"`
}

func normalizeMode(mode string) (string, error) {
	switch mode {
	case "", ModeSingle:
		return ModeSingle, nil
	case ModeBatch, ModeMultiToSingle:
		return mode, nil
	}
	return "", fmt.Errorf("不支持的添加模式：%s", mode)
}

// CreateChannel posts the channel. new-api does not return the new IDs, so they are found by
// listing channels of the same type newer than the highest ID seen before the create, matching
// the name.
func (a *NewAPIAdapter) CreateChannel(ctx context.Context, req CreateRequest) (*CreateResult, error) {
	mode, err := normalizeMode(req.Mode)
	if err != nil {
		return nil, err
	}
	req.Mode = mode
	before, err := listChannels(ctx, a.client, ListOptions{Page: 1, PageSize: 1, Type: req.Channel.Type})
	if err != nil {
		return nil, err
	}
	maxBefore := 0
	if len(before.Items) > 0 {
		maxBefore = before.Items[0].Id
	}

	body := addChannelBody{Mode: mode, Channel: req.Channel}
	if mode == ModeMultiToSingle {
		body.MultiKeyMode = req.MultiKeyMode
	}
	if _, err := a.client.do(ctx, http.MethodPost, "/api/channel/", nil, body, callOptions{}); err != nil {
		return nil, err
	}

	ids, err := a.findCreatedIDs(ctx, req.Channel, maxBefore)
	if err != nil {
		return nil, err
	}
	want := req.expectedChannelCount()
	if len(ids) == 0 {
		return nil, errors.New("远程渠道已创建，但无法确定远程渠道 ID")
	}
	result := &CreateResult{RemoteIDs: ids}
	if len(ids) != want {
		result.Warning = fmt.Sprintf("预期创建 %d 个远程渠道，按名称找到 %d 个", want, len(ids))
	}
	return result, nil
}

const createdLookupPageSize = 100

func (a *NewAPIAdapter) findCreatedIDs(ctx context.Context, ch ChannelPayload, maxBefore int) ([]int, error) {
	ids := make([]int, 0, 1)
	for page := 1; ; page++ {
		res, err := listChannels(ctx, a.client, ListOptions{Page: page, PageSize: createdLookupPageSize, Type: ch.Type})
		if err != nil {
			return nil, err
		}
		reachedOld := false
		for _, item := range res.Items {
			if item.Id <= maxBefore {
				reachedOld = true
				break
			}
			if item.Name == ch.Name {
				ids = append(ids, item.Id)
			}
		}
		if reachedOld || len(res.Items) < createdLookupPageSize {
			break
		}
	}
	sort.Ints(ids)
	return ids, nil
}

type updateChannelBody struct {
	Id int `json:"id"`
	ChannelPayload
}

// UpdateChannel sends PUT /api/channel/. new-api rejects "status" here, so it is never sent.
func (a *NewAPIAdapter) UpdateChannel(ctx context.Context, remoteID int, ch ChannelPayload) error {
	ch.Status = 0
	ch = ch.withClearedStrings()
	_, err := a.client.do(ctx, http.MethodPut, "/api/channel/", nil, updateChannelBody{Id: remoteID, ChannelPayload: ch}, callOptions{})
	return err
}

func (a *NewAPIAdapter) DeleteChannel(ctx context.Context, remoteID int) (DeleteOutcome, error) {
	if _, err := a.client.do(ctx, http.MethodDelete, "/api/channel/"+strconv.Itoa(remoteID), nil, nil, callOptions{}); err != nil {
		return "", err
	}
	return DeleteOutcomeDeleted, nil
}

func (a *NewAPIAdapter) setStatus(ctx context.Context, remoteID int, status int) error {
	_, err := a.client.do(ctx, http.MethodPost, "/api/channel/"+strconv.Itoa(remoteID)+"/status", nil,
		map[string]int{"status": status}, callOptions{})
	return err
}

func (a *NewAPIAdapter) EnableChannel(ctx context.Context, remoteID int) error {
	return a.setStatus(ctx, remoteID, RemoteStatusEnabled)
}

func (a *NewAPIAdapter) DisableChannel(ctx context.Context, remoteID int) error {
	return a.setStatus(ctx, remoteID, RemoteStatusManuallyDisabled)
}

func (a *NewAPIAdapter) GetChannel(ctx context.Context, remoteID int) (*RemoteChannel, error) {
	return getChannel(ctx, a.client, remoteID)
}

func (a *NewAPIAdapter) ListChannels(ctx context.Context, opts ListOptions) (*ChannelPage, error) {
	return listChannels(ctx, a.client, opts)
}

func getChannel(ctx context.Context, client *Client, remoteID int) (*RemoteChannel, error) {
	resp, err := client.do(ctx, http.MethodGet, "/api/channel/"+strconv.Itoa(remoteID), nil, nil, callOptions{})
	if err != nil {
		return nil, err
	}
	ch := &RemoteChannel{}
	if err := resp.decodeData(ch); err != nil {
		return nil, err
	}
	ch.Raw = resp.Envelope.Data
	return ch, nil
}

// listChannels pages GET /api/channel/ newest first (id_sort=true).
func listChannels(ctx context.Context, client *Client, opts ListOptions) (*ChannelPage, error) {
	if opts.Page < 1 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 100
	}
	q := url.Values{}
	q.Set("p", strconv.Itoa(opts.Page))
	q.Set("page_size", strconv.Itoa(opts.PageSize))
	q.Set("id_sort", "true")
	if opts.Type > 0 {
		q.Set("type", strconv.Itoa(opts.Type))
	}
	resp, err := client.do(ctx, http.MethodGet, "/api/channel/", q, nil, callOptions{})
	if err != nil {
		return nil, err
	}
	var data struct {
		Items []RemoteChannel `json:"items"`
		Total int             `json:"total"`
	}
	if err := resp.decodeData(&data); err != nil {
		return nil, err
	}
	return &ChannelPage{Items: data.Items, Total: data.Total}, nil
}

// Ping checks that a site is reachable (GET /api/status, no credentials) and returns its version.
func Ping(ctx context.Context, baseURL string) (*ConnectionInfo, error) {
	client, err := NewClient(Config{BaseURL: baseURL, AuthType: constant.SiteAuthAPIKey, APIKey: "-", UserID: 1}, Options{})
	if err != nil {
		return nil, err
	}
	start := time.Now()
	resp, err := client.do(ctx, http.MethodGet, "/api/status", nil, nil, callOptions{noAuth: true})
	if err != nil {
		return nil, err
	}
	info := &ConnectionInfo{LatencyMs: time.Since(start).Milliseconds()}
	var status struct {
		Version string `json:"version"`
	}
	if resp.decodeData(&status) == nil {
		info.Version = status.Version
	}
	return info, nil
}
