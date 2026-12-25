package main

import (
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/esrrhs/gohome/common"
	"github.com/esrrhs/gohome/loggo"
)

const (
	reconnectMinDelay = time.Second
	reconnectMaxDelay = 60 * time.Second
	// failoverStableSession is how long a connection has to survive before the
	// backoff is lowered back to its minimum. Without it a pool that accepts
	// the login and drops the link immediately would be dialled every second
	// forever.
	failoverStableSession = 30 * time.Second
	// failoverMaxFails is the number of consecutive failures on one pool (dial
	// errors or rejected shares) before the next server in the list is tried.
	failoverMaxFails = 3
)

// poolHooks lets Failover watch the client it currently owns. Clients report a
// dead connection through onLost and every share verdict through
// onShareResult, so a pool that rejects everything is replaced as well.
type poolHooks struct {
	onLost        func(error)
	onShareResult func(bool)
}

// splitServers splits a comma separated -server value into pool addresses.
func splitServers(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// describeConnErr separates "the pool hung up" from "the network failed" in
// the reconnect log, which is the first thing needed when a long run dies.
func describeConnErr(err error) string {
	if errors.Is(err, io.EOF) {
		return "pool closed the connection"
	}
	return "network error: " + err.Error()
}

// Failover owns the pool connection: it keeps one client at a time, retries
// with exponential backoff after a loss and moves on to the next server after
// repeated failures.
type Failover struct {
	servers []string
	create  func(string, *poolHooks) (poolClient, error)

	minDelay time.Duration
	maxDelay time.Duration

	hooks *poolHooks
	lost  chan error
	stop  chan struct{}
	once  sync.Once

	mu      sync.RWMutex
	cur     poolClient
	curName string
	rejects int
	pools   int32
	// forceSwitch is set when a rejection streak, not a broken connection, is
	// the reason the current pool has to go: the next loss event then switches
	// servers instead of redialling the same one.
	forceSwitch atomic.Bool
}

// NewFailover starts the reconnect loop. It returns without a live connection
// when every server is down: the loop keeps retrying with exponential backoff
// instead of killing the miner.
func NewFailover(servers []string, create func(string, *poolHooks) (poolClient, error)) (*Failover, error) {
	return newFailover(servers, create, reconnectMinDelay, reconnectMaxDelay)
}

func newFailover(servers []string, create func(string, *poolHooks) (poolClient, error),
	minDelay time.Duration, maxDelay time.Duration) (*Failover, error) {
	if len(servers) == 0 {
		return nil, errors.New("no pool server configured")
	}
	if minDelay <= 0 {
		minDelay = reconnectMinDelay
	}
	if maxDelay < minDelay {
		maxDelay = minDelay
	}

	f := &Failover{
		servers:  servers,
		create:   create,
		minDelay: minDelay,
		maxDelay: maxDelay,
		lost:     make(chan error, 1),
		stop:     make(chan struct{}),
	}
	f.hooks = &poolHooks{
		onLost:        f.reportLost,
		onShareResult: f.shareResult,
	}

	go f.supervise()

	return f, nil
}

// reportLost wakes the supervisor. The send never blocks: the listener must be
// free to exit even when the supervisor is busy.
func (f *Failover) reportLost(err error) {
	select {
	case f.lost <- err:
	default:
	}
}

// shareResult drops the current pool after failoverMaxFails rejected shares in
// a row. Closing the connection unblocks the client's read loop, which reports
// the loss and lets the supervisor move on.
func (f *Failover) shareResult(ok bool) {
	f.mu.Lock()
	if ok {
		f.rejects = 0
		f.mu.Unlock()
		return
	}
	f.rejects++
	fails := f.rejects
	f.mu.Unlock()

	if fails >= failoverMaxFails {
		f.forceSwitch.Store(true)
		loggo.Warn("Failover %v consecutive shares rejected, dropping %v", fails, f.currentName())
		f.drop()
	}
}

func (f *Failover) drop() {
	f.mu.RLock()
	p := f.cur
	f.mu.RUnlock()
	if p == nil {
		return
	}
	// Closing the connection unblocks the client's read loop, which reports the
	// loss. Reporting it here as well would leave a stale event in the channel
	// that the supervisor would later mistake for a loss of the next pool.
	p.Close()
}

func (f *Failover) setCurrent(p poolClient, server string) {
	f.mu.Lock()
	f.cur = p
	f.curName = server
	f.rejects = 0
	f.mu.Unlock()
	f.forceSwitch.Store(false)
	atomic.AddInt32(&f.pools, 1)
}

func (f *Failover) clearCurrent() {
	f.mu.Lock()
	f.cur = nil
	f.mu.Unlock()
}

func (f *Failover) currentName() string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.curName
}

// supervise is the only goroutine that creates clients, so the backoff state
// needs no locking.
func (f *Failover) supervise() {
	defer common.CrashLog()

	idx := 0
	fails := 0
	delay := f.minDelay

	for {
		server := f.servers[idx]
		start := time.Now()
		p, err := f.create(server, f.hooks)
		if err == nil {
			f.setCurrent(p, server)
			loggo.Info("Failover mining on %v (%d server(s) configured)", server, len(f.servers))
			select {
			case err := <-f.lost:
				f.clearCurrent()
				loggo.Warn("Failover lost %v after %v: %v", server, time.Since(start).Round(time.Second), describeConnErr(err))
				switch {
				case f.forceSwitch.Swap(false):
					// The rejection streak is already the evidence needed to move
					// on, so this counts as a full round of failures.
					fails = failoverMaxFails
				case time.Since(start) >= failoverStableSession:
					delay = f.minDelay
					fails = 0
				default:
					fails++
				}
			case <-f.stop:
				f.clearCurrent()
				return
			}
		} else {
			loggo.Error("Failover connect %v fail %v", server, err)
			fails++
		}

		if fails >= failoverMaxFails {
			fails = 0
			delay = f.minDelay
			if len(f.servers) > 1 {
				idx = (idx + 1) % len(f.servers)
				loggo.Warn("Failover switching to %v", f.servers[idx])
			} else {
				loggo.Warn("Failover %v failed %d times in a row, retrying in %v", server, failoverMaxFails, delay)
			}
		}

		select {
		case <-time.After(delay):
		case <-f.stop:
			return
		}
		delay = nextReconnectDelay(delay, f.maxDelay)
	}
}

func nextReconnectDelay(d time.Duration, max time.Duration) time.Duration {
	d *= 2
	if d > max {
		return max
	}
	return d
}

func (f *Failover) hb() {
	f.mu.RLock()
	p := f.cur
	f.mu.RUnlock()
	if p != nil {
		p.hb()
	}
}

func (f *Failover) submit(jr *JobResult) {
	f.mu.RLock()
	p := f.cur
	f.mu.RUnlock()
	if p == nil {
		if jr != nil && jr.job != nil {
			loggo.Warn("Failover no pool connected, drop share %v", jr.job.id)
		}
		return
	}
	p.submit(jr)
}

// Close stops the reconnect loop and closes the live connection. Worker
// goroutines are owned by Miner, not by the pool.
func (f *Failover) Close() {
	f.once.Do(func() {
		close(f.stop)
		f.mu.RLock()
		p := f.cur
		f.mu.RUnlock()
		if p != nil {
			p.Close()
		}
	})
}
