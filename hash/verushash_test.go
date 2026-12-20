package hash

import (
	"encoding/hex"
	"testing"
)

// TestVerusHash checks VerusHash 2.2 against the digests produced by compiling
// VerusCoin's src/crypto with the hardware AES-NI/PCLMUL/SSE4.1 CLHash loop
// (haraka_portable.c provides the Haraka rounds). The same harness was
// cross-checked against this implementation iteration by iteration inside the
// CLHash loop, and it also covers the block-length cases that exercise the
// FillExtra paths of VerusHash's finalisation.
func TestVerusHash(t *testing.T) {
	for _, v := range verusHashVectors {
		if got := hex.EncodeToString(verusHash(v.in)); got != v.want {
			t.Fatalf("verushash(%s) = %s, want %s", v.name, got, v.want)
		}
	}
}
