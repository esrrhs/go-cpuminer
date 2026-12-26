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
