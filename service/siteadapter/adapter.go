// Package siteadapter talks to remote sites (new-api compatible deployments) on behalf of the
// push engine. Each site type implements Adapter and registers a Factory in init(); adding a
// new site type only needs a new implementation file.
//
// Every remote HTTP call can be captured with a Recorder (see WithRecorder) so callers can write
// push logs; recorded requests and responses are already redacted (keys, passwords, cookies,
// tokens masked).
package siteadapter

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
)

// Adapter is the per-site-type remote API.
type Adapter interface {
	// Type returns the site type this adapter serves (constant.SiteType*).
	Type() string
	// CanDelete reports whether remote channels can be hard deleted; otherwise DeleteChannel archives.
	CanDelete() bool

	TestConnection(ctx context.Context) (*ConnectionInfo, error)
	// CreateChannel creates one channel (single, multi_to_single) or one per key (batch) and
	// returns the remote channel IDs.
	CreateChannel(ctx context.Context, req CreateRequest) (*CreateResult, error)
	// UpdateChannel updates the remote channel's fields. Status is not touched (use Enable/Disable).
	// An empty Key keeps the remote key.
	UpdateChannel(ctx context.Context, remoteID int, ch ChannelPayload) error
	// DeleteChannel removes the remote channel, or disables + archives it on sites without hard delete.
	DeleteChannel(ctx context.Context, remoteID int) (DeleteOutcome, error)
	EnableChannel(ctx context.Context, remoteID int) error
	DisableChannel(ctx context.Context, remoteID int) error
	GetChannel(ctx context.Context, remoteID int) (*RemoteChannel, error)
	ListChannels(ctx context.Context, opts ListOptions) (*ChannelPage, error)
}

// Create modes (same as new-api AddChannelRequest.mode).
const (
	ModeSingle        = "single"
	ModeBatch         = "batch"           // one channel per key line
	ModeMultiToSingle = "multi_to_single" // one channel holding all keys
)

// CreateRequest describes a channel creation.
type CreateRequest struct {
	Mode         string         // ModeSingle / ModeBatch / ModeMultiToSingle; empty = single
	MultiKeyMode string         // "random" | "polling" for multi_to_single
	Channel      ChannelPayload // Key holds one key, or newline separated keys for batch / multi_to_single
}

// CreateResult lists the remote channel IDs in creation order.
type CreateResult struct {
	RemoteIDs []int
	// Warning is set when the result is usable but not certain (e.g. the remote ID had to be
	// looked up and the count differs from the expected number).
	Warning string
}

// DeleteOutcome tells the push engine what happened to the remote channel.
type DeleteOutcome string

const (
	DeleteOutcomeDeleted  DeleteOutcome = "deleted"  // remote channel is gone
	DeleteOutcomeArchived DeleteOutcome = "archived" // remote channel was disabled + archived (not deleted)
)

// ConnectionInfo is returned by TestConnection.
type ConnectionInfo struct {
	Version            string `json:"version"`
	RemoteChannelCount int    `json:"remote_channel_count"`
	LatencyMs          int64  `json:"latency"`
}

// ListOptions pages through remote channels (Page starts at 1).
type ListOptions struct {
	Page     int
	PageSize int
	Type     int // 0 = all types
}

// ChannelPage is one page of remote channels.
type ChannelPage struct {
	Items []RemoteChannel
	Total int
}

// Remote channel status values (new-api, plus mangoglow's archived).
const (
	RemoteStatusEnabled          = 1
	RemoteStatusManuallyDisabled = 2
	RemoteStatusAutoDisabled     = 3
	RemoteStatusArchived         = 4 // mangoglow only
)

// Factory builds an adapter for one site.
type Factory func(cfg Config, client *Client) (Adapter, error)

var (
	registryMu sync.RWMutex
	registry   = map[string]Factory{}
)

// Register makes a site type available. It panics on duplicates (programming error).
func Register(siteType string, factory Factory) {
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, ok := registry[siteType]; ok {
		panic("siteadapter: duplicate registration for " + siteType)
	}
	registry[siteType] = factory
}

// SupportedTypes lists the registered site types, sorted.
func SupportedTypes() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]string, 0, len(registry))
	for t := range registry {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// ErrUnsupportedSiteType is returned by New for an unknown site type.
var ErrUnsupportedSiteType = errors.New("不支持的站点类型")

// New builds the adapter for cfg.Type.
func New(cfg Config, opts Options) (Adapter, error) {
	registryMu.RLock()
	factory, ok := registry[cfg.Type]
	registryMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w：%s", ErrUnsupportedSiteType, cfg.Type)
	}
	client, err := NewClient(cfg, opts)
	if err != nil {
		return nil, err
	}
	return factory(cfg, client)
}
