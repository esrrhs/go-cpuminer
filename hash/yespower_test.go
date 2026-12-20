package hash

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/big"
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

func TestYescryptAliases(t *testing.T) {
	// yescryptr16 and yescryptr32 are the yescrypt 0.5 core with a fixed client
	// key, which is the same function as yespower 0.5 with that personalization.
	pairs := [][2]string{
		{"yescryptr16", "yespower-cryply"},
		{"yescryptr32", "yespower-wavi"},
	}
	in := yespowerTestInput()
	var h Hasher
	for _, p := range pairs {
		if !Supported(p[0]) || !Test(p[0]) {
			t.Fatalf("%s not supported or failed its vector", p[0])
		}
		got := hex.EncodeToString(h.Sum(in, p[0], 0, nil))
		want := hex.EncodeToString(h.Sum(in, p[1], 0, nil))
		if got != want {
			t.Fatalf("%s = %s, want %s (same as %s)", p[0], got, want, p[1])
		}
	}
	for _, name := range []string{"yescrypt", "yescryptr8"} {
		if !Supported(name) || !Test(name) {
			t.Fatalf("%s not supported or failed its vector", name)
		}
	}
	// yescryptr8 must differ from the N=2048, r=8 case without a client key.
	r8 := hex.EncodeToString(h.Sum(in, "yescryptr8", 0, nil))
	plain := hex.EncodeToString(h.Sum(in, "yescrypt", 0, nil))
	if r8 == plain {
		t.Fatalf("yescryptr8 equals yescrypt, the client key was ignored")
	}
}

// TestYescryptFennecBlock checks the yescryptr16 implementation against a real
// Fennec (FNNC) mainnet block. The header below is the 80-byte serialization of
// block 812737 (version, previous block, merkle root, time, bits, nonce) from
// the public explorer https://scan.fennecblockchain.com/api/getblock.
//
// Fennec keeps the Bitcoin double SHA-256 block hash as the chain identity and
// applies yescryptr16 only to the proof of work, so the two are checked
// separately: SHA256d(header) must equal the block hash from the explorer, and
// yescryptr16(header) must equal the value the pool's reference implementation
// computes for this header and must satisfy the target encoded in bits.
func TestYescryptFennecBlock(t *testing.T) {
	const header = "0000002086828aabd47755ae2279abeb4f4f5f83c83d568878de504421623b531fe62b17ff9b783106383eb97442568f34c078d77b6cca73401cb118718e6247a75a0aa26bc3276be8e1011e80000ef3"
	const blockHash = "53e25e799b69cc5168d0e5ee4414db247d4987734b30d1fa023983a23cae37b1"
	const wantPow = "835504db373769a7f744aa6e159658d42c75ee4552ab33204445c53db6010000"
	raw, err := hex.DecodeString(header)
	if err != nil || len(raw) != 80 {
		t.Fatalf("bad header: %v, %d bytes", err, len(raw))
	}

	first := sha256.Sum256(raw)
	second := sha256.Sum256(first[:])
	for i, j := 0, len(second)-1; i < j; i, j = i+1, j-1 {
		second[i], second[j] = second[j], second[i]
	}
	if got := hex.EncodeToString(second[:]); got != blockHash {
		t.Fatalf("SHA256d(header) = %s, want block hash %s", got, blockHash)
	}

	var h Hasher
	pow := h.Sum(raw, "yescryptr16", 0, nil)
	if got := hex.EncodeToString(pow); got != wantPow {
		t.Fatalf("yescryptr16(block 812737) = %s, want %s", got, wantPow)
	}

	// The proof of work compares the hash as a big endian number with the
	// target encoded in the header's nBits, so reverse the internal bytes.
	for i, j := 0, len(pow)-1; i < j; i, j = i+1, j-1 {
		pow[i], pow[j] = pow[j], pow[i]
	}
	value := new(big.Int).SetBytes(pow)
	bits := binary.LittleEndian.Uint32(raw[72:])
	exponent := uint(bits >> 24)
	mantissa := new(big.Int).SetUint64(uint64(bits & 0x007fffff))
	target := new(big.Int).Lsh(mantissa, 8*(exponent-3))
	if value.Cmp(target) > 0 {
		t.Fatalf("proof of work %s is above target %s", value.Text(16), target.Text(16))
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
