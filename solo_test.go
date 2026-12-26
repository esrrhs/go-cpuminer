package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeDaemon answers the two JSON-RPC methods solo mode uses.
type fakeDaemon struct {
	mu        sync.Mutex
	height    uint64
	block     string
	hashing   string
	diff      uint64
	seed      string
	submitted []string
	calls     int
}

func startFakeDaemon(t *testing.T, d *fakeDaemon) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req soloRPCReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		d.mu.Lock()
		defer d.mu.Unlock()

		var result interface{}
		switch req.Method {
		case "get_block_template":
			d.calls++
			result = map[string]interface{}{
				"blockhashing_blob":  d.hashing,
				"blocktemplate_blob": d.block,
				"difficulty":         d.diff,
				"height":             d.height,
				"prev_hash":          "aa",
				"seed_hash":          d.seed,
				"status":             "OK",
			}
		case "submit_block":
			var params []string
			raw, _ := json.Marshal(req.Params)
			json.Unmarshal(raw, &params)
			d.submitted = append(d.submitted, params...)
			result = map[string]interface{}{"status": "OK"}
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  result,
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newFakeDaemon() *fakeDaemon {
	tmpl := make([]byte, 120)
	for i := range tmpl {
		tmpl[i] = byte(i)
	}
	return &fakeDaemon{
		height:  3831967,
		block:   hex.EncodeToString(tmpl),
		hashing: TEST_BLOB,
		diff:    500,
	}
}

func TestSoloURL(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:18081":            "http://127.0.0.1:18081/json_rpc",
		"http://127.0.0.1:18081":     "http://127.0.0.1:18081/json_rpc",
		"http://127.0.0.1:18081/":    "http://127.0.0.1:18081/json_rpc",
		"https://node.example:18081": "https://node.example:18081/json_rpc",
		"https://node.example/json_rpc": "https://node.example/json_rpc",
	}
	for in, want := range cases {
		got, err := soloURL(in)
		if err != nil || got != want {
			t.Fatalf("soloURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := soloURL(""); err == nil {
		t.Fatal("empty daemon address should fail")
	}
}

func TestSoloJobAndSubmit(t *testing.T) {
	d := newFakeDaemon()
	srv := startFakeDaemon(t, d)

	jobs := make(chan *Job, 4)
	stat := &Stat{}
	s, err := NewSolo([]string{srv.URL}, NewAlgorithm("cn/0"), "wallet", jobs, stat)
	if err != nil {
		t.Fatal(err)
	}

	job := waitJob(t, jobs)
	if job.height != d.height || job.nonceOffset() != soloNoncePos {
		t.Fatalf("job height=%v noncePos=%v", job.height, job.nonceOffset())
	}
	if want := soloTarget(500); job.target != want {
		t.Fatalf("target = %v, want %v", job.target, want)
	}
	if job.algorithm.supportAlgoName() != "cn/0" {
		t.Fatalf("algo = %v", job.algorithm.name())
	}

	s.submit(&JobResult{job: job, nonce: 0x11223344})

	d.mu.Lock()
	submitted := append([]string(nil), d.submitted...)
	d.mu.Unlock()
	if len(submitted) != 1 {
		t.Fatalf("submitted %d blocks, want 1", len(submitted))
	}
	ok, raw := fromHex(submitted[0])
	if !ok {
		t.Fatal("submitted block is not hex")
	}
	_, wantBlock := fromHex(d.block)
	if hex.EncodeToString(raw[:soloNoncePos]) != hex.EncodeToString(wantBlock[:soloNoncePos]) {
		t.Fatal("block prefix changed")
	}
	if got := binary.LittleEndian.Uint32(raw[soloNoncePos:]); got != 0x11223344 {
		t.Fatalf("nonce in block = %#x", got)
	}
	if hex.EncodeToString(raw[soloNoncePos+4:]) != hex.EncodeToString(wantBlock[soloNoncePos+4:]) {
		t.Fatal("block suffix changed")
	}
}

// TestSoloTemplateRotation checks that a new daemon template becomes a new job
// and that the old job keeps the template it was mined on.
func TestSoloTemplateRotation(t *testing.T) {
	d := newFakeDaemon()
	srv := startFakeDaemon(t, d)

	jobs := make(chan *Job, 4)
	s, err := NewSolo([]string{srv.URL}, NewAlgorithm("cn/0"), "wallet", jobs, statOf())
	if err != nil {
		t.Fatal(err)
	}
	first := waitJob(t, jobs)
	firstBlock := d.block

	d.mu.Lock()
	tmpl := make([]byte, 120)
	tmpl[99] = 7
	d.block = hex.EncodeToString(tmpl)
	d.height++
	d.mu.Unlock()

	if err := s.refresh(); err != nil {
		t.Fatal(err)
	}
	second := waitJob(t, jobs)
	if second.id == first.id || second.height != first.height+1 {
		t.Fatalf("second job id=%v height=%v", second.id, second.height)
	}

	// The first job still maps to its own template, so a share found on it is
	// submitted against the old blob rather than the rotated one.
	s.submit(&JobResult{job: first, nonce: 1})

	d.mu.Lock()
	submitted := append([]string(nil), d.submitted...)
	d.mu.Unlock()
	if len(submitted) != 1 {
		t.Fatalf("submitted %d blocks, want 1", len(submitted))
	}
	ok, raw := fromHex(submitted[0])
	okOld, oldBlock := fromHex(firstBlock)
	if !ok || !okOld {
		t.Fatal("submitted block is not hex")
	}
	if hex.EncodeToString(raw) != hex.EncodeToString(oldBlock[:soloNoncePos])+
		"01000000"+hex.EncodeToString(oldBlock[soloNoncePos+4:]) {
		t.Fatal("submitted block should be the template the job was mined on")
	}
}

func statOf() *Stat { return &Stat{} }

// TestSoloBasicAuth checks that the daemon address may carry HTTP credentials.
func TestSoloBasicAuth(t *testing.T) {
	type auth struct{ user, pass string }
	got := make(chan auth, 1)

	d := newFakeDaemon()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		select {
		case got <- auth{user, pass}:
		default:
		}
		var req soloRPCReq
		json.NewDecoder(r.Body).Decode(&req)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]interface{}{
				"blockhashing_blob":  d.hashing,
				"blocktemplate_blob": d.block,
				"difficulty":         d.diff,
				"height":             d.height,
				"seed_hash":          d.seed,
				"status":             "OK",
			},
		})
	}))
	defer srv.Close()

	url := strings.Replace(srv.URL, "http://", "http://user:secret@", 1)
	if _, err := NewSolo([]string{url}, NewAlgorithm("cn/0"), "wallet", make(chan *Job, 1), &Stat{}); err != nil {
		t.Fatal(err)
	}
	select {
	case a := <-got:
		if a.user != "user" || a.pass != "secret" {
			t.Fatalf("basic auth = %v/%v", a.user, a.pass)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no request reached the fake daemon")
	}
}

