//go:build !cuda || !cgo || (!windows && !linux)

package hash

import "testing"

// TestGPUStubFallback checks that a build without the CUDA backend reports no
// GPU algorithms, rejects enabling the GPU and keeps every hash on the CPU.
func TestGPUStubFallback(t *testing.T) {
	if GPUAvailable() {
		t.Fatal("GPUAvailable = true without the cuda build tag")
	}
	if GPUDefault() {
		t.Fatal("GPUDefault = true without the cuda build tag")
	}
	if err := SetGPU(true, 0); err == nil {
		t.Fatal("SetGPU(true) succeeded without the cuda build tag")
	}
	if err := SetGPU(false, 0); err != nil {
		t.Fatalf("SetGPU(false) = %v", err)
	}
	h := New()
	blob := make([]byte, 80)
	for i := range blob {
		blob[i] = byte(i*5 + 3)
	}
	for _, algo := range Algo() {
		if GPUAlgo(algo) {
			t.Fatalf("%s reports a GPU path without the cuda build tag", algo)
		}
		if batch := GPUBatchSize(algo); batch != 0 {
			t.Fatalf("%s batch = %d without the cuda build tag", algo, batch)
		}
		if _, _, ok := h.SumMixBatch(blob, algo, 0, []byte("test seed"), 1, GPUNonceOffset(algo)); ok {
			t.Fatalf("%s batch hashed on GPU without the cuda build tag", algo)
		}
	}
	if sum := h.Sum(blob, "cn/upx2", 0, nil); len(sum) != 32 {
		t.Fatalf("CPU fallback hash length = %d", len(sum))
	}
}
