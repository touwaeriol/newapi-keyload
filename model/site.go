package model

import (
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
)

// Site is a remote push target (a new-api compatible deployment).
//
// Credentials depend on AuthType:
//   - api_key:  Credential = access token (encrypted), CredentialUserId = remote user id sent as New-Api-User
//   - password: LoginUsername + Credential = password (encrypted); the remote session is cached in Redis
//
// Credential is never serialised to clients; use MaskedCredential for display.
type Site struct {
	Id               int    `json:"id"`
	Name             string `json:"name" gorm:"type:varchar(128);not null"`
	Type             string `json:"type" gorm:"type:varchar(32);not null"` // constant.SiteType*
	BaseURL          string `json:"base_url" gorm:"column:base_url;type:varchar(512);not null"`
	AuthType         string `json:"auth_type" gorm:"type:varchar(16);not null"` // constant.SiteAuth*
	Credential       string `json:"-" gorm:"type:text"`                         // encrypted with common.EncryptSecret
	CredentialUserId int    `json:"credential_user_id" gorm:"default:0"`
	LoginUsername    string `json:"login_username" gorm:"type:varchar(128)"`
	UserId           int    `json:"user_id" gorm:"index"`             // platform admin who created the site
	Status           int    `json:"status" gorm:"type:int;default:1"` // constant.StatusEnabled / StatusDisabled
	SyncInterval     int    `json:"sync_interval"`                    // minutes; 0 disables scheduled sync (default constant.DefaultSiteSyncInterval, set by service)
	LastSyncedAt     int64  `json:"last_synced_at" gorm:"bigint;default:0"`
	LastSyncStatus   string `json:"last_sync_status" gorm:"type:varchar(16)"` // synced / partial / failed
	// result of the last connection test or sync
	ConnStatus         string `json:"conn_status" gorm:"type:varchar(16)"` // ok / fail / "" (unknown)
	Latency            int64  `json:"latency"`
	RemoteChannelCount int    `json:"remote_channel_count"`
	Remark             string `json:"remark" gorm:"type:varchar(255)"`
	// Config is type specific extension config (JSON), e.g. mangoglow's security_gateway defaults:
	// {"security_gateway": {"mode": "random", "timeline": "SHORT", ...}}. See service/siteadapter.
	Config      string `json:"config" gorm:"type:text"`
	CreatedTime int64  `json:"created_time" gorm:"bigint"`
	UpdatedTime int64  `json:"updated_time" gorm:"bigint"`
}

func (s *Site) Enabled() bool {
	return s.Status == constant.StatusEnabled
}

// CanDeleteRemote reports whether remote channels can be deleted (mangoglow only archives).
func (s *Site) CanDeleteRemote() bool {
	return s.Type != constant.SiteTypeMangoglow
}

// SetCredential encrypts and stores the plain credential (token or password).
func (s *Site) SetCredential(plain string) error {
	encrypted, err := common.EncryptSecret(plain)
	if err != nil {
		return err
	}
	s.Credential = encrypted
	return nil
}

// PlainCredential decrypts the stored credential.
func (s *Site) PlainCredential() (string, error) {
	return common.DecryptSecret(s.Credential)
}

// MaskedCredential returns the credential masked for display; empty when unset or undecryptable.
func (s *Site) MaskedCredential() string {
	plain, err := s.PlainCredential()
	if err != nil || plain == "" {
		return ""
	}
	// a password reveals nothing: unlike an API key there is no prefix/suffix worth telling apart
	if s.AuthType == constant.SiteAuthPassword {
		return "********"
	}
	return common.MaskSecret(plain)
}

// SiteChannelType marks a channel type accepted by a site together with its base_url rule.
// An empty BaseURLRule means constant.DefaultBaseURLRule.
type SiteChannelType struct {
	Id          int    `json:"id"`
	SiteId      int    `json:"site_id" gorm:"not null;uniqueIndex:idx_site_channel_type"`
	ChannelType int    `json:"channel_type" gorm:"not null;uniqueIndex:idx_site_channel_type"`
	BaseURLRule string `json:"base_url_rule" gorm:"column:base_url_rule;type:text"`
	CreatedTime int64  `json:"created_time" gorm:"bigint"`
}

// Template holds default channel attributes for one (site, channel type); at most one per pair.
// Attributes is a JSON object with new-api channel fields (group, models, model_mapping,
// priority, weight, tag, auto_ban, status_code_mapping, param_override, test_model, name_rule, ...).
// Templates only fill fields the supplier left empty (null or empty string).
type Template struct {
	Id          int    `json:"id"`
	SiteId      int    `json:"site_id" gorm:"not null;uniqueIndex:idx_template_site_type"`
	ChannelType int    `json:"channel_type" gorm:"not null;uniqueIndex:idx_template_site_type"`
	Name        string `json:"name" gorm:"type:varchar(128)"`
	Attributes  string `json:"attributes" gorm:"type:text"`
	CreatedTime int64  `json:"created_time" gorm:"bigint"`
	UpdatedTime int64  `json:"updated_time" gorm:"bigint"`
}
