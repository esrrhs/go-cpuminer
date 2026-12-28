package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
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

// kawpowJob is one mining.notify payload from a KawPow pool. The layout was
// checked against rvn.2miners.com:6060:
// [job_id, header_hash, seed_hash, target, clean_jobs, height, ...]. The height
// selects the KawPow cache/DAG epoch and the progpow period, so it is required.
type kawpowJob struct {
	id     string
	header string
	seed   string
	target string
	clean  bool
	height uint64
}

// verusJob is one mining.notify payload from a Verus pool. The layout was taken
// from pool.verus.io:9999 and matches getJobParams() in cryptocurrency-stratum-
// pool's zBlockTemplate.js: the pool sends the header fields the miner cannot
// rebuild locally (it builds the coinbase and merkle tree itself) plus the
// 32-byte nonce's pool half in mining.subscribe:
//
//	[job_id, version, prevhash, merkleroot, saplingroot, ntime, bits, clean, extra]
//
// All hashes arrive already byte-reversed, i.e. in the order they go into the
// serialised header. The trailing field has no counterpart in Bitcoin Stratum;
// pools append it after the 140-byte header when hashing a share.
type verusJob struct {
	id       string
	version  string
	prevhash string
	merkle   string
	sapling  string
	ntime    string
	bits     string
	clean    bool
	extra    string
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

	// hooks are set by Failover so a dropped connection and every share
	// verdict reach the reconnect supervisor.
	hooks *poolHooks

	writeLock sync.Mutex
	stateLock sync.Mutex
	pending   map[int]chan btcResponse
	// submits holds the request ids of mining.submit calls that still wait for
	// the pool's verdict, so accepted and rejected shares reach the statistics.
	submits  map[int]bool
	sequence int

	extranonce1 string
	en2Size     int
	// extranonceSub records that the pool listed mining.set_extranonce in the
	// subscribe result, i.e. that it rotates the extranonce like a NiceHash
	// proxy does. The client then asks for those updates explicitly.
	extranonceSub bool
	diff          float64
	targetHex   string
	job         *btcJob
	kpJob       *kawpowJob
	verusJobCur *verusJob
}

func NewBStratum(pool string, alg *Algorithm, user string, pass string, jobs chan *Job, stat *Stat, tlsOn bool, tlsSkipVerify bool, hooks *poolHooks) (*BStratum, error) {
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
		hooks:         hooks,
		pending:       make(map[int]chan btcResponse),
		submits:       make(map[int]bool),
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

// Close drops the live connection; the read loop then reports the loss to
// Failover, which decides whether to redial or to use the next server.
func (b *BStratum) Close() {
	if b.conn != nil {
		b.conn.Close()
	}
}

func (b *BStratum) reportShare(ok bool) {
	if b.hooks != nil && b.hooks.onShareResult != nil {
		b.hooks.onShareResult(ok)
	}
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

	// Bitcoin Stratum answers [[["mining.set_difficulty", "id"], ...], "extranonce1", extranonce2_size].
	// Some pools, rvn.2miners.com among them, drop the subscription list and the
	// result types vary, so only the string fields are relied on.
	var sub []json.RawMessage
	if err := json.Unmarshal(res, &sub); err != nil {
		return fmt.Errorf("bad subscribe result %s", res)
	}
	var strs []string
	for _, raw := range sub {
		var s string
		// JSON null unmarshals into a string without an error, so skip nulls
		// explicitly: Verus pools send [null, extranonce1].
		if string(bytes.TrimSpace(raw)) == "null" {
			continue
		}
		if json.Unmarshal(raw, &s) == nil && s != "" {
			strs = append(strs, s)
		}
	}
	switch {
	case len(strs) >= 2:
		b.extranonce1 = strs[0]
		if n, err := strconv.Atoi(strs[1]); err == nil {
			b.en2Size = n
		}
	case len(strs) == 1:
		// Verus pools answer [null, extranonce1]: no subscription list and no
		// extranonce2 size, because the nonce layout fixes it to 32-en1 bytes.
		b.extranonce1 = strs[0]
		if len(sub) >= 3 {
			json.Unmarshal(sub[2], &b.en2Size)
		}
	}
	if b.en2Size < 0 {
		b.en2Size = 0
	}

	// NiceHash proxies rotate extranonce1 and announce it with
	// mining.set_extranonce. Pools that do that list the method in the
	// subscription result; ask for the updates before authorizing so a rotation
	// can never be missed.
	if b.hasExtranonceSubscription(sub) {
		id = b.nextID()
		if err := b.write("mining.extranonce.subscribe", id, []interface{}{}); err != nil {
			return err
		}
		if _, err := b.readSync(id); err != nil {
			loggo.Warn("BStratum mining.extranonce.subscribe rejected %v", err)
			b.extranonceSub = false
		} else {
			b.extranonceSub = true
		}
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
			loggo.Error("BStratum connection lost %v", describeConnErr(err))
			b.Close()
			if b.hooks != nil && b.hooks.onLost != nil {
				b.hooks.onLost(err)
			}
			return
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
			if b.takeSubmit(rsp.Id) {
				atomic.AddUint32(&b.stat.submitJobFail, 1)
				loggo.Error("BStratum share rejected %s", rsp.Error)
				b.reportShare(false)
				continue
			}
			b.deliver(rsp.Id, btcResponse{err: fmt.Errorf("rpc error %s", rsp.Error)})
		} else {
			if b.takeSubmit(rsp.Id) {
				atomic.AddUint32(&b.stat.submitJobOK, 1)
				loggo.Debug("BStratum share accepted %v", rsp.Id)
				b.reportShare(true)
				continue
			}
			b.deliver(rsp.Id, btcResponse{result: rsp.Result})
		}
	}
}

