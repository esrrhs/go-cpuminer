//go:build cuda && cgo && (windows || linux)

package hash

import (
	"encoding/binary"
	"encoding/hex"
	"sort"
	"testing"
	"time"
)

func cnCPUSum(algo string, blob []byte) []byte {
	return cnCPUSumHeight(algo, blob, 0)
}

func cnCPUSumHeight(algo string, blob []byte, height uint64) []byte {
	h := New()
	if algo == cnGPUAlgo {
		return h.cnExtState(cnGPUMem).sumGPU(blob)
	}
	if v, ok := cnExtVariants[algo]; ok {
		return h.cnExtState(v.memBytes).sum(v, blob)
	}
	return h.cn.Sum(blob, algo, height)
}

func cnVariantTestAlgos() []string {
	var algos []string
	for algo := range cnClassicParams {
		algos = append(algos, algo)
	}
	for algo := range cnExtVariants {
		if _, ok := cnGenericParams(algo); ok {
			algos = append(algos, algo)
		}
	}
	sort.Strings(algos)
	return algos
}

func cnVariantTestHeight(algo string) uint64 {
	if algo == "cn/r" {
		return 1806260
	}
	return 0
}

func TestCNVariantGPUCudaVectors(t *testing.T) {
	enableTestGPU(t)
	h := New()
	for _, algo := range cnVariantTestAlgos() {
		height := cnVariantTestHeight(algo)
		start := time.Now()
		got := h.Sum(cnTestInput, algo, height, nil)
		want := cnCPUSumHeight(algo, cnTestInput, height)
		if len(got) != 32 || hex.EncodeToString(got) != hex.EncodeToString(want) {
			t.Fatalf("%s: got %x, want %x", algo, got, want)
		}
		t.Logf("%s single GPU hash: %v", algo, time.Since(start))
	}
}

func TestCNVariantGPUCudaBatchNonces(t *testing.T) {
	enableTestGPU(t)
	h := New()
	const batch = 2
	const base = uint32(0x11223344)
	for _, algo := range cnVariantTestAlgos() {
		height := cnVariantTestHeight(algo)
		blob := append([]byte(nil), cnTestInput...)
		binary.LittleEndian.PutUint32(blob[39:], base)
		start := time.Now()
		hashes, mixes, ok := h.SumMixBatch(blob, algo, height, nil, batch, 39)
		if !ok {
			t.Fatalf("%s: batch failed", algo)
		}
		if mixes != nil {
			t.Fatalf("%s: expected nil mix, got %d bytes", algo, len(mixes))
		}
		t.Logf("%s batch of %d GPU hashes: %v", algo, batch, time.Since(start))
		for i := 0; i < batch; i++ {
			slot := append([]byte(nil), cnTestInput...)
			binary.LittleEndian.PutUint32(slot[39:], base+uint32(i))
			want := cnCPUSumHeight(algo, slot, height)
			got := hashes[i*32 : (i+1)*32]
			if hex.EncodeToString(got) != hex.EncodeToString(want) {
				t.Fatalf("%s slot %d nonce %x: got %x, want %x",
					algo, i, base+uint32(i), got, want)
			}
		}
	}
}

func TestCNGPUCudaVectors(t *testing.T) {
	enableTestGPU(t)
	h := New()
	for _, tc := range []struct {
		algo string
		want string
	}{
		{cnCCXAlgo, cnExtVectors[cnCCXAlgo]},
		{cnGPUAlgo, cnGPUVector},
	} {
		start := time.Now()
		got := h.Sum(cnTestInput, tc.algo, 0, nil)
		if hex.EncodeToString(got) != tc.want {
			t.Fatalf("%s: got %x, want %s", tc.algo, got, tc.want)
		}
		t.Logf("%s single GPU hash: %v", tc.algo, time.Since(start))
	}
}

func TestCNGPUCudaBatchNonces(t *testing.T) {
	enableTestGPU(t)
	h := New()
	const batch = 2
	const base = uint32(0x11223344)
	for _, tc := range []struct {
		algo string
	}{
		{cnGPUAlgo},
		{cnCCXAlgo},
	} {
		blob := append([]byte(nil), cnTestInput...)
		binary.LittleEndian.PutUint32(blob[39:], base)
		start := time.Now()
		hashes, mixes, ok := h.SumMixBatch(blob, tc.algo, 0, nil, batch, 39)
		if !ok {
			t.Fatalf("%s: batch failed", tc.algo)
		}
		if mixes != nil {
			t.Fatalf("%s: expected nil mix, got %d bytes", tc.algo, len(mixes))
		}
		t.Logf("%s batch of %d GPU hashes: %v", tc.algo, batch, time.Since(start))
		for i := 0; i < batch; i++ {
			slot := append([]byte(nil), cnTestInput...)
			binary.LittleEndian.PutUint32(slot[39:], base+uint32(i))
			want := cnCPUSum(tc.algo, slot)
			got := hashes[i*32 : (i+1)*32]
			if hex.EncodeToString(got) != hex.EncodeToString(want) {
				t.Fatalf("%s slot %d nonce %x: got %x, want %x",
					tc.algo, i, base+uint32(i), got, want)
			}
		}
	}
}
