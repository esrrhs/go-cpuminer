package main

import (
	"bufio"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/esrrhs/gohome/common"
	"github.com/esrrhs/gohome/loggo"
)

// btcJob is one mining.notify payload from a Bitcoin Stratum pool.
type btcJob struct {
	id       string
	prevhash string
	coinb1   string
	coinb2   string
	version  string
	nbits    string
	ntime    string
	branches []string
}

type btcResponse struct {
	result json.RawMessage
	err    error
}

// BStratum speaks Bitcoin Stratum (subscribe/authorize/notify/submit), used by
// GhostRider and other non-CryptoNote pools. stratum.go stays CryptoNote-only.
type BStratum struct {
	pool          string
	alg           *Algorithm
	user          string
	pass          string
	agent         string
	jobs          chan *Job
	stat          *Stat
	tlsOn         bool
	tlsSkipVerify bool

	conn   net.Conn
	reader *bufio.Reader

	writeLock sync.Mutex
	stateLock sync.Mutex
	pending   map[int]chan btcResponse
	sequence  int

	extranonce1 string
	en2Size     int
	diff        float64
	job         *btcJob
}

func NewBStratum(pool string, alg *Algorithm, user string, pass string, jobs chan *Job, stat *Stat, tlsOn bool, tlsSkipVerify bool) (*BStratum, error) {
	b := &BStratum{
		pool:          pool,
		alg:           alg,
		user:          user,
		pass:          pass,
		agent:         "go-cpuminer/" + GetVersionInfo(),
		jobs:          jobs,
		stat:          stat,
		tlsOn:         tlsOn,
		tlsSkipVerify: tlsSkipVerify,
		pending:       make(map[int]chan btcResponse),
		sequence:      1,
	}

	if err := b.Reconnect(); err != nil {
		loggo.Error("BStratum New fail %v %v", pool, err)
		return nil, err
	}

	go b.listen()

	loggo.Info("BStratum New ok")
	return b, nil
}

func (b *BStratum) Reconnect() error {
	loggo.Info("BStratum New start Using user %v pool %v", b.user, b.pool)

	if b.conn != nil {
		b.conn.Close()
	}

	addr, err := parsePoolAddr(b.pool, b.tlsOn)
	if err != nil {
		return err
	}

	var conn net.Conn
	if addr.tls {
		if b.tlsSkipVerify {
			loggo.Warn("BStratum TLS certificate verification disabled for %v", addr.hostPort)
		}
		conn, err = tls.Dial("tcp", addr.hostPort, &tls.Config{
			ServerName:         addr.host,
			InsecureSkipVerify: b.tlsSkipVerify,
			MinVersion:         tls.VersionTLS12,
		})
	} else {
		conn, err = net.Dial("tcp", addr.hostPort)
	}
	if err != nil {
		loggo.Error("BStratum Dial fail %v %v", addr.hostPort, err)
		return err
	}

	b.conn = conn
	b.reader = bufio.NewReader(conn)
	loggo.Info("BStratum pool connect ok %v->%v", conn.LocalAddr(), conn.RemoteAddr())

	if err := b.handshake(); err != nil {
		b.conn.Close()
		return err
	}
	return nil
}

func (b *BStratum) handshake() error {
	id := b.nextID()
	if err := b.write("mining.subscribe", id, []interface{}{b.agent}); err != nil {
		return err
	}
	res, err := b.readSync(id)
	if err != nil {
		return err
	}

	// [[["mining.set_difficulty", "id"], ...], "extranonce1", extranonce2_size]
	var sub []json.RawMessage
	if err := json.Unmarshal(res, &sub); err != nil || len(sub) < 3 {
		return fmt.Errorf("bad subscribe result %s", res)
	}
	if err := json.Unmarshal(sub[1], &b.extranonce1); err != nil {
		return fmt.Errorf("bad extranonce1 %s", sub[1])
	}
	if err := json.Unmarshal(sub[2], &b.en2Size); err != nil || b.en2Size <= 0 {
		return fmt.Errorf("bad extranonce2 size %s", sub[2])
	}

	id = b.nextID()
	if err := b.write("mining.authorize", id, []interface{}{b.user, b.pass}); err != nil {
		return err
	}
	res, err = b.readSync(id)
	if err != nil {
		return err
	}
	var ok bool
	if err := json.Unmarshal(res, &ok); err != nil || !ok {
		return fmt.Errorf("authorize rejected %s", res)
	}
	return nil
}

