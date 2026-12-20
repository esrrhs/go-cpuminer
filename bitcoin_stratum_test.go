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

	b, err := NewBStratum(pool.addr(), NewAlgorithm("cn/0"), "wallet", "x", jobs, stat, false, false)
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
	b, err := NewBStratum(l.Addr().String(), NewAlgorithm("kawpow/rvn"), "wallet", "x", jobs, stat, false, false)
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
	const (
		prevhash   = "f5e31cedfdf0bc98886e0d3bc9bd1727ae8645ee66732e8123e936b49a903b87"
		coinb1     = "01000000"
		coinb2     = "ffffffff"
		branch     = "1111111111111111111111111111111111111111111111111111111111111111"
		sapling    = "2222222222222222222222222222222222222222222222222222222222222222"
		solution   = "070707070707070707070707070707070707070707070707070707"
		target     = "0000000fffff0000000000000000000000000000000000000000000000000000"
		verusNtime = "5f5e1000"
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
						"0f0f0f0f",
						4,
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
				// Verus jobs carry the sapling root and the solution vector after
				// the nine Bitcoin Stratum fields.
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.notify",
					"params": []interface{}{
						"vjob-1", prevhash, coinb1, coinb2,
						[]string{branch},
						"20000000", "1d00ffff", verusNtime, true,
						sapling, solution,
					},
				})
				// A bare nine-field job: the sapling root and the solution are then
				// defaulted so older Verus pool builds keep working.
				enc.Encode(map[string]interface{}{
					"id":     nil,
					"method": "mining.notify",
					"params": []interface{}{
						"vjob-2", prevhash, coinb1, coinb2,
						[]string{branch},
						"20000000", "1d00ffff", verusNtime, true,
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
	b, err := NewBStratum(l.Addr().String(), NewAlgorithm("verushash"), "wallet", "x", jobs, stat, false, false)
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

	// 112 fixed header bytes + compact-size byte + 27 solution bytes.
	if job.id != "vjob-1" || job.size != 140 || job.nonceOffset() != 108 || job.nonce() != 0 {
		t.Fatalf("job id=%v size=%v noncePos=%v nonce=%v", job.id, job.size, job.nonceOffset(), job.nonce())
	}
	if v := binary.LittleEndian.Uint32(job.blob[0:]); v != 0x20000000 {
		t.Fatalf("version = %x", v)
	}
	if nt := binary.LittleEndian.Uint32(job.blob[100:]); nt != 0x5f5e1000 {
		t.Fatalf("ntime = %x", nt)
	}
	if nb := binary.LittleEndian.Uint32(job.blob[104:]); nb != 0x1d00ffff {
		t.Fatalf("nbits = %x", nb)
	}
	if got := hex.EncodeToString(job.blob[68:100]); got != sapling {
		t.Fatalf("sapling root = %s", got)
	}
	if job.blob[112] != 27 {
		t.Fatalf("solution length byte = %d", job.blob[112])
	}
	if got := hex.EncodeToString(job.blob[113:140]); got != solution {
		t.Fatalf("solution = %s", got)
	}
	if job.target != 0x0000000fffff0000 {
		t.Fatalf("target = %x", job.target)
	}

	coinbase := mustHex(t, coinb1+"0f0f0f0f"+"00000000"+coinb2)
	root := sha256d(coinbase)
	root = sha256d(append(root, mustHex(t, strings.Repeat("11", 32))...))
	if got := hex.EncodeToString(job.blob[36:68]); got != hex.EncodeToString(root) {
		t.Fatalf("merkle root = %s, want %x", got, root)
	}

	var bare *Job
	select {
	case bare = <-jobs:
	case <-time.After(2 * time.Second):
		t.Fatal("no bare verus job")
	}
	if bare.id != "vjob-2" || bare.size != 140 || bare.blob[112] != 27 {
		t.Fatalf("bare job id=%v size=%v solLen=%d", bare.id, bare.size, bare.blob[112])
	}
	for i := 68; i < 100; i++ {
		if bare.blob[i] != 0 {
			t.Fatalf("bare job sapling root not zero at %d", i)
		}
	}
	for i := 113; i < 140; i++ {
		if bare.blob[i] != 0 {
			t.Fatalf("bare job solution not zero at %d", i)
		}
	}

	b.submit(&JobResult{job: job, nonce: 0x11223344})

	select {
	case params := <-submits:
		if len(params) != 5 {
			t.Fatalf("submit params = %v", params)
		}
		want := []string{"wallet", "vjob-1", "00000000", verusNtime, "11223344"}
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
