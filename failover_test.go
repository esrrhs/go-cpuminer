package main

import (
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSplitServers(t *testing.T) {
	got := splitServers(" a:1, b:2 ,, c:3 ")
	want := []string{"a:1", "b:2", "c:3"}
	if len(got) != len(want) {
		t.Fatalf("splitServers = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("splitServers = %v, want %v", got, want)
		}
	}
	if len(splitServers("")) != 0 {
		t.Fatal("empty value should not produce a server")
	}
}

// TestFailoverSkipsDeadPool covers the phase 11 acceptance case: the first
// pool refuses the connection and the second one serves the job.
func TestFailoverSkipsDeadPool(t *testing.T) {
	pool := startFakePool(t, "cn/0", "", false)

	dead, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadAddr := dead.Addr().String()
	dead.Close()

	jobs := make(chan *Job, 2)
	stat := &Stat{}
	f, err := newFailover([]string{deadAddr, pool.addr()}, func(server string, hooks *poolHooks) (poolClient, error) {
		return NewStratum(server, NewAlgorithm("cn/0"), "wallet", "x", jobs, stat, false, false, hooks)
	}, 5*time.Millisecond, 20*time.Millisecond, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	job := waitJob(t, jobs)
	if job.id != "job-1" || job.algorithm.supportAlgoName() != "cn/0" {
		t.Fatalf("job = %+v", job)
	}
	if name := f.currentName(); name != pool.addr() {
		t.Fatalf("failover stayed on %v, want %v", name, pool.addr())
	}
}

// TestFailoverRetriesAfterAllPoolsDown checks the exponential backoff path:
// with every pool down the loop keeps retrying and picks the pool up once it
// comes back.
func TestFailoverRetriesAfterAllPoolsDown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	jobs := make(chan *Job, 2)
	f, err := newFailover([]string{addr}, func(server string, hooks *poolHooks) (poolClient, error) {
		return NewStratum(server, NewAlgorithm("cn/0"), "wallet", "x", jobs, &Stat{}, false, false, hooks)
	}, 5*time.Millisecond, 10*time.Millisecond, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Let a few failed rounds pass before the pool appears.
	time.Sleep(100 * time.Millisecond)

	ln2, err := net.Listen("tcp", addr)
	if err != nil {
		t.Skipf("cannot reuse %v: %v", addr, err)
	}
	p := &fakePool{ln: ln2, algo: "cn/0", submit: make(chan SubmitParam, 4)}
	go p.serve()
	t.Cleanup(func() { ln2.Close() })

	job := waitJob(t, jobs)
	if job.id != "job-1" {
		t.Fatalf("job = %+v", job)
	}
}

type stubPool struct {
	server string
	hooks  *poolHooks
	closed int32
}

func (s *stubPool) hb()             {}
func (s *stubPool) submit(*JobResult) {}
func (s *stubPool) Close() {
	if atomic.CompareAndSwapInt32(&s.closed, 0, 1) {
		s.hooks.onLost(errors.New("client closed"))
	}
}

// TestFailoverDropsPoolAfterRejections checks that three consecutive rejected
// shares make the miner leave a pool, and that an accepted share resets the
// streak.
func TestFailoverDropsPoolAfterRejections(t *testing.T) {
	connected := make(chan string, 4)
	var mu sync.Mutex
	pools := map[string]*stubPool{}
	create := func(server string, hooks *poolHooks) (poolClient, error) {
		p := &stubPool{server: server, hooks: hooks}
		mu.Lock()
		pools[server] = p
		mu.Unlock()
		connected <- server
		return p, nil
	}

	f, err := newFailover([]string{"a:1", "b:2"}, create, 5*time.Millisecond, 10*time.Millisecond, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if got := <-connected; got != "a:1" {
		t.Fatalf("first pool = %v, want a:1", got)
	}
	waitFor(t, func() bool { return f.currentName() == "a:1" })

	// Two rejections and an acceptance must not count as a streak.
	f.hooks.onShareResult(false)
	f.hooks.onShareResult(false)
	f.hooks.onShareResult(true)
	f.hooks.onShareResult(false)
	f.hooks.onShareResult(false)
	select {
	case got := <-connected:
		t.Fatalf("pool switched after a non-consecutive streak: %v", got)
	case <-time.After(50 * time.Millisecond):
	}

	f.hooks.onShareResult(false)
	select {
	case got := <-connected:
		if got != "b:2" {
			t.Fatalf("second pool = %v, want b:2", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pool was not dropped after three consecutive rejections")
	}

	mu.Lock()
	defer mu.Unlock()
	if pools["a:1"] == nil || atomic.LoadInt32(&pools["a:1"].closed) != 1 {
		t.Fatal("the rejecting pool should be closed")
	}
}

// TestFailoverReconnectsWhenPoolGoesSilent covers the phase 14 watchdog: a
// pool that keeps the connection open but stops sending jobs is dropped after
// the timeout and dialled again, while a pool that keeps sending jobs is left
// alone.
func TestFailoverReconnectsWhenPoolGoesSilent(t *testing.T) {
	connected := make(chan string, 8)
	create := func(server string, hooks *poolHooks) (poolClient, error) {
		p := &stubPool{server: server, hooks: hooks}
		connected <- server
		return p, nil
	}

	timeout := 80 * time.Millisecond
	f, err := newFailover([]string{"a:1"}, create, 5*time.Millisecond, 10*time.Millisecond, timeout)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if got := <-connected; got != "a:1" {
		t.Fatalf("first pool = %v, want a:1", got)
	}
	waitFor(t, func() bool { return f.currentName() == "a:1" })

	// Job updates arriving faster than the timeout keep the connection alive.
	deadline := time.Now().Add(3 * timeout)
	for time.Now().Before(deadline) {
		f.hooks.onJob()
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case got := <-connected:
		t.Fatalf("pool reconnected while jobs kept arriving: %v", got)
	case <-time.After(30 * time.Millisecond):
	}

	// Once the updates stop, the watchdog drops the connection and redials.
	select {
	case got := <-connected:
		if got != "a:1" {
			t.Fatalf("reconnected to %v, want a:1", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watchdog did not reconnect after the pool went silent")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}