func (b *BStratum) listen() {
	defer common.CrashLog()
	loggo.Info("BStratum Starting Listener")

	for {
		line, err := b.reader.ReadString('\n')
		if err != nil {
			loggo.Error("BStratum Connection lost %v", err)
			time.Sleep(time.Second)
			if err := b.Reconnect(); err != nil {
				time.Sleep(5 * time.Second)
			}
			continue
		}

		loggo.Debug("BStratum recv %v", strings.TrimSpace(line))

		var rsp struct {
			Id     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &rsp); err != nil {
			loggo.Error("BStratum Unmarshal fail %v", line)
			continue
		}

		if rsp.Method != "" {
			if err := b.handle(rsp.Method, rsp.Params); err != nil {
				loggo.Error("BStratum handle %v fail %v", rsp.Method, err)
			}
			continue
		}

		if len(rsp.Error) > 0 && string(rsp.Error) != "null" {
			b.deliver(rsp.Id, btcResponse{err: fmt.Errorf("rpc error %s", rsp.Error)})
		} else {
			b.deliver(rsp.Id, btcResponse{result: rsp.Result})
		}
	}
}

func (b *BStratum) deliver(id int, r btcResponse) {
	b.stateLock.Lock()
	ch := b.pending[id]
	delete(b.pending, id)
	b.stateLock.Unlock()
	if ch != nil {
		ch <- r
	}
}

func (b *BStratum) handle(method string, params json.RawMessage) error {
	switch method {
	case "mining.set_difficulty":
		var p []float64
		if err := json.Unmarshal(params, &p); err != nil || len(p) == 0 {
			return fmt.Errorf("bad difficulty %s", params)
		}
		b.stateLock.Lock()
		b.diff = p[0]
		cur := b.job
		b.stateLock.Unlock()
		loggo.Info("BStratum set difficulty %v", p[0])
		// Rebuild the current job so the new difficulty takes effect even if
		// set_difficulty arrives after mining.notify.
		if cur != nil {
			if job, err := b.buildJob(cur); err == nil {
				select {
				case b.jobs <- job:
				default:
					loggo.Warn("BStratum job channel full, drop %v", job.id)
				}
			}
		}
	case "mining.notify":
		return b.handleNotify(params)
	}
	return nil
}

func (b *BStratum) handleNotify(params json.RawMessage) error {
	var p []json.RawMessage
	if err := json.Unmarshal(params, &p); err != nil || len(p) < 9 {
		return fmt.Errorf("bad notify %s", params)
	}

	j := &btcJob{}
	for i, dst := range []*string{&j.id, &j.prevhash, &j.coinb1, &j.coinb2} {
		if err := json.Unmarshal(p[i], dst); err != nil {
			return fmt.Errorf("bad notify field %d", i)
		}
	}
	if err := json.Unmarshal(p[4], &j.branches); err != nil {
		return fmt.Errorf("bad merkle branches")
	}
	for i, dst := range []*string{&j.version, &j.nbits, &j.ntime} {
		if err := json.Unmarshal(p[5+i], dst); err != nil {
			return fmt.Errorf("bad notify field %d", i+5)
		}
	}

	b.stateLock.Lock()
	b.job = j
	b.stateLock.Unlock()

	job, err := b.buildJob(j)
	if err != nil {
		return err
	}

	select {
	case b.jobs <- job:
	default:
		loggo.Warn("BStratum job channel full, drop %v", j.id)
	}
	return nil
}

func (b *BStratum) buildJob(bj *btcJob) (*Job, error) {
	b.stateLock.Lock()
	en1, en2Size, diff := b.extranonce1, b.en2Size, b.diff
	b.stateLock.Unlock()

	en2 := strings.Repeat("0", en2Size*2)

	ok, coinbase := fromHex(bj.coinb1 + en1 + en2 + bj.coinb2)
	if !ok {
		return nil, fmt.Errorf("bad coinbase")
	}
	root := sha256d(coinbase)
	for _, branch := range bj.branches {
		ok, raw := fromHex(branch)
		if !ok || len(raw) != 32 {
			return nil, fmt.Errorf("bad merkle branch %v", branch)
		}
		root = sha256d(append(root, raw...))
	}

	version, ok1 := hexUint32(bj.version)
	ntime, ok2 := hexUint32(bj.ntime)
	nbits, ok3 := hexUint32(bj.nbits)
	if !ok1 || !ok2 || !ok3 {
		return nil, fmt.Errorf("bad header fields")
	}
	ok, prev := fromHex(bj.prevhash)
	if !ok || len(prev) != 32 {
		return nil, fmt.Errorf("bad prevhash")
	}
	var header [80]byte
	binary.LittleEndian.PutUint32(header[0:], version)
	for i := 0; i < 32; i++ {
		header[4+i] = prev[31-i]
	}
	copy(header[36:], root)
	binary.LittleEndian.PutUint32(header[68:], ntime)
	binary.LittleEndian.PutUint32(header[72:], nbits)

	job := &Job{}
	job.id = bj.id
	job.algorithm = b.alg
	job.noncePos = 76
	if !job.setBlob(hex.EncodeToString(header[:])) {
		return nil, fmt.Errorf("set blob fail")
	}

	// Bitcoin difficulty 1 target is 0xffff * 2^208. Comparing the top 64
	// bits of the hash (sum[24:] as little endian) uses the same value
	// shifted down by 2^192, i.e. 0xffff * 2^16 / difficulty.
	job.target = btcTarget(diff)
	job.diff = toDiff(job.target)
	return job, nil
}

