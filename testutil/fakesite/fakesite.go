// Package fakesite emulates the remote admin API of a new-api site ("newapi") or a mangoglow
// site ("mangoglow"), with in-memory channels. It is used by the site adapter tests through
// httptest and by the standalone tool `go run ./tools/fakesite` for local end-to-end runs.
//
// Supported endpoints (only what the site adapters call):
//
//	GET  /api/status
//	POST /api/user/login                         username + password → session
//	GET  /api/channel/?p=&page_size=&type=       list (newest first)
//	POST /api/channel/                           create: mode single | batch | multi_to_single
//	PUT  /api/channel/                           update (rejects "status")
//	GET  /api/channel/:id
//	DELETE /api/channel/:id                      newapi only
//	POST /api/channel/:id/status                 newapi only
//	PUT  /api/channel/:id/sensitive-config       mangoglow only
//	POST /api/channel/:id/lifecycle              mangoglow only: enable | disable | archive | restore
//	GET  /api/channel/security_gateway/batch/:id mangoglow only
//
// Authentication: "Authorization: Bearer <APIKey>" or a login session (cookie "session" for the
// old login style, Bearer access token for the new one), always with "New-Api-User: <UserID>".
package fakesite

import (
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/touwaeriol/newapi-keyload/common"
)

const (
	VariantNewAPI    = "newapi"
	VariantMangoglow = "mangoglow"

	// LoginStyleCookie is old new-api: session cookie + data.id.
	LoginStyleCookie = "cookie"
	// LoginStyleToken is new new-api: data.access_token + data.user.id + refresh cookie.
	LoginStyleToken = "token"

	maxKeptRequests = 1000
)

// Config holds the fake site's behaviour and credentials. Zero credential fields disable that
// way of signing in.
type Config struct {
	Variant    string // VariantNewAPI or VariantMangoglow
	APIKey     string // admin access token accepted as Bearer
	UserID     int    // expected New-Api-User header
	Username   string // login username
	Password   string // login password
	LoginStyle string // LoginStyleCookie (default) or LoginStyleToken
}

// Request is one request the site received (kept for test assertions).
type Request struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

// Site is an http.Handler. All methods are safe for concurrent use.
type Site struct {
	cfg Config

	mu       sync.Mutex
	nextID   int
	channels map[int]map[string]any
	requests []Request
	sessions map[string]bool
	logins   int
	batches  map[string][]int

	rateLimitNext  int
	retryAfter     string
	plainPutReject bool
	asyncCreate    bool
	pollsUntilDone int
	down           bool
}

func New(cfg Config) *Site {
	if cfg.LoginStyle == "" {
		cfg.LoginStyle = LoginStyleCookie
	}
	return &Site{cfg: cfg, nextID: 100, channels: map[int]map[string]any{}, sessions: map[string]bool{}, batches: map[string][]int{}}
}

// ---- knobs and inspection for tests ----

// SetLoginStyle switches between the old (cookie) and new (token) login response.
func (s *Site) SetLoginStyle(style string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.LoginStyle = style
}

// RateLimitNext answers the next n requests with 429 and the given Retry-After header.
func (s *Site) RateLimitNext(n int, retryAfter string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rateLimitNext, s.retryAfter = n, retryAfter
}

// RejectPlainPut makes mangoglow's ordinary PUT answer "Invalid parameters" (seen on the real site).
func (s *Site) RejectPlainPut(reject bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plainPutReject = reject
}

// AsyncCreate makes mangoglow's create return 202 without ids; the batch becomes terminal after
// pollsUntilDone status polls.
func (s *Site) AsyncCreate(pollsUntilDone int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asyncCreate, s.pollsUntilDone = true, pollsUntilDone
}

// InvalidateSessions drops every login session (simulates expiry).
func (s *Site) InvalidateSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = map[string]bool{}
}

// Logins is the number of successful logins.
func (s *Site) Logins() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins
}

