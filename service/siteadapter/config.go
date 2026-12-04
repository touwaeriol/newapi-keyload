package siteadapter

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
)

// Config is everything an adapter needs to reach one site. Secrets are plain text here and
// must never be logged; build it with FromSite.
type Config struct {
	SiteID   int
	Type     string
	BaseURL  string
	AuthType string // constant.SiteAuthAPIKey / constant.SiteAuthPassword

	APIKey string // api_key auth: sent as Authorization: Bearer <APIKey>
	UserID int    // api_key auth: sent as New-Api-User

	Username string // password auth
	Password string // password auth

	// Extra is the site's extension config (model.Site.Config), type specific JSON.
	Extra json.RawMessage
}

// FromSite decrypts the site credential and builds a Config.
func FromSite(site *model.Site) (Config, error) {
	secret, err := site.PlainCredential()
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		SiteID:   site.Id,
		Type:     site.Type,
		BaseURL:  site.BaseURL,
		AuthType: site.AuthType,
	}
	if strings.TrimSpace(site.Config) != "" {
		cfg.Extra = json.RawMessage(site.Config)
	}
	switch site.AuthType {
	case constant.SiteAuthAPIKey:
		cfg.APIKey = secret
		cfg.UserID = site.CredentialUserId
	case constant.SiteAuthPassword:
		cfg.Username = site.LoginUsername
		cfg.Password = secret
	}
	return cfg, nil
}

func (c Config) validate() error {
	if strings.TrimSpace(c.BaseURL) == "" {
		return errors.New("站点地址为空")
	}
	switch c.AuthType {
	case constant.SiteAuthAPIKey:
		if c.APIKey == "" || c.UserID <= 0 {
			return errors.New("API Key 认证需要填写 API Key 和用户 ID")
		}
	case constant.SiteAuthPassword:
		if c.Username == "" || c.Password == "" {
			return errors.New("账号密码认证需要填写用户名和密码")
		}
	default:
		return errors.New("未知的认证方式：" + c.AuthType)
	}
	return nil
}

// Options tune HTTP behaviour; zero values use defaults.
type Options struct {
	HTTPClient   *http.Client  // default: 30s timeout
	Sessions     SessionStore  // password-auth session cache; default DefaultSessionStore()
	MaxRetries   int           // retries after HTTP 429; default 3 (negative = no retry)
	MaxRetryWait time.Duration // cap of a single 429 wait; default 2m
	// Sleep waits for d or until ctx is done; replaceable in tests.
	Sleep        func(ctx context.Context, d time.Duration) error
	PollInterval time.Duration // async batch polling interval (mangoglow); default 2s
	PollTimeout  time.Duration // async batch polling timeout (mangoglow); default 60s
}
