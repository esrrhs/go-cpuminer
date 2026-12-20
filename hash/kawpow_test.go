package hash

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestKawPowVectors(t *testing.T) {
	if !testKawPow() {
		t.Fatal("kawpow reference vectors failed")
	}
}

func TestKawPowSum(t *testing.T) {
	h := New()
	for _, v := range kawpowVectors {
		blob := make([]byte, 40)
		copy(blob, v.header[:])
		binary.LittleEndian.PutUint64(blob[32:], v.nonce)
		got := h.Sum(blob, kawpowAlgo, uint64(v.height), nil)
		if hex.EncodeToString(got) != v.hash {
			t.Fatalf("height %d nonce %x: got %x want %s", v.height, v.nonce, got, v.hash)
		}
	}
	if got := h.Sum(make([]byte, 32), kawpowAlgo, 0, nil); got != nil {
		t.Fatalf("short blob should be rejected, got %x", got)
	}
}

func TestKawPowSeedHash(t *testing.T) {
	// The seed hash rvn.2miners.com:6060 sent together with height 4676596.
	// It must equal the epoch 623 seed, which locks kpEpochLength to the
	// height-to-epoch mapping the pools use.
	want := "c6313f14198fbbd25c06674f47156a67478f6706a41ca58b9b61d2bf1036346b"
	if got := kpSeed(4676596 / kpEpochLength); hex.EncodeToString(got[:]) != want {
		t.Fatalf("epoch %d seed hash = %x, want %s", 4676596/kpEpochLength, got, want)
	}
}

func TestKawPowEpochSizes(t *testing.T) {
	// Known values from the ethash cache_sizes/dag_sizes tables.
	if got := kpCacheSize(0); got != 16776896 {
		t.Fatalf("epoch 0 cache size = %d", got)
	}
	if got := kpDagSize(0); got != 1073739904 {
		t.Fatalf("epoch 0 dag size = %d", got)
	}
	if got := kpCacheSize(1); got != 16907456 {
		t.Fatalf("epoch 1 cache size = %d", got)
	}
	if got := kpDagSize(1); got != 1082130304 {
		t.Fatalf("epoch 1 dag size = %d", got)
	}
	if got := kpCacheSize(2047); got != 285081536 {
		t.Fatalf("epoch 2047 cache size = %d", got)
	}
	if got := kpDagSize(2047); got != 18245220736 {
		t.Fatalf("epoch 2047 dag size = %d", got)
	}
}
