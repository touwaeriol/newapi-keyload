// Package push is the push engine: it keeps every (channel, site) pair's remote channel in line
// with the local channel, the site's accepted types / base_url rules / templates and the site
// status (design-notes §4), runs the delete flow (§8.2) and the scheduled sync (§8.3).
//
// Jobs run on an in-process worker pool. Each job re-reads the channel, site, rule, template and
// push record from the database under a lock for its (channel, site) pair and decides what to do,
// so jobs are idempotent: duplicates and out-of-order jobs converge to the same state, and the
// remote site is only called when the merged payload changed (PushRecord.PayloadHash).
// A Redis queue was not used because KeyDispatch runs as a single instance and all state lives
// in PostgreSQL: records left "pending" / "pushing" by a restart are re-queued by Recover.
package push

import (
	"strconv"
	"sync"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/service/siteadapter"
)

// Job asks the engine to reconcile one channel on one site.
type Job struct {
	ChannelId int
	SiteId    int
	Trigger   string // constant.PushTrigger*
	// ChannelChanged marks jobs caused by a channel edit (used to flag "pending sync" on disabled sites).
	ChannelChanged bool
	// Force calls the remote site even when the payload did not change (manual retry).
	Force bool
	// Repush lets an admin push a withdrawn record again.
	Repush bool
}

// Engine runs push jobs.
type Engine struct {
	// AdapterOptions are passed to siteadapter.New (tests shorten timeouts here).
	AdapterOptions siteadapter.Options

	jobs     chan Job
	inflight sync.WaitGroup
	locks    sync.Map // "channel:site" -> *sync.Mutex
	syncMu   sync.Map // site id -> *sync.Mutex
	startMu  sync.Mutex
	started  bool
}

// Workers is the number of concurrent push jobs.
const Workers = 4

// Default is the process-wide engine used by controllers.
var Default = NewEngine()

func NewEngine() *Engine {
	return &Engine{jobs: make(chan Job, 4096)}
}

// Start launches the workers (idempotent).
func (e *Engine) Start() {
	e.startMu.Lock()
	defer e.startMu.Unlock()
	if e.started {
		return
	}
	e.started = true
	for i := 0; i < Workers; i++ {
		go e.worker()
	}
}

func (e *Engine) worker() {
	for job := range e.jobs {
		e.runJob(job)
		e.inflight.Done()
	}
}

func (e *Engine) runJob(job Job) {
	defer func() {
		if r := recover(); r != nil {
			common.SysErrorf("push job %d/%d panicked: %v", job.ChannelId, job.SiteId, r)
		}
	}()
	unlock := e.lockPair(job.ChannelId, job.SiteId)
	defer unlock()
	if err := e.reconcile(job); err != nil {
		common.SysErrorf("push job channel %d site %d: %v", job.ChannelId, job.SiteId, err)
	}
}

// Enqueue schedules jobs asynchronously.
func (e *Engine) Enqueue(jobs ...Job) {
	e.Start()
	for _, job := range jobs {
		e.inflight.Add(1)
		select {
		case e.jobs <- job:
		default:
			go func(j Job) { e.jobs <- j }(job) // queue full: never block the request
		}
	}
}

// Flush waits until every queued job has finished (tests, graceful shutdown).
func (e *Engine) Flush() {
	e.inflight.Wait()
}

// lockPair serialises work on one (channel, site) pair and returns the unlock function.
func (e *Engine) lockPair(channelId, siteId int) func() {
	key := strconv.Itoa(channelId) + ":" + strconv.Itoa(siteId)
	v, _ := e.locks.LoadOrStore(key, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// RunNow reconciles one pair synchronously (manual retry / re-push) and returns the error.
func (e *Engine) RunNow(job Job) error {
	unlock := e.lockPair(job.ChannelId, job.SiteId)
	defer unlock()
	return e.reconcile(job)
}