// submitID allocates a request id and marks it as a pending share verdict.
func (b *BStratum) submitID() int {
	b.stateLock.Lock()
	defer b.stateLock.Unlock()
	id := b.sequence
	b.sequence++
	b.submits[id] = true
	return id
}

// takeSubmit reports whether id belongs to a mining.submit and forgets it.
func (b *BStratum) takeSubmit(id int) bool {
	b.stateLock.Lock()
	defer b.stateLock.Unlock()
	if !b.submits[id] {
		return false
	}
	delete(b.submits, id)
	return true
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
		b.stateLock.Unlock()
		loggo.Info("BStratum set difficulty %v", p[0])
		b.rebuildCurrent()
	case "mining.notify":
		if err := b.handleNotify(params); err != nil {
			return err
		}
	case "mining.set_target":
		// KawPow pools (e.g. rvn.2miners.com) send the share target as a full
		// 32-byte big-endian hex number instead of a difficulty scalar.
		var p []string
		if err := json.Unmarshal(params, &p); err != nil || len(p) == 0 {
			return fmt.Errorf("bad target %s", params)
		}
		b.stateLock.Lock()
		b.targetHex = p[0]
		b.stateLock.Unlock()
		loggo.Info("BStratum set target %v", p[0])
		b.rebuildCurrent()
	case "mining.set_extranonce":
		// NiceHash proxies rotate extranonce1 without sending a new job; the
		// coinbase and therefore every merkle root has to be rebuilt.
		var p []json.RawMessage
		if err := json.Unmarshal(params, &p); err != nil || len(p) < 2 {
			return fmt.Errorf("bad extranonce %s", params)
		}
		var en1 string
		if err := json.Unmarshal(p[0], &en1); err != nil || en1 == "" {
			return fmt.Errorf("bad extranonce %s", params)
		}
		var size int
		if err := json.Unmarshal(p[1], &size); err != nil || size < 0 {
			return fmt.Errorf("bad extranonce size %s", params)
		}
		b.stateLock.Lock()
		b.extranonce1 = en1
		b.en2Size = size
		b.stateLock.Unlock()
		loggo.Info("BStratum set extranonce1 %v size %v", en1, size)
		b.rebuildCurrent()
	default:
		return nil
	}
	// Any accepted job or target update proves the pool is alive; the watchdog
	// in Failover drops connections that stay silent.
	if b.hooks != nil && b.hooks.onJob != nil {
		b.hooks.onJob()
	}
	return nil
}

