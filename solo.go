package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/esrrhs/gohome/loggo"
)

const (
	// soloNoncePos is where the Monero block header keeps its 4-byte nonce.
	// The hashing blob is: major(1) minor(1) timestamp(varint, 5) prev_id(32)
	// nonce(4) merkle_root(32) = 76 bytes, so the nonce starts at offset 39.
	soloNoncePos = 39
	// soloPollInterval is how often the daemon template is refetched. Monerod
	// rotates the template when new transactions arrive, and mining a stale
	// template wastes work, so it matches the interval pools use for new jobs.
	soloPollInterval = 30 * time.Second
	// soloMaxTemplates bounds the job-to-template map. Only jobs younger than a
	// couple of polls can still produce a valid block.
	soloMaxTemplates = 8
)

// soloTemplate is one get_block_template answer, reduced to what mining needs.
type soloTemplate struct {
	blockHashing string
	block        string
	height       uint64
	diff         uint64
	seed         string
}

// Solo mines directly against a Monero daemon: it gets a block template, turns
// it into a job for the normal worker path, and submits the finished block with
// submit_block instead of a share. The daemon builds the coinbase and pays the
// wallet passed with -user, so no pool is involved.
type Solo struct {
	// urls holds every configured daemon; urlIdx is the one currently used.
	// A failed RPC rotates to the next node, so a single dead or lagging node
	// does not stop solo mining.
	urls   []string
	urlIdx int
	algo   *Algorithm
	wallet string
	jobs   chan *Job
	stat   *Stat
	client *http.Client

	mu        sync.Mutex
	tmpl      *soloTemplate
	templates map[string]*soloTemplate
	lastPoll  time.Time

	exit atomic.Bool
}

func NewSolo(servers []string, alg *Algorithm, wallet string, jobs chan *Job, stat *Stat) (*Solo, error) {
	if wallet == "" {
		return nil, errors.New("solo mode requires -user wallet address")
	}
	if len(servers) == 0 {
		return nil, errors.New("solo mode requires -server daemon address")
	}
	var urls []string
	for _, server := range servers {
		u, err := soloURL(server)
		if err != nil {
			return nil, err
		}
		urls = append(urls, u)
	}
	s := &Solo{
		urls:      urls,
		algo:      alg,
		wallet:    wallet,
		jobs:      jobs,
		stat:      stat,
		client:    &http.Client{Timeout: 30 * time.Second},
		templates: make(map[string]*soloTemplate),
	}
	// refresh rotates through the node list on failure, so the first reachable
	// daemon wins and a dead one is skipped.
	if err := s.refresh(); err != nil {
		return nil, err
	}
	loggo.Info("Solo connected to %v", s.currentURL())
	return s, nil
}

// soloURL normalises the -server value of solo mode. A bare host:port is taken
// as http, and /json_rpc is appended when the URL has no path.
func soloURL(server string) (string, error) {
	raw := strings.TrimSpace(server)
	if raw == "" {
		return "", errors.New("solo mode requires -server daemon address")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	raw = strings.TrimSuffix(raw, "/")
	if !strings.HasSuffix(raw, "/json_rpc") {
		raw += "/json_rpc"
	}
	return raw, nil
}

type soloRPCReq struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      string      `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params"`
}

type soloRPCErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type soloRPCResp struct {
	Result json.RawMessage `json:"result"`
	Error  *soloRPCErr     `json:"error"`
}

type soloBlockTemplate struct {
	BlockhashingBlob  string `json:"blockhashing_blob"`
	BlocktemplateBlob string `json:"blocktemplate_blob"`
	Difficulty        uint64 `json:"difficulty"`
	Height            uint64 `json:"height"`
	PrevHash          string `json:"prev_hash"`
	SeedHash          string `json:"seed_hash"`
	Status            string `json:"status"`
}

type soloSubmitResult struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func (s *Solo) currentURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.urls[s.urlIdx]
}

// rotate moves to the next daemon after url failed. Another goroutine may have
// rotated already, in which case the current choice is kept.
func (s *Solo) rotate(url string, cause error) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.urls) == 1 {
		return s.urls[0]
	}
	if s.urls[s.urlIdx] == url {
		s.urlIdx = (s.urlIdx + 1) % len(s.urls)
	}
	next := s.urls[s.urlIdx]
	loggo.Warn("Solo node %v failed (%v), switching to %v", url, cause, next)
	return next
}

// call posts one JSON-RPC request. With several daemons configured a failed
// call is retried once per remaining node, and the working node stays selected
// for the next call.
func (s *Solo) call(method string, params interface{}, out interface{}) error {
	body, err := json.Marshal(soloRPCReq{JSONRPC: "2.0", ID: "0", Method: method, Params: params})
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < len(s.urls); attempt++ {
		url := s.currentURL()
		err := s.post(url, body, method, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if len(s.urls) == 1 {
			break
		}
		s.rotate(url, err)
	}
	return lastErr
}

func (s *Solo) post(url string, body []byte, method string, out interface{}) error {
	resp, err := s.client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: http %d", method, resp.StatusCode)
	}

	var rsp soloRPCResp
	if err := json.Unmarshal(raw, &rsp); err != nil {
		return fmt.Errorf("%s: bad response %s", method, raw)
	}
	if rsp.Error != nil {
		return fmt.Errorf("%s: %s", method, rsp.Error.Message)
	}
	if out != nil {
		if err := json.Unmarshal(rsp.Result, out); err != nil {
			return fmt.Errorf("%s: bad result %s", method, raw)
		}
	}
	return nil
}

