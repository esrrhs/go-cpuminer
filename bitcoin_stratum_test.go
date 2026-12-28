package main

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeBtcPool struct {
	listener net.Listener
	submits  chan []json.RawMessage
}

func (p *fakeBtcPool) addr() string {
	return p.listener.Addr().String()
}

func startFakeBtcPool(t *testing.T) *fakeBtcPool {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeBtcPool{listener: l, submits: make(chan []json.RawMessage, 4)}

	const (
		coinb1   = "01000000"
		coinb2   = "ffffffff"
		branch   = "1111111111111111111111111111111111111111111111111111111111111111"
		prevhash = "f5e31cedfdf0bc98886e0d3bc9bd1727ae8645ee66732e8123e936b49a903b87"
	)

	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		enc := json.NewEncoder(conn)
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			var req struct {
				Id     int               `json:"id"`
				Method string            `json:"method"`
				Params []json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
				continue
			}

			switch req.Method {
			case "mining.subscribe":
				enc.Encode(map[string]interface{}{
					"id": req.Id,
					"result": []interface{}{
						[]interface{}{[]string{"mining.set_difficulty", "sub"}},
						"0f0f0f0f",
						4,
					},
					"error": nil,
				})
			case "mining.authorize":
				enc.Encode(map[string]interface{}{"id": req.Id, "result": true, "error": nil})
				enc.Encode(map[string]interface{}{"id": nil, "method": "mining.set_difficulty", "params": []interface{}{2}})
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.notify",
					"params": []interface{}{
						"job-1", prevhash, coinb1, coinb2,
						[]string{branch},
						"20000000", "1d00ffff", "5f5e1000", true,
					},
				})
			case "mining.submit":
				p.submits <- req.Params
				enc.Encode(map[string]interface{}{"id": req.Id, "result": true, "error": nil})
			}
		}
	}()

	t.Cleanup(func() { l.Close() })
	return p
}

