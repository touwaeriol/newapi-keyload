// Package constant holds the enum values shared by model, service and controller.
// String enums are stored as-is in the database and returned to the frontend.
package constant

// User roles (numeric values match new-api so the reused frontend works unchanged).
const (
	RoleGuest    = 0
	RoleSupplier = 1   // 供应商
	RoleAdmin    = 10  // 管理员（供应商的超集）
	RoleRoot     = 100 // 超级管理员
)

// User / site / channel enable status (new-api convention).
const (
	StatusEnabled  = 1
	StatusDisabled = 2
)

// Site types.
const (
	SiteTypeNewAPI    = "new-api"
	SiteTypeMangoglow = "mangoglow" // remote channels can only be disabled and archived, never deleted
)

// Site auth types.
const (
	SiteAuthAPIKey   = "api_key"  // access token + New-Api-User header
	SiteAuthPassword = "password" // login with username/password, keep the session
)

// DefaultSiteSyncInterval is the default sync interval in minutes (0 = scheduled sync off).
const DefaultSiteSyncInterval = 10

// DefaultBaseURLRule is used when an accepted channel type has an empty rule.
const DefaultBaseURLRule = "base_url == null"

// Channel delete state.
const (
	ChannelDeleteNone          = 0
	ChannelDeleteInProgress    = 1 // 删除中
	ChannelDeletePartialFailed = 2 // 删除部分失败
)

// Push record status.
const (
	PushStatusPending = "pending" // 待推送
	PushStatusPushing = "pushing" // 推送中
	PushStatusPushed  = "pushed"  // 已推送
	PushStatusFailed  = "failed"  // 失败
	PushStatusSkipped = "skipped" // 已跳过
)

// Push log operations.
const (
	PushOpCreate  = "create"  // 创建渠道
	PushOpUpdate  = "update"  // 更新渠道
	PushOpDelete  = "delete"  // 删除渠道
	PushOpArchive = "archive" // 禁用并归档
)

// Push log triggers.
const (
	PushTriggerAuto     = "auto"           // 自动
	PushTriggerRetry    = "manual_retry"   // 手动重试
	PushTriggerWithdraw = "admin_withdraw" // 管理员撤回
	PushTriggerDelete   = "user_delete"    // 用户删除
)

// Sync log triggers.
const (
	SyncTriggerScheduled = "scheduled" // 定时
	SyncTriggerManual    = "manual"    // 手动
)
