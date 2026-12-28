//go:build cuda && cgo && (windows || linux)

package main

import (
	"bytes"
	"encoding/binary"
	"sync/atomic"
	"testing"
	"time"

	"github.com/esrrhs/go-cpuminer/hash"
)

// TestKawPowGPUWorkerBatch checks that a worker on the CUDA path walks the
// batch nonces in order and reports hashes for the nonce it claims.
func TestKawPowGPUWorkerBatch(t *testing.T) {
	if err := hash.SetGPU(true, 0); err != nil {
		t.Skipf("CUDA GPU unavailable: %v", err)
	}
	t.Logf("%s", hash.GPUInfo())

	job := &Job{algorithm: NewAlgorithm("kawpow/rvn"), size: 40, height: 0, target: ^uint64(0)}
	for i := 0; i < 32; i++ {
		job.blob[i] = byte(i*3 + 1)
	}
	seq := addNonceSequence()
	stat := &Stat{}
	// Big enough for a whole batch so the worker never blocks on a send before
	// the test bumps the sequence to stop it.
	result := make(chan *JobResult, 8192)
	w := NewWorker(result, stat)
	w.setJob(job, seq, &Nonce{})
	go w.start()
	defer atomic.AddUint64(&gSequence, 1)

	const want = 4
	got := make([]*JobResult, 0, want)
	timeout := time.After(5 * time.Minute)
	for len(got) < want {
		select {
		case r := <-result:
			got = append(got, r)
		case <-timeout:
			t.Fatalf("timed out waiting for GPU worker results, got %d", len(got))
		}
	}
	atomic.AddUint64(&gSequence, 1)

	h := hash.New()
	for i, r := range got {
		if r.nonce != uint64(i) {
			t.Fatalf("result %d nonce = %d, want %d", i, r.nonce, i)
		}
		blob := append([]byte(nil), job.blob[:40]...)
		binary.LittleEndian.PutUint64(blob[32:], r.nonce)
		sum, mix := h.SumMix(blob, "kawpow/rvn", 0, nil)
		if !bytes.Equal(sum, r.hash[:]) || !bytes.Equal(mix, r.mix) {
			t.Fatalf("result %d nonce %d: got hash %x mix %x, want hash %x mix %x",
				i, r.nonce, r.hash[:], r.mix, sum, mix)
		}
	}
}

// TestCNUpx2GPUWorkerReserveBoundary checks that a GPU batch that does not
// divide the worker reserve block still walks nonces without gaps or repeats
// across the reserve boundary.
func TestCNUpx2GPUWorkerReserveBoundary(t *testing.T) {
	if err := hash.SetGPU(true, 0); err != nil {
		t.Skipf("CUDA GPU unavailable: %v", err)
	}
	batch := hash.GPUBatchSize("cn/upx2")
	if batch <= 0 {
		t.Skip("CUDA cn/upx2 batch path unavailable")
	}
	if kReserveCount%batch == 0 {
		t.Skipf("batch %d divides reserve %d", batch, kReserveCount)
	}
	t.Logf("%s batch %d", hash.GPUInfo(), batch)

	const size = 76
	job := &Job{algorithm: NewAlgorithm("cn/upx2"), size: size, height: 0, target: ^uint64(0)}
	for i := 0; i < size; i++ {
		job.blob[i] = byte(i*3 + 1)
	}
	// Start the 64-bit nonce at zero so results count from zero.
	for i := 43; i < 47; i++ {
		job.blob[i] = 0
	}
	seq := addNonceSequence()
	stat := &Stat{}
	result := make(chan *JobResult, 4096)
	w := NewWorker(result, stat)
	w.setJob(job, seq, &Nonce{})
	go w.start()
	defer atomic.AddUint64(&gSequence, 1)

	check := map[uint32]bool{
		0:                         true,
		uint32(batch - 1):         true,
		uint32(batch):             true,
		uint32(kReserveCount - 1): true,
		uint32(kReserveCount):     true,
		uint32(kReserveCount + 1): true,
	}
	h := hash.New()
	var next uint64
	timeout := time.After(2 * time.Minute)
	for next <= uint64(kReserveCount+1) {
		select {
		case r := <-result:
			if r.nonce != next {
				t.Fatalf("nonce = %d, want %d", r.nonce, next)
			}
			if check[uint32(next)] {
				blob := append([]byte(nil), job.blob[:size]...)
				binary.LittleEndian.PutUint64(blob[39:], r.nonce)
				sum, _ := h.SumMix(blob, "cn/upx2", 0, nil)
				if !bytes.Equal(sum, r.hash[:]) {
					t.Fatalf("nonce %d: got hash %x, want %x", r.nonce, r.hash[:], sum)
				}
			}
			next++
		case <-timeout:
			t.Fatalf("timed out at nonce %d", next)
		}
	}
	atomic.AddUint64(&gSequence, 1)
}