// refresh fetches a template and pushes a job when the daemon moved on. A
// changed template blob means new transactions were added, which restarts the
// nonce search just like a pool job would.
func (s *Solo) refresh() error {
	var res soloBlockTemplate
	err := s.call("get_block_template", map[string]interface{}{
		"wallet_address": s.wallet,
		"reserve_size":   0,
	}, &res)
	if err != nil {
		return err
	}
	if res.BlockhashingBlob == "" || res.BlocktemplateBlob == "" {
		return errors.New("get_block_template returned no blob")
	}

	t := &soloTemplate{
		blockHashing: res.BlockhashingBlob,
		block:        res.BlocktemplateBlob,
		height:       res.Height,
		diff:         res.Difficulty,
		seed:         res.SeedHash,
	}

	s.mu.Lock()
	s.lastPoll = time.Now()
	changed := s.tmpl == nil || s.tmpl.block != t.block
	s.tmpl = t
	s.mu.Unlock()

	if !changed {
		return nil
	}
	return s.pushJob(t)
}

func (s *Solo) pushJob(t *soloTemplate) error {
	job := &Job{}
	job.id = fmt.Sprintf("%d", t.height)
	job.algorithm = s.algo
	job.height = t.height
	job.noncePos = soloNoncePos

	if !job.setBlob(t.blockHashing) {
		return fmt.Errorf("bad blockhashing_blob at height %d", t.height)
	}
	if s.algo != nil && s.algo.family() == RANDOM_X {
		if !job.setSeedHash(t.seed) {
			return fmt.Errorf("block template at height %d has no usable seed_hash", t.height)
		}
	}
	job.target = soloTarget(t.diff)
	job.diff = t.diff

	s.mu.Lock()
	s.templates[job.id] = t
	if len(s.templates) > soloMaxTemplates {
		for id := range s.templates {
			if id != job.id {
				delete(s.templates, id)
				break
			}
		}
	}
	s.mu.Unlock()

	select {
	case s.jobs <- job:
	default:
		loggo.Warn("Solo job channel full, drop height %v", t.height)
	}
	loggo.Info("Solo job height=%v diff=%v target=%v", job.height, job.diff, job.target)
	return nil
}

// soloTarget converts a Monero difficulty into the top-64-bit target the
// worker compares against: target = 2^64 / difficulty.
func soloTarget(diff uint64) uint64 {
	if diff == 0 {
		return ^uint64(0)
	}
	t := ^uint64(0) / diff
	if t == 0 {
		return 1
	}
	return t
}

func (s *Solo) hb() {
	if s.exit.Load() {
		return
	}
	s.mu.Lock()
	last := s.lastPoll
	s.mu.Unlock()
	if time.Since(last) < soloPollInterval {
		return
	}
	if err := s.refresh(); err != nil {
		loggo.Error("Solo refresh fail %v", err)
	}
}

// submit writes the found nonce into the template the job was mined on and
// hands the finished block to the daemon. The previous template is not used:
// if the daemon already rotated it the block would be stale, so the job id is
// looked up explicitly.
func (s *Solo) submit(jr *JobResult) {
	if jr == nil || jr.job == nil {
		return
	}

	atomic.AddUint32(&s.stat.submitJob, 1)

	s.mu.Lock()
	t := s.templates[jr.job.id]
	s.mu.Unlock()
	if t == nil {
		atomic.AddUint32(&s.stat.submitJobFail, 1)
		loggo.Warn("Solo block for unknown job %v, drop", jr.job.id)
		return
	}

	block, err := soloBlockWithNonce(t.block, uint32(jr.nonce))
	if err != nil {
		atomic.AddUint32(&s.stat.submitJobFail, 1)
		loggo.Error("Solo block build fail %v", err)
		return
	}

	var res soloSubmitResult
	if err := s.call("submit_block", []string{block}, &res); err != nil {
		atomic.AddUint32(&s.stat.submitJobFail, 1)
		loggo.Error("Solo submit_block fail height=%v nonce=%v %v", t.height, uint32(jr.nonce), err)
		return
	}
	atomic.AddUint32(&s.stat.submitJobOK, 1)
	loggo.Warn("Solo block submitted height=%v nonce=%v status=%v", t.height, uint32(jr.nonce), res.Status)

	// A block changes the height, so stop mining the old template right away.
	if err := s.refresh(); err != nil {
		loggo.Error("Solo refresh after block fail %v", err)
	}
}

func soloBlockWithNonce(blockHex string, nonce uint32) (string, error) {
	ok, raw := fromHex(blockHex)
	if !ok {
		return "", errors.New("block blob is not hex")
	}
	if len(raw) < soloNoncePos+4 {
		return "", fmt.Errorf("block blob is %d bytes, shorter than the nonce offset", len(raw))
	}
	binary.LittleEndian.PutUint32(raw[soloNoncePos:], nonce)
	return hex.EncodeToString(raw), nil
}

func (s *Solo) Close() {
	s.exit.Store(true)
}