// TestSoloSkipsDeadNodeAtStartup checks that a node returning HTTP 500 is
// skipped and the next daemon in the list serves the template.
func TestSoloSkipsDeadNodeAtStartup(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()

	d := newFakeDaemon()
	good := startFakeDaemon(t, d)

	jobs := make(chan *Job, 4)
	s, err := NewSolo([]string{bad.URL, good.URL}, NewAlgorithm("cn/0"), "wallet", jobs, statOf())
	if err != nil {
		t.Fatal(err)
	}
	job := waitJob(t, jobs)
	if job.height != d.height {
		t.Fatalf("job height = %v, want %v", job.height, d.height)
	}
	if got, want := s.currentURL(), good.URL+"/json_rpc"; got != want {
		t.Fatalf("current node = %v, want %v", got, want)
	}
}

// TestSoloSwitchesNodeAfterFailure checks runtime failover: the node that
// served the first template starts returning 500, the next refresh moves to the
// second daemon and the block is submitted there.
func TestSoloSwitchesNodeAfterFailure(t *testing.T) {
	var failFirst int32
	firstDaemon := newFakeDaemon()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.LoadInt32(&failFirst) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      "0",
			"result": map[string]interface{}{
				"blockhashing_blob":  firstDaemon.hashing,
				"blocktemplate_blob": firstDaemon.block,
				"difficulty":         firstDaemon.diff,
				"height":             firstDaemon.height,
				"seed_hash":          firstDaemon.seed,
				"status":             "OK",
			},
		})
	}))
	defer first.Close()

	secondDaemon := newFakeDaemon()
	secondDaemon.height++
	tmpl := make([]byte, 120)
	tmpl[99] = 9
	secondDaemon.block = hex.EncodeToString(tmpl)
	second := startFakeDaemon(t, secondDaemon)

	jobs := make(chan *Job, 4)
	s, err := NewSolo([]string{first.URL, second.URL}, NewAlgorithm("cn/0"), "wallet", jobs, statOf())
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, jobs)
	if got, want := s.currentURL(), first.URL+"/json_rpc"; got != want {
		t.Fatalf("current node = %v, want %v", got, want)
	}

	atomic.StoreInt32(&failFirst, 1)
	if err := s.refresh(); err != nil {
		t.Fatal(err)
	}
	job := waitJob(t, jobs)
	if job.height != secondDaemon.height {
		t.Fatalf("job height = %v, want %v", job.height, secondDaemon.height)
	}
	if got, want := s.currentURL(), second.URL+"/json_rpc"; got != want {
		t.Fatalf("current node = %v, want %v", got, want)
	}

	s.submit(&JobResult{job: job, nonce: 0x55667788})
	secondDaemon.mu.Lock()
	submitted := len(secondDaemon.submitted)
	secondDaemon.mu.Unlock()
	if submitted != 1 {
		t.Fatalf("second daemon got %d blocks, want 1", submitted)
	}
}

func TestSoloRejectsMissingTemplate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req soloRPCReq
		json.NewDecoder(r.Body).Decode(&req)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   map[string]interface{}{"code": -1, "message": "no template"},
		})
	}))
	defer srv.Close()

	if _, err := NewSolo([]string{srv.URL}, NewAlgorithm("cn/0"), "wallet", make(chan *Job, 1), &Stat{}); err == nil {
		t.Fatal("a daemon error should fail startup")
	}
}