// RequestsTo returns the received requests with this method and path (last 1000 kept).
func (s *Site) RequestsTo(method, path string) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Request
	for _, r := range s.requests {
		if r.Method == method && r.Path == path {
			out = append(out, r)
		}
	}
	return out
}

// Channel returns a copy of the stored channel (with its key), or nil.
func (s *Site) Channel(id int) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := s.channels[id]
	if ch == nil {
		return nil
	}
	out := make(map[string]any, len(ch))
	for k, v := range ch {
		out[k] = v
	}
	return out
}

// ChannelReadBack returns the channel as the site's API shows it (key hidden), or nil.
func (s *Site) ChannelReadBack(id int) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := s.channels[id]
	if ch == nil {
		return nil
	}
	return s.readBack(ch)
}

// AddChannel stores a channel directly (pre-existing remote data) and returns its id.
func (s *Site) AddChannel(fields map[string]any) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addChannel(fields)
}

// SetChannelFields overwrites fields of a stored channel (e.g. status 3 = disabled by the site,
// used_quota), to simulate changes made on the remote side.
func (s *Site) SetChannelFields(id int, fields map[string]any) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := s.channels[id]
	if ch == nil {
		return false
	}
	for k, v := range fields {
		ch[k] = v
	}
	return true
}

// SetChannelField overwrites one field of a stored channel (see SetChannelFields).
func (s *Site) SetChannelField(id int, key string, value any) bool {
	return s.SetChannelFields(id, map[string]any{key: value})
}

// ChannelIds lists the stored channel ids in ascending order.
func (s *Site) ChannelIds() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]int, 0, len(s.channels))
	for id := range s.channels {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

// SetDown makes the site answer every request with 503 (unreachable), or reachable again.
func (s *Site) SetDown(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

// ---- HTTP ----

func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = common.Unmarshal(raw, &body)
	s.requests = append(s.requests, Request{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
	if len(s.requests) > maxKeptRequests {
		s.requests = s.requests[len(s.requests)-maxKeptRequests:]
	}

	if s.down {
		fail(w, http.StatusServiceUnavailable, "", "site down")
		return
	}
	if s.rateLimitNext > 0 {
		s.rateLimitNext--
		w.Header().Set("Retry-After", s.retryAfter)
		fail(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests")
		return
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/status":
		ok(w, map[string]any{"version": "v-fake", "system_name": "fakesite-" + s.cfg.Variant})
		return
	case r.Method == http.MethodPost && r.URL.Path == "/api/user/login":
		s.login(w, body)
		return
	}
	if !s.authorized(r) {
		fail(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "unauthorized")
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "api" || parts[1] != "channel" {
		notFound(w)
		return
	}
	rest := parts[2:]
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		s.list(w, r)
	case len(rest) == 0 && r.Method == http.MethodPost:
		s.create(w, body)
	case len(rest) == 0 && r.Method == http.MethodPut:
		s.update(w, body)
	case len(rest) == 3 && rest[0] == "security_gateway" && rest[1] == "batch" && r.Method == http.MethodGet && s.cfg.Variant == VariantMangoglow:
		s.batchStatus(w, rest[2])
	case len(rest) >= 1:
		id, err := strconv.Atoi(rest[0])
		if err != nil {
			notFound(w)
			return
		}
		s.channelOp(w, r.Method, id, rest[1:], body)
	default:
		notFound(w)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := common.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func ok(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "", "data": data})
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	body := map[string]any{"success": false, "message": msg}
	if code != "" {
		body["code"] = code
	}
	writeJSON(w, status, body)
}

func notFound(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte("Invalid URL"))
}

func (s *Site) addChannel(fields map[string]any) int {
	s.nextID++
	id := s.nextID
	ch := map[string]any{"status": 1, "used_quota": 0, "model_mapping": nil, "tag": nil}
	for k, v := range fields {
		ch[k] = v
	}
	ch["id"] = id
	s.channels[id] = ch
	return id
}

func (s *Site) authorized(r *http.Request) bool {
	if r.Header.Get("New-Api-User") != strconv.Itoa(s.cfg.UserID) {
		return false
	}
	auth := r.Header.Get("Authorization")
	if s.cfg.APIKey != "" && auth == "Bearer "+s.cfg.APIKey {
		return true
	}
	if token, found := strings.CutPrefix(auth, "Bearer "); found && s.sessions[token] {
		return true
	}
	if ck, err := r.Cookie("session"); err == nil && s.sessions[ck.Value] {
		return true
	}
	return false
}

func (s *Site) login(w http.ResponseWriter, body map[string]any) {
	if s.cfg.Username == "" || body["username"] != s.cfg.Username || body["password"] != s.cfg.Password {
		fail(w, http.StatusOK, "", "用户名或密码错误")
		return
	}
	s.logins++
	token := "sess-" + strconv.Itoa(s.logins) + "-abcdef"
	s.sessions[token] = true
	if s.cfg.LoginStyle == LoginStyleToken {
		http.SetCookie(w, &http.Cookie{Name: "refresh", Value: "refresh-" + token, Path: "/"})
		ok(w, map[string]any{"access_token": token, "token_type": "Bearer", "user": map[string]any{"id": s.cfg.UserID}})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "session", Value: token, Path: "/"})
	ok(w, map[string]any{"id": s.cfg.UserID, "username": s.cfg.Username})
}

func (s *Site) list(w http.ResponseWriter, r *http.Request) {
	typeFilter, _ := strconv.Atoi(r.URL.Query().Get("type"))
	ids := make([]int, 0, len(s.channels))
	for id, ch := range s.channels {
		if typeFilter > 0 && toInt(ch["type"]) != typeFilter {
			continue
		}
		ids = append(ids, id)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ids)))
	page, _ := strconv.Atoi(r.URL.Query().Get("p"))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	start := (page - 1) * size
	items := []map[string]any{}
	for i := start; i < len(ids) && i < start+size; i++ {
		items = append(items, s.readBack(s.channels[ids[i]]))
	}
	ok(w, map[string]any{"items": items, "total": len(ids), "page": page, "page_size": size})
}