// TestGRGPUWorkerBatch checks the worker batch path for GhostRider, whose
// 4-byte nonce sits at offset 76 of the 80-byte header.
func TestGRGPUWorkerBatch(t *testing.T) {
	if err := hash.SetGPU(true, 0); err != nil {
		t.Skipf("CUDA GPU unavailable: %v", err)
	}
	if batch := hash.GPUBatchSize("gr"); batch <= 0 {
		t.Skip("CUDA gr batch path unavailable")
	}
	t.Logf("%s", hash.GPUInfo())

	job := &Job{algorithm: NewAlgorithm("gr"), size: 80, height: 0, target: ^uint64(0), noncePos: 76}
	for i := 0; i < 80; i++ {
		job.blob[i] = byte(i*5 + 3)
	}
	for i := 76; i < 80; i++ {
		job.blob[i] = 0
	}
	// Compute the CPU references with the GPU switched off.
	const want = 4
	cpuWant := make([][]byte, want)
	h := hash.New()
	if err := hash.SetGPU(false, 0); err != nil {
		t.Fatalf("SetGPU(false) = %v", err)
	}
	for i := 0; i < want; i++ {
		blob := append([]byte(nil), job.blob[:80]...)
		binary.LittleEndian.PutUint32(blob[76:], uint32(i))
		cpuWant[i], _ = h.SumMix(blob, "gr", 0, nil)
	}
	if err := hash.SetGPU(true, 0); err != nil {
		t.Fatalf("SetGPU(true) = %v", err)
	}

	seq := addNonceSequence()
	stat := &Stat{}
	result := make(chan *JobResult, 4096)
	w := NewWorker(result, stat)
	w.setJob(job, seq, &Nonce{})
	go w.start()
	defer atomic.AddUint64(&gSequence, 1)

	got := make([]*JobResult, 0, want)
	timeout := time.After(5 * time.Minute)
	for len(got) < want {
		select {
		case r := <-result:
			got = append(got, r)
		case <-timeout:
			t.Fatalf("timed out waiting for gr GPU worker results, got %d", len(got))
		}
	}
	atomic.AddUint64(&gSequence, 1)

	for i, r := range got {
		if r.nonce != uint64(i) {
			t.Fatalf("result %d nonce = %d, want %d", i, r.nonce, i)
		}
		if !bytes.Equal(r.hash[:], cpuWant[i]) {
			t.Fatalf("result %d nonce %d: got hash %x, want %x", i, r.nonce, r.hash[:], cpuWant[i])
		}
	}
}

