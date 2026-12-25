package main

import (
	"bufio"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

type fakePool struct {
	ln      net.Listener
	algo    string
	seed    string
	submit  chan SubmitParam
	tlsConf *tls.Config
}

func startFakePool(t *testing.T, algo, seed string, useTLS bool) *fakePool {
	t.Helper()
	p := &fakePool{algo: algo, seed: seed, submit: make(chan SubmitParam, 4)}
	var err error
	if useTLS {
		p.tlsConf = testTLSConfig(t)
		p.ln, err = tls.Listen("tcp", "127.0.0.1:0", p.tlsConf)
	} else {
		p.ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		t.Fatal(err)
	}
	go p.serve()
	t.Cleanup(func() { p.ln.Close() })
	return p
}

func (p *fakePool) addr() string { return p.ln.Addr().String() }

func (p *fakePool) serve() {
	for {
		conn, err := p.ln.Accept()
		if err != nil {
			return
		}
		go p.handle(conn)
	}
}

func (p *fakePool) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return
		}
		var req JSONRpcReq
		if err := json.Unmarshal(line, &req); err != nil {
			return
		}
		switch req.Method {
		case "login":
			job := map[string]interface{}{
				"blob":   TEST_BLOB,
				"job_id": "job-1",
				"target": TEST_TARGET,
				"algo":   p.algo,
				"height": 1,
			}
			if p.seed != "" {
				job["seed_hash"] = p.seed
			}
			resp := map[string]interface{}{
				"id":      req.Id,
				"jsonrpc": "2.0",
				"result": map[string]interface{}{
					"id":     "miner-1",
					"status": "OK",
					"job":    job,
				},
			}
			writeJSON(conn, resp)
		case "submit":
			var params SubmitParam
			if req.Params != nil {
				raw, _ := json.Marshal(req.Params)
				_ = json.Unmarshal(raw, &params)
			}
			p.submit <- params
			writeJSON(conn, map[string]interface{}{
				"id":      req.Id,
				"jsonrpc": "2.0",
				"result":  map[string]string{"status": "OK"},
			})
		case "keepalived":
			writeJSON(conn, map[string]interface{}{
				"id":      req.Id,
				"jsonrpc": "2.0",
				"result":  map[string]string{"status": "OK"},
			})
		}
	}
}

func writeJSON(conn net.Conn, v interface{}) {
	b, _ := json.Marshal(v)
	conn.Write(append(b, '\n'))
}

func testTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}}
}

func waitJob(t *testing.T, jobs <-chan *Job) *Job {
	t.Helper()
	select {
	case job := <-jobs:
		return job
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for job")
		return nil
	}
}

