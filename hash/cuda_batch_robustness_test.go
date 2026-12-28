//go:build cuda && cgo && (windows || linux)

package hash

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// TestGPUBatchBounds checks that every GPU algorithm reports a positive batch
// within the global cap and rejects one hash more than its batch.
func TestGPUBatchBounds(t *testing.T) {
	enableTestGPU(t)
	h := New()
	blob := make([]byte, 80)
	for i := range blob {
		blob[i] = byte(i*7 + 1)
	}
	seed := []byte("test seed")
	algos := Algo()
	gpuCount := 0
	for _, algo := range algos {
		if !GPUAlgo(algo) {
			continue
		}
		gpuCount++
		batch := GPUBatchSize(algo)
		if batch <= 0 || batch > gpuBatchCount {
			t.Fatalf("%s batch = %d, want 1..%d", algo, batch, gpuBatchCount)
		}
		offset := GPUNonceOffset(algo)
		if _, _, ok := h.SumMixBatch(blob, algo, 0, seed, batch+1, offset); ok {
			t.Fatalf("%s accepted batch+1 (%d) hashes", algo, batch+1)
		}
		if _, _, ok := h.SumMixBatch(blob, algo, 0, seed, 0, offset); ok {
			t.Fatalf("%s accepted an empty batch", algo)
		}
	}
	if gpuCount != len(algos) {
		t.Fatalf("GPU algorithms = %d, want all %d", gpuCount, len(algos))
	}
}

// gpuTestCPUSum hashes blob on the CPU regardless of the GPU state.
func gpuTestCPUSum(h *Hasher, algo string, blob []byte, height uint64) []byte {
	switch algo {
	case grAlgo:
		return h.ghostRiderSum(blob)
	case verusHashAlgo:
		return verusHash(blob)
	}
	if _, ok := argon2Variants[algo]; ok {
		return argon2Sum(algo, blob)
	}
	if v, ok := yespowerVariants[algo]; ok {
		return yespowerSum(blob, v)
	}
	return cnCPUSumHeight(algo, blob, height)
}

// TestGPUMaxBatch runs one full batch for representative families and checks
// the last slot against the CPU hash of the last nonce.
func TestGPUMaxBatch(t *testing.T) {
	enableTestGPU(t)
	gpuMu.Lock()
	if st := gpuState; st != nil {
		st.releaseScratch()
	}
	gpuMu.Unlock()
	defer func() {
		gpuMu.Lock()
		if st := gpuState; st != nil {
			st.releaseScratch()
		}
		gpuMu.Unlock()
	}()
	h := New()
	seed := []byte("test seed")
	algos := []string{"cn/upx2", "cn/ccx", "cn-heavy/0", "argon2/chukwa", "verushash", "gr", "yescryptr8"}
	for _, algo := range algos {
		batch := GPUBatchSize(algo)
		if batch <= 0 {
			t.Fatalf("%s batch unavailable", algo)
		}
		blob := make([]byte, 80)
		for i := range blob {
			blob[i] = byte(i*3 + 1)
		}
		offset := 39
		if algo == "gr" {
			offset = 76
		}
		// Start the nonce at zero so the last slot is batch-1.
		for i := offset; i < offset+4; i++ {
			blob[i] = 0
		}
		hashes, _, ok := h.SumMixBatch(blob, algo, 0, seed, batch, offset)
		if !ok {
			t.Fatalf("%s batch of %d failed", algo, batch)
		}
		if len(hashes) != batch*32 {
			t.Fatalf("%s batch hashes = %d, want %d", algo, len(hashes), batch*32)
		}
		last := append([]byte(nil), blob...)
		binary.LittleEndian.PutUint32(last[offset:], uint32(batch-1))
		want := gpuTestCPUSum(h, algo, last, 0)
		got := hashes[(batch-1)*32 : batch*32]
		if !bytes.Equal(got, want) {
			t.Fatalf("%s last slot (nonce %d): got %x, want %x", algo, batch-1, got, want)
		}
	}
}

// TestGPUDisabledFallback checks that disabling the GPU at runtime sends batch
// and single hashes back to the CPU with identical results.
func TestGPUDisabledFallback(t *testing.T) {
	enableTestGPU(t)
	h := New()
	blob := make([]byte, 76)
	for i := range blob {
		blob[i] = byte(i*5 + 2)
	}
	hashes, _, ok := h.SumMixBatch(blob, "cn/upx2", 0, nil, 2, 39)
	if !ok {
		t.Fatal("GPU batch failed before disabling")
	}
	gpuFirst := append([]byte(nil), hashes[:32]...)

	if err := SetGPU(false, 0); err != nil {
		t.Fatalf("SetGPU(false) = %v", err)
	}
	defer SetGPU(true, 0)
	if GPUAvailable() {
		t.Fatal("GPUAvailable = true after SetGPU(false)")
	}
	for _, algo := range Algo() {
		if GPUAlgo(algo) {
			t.Fatalf("%s reports GPU available after SetGPU(false)", algo)
		}
		if batch := GPUBatchSize(algo); batch != 0 {
			t.Fatalf("%s batch = %d after SetGPU(false)", algo, batch)
		}
		if _, _, ok := h.SumMixBatch(blob, algo, 0, []byte("test seed"), 1, 39); ok {
			t.Fatalf("%s batch hashed after SetGPU(false)", algo)
		}
	}
	cpuFirst := h.Sum(blob, "cn/upx2", 0, nil)
	if !bytes.Equal(cpuFirst, gpuFirst) {
		t.Fatalf("CPU fallback hash %x != GPU hash %x", cpuFirst, gpuFirst)
	}
}

// TestGPULowVRAMFallback checks that a GPU with too little free VRAM reports
// batch size zero and falls back to the CPU instead of failing.
func TestGPULowVRAMFallback(t *testing.T) {
	enableTestGPU(t)
	gpuMu.Lock()
	st := gpuState
	saved := st.freeMiB
	st.freeMiB = 512
	gpuMu.Unlock()
	defer func() {
		gpuMu.Lock()
		st.freeMiB = saved
		gpuMu.Unlock()
	}()

	h := New()
	blob := make([]byte, 80)
	for i := range blob {
		blob[i] = byte(i + 1)
	}
	for _, algo := range []string{"cn/0", "cn/gpu", "rx/0", "argon2/chukwa"} {
		if batch := GPUBatchSize(algo); batch != 0 {
			t.Fatalf("%s batch = %d with 512 MiB free, want 0", algo, batch)
		}
		if _, _, ok := h.SumMixBatch(blob, algo, 0, []byte("test seed"), 1, 39); ok {
			t.Fatalf("%s hashed on GPU with 512 MiB free", algo)
		}
	}
	if sum := h.Sum(blob, "cn/0", 0, nil); len(sum) != 32 {
		t.Fatalf("CPU fallback cn/0 hash length = %d", len(sum))
	}
}
