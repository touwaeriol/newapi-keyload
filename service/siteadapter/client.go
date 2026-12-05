package siteadapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
)

const maxResponseBytes = 4 << 20

// RemoteError is a failed remote call: non-2xx HTTP status or {"success": false}.
type RemoteError struct {
	StatusCode int
	Code       string // site specific error code, e.g. SECURITY_GATEWAY_REQUIRED (mangoglow)
	Message    string
}

func (e *RemoteError) Error() string {
	label := "HTTP " + strconv.Itoa(e.StatusCode)
	if e.Code != "" {
		label += " " + e.Code
	}
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.StatusCode)
	}
	return fmt.Sprintf("远程站点返回错误（%s）：%s", label, msg)
}

// IsRemoteStatus reports whether err is a RemoteError with the given HTTP status.
func IsRemoteStatus(err error, status int) bool {
	var re *RemoteError
	return errors.As(err, &re) && re.StatusCode == status
}

// envelope is the common new-api response body.
type envelope struct {
	Success *bool           `json:"success"`
	Message string          `json:"message"`
	Code    string          `json:"code"`
	Data    json.RawMessage `json:"data"`
}

type response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	Envelope   envelope
}

// decodeData unmarshals the envelope's data field.
func (r *response) decodeData(v any) error {
	if len(r.Envelope.Data) == 0 || string(r.Envelope.Data) == "null" {
		return errors.New("远程站点返回的数据为空")
	}
	if err := common.Unmarshal(r.Envelope.Data, v); err != nil {
		return fmt.Errorf("无法解析远程站点返回的数据：%w", err)
	}
	return nil
}

// Client performs authenticated calls to one site.
type Client struct {
	cfg          Config
	baseURL      string
	http         *http.Client
	sessions     SessionStore
	maxRetries   int
	maxRetryWait time.Duration
	sleep        func(ctx context.Context, d time.Duration) error
	pollInterval time.Duration
	pollTimeout  time.Duration

	loginMu sync.Mutex
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// NewClient validates cfg and applies option defaults.
func NewClient(cfg Config, opts Options) (*Client, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	c := &Client{
		cfg:          cfg,
		baseURL:      strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		http:         opts.HTTPClient,
		sessions:     opts.Sessions,
		maxRetries:   opts.MaxRetries,
		maxRetryWait: opts.MaxRetryWait,
		sleep:        opts.Sleep,
		pollInterval: opts.PollInterval,
		pollTimeout:  opts.PollTimeout,
	}
	if c.http == nil {
		c.http = &http.Client{Timeout: 30 * time.Second}
	}
	if c.sessions == nil {
		c.sessions = DefaultSessionStore()
	}
	if c.maxRetries == 0 {
		c.maxRetries = 3
	}
	if c.maxRetries < 0 {
		c.maxRetries = 0
	}
	if c.maxRetryWait <= 0 {
		c.maxRetryWait = 2 * time.Minute
	}
	if c.sleep == nil {
		c.sleep = sleepCtx
	}
	if c.pollInterval <= 0 {
		c.pollInterval = 2 * time.Second
	}
	if c.pollTimeout <= 0 {
		c.pollTimeout = 60 * time.Second
	}
	return c, nil
}

type callOptions struct {
	noAuth bool
}

// do sends one logical request: it authenticates, retries on 429 (honouring Retry-After),
// re-logs in once on 401 for password auth, records every attempt and checks the envelope.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, opts callOptions) (*response, error) {
	var payload []byte
	if body != nil {
		b, err := common.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = b
	}
	target := path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	reloggedIn := false
	rateLimitRetries := 0
	for attempt := 1; ; attempt++ {
		var session *Session
		if !opts.noAuth && c.cfg.AuthType == constant.SiteAuthPassword {
			s, err := c.ensureSession(ctx)
			if err != nil {
				return nil, err
			}
			session = s
		}
		resp, err := c.send(ctx, method, target, payload, session, opts, attempt)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusTooManyRequests && rateLimitRetries < c.maxRetries {
			rateLimitRetries++
			if err := c.sleep(ctx, c.retryAfter(resp.Header, rateLimitRetries)); err != nil {
				return nil, err
			}
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized && session != nil && !reloggedIn {
			reloggedIn = true
			if err := c.sessions.Delete(ctx, c.cfg.SiteID); err != nil {
				return nil, err
			}
			continue
		}
		return resp, checkResponse(resp)
	}
}

func checkResponse(resp *response) error {
	ok := resp.StatusCode >= 200 && resp.StatusCode < 300
	if ok && (resp.Envelope.Success == nil || *resp.Envelope.Success) {
		return nil
	}
	msg := resp.Envelope.Message
	if msg == "" && resp.Envelope.Success == nil {
		msg = strings.TrimSpace(string(resp.Body))
		if len(msg) > 200 {
			msg = msg[:200]
		}
	}
	return &RemoteError{StatusCode: resp.StatusCode, Code: resp.Envelope.Code, Message: msg}
}

// retryAfter returns how long to wait before retry n (1-based) after a 429.
func (c *Client) retryAfter(h http.Header, n int) time.Duration {
	wait := time.Duration(1<<(n-1)) * time.Second
	if v := strings.TrimSpace(h.Get("Retry-After")); v != "" {
		if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
			wait = time.Duration(secs) * time.Second
		} else if at, err := http.ParseTime(v); err == nil {
			wait = time.Until(at)
		}
	}
	if wait < 0 {
		wait = 0
	}
	if wait > c.maxRetryWait {
		wait = c.maxRetryWait
	}
	return wait
}

