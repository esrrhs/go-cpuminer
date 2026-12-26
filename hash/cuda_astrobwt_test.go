//go:build cuda && cgo && (windows || linux)

package hash

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"
)

func TestAstroBWTGPUCudaVector(t *testing.T) {
	enableTestGPU(t)
	h := New()
	start := time.Now()
	got := h.Sum(cnTestInput, astrobwtAlgo, 0, nil)
	if hex.EncodeToString(got) != astrobwtVector {
		t.Fatalf("astrobwt: got %x, want %s", got, astrobwtVector)
	}
	t.Logf("astrobwt single GPU hash: %v", time.Since(start))
}

func TestAstroBWTGPUCudaBatchNonces(t *testing.T) {
	enableTestGPU(t)
	h := New()
	const batch = 4
	const base = uint32(0x11223344)
	blob := append([]byte(nil), cnTestInput...)
	binary.LittleEndian.PutUint32(blob[39:], base)
	start := time.Now()
	hashes, mixes, ok := h.SumMixBatch(blob, astrobwtAlgo, 0, nil, batch, 39)
	if !ok {
		t.Fatal("astrobwt: batch failed")
	}
	if mixes != nil {
		t.Fatalf("astrobwt: expected nil mix, got %d bytes", len(mixes))
	}
	t.Logf("astrobwt batch of %d GPU hashes: %v", batch, time.Since(start))
	for i := 0; i < batch; i++ {
		slot := append([]byte(nil), cnTestInput...)
		binary.LittleEndian.PutUint32(slot[39:], base+uint32(i))
		want := astrobwtSum(slot)
		got := hashes[i*32 : (i+1)*32]
		if hex.EncodeToString(got) != hex.EncodeToString(want) {
			t.Fatalf("astrobwt slot %d nonce %x: got %x, want %x",
				i, base+uint32(i), got, want)
		}
	}
}
