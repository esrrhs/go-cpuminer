//go:build cuda && cgo && (windows || linux)

package hash

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"
)

func TestVerusHashGPUCudaVectors(t *testing.T) {
	enableTestGPU(t)
	h := New()
	for _, v := range verusHashVectors {
		start := time.Now()
		got := h.Sum(v.in, verusHashAlgo, 0, nil)
		if hex.EncodeToString(got) != v.want {
			t.Fatalf("verushash(%s): got %x, want %s", v.name, got, v.want)
		}
		t.Logf("verushash(%s) single GPU hash: %v", v.name, time.Since(start))
	}
}

func TestVerusHashGPUCudaBatchNonces(t *testing.T) {
	enableTestGPU(t)
	h := New()
	const batch = 128
	const base = uint32(0x11223344)
	blob := append([]byte(nil), cnTestInput...)
	binary.LittleEndian.PutUint32(blob[39:], base)
	start := time.Now()
	hashes, mixes, ok := h.SumMixBatch(blob, verusHashAlgo, 0, nil, batch, 39)
	if !ok {
		t.Fatal("verushash: batch failed")
	}
	if mixes != nil {
		t.Fatalf("verushash: expected nil mix, got %d bytes", len(mixes))
	}
	t.Logf("verushash batch of %d GPU hashes: %v", batch, time.Since(start))
	for i := 0; i < batch; i++ {
		slot := append([]byte(nil), cnTestInput...)
		binary.LittleEndian.PutUint32(slot[39:], base+uint32(i))
		want := verusHash(slot)
		got := hashes[i*32 : (i+1)*32]
		if hex.EncodeToString(got) != hex.EncodeToString(want) {
			t.Fatalf("verushash slot %d nonce %x: got %x, want %x",
				i, base+uint32(i), got, want)
		}
	}
}