// TestGPUWorkerFallback checks that a worker whose GPU was disabled hashes on
// the CPU and reports the same hashes.
func TestGPUWorkerFallback(t *testing.T) {
	if err := hash.SetGPU(true, 0); err != nil {
		t.Skipf("CUDA GPU unavailable: %v", err)
	}
	if err := hash.SetGPU(false, 0); err != nil {
		t.Fatalf("SetGPU(false) = %v", err)
	}
	defer hash.SetGPU(true, 0)

	const size = 76
	job := &Job{algorithm: NewAlgorithm("cn/upx2"), size: size, height: 0, target: ^uint64(0)}
	for i := 0; i < size; i++ {
		job.blob[i] = byte(i*3 + 1)
	}
	for i := 39; i < 47; i++ {
		job.blob[i] = 0
	}
	seq := addNonceSequence()
	stat := &Stat{}
	result := make(chan *JobResult, 16)
	w := NewWorker(result, stat)
	w.setJob(job, seq, &Nonce{})
	go w.start()
	defer atomic.AddUint64(&gSequence, 1)

	const want = 2
	got := make([]*JobResult, 0, want)
	timeout := time.After(time.Minute)
	for len(got) < want {
		select {
		case r := <-result:
			got = append(got, r)
		case <-timeout:
			t.Fatalf("timed out waiting for CPU fallback results, got %d", len(got))
		}
	}
	atomic.AddUint64(&gSequence, 1)

	h := hash.New()
	for i, r := range got {
		if r.nonce != uint64(i) {
			t.Fatalf("result %d nonce = %d, want %d", i, r.nonce, i)
		}
		blob := append([]byte(nil), job.blob[:size]...)
		binary.LittleEndian.PutUint64(blob[39:], r.nonce)
		sum, _ := h.SumMix(blob, "cn/upx2", 0, nil)
		if !bytes.Equal(sum, r.hash[:]) {
			t.Fatalf("result %d nonce %d: got hash %x, want %x", i, r.nonce, r.hash[:], sum)
		}
	}
}

// TestCNCCXGPUWorkerBatch checks the worker batch path for a CryptoNight
// algorithm, whose GPU results carry no mix hash.
func TestCNCCXGPUWorkerBatch(t *testing.T) {
	if err := hash.SetGPU(true, 0); err != nil {
		t.Skipf("CUDA GPU unavailable: %v", err)
	}
	if batch := hash.GPUBatchSize("cn/ccx"); batch <= 0 {
		t.Skip("CUDA cn/ccx batch path unavailable")
	}
	t.Logf("%s", hash.GPUInfo())

	const size = 76
	job := &Job{algorithm: NewAlgorithm("cn/ccx"), size: size, height: 0, target: ^uint64(0)}
	for i := 0; i < size; i++ {
		job.blob[i] = byte(i*3 + 1)
	}
	seq := addNonceSequence()
	stat := &Stat{}
	result := make(chan *JobResult, 8192)
	w := NewWorker(result, stat)
	w.setJob(job, seq, &Nonce{})
	go w.start()
	defer atomic.AddUint64(&gSequence, 1)

	const want = 4
	got := make([]*JobResult, 0, want)
	timeout := time.After(5 * time.Minute)
	for len(got) < want {
		select {
		case r := <-result:
			got = append(got, r)
		case <-timeout:
			t.Fatalf("timed out waiting for cn/ccx GPU worker results, got %d", len(got))
		}
	}
	atomic.AddUint64(&gSequence, 1)

	h := hash.New()
	for i, r := range got {
		if uint32(r.nonce) != uint32(i) {
			t.Fatalf("result %d nonce low = %d, want %d", i, uint32(r.nonce), i)
		}
		if len(r.mix) != 0 {
			t.Fatalf("result %d: expected empty mix, got %x", i, r.mix)
		}
		blob := append([]byte(nil), job.blob[:size]...)
		binary.LittleEndian.PutUint64(blob[39:], r.nonce)
		sum, _ := h.SumMix(blob, "cn/ccx", 0, nil)
		if !bytes.Equal(sum, r.hash[:]) {
			t.Fatalf("result %d nonce %d: got hash %x, want %x", i, r.nonce, r.hash[:], sum)
		}
	}
}