func btcTarget(diff float64) uint64 {
	if diff <= 0 {
		return ^uint64(0)
	}
	t := 4294901760.0 / diff
	if t < 1 {
		return 1
	}
	return uint64(t)
}

func (b *BStratum) submit(jr *JobResult) {
	if jr == nil || jr.job == nil {
		return
	}

	b.stateLock.Lock()
	en2Size := b.en2Size
	ntime := ""
	if b.job != nil {
		ntime = b.job.ntime
	}
	b.stateLock.Unlock()

	if ntime == "" {
		ntime = fmt.Sprintf("%08x", binary.LittleEndian.Uint32(jr.job.blob[68:]))
	}

	atomic.AddUint32(&b.stat.submitJob, 1)

	en2 := strings.Repeat("0", en2Size*2)
	nonce := fmt.Sprintf("%08x", jr.nonce)

	// Bitcoin Stratum pools answer submits asynchronously; do not block the
	// commit loop waiting for a response.
	if err := b.write("mining.submit", b.nextID(), []interface{}{b.user, jr.job.id, en2, ntime, nonce}); err != nil {
		loggo.Error("BStratum submit fail %v", err)
		atomic.AddUint32(&b.stat.submitJobFail, 1)
		return
	}
}

func (b *BStratum) hb() {
}

func (b *BStratum) call(method string, params []interface{}) (json.RawMessage, error) {
	b.stateLock.Lock()
	id := b.sequence
	b.sequence++
	ch := make(chan btcResponse, 1)
	b.pending[id] = ch
	b.stateLock.Unlock()

	defer func() {
		b.stateLock.Lock()
		delete(b.pending, id)
		b.stateLock.Unlock()
	}()

	if err := b.write(method, id, params); err != nil {
		return nil, err
	}

	select {
	case r := <-ch:
		return r.result, r.err
	case <-time.After(30 * time.Second):
		return nil, fmt.Errorf("%s timeout", method)
	}
}

func (b *BStratum) nextID() int {
	b.stateLock.Lock()
	id := b.sequence
	b.sequence++
	b.stateLock.Unlock()
	return id
}

func (b *BStratum) write(method string, id int, params []interface{}) error {
	msg, err := json.Marshal(map[string]interface{}{
		"id":     id,
		"method": method,
		"params": params,
	})
	if err != nil {
		return err
	}
	msg = append(msg, '\n')

	b.writeLock.Lock()
	_, err = b.conn.Write(msg)
	b.writeLock.Unlock()
	if err != nil {
		return err
	}
	loggo.Debug("BStratum send %v", strings.TrimSpace(string(msg)))
	return nil
}

// readSync is used during the handshake, before the listener starts.
func (b *BStratum) readSync(id int) (json.RawMessage, error) {
	for {
		line, err := b.reader.ReadString('\n')
		if err != nil {
			return nil, err
		}

		var rsp struct {
			Id     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &rsp); err != nil {
			continue
		}
		if rsp.Method != "" {
			if err := b.handle(rsp.Method, rsp.Params); err != nil {
				loggo.Error("BStratum handle %v fail %v", rsp.Method, err)
			}
			continue
		}
		if rsp.Id != id {
			continue
		}
		if len(rsp.Error) > 0 && string(rsp.Error) != "null" {
			return nil, fmt.Errorf("rpc error %s", rsp.Error)
		}
		return rsp.Result, nil
	}
}

func sha256d(data []byte) []byte {
	first := sha256.Sum256(data)
	second := sha256.Sum256(first[:])
	return second[:]
}

func hexUint32(s string) (uint32, bool) {
	ok, raw := fromHex(s)
	if !ok || len(raw) != 4 {
		return 0, false
	}
	return binary.BigEndian.Uint32(raw), true
}
