package hash

import (
	"encoding/hex"
	"testing"
)

func TestYespowerVectors(t *testing.T) {
	in := yespowerTestInput()
	for _, v := range yespowerVectors {
		got := hex.EncodeToString(yespowerSum(in, v.variant()))
		if got != v.want {
			t.Fatalf("yespower(%d, %d, %d, %q, fromInput=%v) = %s, want %s",
				v.version, v.n, v.r, v.pers, v.fromIn, got, v.want)
		}
	}
}

func TestYespowerSupported(t *testing.T) {
	for name := range yespowerVariants {
		if !Supported(name) {
			t.Fatalf("%s not listed as supported", name)
		}
		if !Test(name) {
			t.Fatalf("%s failed its vector test", name)
		}
	}
}

func TestYespowerSumNilSeed(t *testing.T) {
	var h Hasher
	blob := make([]byte, 80)
	got := h.Sum(blob, "yespower", 0, nil)
	if len(got) != 32 {
		t.Fatalf("got %d bytes, want 32", len(got))
	}
}