func TestFakePoolLoginAndSubmit(t *testing.T) {
	pool := startFakePool(t, "cn-heavy/xhv", "", false)
	jobs := make(chan *Job, 2)
	s, err := NewStratum(pool.addr(), NewAlgorithm("cn-heavy/xhv"), "wallet", "x", jobs, &Stat{}, false, false, nil)
	if err != nil || s == nil {
		t.Fatalf("stratum: %v %v", s, err)
	}
	job := waitJob(t, jobs)
	if job.id != "job-1" || job.algorithm.supportAlgoName() != "cn-heavy/xhv" {
		t.Fatalf("job = %+v", job)
	}

	s.submit(&JobResult{job: job, nonce: 0x01020304, hash: [32]byte{1, 2, 3}})
	select {
	case got := <-pool.submit:
		if got.JobId != "job-1" || got.Nonce != "04030201" {
			t.Fatalf("submit = %+v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for submit")
	}
}

func TestSubmitResponseStringOK(t *testing.T) {
	stat := &Stat{}
	s := &Stratum{stat: stat, jobs: make(chan *Job, 1), rpcid: "miner-1"}
	s.submits.Store(7, &JobResult{job: &Job{id: "job-1"}, submit: time.Now()})

	var rsp JSONRpcRsp
	if err := json.Unmarshal([]byte(`{"id":7,"jsonrpc":"2.0","error":null,"result":"OK"}`), &rsp); err != nil {
		t.Fatal(err)
	}
	if !s.handleRsp(rsp) {
		t.Fatal("string result should be handled")
	}
	if got := atomic.LoadUint32(&stat.submitJobOK); got != 1 {
		t.Fatalf("submitJobOK = %d, want 1", got)
	}
}

func TestParseJobRequiresRandomXSeed(t *testing.T) {
	s := &Stratum{alg: NewAlgorithm("rx/0"), jobs: make(chan *Job, 1), stat: &Stat{}, rpcid: "miner-1"}
	job := &JobReplyData{JobId: "job-1", Blob: TEST_BLOB, Target: TEST_TARGET, Algo: "rx/0"}
	if s.parseJob(job) {
		t.Fatal("RandomX job without seed_hash should be dropped")
	}

	job.SeedHash = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	if !s.parseJob(job) {
		t.Fatal("RandomX job with seed_hash should be accepted")
	}
	got := <-s.jobs
	if got.algorithm.supportAlgoName() != "rx/0" || len(got.seed) != kMaxSeedSize {
		t.Fatalf("job algo=%v seed=%x", got.algorithm.name(), got.seed)
	}
}

func TestFakePoolRejectsUnsupportedAlgo(t *testing.T) {
	pool := startFakePool(t, "rx/arq", "", false)
	jobs := make(chan *Job, 2)
	s, err := NewStratum(pool.addr(), NewAlgorithm("cn/0"), "wallet", "x", jobs, &Stat{}, false, false, nil)
	if err != nil || s == nil {
		t.Fatalf("stratum: %v %v", s, err)
	}
	select {
	case job := <-jobs:
		t.Fatalf("unsupported job should be dropped, got %v", job.algorithm.name())
	case <-time.After(500 * time.Millisecond):
	}
}

func TestFakePoolRandomXJobKeepsSeed(t *testing.T) {
	seed := "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	pool := startFakePool(t, "rx/0", seed, false)
	jobs := make(chan *Job, 2)
	s, err := NewStratum(pool.addr(), NewAlgorithm("cn/0"), "wallet", "x", jobs, &Stat{}, false, false, nil)
	if err != nil || s == nil {
		t.Fatalf("stratum: %v %v", s, err)
	}
	job := waitJob(t, jobs)
	if job.algorithm.supportAlgoName() != "rx/0" {
		t.Fatalf("algo = %v", job.algorithm.name())
	}
	if hex.EncodeToString(job.seed) != seed {
		t.Fatalf("seed = %x, want %s", job.seed, seed)
	}
}

func TestFakePoolTLSURL(t *testing.T) {
	pool := startFakePool(t, "cn/0", "", true)
	jobs := make(chan *Job, 2)
	s, err := NewStratum("stratum+ssl://"+pool.addr(), NewAlgorithm("cn/0"), "wallet", "x", jobs, &Stat{}, false, true, nil)
	if err != nil || s == nil {
		t.Fatalf("tls url stratum: %v %v", s, err)
	}
	job := waitJob(t, jobs)
	if job.algorithm.supportAlgoName() != "cn/0" {
		t.Fatalf("algo = %s", job.algorithm.name())
	}
}

func TestFakePoolTLS(t *testing.T) {
	pool := startFakePool(t, "cn/0", "", true)
	jobs := make(chan *Job, 2)
	s, err := NewStratum(pool.addr(), NewAlgorithm("cn/0"), "wallet", "x", jobs, &Stat{}, true, true, nil)
	if err != nil || s == nil {
		t.Fatalf("tls stratum: %v %v", s, err)
	}
	job := waitJob(t, jobs)
	if job.algorithm.supportAlgoName() != "cn/0" {
		t.Fatalf("algo = %s", job.algorithm.name())
	}
}

func TestPlainDialToTLSPoolFails(t *testing.T) {
	pool := startFakePool(t, "cn/0", "", true)
	jobs := make(chan *Job, 1)
	s, err := NewStratum(pool.addr(), NewAlgorithm("cn/0"), "wallet", "x", jobs, &Stat{}, false, false, nil)
	if err == nil && s != nil {
		select {
		case <-jobs:
			t.Fatal("plain client should not receive a job from a TLS pool")
		case <-time.After(800 * time.Millisecond):
		}
	}
}

func TestTLSWithoutSkipVerifyRejectsSelfSigned(t *testing.T) {
	pool := startFakePool(t, "cn/0", "", true)
	s, err := NewStratum(pool.addr(), NewAlgorithm("cn/0"), "wallet", "x", make(chan *Job, 1), &Stat{}, true, false, nil)
	if err == nil || s != nil {
		t.Fatalf("expected TLS verification failure, stratum=%v err=%v", s, err)
	}
}
