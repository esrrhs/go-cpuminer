package hash

import (
	"bytes"
	"encoding/hex"
	"os"
	"testing"

	randomx "git.gammaspectra.live/P2Pool/go-randomx/v5"
)

// TestRandomXKnownVectors checks the official RandomX vectors in light mode.
// The vector table itself is also used by Test("rx/0") at runtime.
func TestRandomXKnownVectors(t *testing.T) {
	for algo, vectors := range rxVectors {
		for i, v := range vectors {
			got := randomXVectorHash(algo, v.key, v.input)
			if hex.EncodeToString(got) != v.want {
				t.Errorf("%s vector %d key=%q: got %x, want %s", algo, i, v.key, got, v.want)
			}
		}
	}
}

// TestRandomXSeedSwitch exercises the shared cache/dataset pool: two seeds must
// produce different hashes, and Prepare must be safe to call repeatedly.
func TestRandomXSeedSwitch(t *testing.T) {
	SetRandomXLight(true)
	t.Cleanup(func() { SetRandomXLight(false) })

	input := make([]byte, 76)
	for i := range input {
		input[i] = byte(i * 3)
	}
	seedA := bytes.Repeat([]byte{0x11}, 32)
	seedB := bytes.Repeat([]byte{0x22}, 32)

	h := New()
	a := h.Sum(input, "rx/0", 0, seedA)
	if len(a) != 32 {
		t.Fatalf("seed A hash len = %d", len(a))
	}
	b := h.Sum(input, "rx/0", 0, seedB)
	if len(b) != 32 {
		t.Fatalf("seed B hash len = %d", len(b))
	}
	if bytes.Equal(a, b) {
		t.Fatal("different seeds produced the same hash")
	}
	if err := Prepare("rx/0", seedA); err != nil {
		t.Fatalf("prepare seed A: %v", err)
	}
	if err := Prepare("rx/0", seedA); err != nil {
		t.Fatalf("prepare seed A again: %v", err)
	}
}

// TestRandomXFullMatchesLight checks that full mode returns the same values as
// light mode. It allocates the ~2 GiB dataset, so it is opt-in:
//
//	GOCPUMINER_RANDOMX_FULL=1 go test ./hash -run TestRandomXFullMatchesLight -v
func TestRandomXFullMatchesLight(t *testing.T) {
	if os.Getenv("GOCPUMINER_RANDOMX_FULL") != "1" {
		t.Skip("set GOCPUMINER_RANDOMX_FULL=1 to build the full RandomX dataset")
	}
	vectors := rxVectors["rx/0"]
	v := vectors[len(vectors)-1]

	entry, err := rxPool.build("rx/0", v.key, false)
	if err != nil {
		t.Fatalf("build full entry: %v", err)
	}
	if !entry.full {
		t.Fatal("full dataset was not allocated")
	}

	vm, err := randomx.NewVMWithConfig(entry.flags, entry.cache, entry.dataset, entry.config, true)
	if err != nil {
		t.Fatalf("full vm: %v", err)
	}
	var full [32]byte
	vm.CalculateHash(v.input, &full)
	if err := vm.Close(); err != nil {
		t.Errorf("close full vm: %v", err)
	}
	if hex.EncodeToString(full[:]) != v.want {
		t.Fatalf("full hash = %x, want %s", full, v.want)
	}

	light := randomXVectorHash("rx/0", v.key, v.input)
	if !bytes.Equal(full[:], light) {
		t.Fatalf("full = %x, light = %x", full, light)
	}
}
