package siteadapter

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// CallRecord is one remote HTTP call, already redacted. Use it for PushLog / SyncLog rows.
type CallRecord struct {
	Method     string
	Path       string // path + query, relative to the site base URL
	StatusCode int    // 0 when the request did not get a response
	Attempt    int    // 1 for the first try, >1 for retries (429 / re-login)
	DurationMs int64
	// RequestHeaders holds the relevant request headers (Authorization / Cookie masked).
	RequestHeaders map[string]string
	RequestBody    string // redacted, truncated
	ResponseBody   string // redacted, truncated
	Error          string // transport error, if any
}

// RequestSummary renders the request for push logs.
func (r CallRecord) RequestSummary() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s %s", r.Method, r.Path)
	keys := make([]string, 0, len(r.RequestHeaders))
	for k := range r.RequestHeaders {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&sb, "\n%s: %s", k, r.RequestHeaders[k])
	}
	if r.RequestBody != "" {
		sb.WriteString("\n\n")
		sb.WriteString(r.RequestBody)
	}
	return sb.String()
}

// ResponseSummary renders the response for push logs.
func (r CallRecord) ResponseSummary() string {
	if r.Error != "" && r.StatusCode == 0 {
		return "error: " + r.Error
	}
	s := fmt.Sprintf("HTTP %d", r.StatusCode)
	if r.ResponseBody != "" {
		s += "\n\n" + r.ResponseBody
	}
	return s
}

// Recorder collects CallRecords for one logical operation.
type Recorder struct {
	mu    sync.Mutex
	calls []CallRecord
}

func NewRecorder() *Recorder {
	return &Recorder{}
}

func (r *Recorder) add(rec CallRecord) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, rec)
}

// Calls returns a copy of the recorded calls in order.
func (r *Recorder) Calls() []CallRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]CallRecord(nil), r.calls...)
}

type recorderKey struct{}

// WithRecorder makes every remote call made with ctx append to rec.
func WithRecorder(ctx context.Context, rec *Recorder) context.Context {
	return context.WithValue(ctx, recorderKey{}, rec)
}

func recorderFrom(ctx context.Context) *Recorder {
	rec, _ := ctx.Value(recorderKey{}).(*Recorder)
	return rec
}