// hasExtranonceSubscription reports whether the subscribe result lists
// mining.set_extranonce, which is how a NiceHash-style proxy announces that it
// rotates the extranonce.
func (b *BStratum) hasExtranonceSubscription(sub []json.RawMessage) bool {
	if len(sub) == 0 {
		return false
	}
	var methods [][]string
	if err := json.Unmarshal(sub[0], &methods); err != nil {
		return false
	}
	for _, m := range methods {
		if len(m) > 0 && m[0] == "mining.set_extranonce" {
			return true
		}
	}
	return false
}

// rebuildCurrent pushes a fresh copy of the last job so a difficulty, target or
// extranonce change takes effect even when it arrives after mining.notify.
func (b *BStratum) rebuildCurrent() {
	b.stateLock.Lock()
	cur, curKP, curV := b.job, b.kpJob, b.verusJobCur
	b.stateLock.Unlock()

	var job *Job
	var err error
	switch {
	case curKP != nil:
		job, err = b.buildKawPowJob(curKP)
	case curV != nil:
		job, err = b.buildVerusJob(curV)
	case cur != nil:
		job, err = b.buildJob(cur)
	default:
		return
	}
	if err != nil {
		loggo.Error("BStratum rebuild job fail %v", err)
		return
	}
	select {
	case b.jobs <- job:
	default:
		loggo.Warn("BStratum job channel full, drop %v", job.id)
	}
}

// handleKawPowNotify parses the KawPow mining.notify layout. The pool already
// hands over the 32-byte header hash, so no coinbase/merkle work is needed.
func (b *BStratum) handleKawPowNotify(params json.RawMessage) error {
	var p []json.RawMessage
	if err := json.Unmarshal(params, &p); err != nil || len(p) < 6 {
		return fmt.Errorf("bad kawpow notify %s", params)
	}

	j := &kawpowJob{}
	for i, dst := range []*string{&j.id, &j.header, &j.seed, &j.target} {
		if err := json.Unmarshal(p[i], dst); err != nil {
			return fmt.Errorf("bad kawpow notify field %d", i)
		}
	}
	if err := json.Unmarshal(p[4], &j.clean); err != nil {
		return fmt.Errorf("bad kawpow clean jobs %s", p[4])
	}
	if err := json.Unmarshal(p[5], &j.height); err != nil {
		var s string
		if err := json.Unmarshal(p[5], &s); err != nil {
			return fmt.Errorf("bad kawpow height %s", p[5])
		}
		h, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return fmt.Errorf("bad kawpow height %s", p[5])
		}
		j.height = h
	}

	b.stateLock.Lock()
	b.kpJob = j
	if j.target != "" {
		b.targetHex = j.target
	}
	b.stateLock.Unlock()

	job, err := b.buildKawPowJob(j)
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

func (b *BStratum) buildKawPowJob(kj *kawpowJob) (*Job, error) {
	b.stateLock.Lock()
	targetHex := b.targetHex
	b.stateLock.Unlock()

	ok, header := fromHex(kj.header)
	if !ok || len(header) != 32 {
		return nil, fmt.Errorf("bad kawpow header hash %v", kj.header)
	}

	// The KawPow blob is the 32-byte header hash followed by the 8-byte
	// little-endian nonce, which is exactly Job.nonceOffset()/nonceSize().
	blob := make([]byte, 40)
	copy(blob, header)

	job := &Job{}
	job.id = kj.id
	job.algorithm = b.alg
	job.height = kj.height
	job.noncePos = 32
	if !job.setBlob(hex.EncodeToString(blob)) {
		return nil, fmt.Errorf("set blob fail")
	}
	if !job.setTarget(targetHex) {
		return nil, fmt.Errorf("bad kawpow target %v", targetHex)
	}
	if kj.seed != "" {
		job.setSeedHash(kj.seed)
	}
	return job, nil
}

