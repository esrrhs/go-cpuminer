//go:build cuda && cgo && (windows || linux)

package hash

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"
)

func TestGhostRiderGPUCudaVectors(t *testing.T) {
	enableTestGPU(t)
	h := New()
	blob1 := make([]byte, 80)
	blob1[4] = 0x10
	blob1[5] = 0x02
	blob2 := make([]byte, 80)
	blob2[4] = 0x43
	blob2[5] = 0x05
	start := time.Now()
	got1 := append([]byte(nil), h.Sum(blob1, grAlgo, 0, nil)...)
	t.Logf("ghostrider single GPU hash: %v", time.Since(start))
	if hex.EncodeToString(got1) != hex.EncodeToString(h.ghostRiderSum(blob1)) {
		t.Fatalf("ghostrider blob1: got %x, want %x", got1, h.ghostRiderSum(blob1))
	}
	got2 := h.Sum(blob2, grAlgo, 0, nil)
	if hex.EncodeToString(got2) != hex.EncodeToString(h.ghostRiderSum(blob2)) {
		t.Fatalf("ghostrider blob2: got %x, want %x", got2, h.ghostRiderSum(blob2))
	}
	xor := make([]byte, 32)
	for i := range xor {
		xor[i] = got1[i] ^ got2[i]
	}
	const wantXor = "42170cc185e6763cc7cb27c417392de2296b406685a4e3d38ce9a58f10fc81e4"
	if hex.EncodeToString(xor) != wantXor {
		t.Fatalf("ghostrider reference xor: got %x, want %s", xor, wantXor)
	}
}

func TestGhostRiderGPUCudaBatchNonces(t *testing.T) {
	enableTestGPU(t)
	h := New()
	const batch = 4
	const base = uint32(0x11223344)
	blob := make([]byte, 80)
	for i := 0; i < 80; i++ {
		blob[i] = byte(i*7 + 3)
	}
	blob[4] = 0x43
	blob[5] = 0x05
	binary.LittleEndian.PutUint32(blob[76:], base)
	start := time.Now()
	hashes, mixes, ok := h.SumMixBatch(blob, grAlgo, 0, nil, batch, 76)
	if !ok {
		t.Fatal("ghostrider: batch failed")
	}
	if mixes != nil {
		t.Fatalf("ghostrider: expected nil mix, got %d bytes", len(mixes))
	}
	t.Logf("ghostrider batch of %d GPU hashes: %v", batch, time.Since(start))
	for i := 0; i < batch; i++ {
		slot := append([]byte(nil), blob...)
		binary.LittleEndian.PutUint32(slot[76:], base+uint32(i))
		want := h.ghostRiderSum(slot)
		got := hashes[i*32 : (i+1)*32]
		if hex.EncodeToString(got) != hex.EncodeToString(want) {
			t.Fatalf("ghostrider slot %d nonce %x: got %x, want %x",
				i, base+uint32(i), got, want)
		}
	}
}
