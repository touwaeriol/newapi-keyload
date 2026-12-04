package siteadapter

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/touwaeriol/newapi-keyload/common"
)

const (
	fakeAPIKey   = "sk-site-admin-key-123456"
	fakeUserID   = 7
	fakeUsername = "root"
	fakePassword = "site-password-987"
)

// fakeSite emulates the remote admin API of new-api ("new-api") or mangoglow ("mangoglow").
type fakeSite struct {
	t       *testing.T
	variant string

	mu       sync.Mutex
	nextID   int
	channels map[int]map[string]any
	requests []fakeRequest

	// auth
	sessions       map[string]bool // valid session tokens
	logins         int
	loginStyle     string // "cookie" (old new-api) or "token" (access_token + refresh cookie)
	rateLimitNext  int    // respond 429 to the next N requests
	retryAfter     string
	plainPutReject bool // mangoglow: ordinary PUT answers Invalid parameters
	// mangoglow async create: 202 without ids, batch becomes terminal after pollsUntilDone polls
	asyncCreate    bool
	pollsUntilDone int
	batches        map[string][]int
}

type fakeRequest struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

func newFakeSite(t *testing.T, variant string) (*fakeSite, *httptest.Server) {
	f := &fakeSite{
		t: t, variant: variant, nextID: 100, channels: map[int]map[string]any{},
		sessions: map[string]bool{}, loginStyle: "cookie", batches: map[string][]int{},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeSite) writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := common.Marshal(v)
	if err != nil {
		f.t.Fatalf("marshal: %v", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func (f *fakeSite) ok(w http.ResponseWriter, data any) {
	f.writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "", "data": data})
}

func (f *fakeSite) fail(w http.ResponseWriter, status int, code, msg string) {
	body := map[string]any{"success": false, "message": msg}
	if code != "" {
		body["code"] = code
	}
	f.writeJSON(w, status, body)
}

func (f *fakeSite) requestsTo(method, path string) []fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeRequest
	for _, r := range f.requests {
		if r.Method == method && r.Path == path {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeSite) channel(id int) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.channels[id]
}

func (f *fakeSite) addChannel(fields map[string]any) int {
	f.nextID++
	id := f.nextID
	ch := map[string]any{"id": id, "status": 1, "used_quota": 0, "model_mapping": nil, "tag": nil}
	for k, v := range fields {
		ch[k] = v
	}
	ch["id"] = id
	f.channels[id] = ch
	return id
}

func (f *fakeSite) authorized(r *http.Request) bool {
	if r.Header.Get("New-Api-User") != strconv.Itoa(fakeUserID) {
		return false
	}
	auth := r.Header.Get("Authorization")
	if auth == "Bearer "+fakeAPIKey {
		return true
	}
	if token, ok := strings.CutPrefix(auth, "Bearer "); ok && f.sessions[token] {
		return true
	}
	if ck, err := r.Cookie("session"); err == nil && f.sessions[ck.Value] {
		return true
	}
	return false
}

func (f *fakeSite) invalidateSessions() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions = map[string]bool{}
}

func (f *fakeSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = common.Unmarshal(raw, &body)
	f.requests = append(f.requests, fakeRequest{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body})

	if f.rateLimitNext > 0 {
		f.rateLimitNext--
		w.Header().Set("Retry-After", f.retryAfter)
		f.fail(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests")
		return
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/status":
		f.ok(w, map[string]any{"version": "v-fake"})
		return
	case r.Method == http.MethodPost && r.URL.Path == "/api/user/login":
		f.login(w, body)
		return
	}
	if !f.authorized(r) {
		f.fail(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "unauthorized")
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/") // api channel ...
	if len(parts) < 2 || parts[0] != "api" || parts[1] != "channel" {
		f.notFound(w)
		return
	}
	rest := parts[2:]
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		f.list(w, r)
	case len(rest) == 0 && r.Method == http.MethodPost:
		f.create(w, body)
	case len(rest) == 0 && r.Method == http.MethodPut:
		f.update(w, body)
	case len(rest) == 3 && rest[0] == "security_gateway" && rest[1] == "batch" && r.Method == http.MethodGet:
		f.batchStatus(w, rest[2])
	case len(rest) >= 1:
		id, err := strconv.Atoi(rest[0])
		if err != nil {
			f.notFound(w)
			return
		}
		f.channelOp(w, r.Method, id, rest[1:], body)
	default:
		f.notFound(w)
	}
}

func (f *fakeSite) notFound(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte("Invalid URL"))
}

func (f *fakeSite) login(w http.ResponseWriter, body map[string]any) {
	if body["username"] != fakeUsername || body["password"] != fakePassword {
		f.fail(w, http.StatusOK, "", "用户名或密码错误")
		return
	}
	f.logins++
	token := "sess-" + strconv.Itoa(f.logins) + "-abcdef"
	f.sessions[token] = true
	if f.loginStyle == "token" {
		http.SetCookie(w, &http.Cookie{Name: "refresh", Value: "refresh-" + token, Path: "/"})
		f.ok(w, map[string]any{"access_token": token, "token_type": "Bearer", "user": map[string]any{"id": fakeUserID}})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "session", Value: token, Path: "/"})
	f.ok(w, map[string]any{"id": fakeUserID, "username": fakeUsername})
}

