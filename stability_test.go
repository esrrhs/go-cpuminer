package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// stabilityTarget makes roughly one in a thousand hashes a share, so the
// submit path is exercised about once every five seconds without flooding the
// pool loop.
const stabilityTarget = "0000000000004000"

// stabilityPool keeps a CryptoNote connection alive and sends a fresh job on
// every tick, which is what a long mining run needs to look like.
type stabilityPool struct {
	ln       net.Listener
	algo     string
	interval time.Duration
	height   uint64
	submits  int32
}

func startStabilityPool(t *testing.T, algo string, interval time.Duration) *stabilityPool {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &stabilityPool{ln: ln, algo: algo, interval: interval, height: 1000}
	go p.serve()
	t.Cleanup(func() { ln.Close() })
	return p
}

func (p *stabilityPool) addr() string { return p.ln.Addr().String() }

func (p *stabilityPool) serve() {
	for {
		conn, err := p.ln.Accept()
		if err != nil {
			return
		}
		go p.handle(conn)
	}
}

func (p *stabilityPool) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)

	lines := make(chan []byte)
	go func() {
		defer close(lines)
		for {
			line, err := r.ReadBytes('\n')
			if err != nil {
				return
			}
			lines <- line
		}
	}()

	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		select {
		case line, ok := <-lines:
			if !ok {
				return
			}
			var req JSONRpcReq
			if err := json.Unmarshal(line, &req); err != nil {
				return
			}
			switch req.Method {
			case "login":
				p.sendJob(conn, req.Id)
			case "submit":
				atomic.AddInt32(&p.submits, 1)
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
		case <-ticker.C:
			p.sendJob(conn, 0)
		}
	}
}

func (p *stabilityPool) sendJob(conn net.Conn, id int) {
	p.height++
	job := map[string]interface{}{
		"blob":    TEST_BLOB,
		"job_id":  fmt.Sprintf("job-%d", p.height),
		"target":  stabilityTarget,
		"algo":    p.algo,
		"height":  p.height,
	}
	if id != 0 {
		writeJSON(conn, map[string]interface{}{
			"id":      id,
			"jsonrpc": "2.0",
			"result": map[string]interface{}{
				"id":     "miner-1",
				"status": "OK",
				"job":    job,
			},
		})
		return
	}
	writeJSON(conn, map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "job",
		"params":  job,
	})
}

// TestMinerStability runs the full miner (pool, dispatch, workers, submit) for
// CPUMINER_STABILITY_SECONDS, default 1800, and reports goroutine and heap
// growth plus the hash rate of every sample. It is skipped by default because
// the run is long; phase 11 of PLAN.md requires it once. The default 10 minute
// test timeout is shorter than the run, so start it with:
//
//	CPUMINER_STABILITY=1 go test . -run TestMinerStability -timeout 45m
func TestMinerStability(t *testing.T) {
	if os.Getenv("CPUMINER_STABILITY") != "1" {
		t.Skip("set CPUMINER_STABILITY=1 to run the long miner stability check")
	}
	seconds := 1800
	if v := os.Getenv("CPUMINER_STABILITY_SECONDS"); v != "" {
		fmt.Sscanf(v, "%d", &seconds)
	}
	threads := 2
	if v := os.Getenv("CPUMINER_STABILITY_THREADS"); v != "" {
		fmt.Sscanf(v, "%d", &threads)
	}

	pool := startStabilityPool(t, "cn/0", 30*time.Second)
	m, err := NewMiner([]string{pool.addr()}, "cn/0", "wallet", "x", threads, false, false, "auto")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	go m.Run()

	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	baseGoroutines := runtime.NumGoroutine()

	start := time.Now()
	lastHash := atomic.LoadUint32(&m.stat.hash)
	lastAt := start
	var rates []float64

	interval := 30 * time.Second
	if time.Duration(seconds)*time.Second < 4*interval {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for time.Since(start) < time.Duration(seconds)*time.Second {
		<-ticker.C
		now := time.Now()
		cur := atomic.LoadUint32(&m.stat.hash)
		if cur < lastHash {
			// Miner.Run clears Stat.hash once a minute to print its own
			// HashSpeed line, so a window that contains that reset cannot be
			// turned into a rate. Report the leak counters and move on.
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			fmt.Printf("STABILITY elapsed=%v goroutines=%d heap_inuse=%.1fMB hashrate=reset submits=%d\n",
				now.Sub(start).Round(time.Second), runtime.NumGoroutine(),
				float64(ms.HeapInuse)/(1024*1024), atomic.LoadInt32(&pool.submits))
			lastHash, lastAt = cur, now
			continue
		}
		rate := float64(cur-lastHash) / now.Sub(lastAt).Seconds()
		lastHash, lastAt = cur, now
		rates = append(rates, rate)

		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		fmt.Printf("STABILITY elapsed=%v goroutines=%d heap_inuse=%.1fMB hashrate=%.1f/s submits=%d\n",
			now.Sub(start).Round(time.Second), runtime.NumGoroutine(),
			float64(ms.HeapInuse)/(1024*1024), rate, atomic.LoadInt32(&pool.submits))
	}

	m.Stop()
	time.Sleep(2 * time.Second)

	var end runtime.MemStats
	runtime.ReadMemStats(&end)
	endGoroutines := runtime.NumGoroutine()

	fmt.Printf("STABILITY done seconds=%d goroutines_start=%d goroutines_end=%d heap_inuse_start=%.1fMB heap_inuse_end=%.1fMB submits=%d\n",
		seconds, baseGoroutines, endGoroutines,
		float64(base.HeapInuse)/(1024*1024), float64(end.HeapInuse)/(1024*1024),
		atomic.LoadInt32(&pool.submits))

	if endGoroutines > baseGoroutines+10 {
		t.Errorf("goroutines grew from %d to %d", baseGoroutines, endGoroutines)
	}
	// 64 MiB of slack absorbs GC timing and the log buffers; a real leak over a
	// 30 minute run is far larger.
	if end.HeapInuse > base.HeapInuse+64<<20 {
		t.Errorf("heap grew from %d to %d bytes", base.HeapInuse, end.HeapInuse)
	}
	if len(rates) >= 6 {
		first := average(rates[:len(rates)/3])
		last := average(rates[len(rates)-len(rates)/3:])
		if first > 0 && last < first/2 {
			t.Errorf("hash rate degraded from %.1f/s to %.1f/s", first, last)
		}
	}
}

func average(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var sum float64
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}