func (c *Client) secrets(session *Session) []string {
	out := []string{c.cfg.APIKey, c.cfg.Password}
	if session != nil {
		out = append(out, session.AccessToken)
		for _, part := range strings.Split(session.Cookie, ";") {
			if _, v, ok := strings.Cut(strings.TrimSpace(part), "="); ok {
				out = append(out, v)
			}
		}
	}
	return out
}

func (c *Client) send(ctx context.Context, method, target string, payload []byte, session *Session, opts callOptions, attempt int) (*response, error) {
	var bodyReader io.Reader
	if payload != nil {
		bodyReader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+target, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if !opts.noAuth {
		c.applyAuth(req, session)
	}

	rec := CallRecord{Method: method, Path: target, Attempt: attempt, RequestHeaders: map[string]string{}}
	for _, name := range []string{"Authorization", "New-Api-User", "Cookie"} {
		if v := req.Header.Get(name); v != "" {
			rec.RequestHeaders[name] = redactHeader(name, v)
		}
	}
	secrets := c.secrets(session)
	rec.RequestBody = redactBody(payload, secrets)

	start := time.Now()
	httpResp, err := c.http.Do(req)
	rec.DurationMs = time.Since(start).Milliseconds()
	recorder := recorderFrom(ctx)
	if err != nil {
		rec.Error = redactLiterals(err.Error(), secrets)
		if recorder != nil {
			recorder.add(rec)
		}
		return nil, fmt.Errorf("请求远程站点失败：%s", rec.Error)
	}
	defer httpResp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(httpResp.Body, maxResponseBytes))
	rec.StatusCode = httpResp.StatusCode
	rec.ResponseBody = redactBody(respBody, secrets)
	if err != nil {
		rec.Error = err.Error()
	}
	if recorder != nil {
		recorder.add(rec)
	}
	if err != nil {
		return nil, fmt.Errorf("读取远程站点响应失败：%w", err)
	}
	resp := &response{StatusCode: httpResp.StatusCode, Header: httpResp.Header, Body: respBody}
	_ = common.Unmarshal(respBody, &resp.Envelope) // non-JSON bodies leave the envelope empty
	return resp, nil
}

func (c *Client) applyAuth(req *http.Request, session *Session) {
	switch c.cfg.AuthType {
	case constant.SiteAuthAPIKey:
		key := strings.TrimSpace(strings.TrimPrefix(c.cfg.APIKey, "Bearer "))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("New-Api-User", strconv.Itoa(c.cfg.UserID))
	case constant.SiteAuthPassword:
		if session == nil {
			return
		}
		if session.AccessToken != "" {
			req.Header.Set("Authorization", "Bearer "+session.AccessToken)
		}
		if session.Cookie != "" {
			req.Header.Set("Cookie", session.Cookie)
		}
		if session.UserID > 0 {
			req.Header.Set("New-Api-User", strconv.Itoa(session.UserID))
		}
	}
}

// defaultSessionTTL applies when the site does not report an expiry.
const defaultSessionTTL = 6 * time.Hour

// ensureSession returns a cached valid session or logs in.
func (c *Client) ensureSession(ctx context.Context) (*Session, error) {
	c.loginMu.Lock()
	defer c.loginMu.Unlock()
	s, err := c.sessions.Get(ctx, c.cfg.SiteID)
	if err != nil {
		common.SysError("site session cache read failed: " + err.Error())
	}
	if s.valid(time.Now()) {
		return s, nil
	}
	return c.login(ctx)
}

// login performs POST /api/user/login and caches the session.
func (c *Client) login(ctx context.Context) (*Session, error) {
	resp, err := c.do(ctx, http.MethodPost, "/api/user/login", nil,
		map[string]string{"username": c.cfg.Username, "password": c.cfg.Password}, callOptions{noAuth: true})
	if err != nil {
		return nil, fmt.Errorf("登录远程站点失败：%w", err)
	}
	var data struct {
		Id              int    `json:"id"`
		Require2FA      bool   `json:"require_2fa"`
		AccessToken     string `json:"access_token"`
		AccessExpiresAt int64  `json:"access_expires_at"`
		User            struct {
			Id int `json:"id"`
		} `json:"user"`
	}
	if err := resp.decodeData(&data); err != nil {
		return nil, fmt.Errorf("登录远程站点失败：%w", err)
	}
	if data.Require2FA {
		return nil, errors.New("远程站点账号开启了两步验证，无法自动登录，请改用 API Key 认证")
	}
	s := &Session{UserID: data.User.Id, AccessToken: data.AccessToken}
	if s.UserID == 0 {
		s.UserID = data.Id
	}
	cookies := (&http.Response{Header: resp.Header}).Cookies()
	parts := make([]string, 0, len(cookies))
	for _, ck := range cookies {
		parts = append(parts, ck.Name+"="+ck.Value)
	}
	s.Cookie = strings.Join(parts, "; ")
	if s.AccessToken == "" && s.Cookie == "" {
		return nil, errors.New("登录远程站点失败：响应里没有会话信息")
	}

	expires := time.Now().Add(defaultSessionTTL).Unix()
	if data.AccessExpiresAt > 0 {
		expires = data.AccessExpiresAt
		if expires > 1e12 { // milliseconds
			expires /= 1000
		}
	}
	s.ExpiresAt = expires - 60 // refresh a minute early
	if err := c.sessions.Set(ctx, c.cfg.SiteID, s); err != nil {
		common.SysError("site session cache write failed: " + err.Error())
	}
	return s, nil
}
