//go:build cuda && cgo && (windows || linux)

package hash

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"sort"
	"testing"
	"time"
)

func yespowerTestAlgos() []string {
	algos := make([]string, 0, len(yespowerVariants))
	for algo := range yespowerVariants {
		algos = append(algos, algo)
	}
	sort.Strings(algos)
	return algos
}

func TestYespowerGPUCudaVectors(t *testing.T) {
	enableTestGPU(t)
	h := New()
	src := yespowerTestInput()
	for _, algo := range yespowerTestAlgos() {
		v := yespowerVariants[algo]
		start := time.Now()
		got := h.Sum(src, algo, 0, nil)
		want := yespowerSum(src, v)
		if !bytes.Equal(got, want) {
			t.Fatalf("%s: got %x, want %x", algo, got, want)
		}
		t.Logf("%s single GPU hash: %v", algo, time.Since(start))
	}
}

func TestYespowerGPUCudaBatchNonces(t *testing.T) {
	enableTestGPU(t)
	h := New()
	const batch = 4
	const base = uint32(0x11223344)
	blob := append([]byte(nil), yespowerTestInput()...)
	binary.LittleEndian.PutUint32(blob[39:], base)
	for _, algo := range yespowerTestAlgos() {
		v := yespowerVariants[algo]
		start := time.Now()
		hashes, mixes, ok := h.SumMixBatch(blob, algo, 0, nil, batch, 39)
		if !ok {
			t.Fatalf("%s: batch failed", algo)
		}
		if mixes != nil {
			t.Fatalf("%s: expected nil mix, got %d bytes", algo, len(mixes))
		}
		t.Logf("%s batch of %d GPU hashes: %v", algo, batch, time.Since(start))
		for i := 0; i < batch; i++ {
			slot := append([]byte(nil), blob...)
			binary.LittleEndian.PutUint32(slot[39:], base+uint32(i))
			want := yespowerSum(slot, v)
			got := hashes[i*32 : (i+1)*32]
			if hex.EncodeToString(got) != hex.EncodeToString(want) {
				t.Fatalf("%s slot %d nonce %x: got %x, want %x",
					algo, i, base+uint32(i), got, want)
			}
		}
	}
}