// readBack mimics the sites: new-api hides keys entirely, mangoglow returns "" and nulls.
func (s *Site) readBack(ch map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range ch {
		if k != "key" {
			out[k] = v
		}
	}
	if s.cfg.Variant == VariantMangoglow {
		out["key"] = ""
		out["test_model"] = nil
		out["setting"] = nil
	}
	return out
}

func toInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

func (s *Site) create(w http.ResponseWriter, body map[string]any) {
	ch, _ := body["channel"].(map[string]any)
	key, _ := ch["key"].(string)
	if ch == nil || key == "" {
		fail(w, http.StatusOK, "", "invalid body")
		return
	}
	if s.cfg.Variant == VariantMangoglow {
		if body["security_gateway"] == nil || body["request_id"] == nil {
			fail(w, http.StatusConflict, "SECURITY_GATEWAY_REQUIRED", "请使用安全网关模式创建渠道")
			return
		}
		ch["status"] = 1 // create status is ignored by mangoglow
	}
	var keys []string
	switch body["mode"] {
	case "batch":
		for _, k := range strings.Split(key, "\n") {
			if k != "" {
				keys = append(keys, k)
			}
		}
	case "single", "multi_to_single":
		keys = []string{key}
	default:
		fail(w, http.StatusOK, "", "不支持的添加模式")
		return
	}
	ids := make([]int, 0, len(keys))
	for _, k := range keys {
		fields := map[string]any{}
		for kk, v := range ch {
			fields[kk] = v
		}
		fields["key"] = k
		if body["mode"] == "multi_to_single" {
			fields["channel_info"] = map[string]any{"is_multi_key": true, "multi_key_mode": body["multi_key_mode"]}
		}
		ids = append(ids, s.addChannel(fields))
	}
	if s.cfg.Variant != VariantMangoglow {
		ok(w, nil) // new-api does not return the new IDs
		return
	}
	batchID := "sgb-" + strconv.Itoa(ids[0])
	items := make([]map[string]any, 0, len(ids))
	for i, id := range ids {
		item := map[string]any{"index": i, "accepted": true, "rejected": false, "existing": false}
		if !s.asyncCreate {
			item["channel_id"] = id
		}
		items = append(items, item)
	}
	data := map[string]any{"batch_id": batchID, "items": items, "settled": false}
	if !s.asyncCreate {
		data["ids"] = ids
	}
	s.batches[batchID] = ids
	writeJSON(w, http.StatusAccepted, map[string]any{"success": true, "message": "", "data": data})
}