func (b *BStratum) handleNotify(params json.RawMessage) error {
	if b.alg != nil && b.alg.family() == KAWPOW {
		return b.handleKawPowNotify(params)
	}
	if b.alg != nil && b.alg.family() == VERUS_HASH {
		return b.handleVerusNotify(params)
	}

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

// handleVerusNotify parses the Verus mining.notify layout described on verusJob
// and turns it into a job.
func (b *BStratum) handleVerusNotify(params json.RawMessage) error {
	var p []json.RawMessage
	if err := json.Unmarshal(params, &p); err != nil || len(p) < 8 {
		return fmt.Errorf("bad verus notify %s", params)
	}

	j := &verusJob{}
	for i, dst := range []*string{&j.id, &j.version, &j.prevhash, &j.merkle, &j.sapling, &j.ntime, &j.bits} {
		if err := json.Unmarshal(p[i], dst); err != nil {
			return fmt.Errorf("bad verus notify field %d", i)
		}
	}
	if err := json.Unmarshal(p[7], &j.clean); err != nil {
		loggo.Warn("BStratum verus clean jobs %s", p[7])
	}
	if len(p) > 8 {
		if err := json.Unmarshal(p[8], &j.extra); err != nil {
			return fmt.Errorf("bad verus notify extra data")
		}
	}

	b.stateLock.Lock()
	b.verusJobCur = j
	b.stateLock.Unlock()

	job, err := b.buildVerusJob(j)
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

// verusHeaderSize is the fixed part of a Verus header: version, previous block
// hash, merkle root, final sapling root, time, bits and the 32-byte nonce.
const verusHeaderSize = 4 + 32 + 32 + 32 + 4 + 4 + 32

// buildVerusJob serialises the header the pool hashed when it built the job:
//
//	version(4) prevhash(32) merkle(32) sapling(32) time(4) bits(4) nonce(32)
//
// All three hashes and the bits field arrive byte-reversed in mining.notify
// (zBlockTemplate.js reverses them while building the template), so they are
// copied as-is; ntime arrives little-endian already. The pool's 4-byte
// extranonce1 is the first quarter of the nonce and the miner's extranonce2
// fills the remaining 28 bytes, so the job's counter lives at offset 112.
// The trailing "extra" field of the notification is appended unchanged: this
// follows the pool protocol (header and extra back to back). Note that a Verus
// mainnet block hashes the header followed by nSolution as a CompactSize
// prefixed vector instead (see hash/verus_realblock_test.go), and the live
// pool's extra currently carries descriptor version 9; share acceptance on the
// live pool is still unverified.
func (b *BStratum) buildVerusJob(vj *verusJob) (*Job, error) {
	b.stateLock.Lock()
	en1, diff, targetHex := b.extranonce1, b.diff, b.targetHex
	b.stateLock.Unlock()

	if en1 == "" {
		return nil, fmt.Errorf("pool did not report extranonce1")
	}
	ok, en1Raw := fromHex(en1)
	if !ok || len(en1Raw) != 4 {
		return nil, fmt.Errorf("bad verus extranonce1 %v", en1)
	}

	// Every numeric field of a Verus job is already the little-endian byte run
	// that goes into the header, so they are copied verbatim.
	ok, version := fromHex(vj.version)
	if !ok || len(version) != 4 {
		return nil, fmt.Errorf("bad verus version")
	}
	ok, ntime := fromHex(vj.ntime)
	if !ok || len(ntime) != 4 {
		return nil, fmt.Errorf("bad verus ntime")
	}
	ok, bits := fromHex(vj.bits)
	if !ok || len(bits) != 4 {
		return nil, fmt.Errorf("bad verus bits %v", vj.bits)
	}
	ok, prev := fromHex(vj.prevhash)
	if !ok || len(prev) != 32 {
		return nil, fmt.Errorf("bad verus prevhash")
	}
	ok, merkle := fromHex(vj.merkle)
	if !ok || len(merkle) != 32 {
		return nil, fmt.Errorf("bad verus merkle root")
	}
	sapling := make([]byte, 32)
	if vj.sapling != "" {
		ok, raw := fromHex(vj.sapling)
		if !ok || len(raw) != 32 {
			return nil, fmt.Errorf("bad verus sapling root")
		}
		sapling = raw
	}

	extra := []byte{}
	if vj.extra != "" {
		ok, raw := fromHex(vj.extra)
		if !ok {
			return nil, fmt.Errorf("bad verus extra data")
		}
		extra = raw
	}

	blob := make([]byte, verusHeaderSize, verusHeaderSize+len(extra))
	copy(blob[0:], version)
	copy(blob[4:], prev)
	copy(blob[36:], merkle)
	copy(blob[68:], sapling)
	copy(blob[100:], ntime)
	copy(blob[104:], bits)
	copy(blob[108:], en1Raw)

	// V2_3 PBaaS solutions: the pool trims trailing zeroes from the daemon's
	// 1344-byte solution and sends that prefix as extra. The share hash uses the
	// full CompactSize-prefixed solution with the pool nonce in the last 15
	// bytes (reserved tail), and the daemon clears non-canonical header fields
	// and descriptor MMR roots before hashing. Keep the original solution for
	// the submit while hashing the canonical form.
	solVer := uint32(0)
	if len(extra) >= 4 {
		solVer = binary.LittleEndian.Uint32(extra[:4])
	}
	if solVer > 6 {
		if len(extra) > 1344 {
			return nil, fmt.Errorf("verus extra too long: %d", len(extra))
		}
		solution := make([]byte, 1344)
		copy(solution, extra)
		copy(solution[1329:1333], en1Raw)

		submitSolution := make([]byte, 3+1344)
		copy(submitSolution[:3], []byte{0xfd, 0x40, 0x05})
		copy(submitSolution[3:], solution)

		clearHeader := make([]byte, verusHeaderSize)
		copy(clearHeader[0:4], version)
		copy(clearHeader[100:104], ntime)
		hashSolution := append([]byte(nil), solution...)
		for i := 8; i < 72; i++ {
			hashSolution[i] = 0
		}
		hashBlob := make([]byte, 0, verusHeaderSize+3+1344)
		hashBlob = append(hashBlob, clearHeader...)
		hashBlob = append(hashBlob, 0xfd, 0x40, 0x05)
		hashBlob = append(hashBlob, hashSolution...)

		job := &Job{}
		job.id = vj.id
		job.algorithm = b.alg
		job.noncePos = verusHeaderSize + 3 + 1329 + 4
		job.verusExtra = vj.extra
		job.verusSoln = hex.EncodeToString(submitSolution)
		if !job.setBlob(hex.EncodeToString(hashBlob)) {
			return nil, fmt.Errorf("set blob fail")
		}
		if targetHex != "" {
			if !job.setTarget(targetHex) {
				return nil, fmt.Errorf("bad verus target %v", targetHex)
			}
		} else {
			job.target = btcTarget(diff)
			job.diff = toDiff(job.target)
		}
		return job, nil
	}

	blob = append(blob, extra...)
	job := &Job{}
	job.id = vj.id
	job.algorithm = b.alg
	job.noncePos = 112
	job.verusExtra = vj.extra
	if !job.setBlob(hex.EncodeToString(blob)) {
		return nil, fmt.Errorf("set blob fail")
	}

	if targetHex != "" {
		if !job.setTarget(targetHex) {
			return nil, fmt.Errorf("bad verus target %v", targetHex)
		}
	} else {
		job.target = btcTarget(diff)
		job.diff = toDiff(job.target)
	}
	return job, nil
}

func (b *BStratum) buildJob(bj *btcJob) (*Job, error) {
	b.stateLock.Lock()
	en1, en2Size, diff := b.extranonce1, b.en2Size, b.diff
	b.stateLock.Unlock()

	if en2Size <= 0 || en1 == "" {
		return nil, fmt.Errorf("pool did not report extranonce1/size")
	}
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
	// Bitcoin Stratum sends the previous block hash with the order of its 32-bit
	// words reversed and the bytes inside each word untouched. The 80-byte
	// header stores the hash in internal order, so each word is byte swapped
	// back without moving the words. fnnc-nodejs-pool builds the header the same
	// way (blockBuilder.js: prevInternal copied as is, notify sent through
	// swapWords).
	for i := 0; i < 32; i++ {
		header[4+i] = prev[(i&^3)+(3-(i&3))]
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
	factor := 1.0
	if b.alg != nil {
		factor = b.alg.diffFactor()
	}
	job.target = btcTarget(diff / factor)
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
	if jr.job.algorithm.family() == KAWPOW {
		b.submitKawPow(jr)
		return
	}
	if jr.job.algorithm.family() == VERUS_HASH {
		b.submitVerus(jr)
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
	nonce := fmt.Sprintf("%08x", uint32(jr.nonce))

	// Bitcoin Stratum pools answer submits asynchronously; do not block the
	// commit loop waiting for a response.
	id := b.submitID()
	if err := b.write("mining.submit", id, []interface{}{b.user, jr.job.id, en2, ntime, nonce}); err != nil {
		b.takeSubmit(id)
		loggo.Error("BStratum submit fail %v", err)
		atomic.AddUint32(&b.stat.submitJobFail, 1)
		return
	}
}

// submitKawPow sends [user, job_id, nonce, mix_hash]. That is the layout
// rvn.2miners.com:6060 accepts; a share with a wrong size is answered with a
// parse error instead of "Low difficulty share".
func (b *BStratum) submitKawPow(jr *JobResult) {
	if len(jr.mix) != 32 {
		loggo.Error("BStratum kawpow submit without mix hash %v", jr.job.id)
		atomic.AddUint32(&b.stat.submitJobFail, 1)
		return
	}

	atomic.AddUint32(&b.stat.submitJob, 1)

	var nonce [8]byte
	binary.LittleEndian.PutUint64(nonce[:], jr.nonce)
	ok1, nonceStr := toHex(nonce[:])
	ok2, mixStr := toHex(jr.mix)
	if !ok1 || !ok2 {
		loggo.Error("BStratum kawpow submit toHex fail %v", jr.nonce)
		atomic.AddUint32(&b.stat.submitJobFail, 1)
		return
	}

	id := b.submitID()
	if err := b.write("mining.submit", id, []interface{}{b.user, jr.job.id, nonceStr, mixStr}); err != nil {
		b.takeSubmit(id)
		loggo.Error("BStratum kawpow submit fail %v", err)
		atomic.AddUint32(&b.stat.submitJobFail, 1)
		return
	}
}

// submitVerus sends [user, job_id, ntime, extranonce2, extra]. Verus pools treat
// their jobs like ZCash ones: the miner never builds the coinbase, but it must
// return the time it hashed, the extranonce2 it used and the job's trailing
// extra data. The 32-byte nonce the pool hashes is extranonce1 followed by
// extranonce2, so the offset-112 bytes of the job are exactly that value.
func (b *BStratum) submitVerus(jr *JobResult) {
	atomic.AddUint32(&b.stat.submitJob, 1)

	// extranonce2 is the last 28 bytes of the header's 32-byte nonce; only its
	// first four bytes are swept by the worker, the rest stay zero. The nonce
	// goes out as the same little-endian bytes that were hashed.
	var nb [4]byte
	binary.LittleEndian.PutUint32(nb[:], uint32(jr.nonce))
	en2 := hex.EncodeToString(nb[:]) + strings.Repeat("0", 48)
	ntime := hex.EncodeToString(jr.job.blob[100:104])

	soln := jr.job.verusExtra
	if jr.job.verusSoln != "" {
		// Patch the 4-byte little-endian nonce into the full solution template.
		// verusSoln holds hex(CompactSize || solution); noncePos is in blob
		// coordinates, so subtract the 140-byte header.
		nonceHex := fmt.Sprintf("%02x%02x%02x%02x", byte(jr.nonce), byte(jr.nonce>>8),
			byte(jr.nonce>>16), byte(jr.nonce>>24))
		off := (jr.job.noncePos - verusHeaderSize) * 2
		if off >= 0 && off+8 <= len(jr.job.verusSoln) {
			soln = jr.job.verusSoln[:off] + nonceHex + jr.job.verusSoln[off+8:]
		} else {
			soln = jr.job.verusSoln
		}
	}

	id := b.submitID()
	if err := b.write("mining.submit", id, []interface{}{b.user, jr.job.id, ntime, en2, soln}); err != nil {
		b.takeSubmit(id)
		loggo.Error("BStratum verus submit fail %v", err)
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
