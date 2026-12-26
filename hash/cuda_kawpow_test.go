//go:build cuda && cgo && (windows || linux)

package hash

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

func enableTestGPU(t *testing.T) {
	t.Helper()
	if err := SetGPU(true, 0); err != nil {
		t.Skipf("CUDA GPU unavailable: %v", err)
	}
	t.Logf("%s", GPUInfo())
}

func TestKawPowGPUVectors(t *testing.T) {
	enableTestGPU(t)
	h := New()
	for i, v := range kawpowVectors {
		blob := make([]byte, 40)
		copy(blob, v.header[:])
		binary.LittleEndian.PutUint64(blob[32:], v.nonce)

		out, mix := h.SumMix(blob, kawpowAlgo, uint64(v.height), nil)
		if len(out) != 32 || len(mix) != 32 {
			t.Fatalf("vector %d: short output hash=%x mix=%x", i, out, mix)
		}
		if hexStr(out) != v.hash || hexStr(mix) != v.mix {
			t.Fatalf("vector %d (height %d nonce %x): got hash %x mix %x, want hash %s mix %s",
				i, v.height, v.nonce, out, mix, v.hash, v.mix)
		}

		const batch = 16
		hashes, mixes, ok := h.SumMixBatch(blob, kawpowAlgo, uint64(v.height), nil, batch, 32)
		if !ok {
			t.Fatalf("vector %d: batch failed", i)
		}
		if len(hashes) != batch*32 || len(mixes) != batch*32 {
			t.Fatalf("vector %d: batch sizes %d/%d", i, len(hashes), len(mixes))
		}
		if hexStr(hashes[:32]) != v.hash || hexStr(mixes[:32]) != v.mix {
			t.Fatalf("vector %d: batch slot 0 hash %x mix %x, want %s / %s",
				i, hashes[:32], mixes[:32], v.hash, v.mix)
		}

		l := kpGetLight(uint32(v.height) / kpEpochLength)
		for _, idx := range []int{1, 5, batch - 1} {
			nonce := uint64(uint32(v.nonce)+uint32(idx)) | (v.nonce & 0xffffffff00000000)
			wantOut, wantMix := kawpowCalculate(v.header, nonce, v.height, l)
			gotOut := hashes[idx*32 : (idx+1)*32]
			gotMix := mixes[idx*32 : (idx+1)*32]
			if !bytes.Equal(gotOut, wantOut[:]) || !bytes.Equal(gotMix, wantMix[:]) {
				t.Fatalf("vector %d batch slot %d (nonce %x): got hash %x mix %x, want hash %x mix %x",
					i, idx, nonce, gotOut, gotMix, wantOut, wantMix)
			}
		}
	}
}

func TestKawPowGPUBenchmark(t *testing.T) {
	enableTestGPU(t)
	h := New()
	blob := make([]byte, 40)
	for i := range blob {
		blob[i] = byte(i)
	}

	start := time.Now()
	if _, _, ok := h.SumMixBatch(blob, kawpowAlgo, 0, nil, gpuBatchCount, 32); !ok {
		t.Fatal("warmup batch failed")
	}
	t.Logf("epoch 0 DAG build plus first batch: %v", time.Since(start))

	batches := 0
	start = time.Now()
	for time.Since(start) < 3*time.Second {
		if _, _, ok := h.SumMixBatch(blob, kawpowAlgo, 0, nil, gpuBatchCount, 32); !ok {
			t.Fatalf("batch %d failed", batches)
		}
		batches++
	}
	elapsed := time.Since(start).Seconds()
	if elapsed <= 0 {
		elapsed = 1
	}
	t.Logf("GPU kawpow speed: %.2f H/s (%d batches of %d nonces in %v)",
		float64(batches*gpuBatchCount)/elapsed, batches, gpuBatchCount, time.Since(start))
}

func hexStr(b []byte) string {
	const hexdigits = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = hexdigits[v>>4]
		out[i*2+1] = hexdigits[v&0xf]
	}
	return string(out)
}