func (f *fakeSite) list(w http.ResponseWriter, r *http.Request) {
	ids := make([]int, 0, len(f.channels))
	typeFilter, _ := strconv.Atoi(r.URL.Query().Get("type"))
	for id, ch := range f.channels {
		if typeFilter > 0 && toInt(ch["type"]) != typeFilter {
			continue
		}
		ids = append(ids, id)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ids)))
	page, _ := strconv.Atoi(r.URL.Query().Get("p"))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	start := (page - 1) * size
	items := []map[string]any{}
	for i := start; i < len(ids) && i < start+size; i++ {
		items = append(items, f.readBack(f.channels[ids[i]]))
	}
	f.ok(w, map[string]any{"items": items, "total": len(ids), "page": page, "page_size": size})
}

// readBack mimics the sites: new-api hides keys entirely, mangoglow returns "".
func (f *fakeSite) readBack(ch map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range ch {
		if k != "key" {
			out[k] = v
		}
	}
	if f.variant == "mangoglow" {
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

func (f *fakeSite) create(w http.ResponseWriter, body map[string]any) {
	ch, _ := body["channel"].(map[string]any)
	if ch == nil {
		f.fail(w, http.StatusOK, "", "invalid body")
		return
	}
	if f.variant == "mangoglow" {
		if body["security_gateway"] == nil || body["request_id"] == nil {
			f.fail(w, http.StatusConflict, "SECURITY_GATEWAY_REQUIRED", "请使用安全网关模式创建渠道")
			return
		}
		ch["status"] = 1 // create status is ignored
	}
	var keys []string
	switch body["mode"] {
	case "batch":
		for _, k := range strings.Split(ch["key"].(string), "\n") {
			if k != "" {
				keys = append(keys, k)
			}
		}
	case "single", "multi_to_single":
		keys = []string{ch["key"].(string)}
	default:
		f.fail(w, http.StatusOK, "", "不支持的添加模式")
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
		ids = append(ids, f.addChannel(fields))
	}
	if f.variant != "mangoglow" {
		f.ok(w, nil) // new-api does not return the new IDs
		return
	}
	batchID := "sgb-" + strconv.Itoa(ids[0])
	items := make([]map[string]any, 0, len(ids))
	for i, id := range ids {
		item := map[string]any{"index": i, "accepted": true, "rejected": false, "existing": false}
		if !f.asyncCreate {
			item["channel_id"] = id
		}
		items = append(items, item)
	}
	data := map[string]any{"batch_id": batchID, "items": items, "settled": false}
	if !f.asyncCreate {
		data["ids"] = ids
	}
	f.batches[batchID] = ids
	f.writeJSON(w, http.StatusAccepted, map[string]any{"success": true, "message": "", "data": data})
}

func (f *fakeSite) batchStatus(w http.ResponseWriter, batchID string) {
	ids, ok := f.batches[batchID]
	if !ok {
		f.fail(w, http.StatusNotFound, "BATCH_NOT_FOUND", "batch not found")
		return
	}
	if f.pollsUntilDone > 0 {
		f.pollsUntilDone--
		f.ok(w, map[string]any{"items": []map[string]any{{"status": "pending"}}, "terminal_count": 0, "total": len(ids)})
		return
	}
	items := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		items = append(items, map[string]any{"channel_id": id, "status": "active"})
	}
	f.ok(w, map[string]any{"items": items, "terminal_count": len(ids), "total": len(ids)})
}

func (f *fakeSite) update(w http.ResponseWriter, body map[string]any) {
	if _, ok := body["status"]; ok {
		f.fail(w, http.StatusOK, "", "Invalid parameters")
		return
	}
	if f.variant == "mangoglow" && f.plainPutReject {
		f.fail(w, http.StatusOK, "", "Invalid parameters")
		return
	}
	ch := f.channels[toInt(body["id"])]
	if ch == nil {
		f.fail(w, http.StatusOK, "", "record not found")
		return
	}
	for k, v := range body {
		if v == nil || (k == "key" && v == "") {
			continue // GORM Updates skips zero values
		}
		ch[k] = v
	}
	f.ok(w, f.readBack(ch))
}

func (f *fakeSite) channelOp(w http.ResponseWriter, method string, id int, rest []string, body map[string]any) {
	ch := f.channels[id]
	switch {
	case len(rest) == 0 && method == http.MethodGet:
		if ch == nil {
			f.fail(w, http.StatusOK, "", "record not found")
			return
		}
		f.ok(w, f.readBack(ch))
	case len(rest) == 0 && method == http.MethodDelete && f.variant == "newapi":
		delete(f.channels, id)
		f.ok(w, nil)
	case len(rest) == 1 && rest[0] == "status" && method == http.MethodPost && f.variant == "newapi":
		ch["status"] = body["status"]
		f.ok(w, true)
	case len(rest) == 1 && rest[0] == "sensitive-config" && method == http.MethodPut && f.variant == "mangoglow":
		for k, v := range body {
			ch[k] = v
		}
		f.ok(w, f.readBack(ch))
	case len(rest) == 1 && rest[0] == "lifecycle" && method == http.MethodPost && f.variant == "mangoglow":
		f.lifecycle(w, ch, body["action"])
	default:
		f.notFound(w)
	}
}

func (f *fakeSite) lifecycle(w http.ResponseWriter, ch map[string]any, action any) {
	from := toInt(ch["status"])
	to := from
	switch action {
	case "enable":
		to = 1
	case "disable":
		to = 2
	case "archive":
		if from != 2 {
			f.fail(w, http.StatusOK, "LIFECYCLE_INVALID", "archive requires a disabled channel")
			return
		}
		to = 4
	case "restore":
		if from != 4 {
			f.fail(w, http.StatusOK, "LIFECYCLE_INVALID", "not archived")
			return
		}
		to = 2
	default:
		f.fail(w, http.StatusOK, "", "Invalid parameters")
		return
	}
	ch["status"] = to
	f.ok(w, map[string]any{"from_status": from, "to_status": to, "changed": from != to})
}
