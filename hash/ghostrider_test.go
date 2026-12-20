package hash

import (
	"encoding/hex"
	"testing"
)

func TestGhostRiderVector(t *testing.T) {
	blob := make([]byte, 80)
	blob[4] = 0x10
	blob[5] = 0x02
	h := New()
	h1 := h.ghostRiderSum(blob)

	blob[4] = 0x43
	blob[5] = 0x05
	h2 := h.ghostRiderSum(blob)

	got := make([]byte, 32)
	for i := range got {
		got[i] = h1[i] ^ h2[i]
	}
	want := "42170cc185e6763cc7cb27c417392de2296b406685a4e3d38ce9a58f10fc81e4"
	if hex.EncodeToString(got) != want {
		t.Fatalf("gr = %s, want %s", hex.EncodeToString(got), want)
	}
}

func TestGhostRiderSupported(t *testing.T) {
	if !Supported("gr") {
		t.Fatal("gr not supported")
	}
	if !Test("gr") {
		t.Fatal("gr failed its reference vector")
	}
	if got := New().Sum(make([]byte, 80), "gr", 0, nil); len(got) != 32 {
		t.Fatalf("got %d bytes, want 32", len(got))
	}
}
