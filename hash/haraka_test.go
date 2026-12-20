package hash

import (
	"encoding/hex"
	"testing"
)

// The Haraka vectors below were produced on 2026-12-20 by compiling VerusCoin's
// src/crypto/haraka_portable.c with gcc -O2 and running haraka512_port /
// haraka256_port on the two inputs used here. haraka256 of the counter input
// also matches the published Haraka v2 test vector 8027ccb8…2c1c.
func TestHaraka(t *testing.T) {
	counter := make([]byte, 32)
	for i := range counter {
		counter[i] = byte(i)
	}
	zeros := make([]byte, 32)
	counter64 := make([]byte, 64)
	for i := range counter64 {
		counter64[i] = byte(i)
	}
	zeros64 := make([]byte, 64)
	cases := []struct {
		fn   func([]byte, []byte)
		in   []byte
		want string
	}{
		{haraka512Port, zeros64, "6165454b61dae9b53d086b1a01d6764a911b2a4707cd23640ab148b3db65caf3"},
		{haraka256Port, zeros, "583066c7dd645eee22980f3c35971b702973d03a029eb246eb44eceb4a4f5863"},
		{haraka512Port, counter64, "be7f723b4e80a99813b292287f306f625a6d57331cae5f34dd9277b0945be2aa"},
		{haraka256Port, counter, "8027ccb87949774b78d0545fb72bf70c695c2a0923cbd47bba1159efbf2b2c1c"},
	}
	for _, c := range cases {
		out := make([]byte, 32)
		c.fn(out, c.in)
		if got := hex.EncodeToString(out); got != c.want {
			t.Fatalf("haraka(%x) = %s, want %s", c.in, got, c.want)
		}
	}
}