func (s *Site) batchStatus(w http.ResponseWriter, batchID string) {
	ids, found := s.batches[batchID]
	if !found {
		fail(w, http.StatusNotFound, "BATCH_NOT_FOUND", "batch not found")
		return
	}
	if s.pollsUntilDone > 0 {
		s.pollsUntilDone--
		ok(w, map[string]any{"items": []map[string]any{{"status": "pending"}}, "terminal_count": 0, "total": len(ids)})
		return
	}
	items := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		items = append(items, map[string]any{"channel_id": id, "status": "active"})
	}
	ok(w, map[string]any{"items": items, "terminal_count": len(ids), "total": len(ids)})
}

func (s *Site) update(w http.ResponseWriter, body map[string]any) {
	if _, found := body["status"]; found {
		fail(w, http.StatusOK, "", "Invalid parameters")
		return
	}
	if s.cfg.Variant == VariantMangoglow && s.plainPutReject {
		fail(w, http.StatusOK, "", "Invalid parameters")
		return
	}
	ch := s.channels[toInt(body["id"])]
	if ch == nil {
		fail(w, http.StatusOK, "", "record not found")
		return
	}
	for k, v := range body {
		if v == nil || (k == "key" && v == "") {
			continue // GORM Updates skips zero values
		}
		ch[k] = v
	}
	ok(w, s.readBack(ch))
}

func (s *Site) channelOp(w http.ResponseWriter, method string, id int, rest []string, body map[string]any) {
	ch := s.channels[id]
	if ch == nil && !(len(rest) == 0 && method == http.MethodDelete) {
		fail(w, http.StatusOK, "", "record not found")
		return
	}
	newAPI := s.cfg.Variant == VariantNewAPI
	switch {
	case len(rest) == 0 && method == http.MethodGet:
		ok(w, s.readBack(ch))
	case len(rest) == 0 && method == http.MethodDelete && newAPI:
		delete(s.channels, id)
		ok(w, nil)
	case len(rest) == 1 && rest[0] == "status" && method == http.MethodPost && newAPI:
		ch["status"] = body["status"]
		ok(w, true)
	case len(rest) == 1 && rest[0] == "sensitive-config" && method == http.MethodPut && !newAPI:
		for k, v := range body {
			ch[k] = v
		}
		ok(w, s.readBack(ch))
	case len(rest) == 1 && rest[0] == "lifecycle" && method == http.MethodPost && !newAPI:
		s.lifecycle(w, ch, body["action"])
	default:
		notFound(w)
	}
}

func (s *Site) lifecycle(w http.ResponseWriter, ch map[string]any, action any) {
	from := toInt(ch["status"])
	to := from
	switch action {
	case "enable":
		to = 1
	case "disable":
		to = 2
	case "archive":
		if from != 2 {
			fail(w, http.StatusOK, "LIFECYCLE_INVALID", "archive requires a disabled channel")
			return
		}
		to = 4
	case "restore":
		if from != 4 {
			fail(w, http.StatusOK, "LIFECYCLE_INVALID", "not archived")
			return
		}
		to = 2
	default:
		fail(w, http.StatusOK, "", "Invalid parameters")
		return
	}
	ch["status"] = to
	ok(w, map[string]any{"from_status": from, "to_status": to, "changed": from != to})
}
