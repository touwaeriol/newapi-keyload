package model

// PushRecord is the state of one channel on one site (unique per channel + site).
type PushRecord struct {
	Id              int    `json:"id"`
	ChannelId       int    `json:"channel_id" gorm:"not null;uniqueIndex:idx_push_channel_site"`
	SiteId          int    `json:"site_id" gorm:"not null;uniqueIndex:idx_push_channel_site;index"`
	Status          string `json:"status" gorm:"type:varchar(16);not null;index"` // constant.PushStatus*
	Reason          string `json:"reason" gorm:"type:text"`                       // failure / skip reason
	RemoteChannelId int    `json:"remote_channel_id" gorm:"default:0"`
	TemplateId      int    `json:"template_id" gorm:"default:0"` // template applied on last push, 0 = none

	// flags
	DisabledBySite bool `json:"disabled_by_site"` // remote channel found disabled by the site (sync)
	RemoteArchived bool `json:"remote_archived"`  // remote channel disabled + archived (sites that cannot delete)
	PendingSync    bool `json:"pending_sync"`     // channel changed while the site was disabled
	Withdrawn      bool `json:"withdrawn"`        // withdrawn by an admin; excluded from auto push

	// MergedFields is a JSON snapshot of the fields actually pushed, with their source:
	// {"models": {"value": "...", "source": "supplier"|"template"}, ...}
	MergedFields string `json:"merged_fields" gorm:"type:text"`

	// PayloadHash is the hash of the merged payload + desired remote status last applied to the
	// remote channel; the engine only calls the site again when it changes (or PendingSync is set).
	PayloadHash string `json:"-" gorm:"type:varchar(64)"`
	// PushedStatus is the channel status (1 enabled / 2 disabled) last set on the remote channel.
	PushedStatus int `json:"-"`
	// RemoteStatus is the remote channel status seen by the last sync (siteadapter.RemoteStatus*), 0 = unknown.
	RemoteStatus       int    `json:"-"`
	RemoteStatusReason string `json:"remote_status_reason" gorm:"type:text"`

	UsedQuota    int64 `json:"used_quota" gorm:"bigint;default:0"` // remote used quota (sync)
	LastPushedAt int64 `json:"last_pushed_at" gorm:"bigint;default:0"`
	LastSyncedAt int64 `json:"last_synced_at" gorm:"bigint;default:0"`
	CreatedTime  int64 `json:"created_time" gorm:"bigint"`
	UpdatedTime  int64 `json:"updated_time" gorm:"bigint"`
}

// PushLog records one remote call made by the push engine. Request/response summaries
// must have keys and credentials masked (common.MaskSecret) before being stored.
type PushLog struct {
	Id              int    `json:"id"`
	ChannelId       int    `json:"channel_id" gorm:"index"`
	ChannelName     string `json:"channel_name" gorm:"type:varchar(255)"` // kept for display after the channel is deleted
	SiteId          int    `json:"site_id" gorm:"index"`
	OwnerId         int    `json:"owner_id" gorm:"index"`
	Operation       string `json:"operation" gorm:"type:varchar(16);index"` // constant.PushOp*
	Trigger         string `json:"trigger" gorm:"type:varchar(32);index"`   // constant.PushTrigger*
	Success         bool   `json:"success" gorm:"index"`
	Message         string `json:"message" gorm:"type:text"`
	RemoteChannelId int    `json:"remote_channel_id"`
	RequestSummary  string `json:"request_summary" gorm:"type:text"`
	ResponseSummary string `json:"response_summary" gorm:"type:text"`
	DurationMs      int    `json:"duration_ms"`
	CreatedAt       int64  `json:"created_at" gorm:"bigint;index"`
}

// SyncLog records one run of the remote status / used quota sync for a site.
type SyncLog struct {
	Id            int    `json:"id"`
	SiteId        int    `json:"site_id" gorm:"index"`
	Trigger       string `json:"trigger" gorm:"type:varchar(16)"` // constant.SyncTrigger*
	Success       bool   `json:"success"`
	Message       string `json:"message" gorm:"type:text"`
	ChannelCount  int    `json:"channel_count"`
	DisabledCount int    `json:"disabled_count"`
	UsedQuota     int64  `json:"used_quota" gorm:"bigint"`
	DurationMs    int    `json:"duration_ms"`
	CreatedAt     int64  `json:"created_at" gorm:"bigint;index"`
}