func TestBitcoinStratumNotifyAndSubmit(t *testing.T) {
	pool := startFakeBtcPool(t)
	jobs := make(chan *Job, 2)
	stat := &Stat{}

	b, err := NewBStratum(pool.addr(), NewAlgorithm("cn/0"), "wallet", "x", jobs, stat, false, false, nil)
	if err != nil {
		t.Fatalf("new bstratum: %v", err)
	}

	var job *Job
	select {
	case job = <-jobs:
	case <-time.After(2 * time.Second):
		t.Fatal("no bitcoin stratum job")
	}

	if job.id != "job-1" || job.size != 80 || job.nonceOffset() != 76 || job.nonce() != 0 {
		t.Fatalf("job id=%v size=%v noncePos=%v nonce=%v", job.id, job.size, job.nonceOffset(), job.nonce())
	}
	if v := binary.LittleEndian.Uint32(job.blob[0:]); v != 0x20000000 {
		t.Fatalf("version = %x", v)
	}
	if nt := binary.LittleEndian.Uint32(job.blob[68:]); nt != 0x5f5e1000 {
		t.Fatalf("ntime = %x", nt)
	}
	if nb := binary.LittleEndian.Uint32(job.blob[72:]); nb != 0x1d00ffff {
		t.Fatalf("nbits = %x", nb)
	}
	// Bitcoin Stratum sends the previous block hash with the word order reversed
	// and the bytes inside each word untouched, as captured from
	// fnnc.pool-pay.com:4100. The header needs the internal order, so each word
	// is byte swapped back in place.
	wantPrev := mustHex(t, "ed1ce3f598bcf0fd3b0d6e882717bdc9ee4586ae812e7366b436e923873b909a")
	if hex.EncodeToString(job.blob[4:36]) != hex.EncodeToString(wantPrev) {
		t.Fatalf("prevhash = %x, want %x", job.blob[4:36], wantPrev)
	}

	coinbase := mustHex(t, "01000000"+"0f0f0f0f"+"00000000"+"ffffffff")
	root := sha256d(coinbase)
	root = sha256d(append(root, mustHex(t, strings.Repeat("11", 32))...))
	if hex.EncodeToString(job.blob[36:68]) != hex.EncodeToString(root) {
		t.Fatalf("merkle root = %x, want %x", job.blob[36:68], root)
	}

	b.submit(&JobResult{job: job, nonce: 0x11223344})

	select {
	case params := <-pool.submits:
		if len(params) != 5 {
			t.Fatalf("submit params = %v", params)
		}
		want := []string{"wallet", "job-1", "00000000", "5f5e1000", "11223344"}
		for i, w := range want {
			var got string
			if err := json.Unmarshal(params[i], &got); err != nil || got != w {
				t.Fatalf("submit param %d = %s, want %s", i, params[i], w)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no submit received")
	}

	if got := atomic.LoadUint32(&stat.submitJob); got != 1 {
		t.Fatalf("submitJob = %d", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadUint32(&stat.submitJobOK) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("accepted share was not counted")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestBitcoinStratumKawPow(t *testing.T) {
	// Format and values captured from rvn.2miners.com:6060.
	const (
		headerHash = "4469862c998c7b4fb5ee57e5e106c17a270c4e058d83cf730b6e6234ab781fdc"
		seedHash   = "c6313f14198fbbd25c06674f47156a67478f6706a41ca58b9b61d2bf1036346b"
		target     = "00000000ffff0000000000000000000000000000000000000000000000000000"
		height     = 4676596
	)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })

	submits := make(chan []json.RawMessage, 4)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		enc := json.NewEncoder(conn)
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			var req struct {
				Id     int               `json:"id"`
				Method string            `json:"method"`
				Params []json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
				continue
			}

			switch req.Method {
			case "mining.subscribe":
				enc.Encode(map[string]interface{}{
					"id": req.Id,
					"result": []interface{}{
						[]interface{}{[]string{"mining.set_target", "sub"}},
						"00b854a8",
						98,
					},
					"error": nil,
				})
			case "mining.authorize":
				enc.Encode(map[string]interface{}{"id": req.Id, "result": true, "error": nil})
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.set_target",
					"params": []interface{}{target},
				})
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.notify",
					"params": []interface{}{
						"d985", headerHash, seedHash, target, true, height, "1b0d1187",
					},
				})
			case "mining.submit":
				submits <- req.Params
			}
		}
	}()

	jobs := make(chan *Job, 4)
	stat := &Stat{}
	b, err := NewBStratum(l.Addr().String(), NewAlgorithm("kawpow/rvn"), "wallet", "x", jobs, stat, false, false, nil)
	if err != nil {
		t.Fatalf("new bstratum: %v", err)
	}

	var job *Job
	select {
	case job = <-jobs:
	case <-time.After(2 * time.Second):
		t.Fatal("no kawpow job")
	}

	if job.id != "d985" || job.size != 40 || job.nonceOffset() != 32 || job.nonceSize() != 8 {
		t.Fatalf("job id=%v size=%v noncePos=%v nonceSize=%v", job.id, job.size, job.nonceOffset(), job.nonceSize())
	}
	if job.height != height {
		t.Fatalf("height = %d", job.height)
	}
	if hex.EncodeToString(job.blob[0:32]) != headerHash {
		t.Fatalf("header hash = %x", job.blob[0:32])
	}
	if job.nonce() != 0 {
		t.Fatalf("nonce = %x, want zero so the pool nonce space stays usable", job.nonce())
	}
	// The 32-byte target is compared through its top 64 bits.
	if job.target != 0x00000000ffff0000 {
		t.Fatalf("target = %x", job.target)
	}

	b.submit(&JobResult{job: job, nonce: 0x1122334455667788, mix: mustHex(t, strings.Repeat("ab", 32))})

	select {
	case params := <-submits:
		if len(params) != 4 {
			t.Fatalf("submit params = %v", params)
		}
		want := []string{"wallet", "d985", "8877665544332211", strings.Repeat("ab", 32)}
		for i, w := range want {
			var got string
			if err := json.Unmarshal(params[i], &got); err != nil || got != w {
				t.Fatalf("submit param %d = %s, want %s", i, params[i], w)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no submit received")
	}

	if got := atomic.LoadUint32(&stat.submitJob); got != 1 {
		t.Fatalf("submitJob = %d", got)
	}
}
func TestVerusStratumNotifyAndSubmit(t *testing.T) {
	// Field values copied from a pool.verus.io:9999 mining.notify so the test
	// pins the layout the live pool uses.
	const (
		prevhash = "6cc92d009e5c52478d606cda39e4fb581db6a5796067b62a59051e0000000000"
		merkle   = "63ab50cf23b6ccad8b338ea7c4cc3f6f7b2d3bfdd0a2a1c1c5bd3f0b7f0e2a41"
		sapling  = "3635b3974567c16454ac1a29c097b835a7326c0fbef4b1bd4bc7c59a4be63326"
		version  = "04000100"
		ntime    = "8ad7276b"
		bits     = "c4542e1b"
		extra    = "0900000000040400"
		target   = "0000004000000000000000000000000000000000000000000000000000000000"
	)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })

	submits := make(chan []json.RawMessage, 4)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		enc := json.NewEncoder(conn)
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			var req struct {
				Id     int               `json:"id"`
				Method string            `json:"method"`
				Params []json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
				continue
			}

			switch req.Method {
			case "mining.subscribe":
				// Verus pools answer with two fields only: a null subscription
				// list and extranonce1.
				enc.Encode(map[string]interface{}{
					"id":     req.Id,
					"result": []interface{}{nil, "0f0f0f0f"},
					"error":  nil,
				})
			case "mining.authorize":
				enc.Encode(map[string]interface{}{"id": req.Id, "result": true, "error": nil})
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.set_target",
					"params": []interface{}{target},
				})
				// [job_id, version, prevhash, merkleroot, saplingroot, ntime,
				//  bits, clean, extra]
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.notify",
					"params": []interface{}{
						"vjob-1", version, prevhash, merkle, sapling,
						ntime, bits, true, extra,
					},
				})
				// An eight-field job: pools that do not append extra data.
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.notify",
					"params": []interface{}{
						"vjob-2", version, prevhash, merkle, sapling,
						ntime, bits, false,
					},
				})
			case "mining.submit":
				submits <- req.Params
				enc.Encode(map[string]interface{}{"id": req.Id, "result": true, "error": nil})
			}
		}
	}()

	jobs := make(chan *Job, 4)
	stat := &Stat{}
	b, err := NewBStratum(l.Addr().String(), NewAlgorithm("verushash"), "wallet", "x", jobs, stat, false, false, nil)
	if err != nil {
		t.Fatalf("new bstratum: %v", err)
	}
	if b.alg.family() != VERUS_HASH {
		t.Fatalf("family = %d", b.alg.family())
	}

	var job *Job
	select {
	case job = <-jobs:
	case <-time.After(2 * time.Second):
		t.Fatal("no verus job")
	}

	// V2_3 PBaaS job: the hashed blob is the 140-byte header with non-canonical
	// fields cleared, then the CompactSize-prefixed 1344-byte solution with the
	// descriptor MMR roots cleared and the pool nonce in the reserved tail.
	if job.id != "vjob-1" || job.size != 140+3+1344 || job.nonceOffset() != 140+3+1329+4 || job.nonce() != 0 {
		t.Fatalf("job id=%v size=%v noncePos=%v nonce=%v", job.id, job.size, job.nonceOffset(), job.nonce())
	}
	if got := hex.EncodeToString(job.blob[0:4]); got != version {
		t.Fatalf("version = %s", got)
	}
	if got := hex.EncodeToString(job.blob[100:104]); got != ntime {
		t.Fatalf("ntime = %s", got)
	}
	for i := 4; i < 140; i++ {
		if i >= 100 && i < 104 {
			continue
		}
		if job.blob[i] != 0 {
			t.Fatalf("non-canonical header byte %d = %02x", i, job.blob[i])
		}
	}
	if got := hex.EncodeToString(job.blob[140:143]); got != "fd4005" {
		t.Fatalf("solution prefix = %s", got)
	}
	if got := hex.EncodeToString(job.blob[143 : 143+len(extra)/2]); got != extra {
		t.Fatalf("solution prefix data = %s", got)
	}
	if got := hex.EncodeToString(job.blob[143+8 : 143+72]); got != strings.Repeat("00", 64) {
		t.Fatalf("descriptor MMR roots not cleared: %s", got)
	}
	if got := hex.EncodeToString(job.blob[143+1329 : 143+1333]); got != "0f0f0f0f" {
		t.Fatalf("pool nonce tail = %s", got)
	}
	if job.target != 0x0000004000000000 {
		t.Fatalf("target = %x", job.target)
	}

	var bare *Job
	select {
	case bare = <-jobs:
	case <-time.After(2 * time.Second):
		t.Fatal("no bare verus job")
	}
	if bare.id != "vjob-2" || bare.size != 140 {
		t.Fatalf("bare job id=%v size=%v", bare.id, bare.size)
	}

	b.submit(&JobResult{job: job, nonce: 0x11223344})

	select {
	case params := <-submits:
		if len(params) != 5 {
			t.Fatalf("submit params = %v", params)
		}
		// [user, job_id, ntime, extranonce2, full solution]
		wantSoln := make([]byte, 3+1344)
		copy(wantSoln[:3], []byte{0xfd, 0x40, 0x05})
		extraRaw, _ := hex.DecodeString(extra)
		copy(wantSoln[3:], extraRaw)
		copy(wantSoln[3+1329:3+1333], []byte{0x0f, 0x0f, 0x0f, 0x0f})
		copy(wantSoln[3+1333:3+1337], []byte{0x44, 0x33, 0x22, 0x11})
		want := []string{"wallet", "vjob-1", ntime, "44332211" + strings.Repeat("0", 48), hex.EncodeToString(wantSoln)}
		for i, w := range want {
			var got string
			if err := json.Unmarshal(params[i], &got); err != nil || got != w {
				t.Fatalf("submit param %d = %s, want %s", i, params[i], w)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no submit received")
	}

	if got := atomic.LoadUint32(&stat.submitJob); got != 1 {
		t.Fatalf("submitJob = %d", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadUint32(&stat.submitJobOK) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("accepted share was not counted")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestBitcoinStratumNiceHashExtranonce covers the NiceHash proxy behaviour: the
// pool lists mining.set_extranonce, expects mining.extranonce.subscribe, and
// later rotates extranonce1 without sending a new job.
func TestBitcoinStratumNiceHashExtranonce(t *testing.T) {
	const (
		coinb1   = "01000000"
		coinb2   = "ffffffff"
		branch   = "1111111111111111111111111111111111111111111111111111111111111111"
		prevhash = "f5e31cedfdf0bc98886e0d3bc9bd1727ae8645ee66732e8123e936b49a903b87"
	)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })

	subscribed := make(chan struct{}, 1)
	rotate := make(chan struct{})
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		enc := json.NewEncoder(conn)
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			var req struct {
				Id     int               `json:"id"`
				Method string            `json:"method"`
				Params []json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
				continue
			}
			switch req.Method {
			case "mining.subscribe":
				enc.Encode(map[string]interface{}{
					"id":    req.Id,
					"error": nil,
					"result": []interface{}{
						[]interface{}{
							[]string{"mining.set_difficulty", "s1"},
							[]string{"mining.set_extranonce", "s2"},
						},
						"0f0f0f0f",
						4,
					},
				})
			case "mining.extranonce.subscribe":
				enc.Encode(map[string]interface{}{"id": req.Id, "result": true, "error": nil})
				subscribed <- struct{}{}
			case "mining.authorize":
				enc.Encode(map[string]interface{}{"id": req.Id, "result": true, "error": nil})
				enc.Encode(map[string]interface{}{
					"id": nil, "method": "mining.set_difficulty", "params": []interface{}{2},
				})
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.notify",
					"params": []interface{}{
						"job-1", prevhash, coinb1, coinb2, []string{branch},
						"20000000", "1d00ffff", "5f5e1000", true,
					},
				})
				<-rotate
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.set_extranonce",
					"params": []interface{}{"aabbccdd", 4},
				})
			}
		}
	}()

	jobs := make(chan *Job, 8)
	b, err := NewBStratum(l.Addr().String(), NewAlgorithm("cn/0"), "wallet", "x", jobs, &Stat{}, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-subscribed:
	case <-time.After(2 * time.Second):
		t.Fatal("client did not send mining.extranonce.subscribe")
	}

	first := waitJob(t, jobs)
	wantRoot := func(en1 string) []byte {
		coinbase := mustHex(t, coinb1+en1+"00000000"+coinb2)
		return sha256d(append(sha256d(coinbase), mustHex(t, branch)...))
	}
	if hex.EncodeToString(first.blob[36:68]) != hex.EncodeToString(wantRoot("0f0f0f0f")) {
		t.Fatalf("first merkle root = %x", first.blob[36:68])
	}

	close(rotate)

	second := waitJob(t, jobs)
	if hex.EncodeToString(second.blob[36:68]) != hex.EncodeToString(wantRoot("aabbccdd")) {
		t.Fatalf("rotated merkle root = %x, want %x", second.blob[36:68], wantRoot("aabbccdd"))
	}
	if second.id != first.id {
		t.Fatalf("job id changed on rotation: %v -> %v", first.id, second.id)
	}

	b.stateLock.Lock()
	en1, en2 := b.extranonce1, b.en2Size
	b.stateLock.Unlock()
	if en1 != "aabbccdd" || en2 != 4 {
		t.Fatalf("extranonce = %v/%v, want aabbccdd/4", en1, en2)
	}
}
