//go:build cuda && cgo && (windows || linux)

package hash

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"
)

func TestCudaRandomX(t *testing.T) {
	enableTestGPU(t)
	h := New()
	for _, algo := range []string{"rx/0", "rx/wow", "rx/arq", "rx/sfx", "rx/keva"} {
		if !GPUAlgo(algo) {
			t.Fatalf("%s: GPU path not enabled", algo)
		}
		var vec rxVector
		for _, v := range rxVectors[algo] {
			if bytes.Equal(v.key, TestKey) {
				vec = v
				break
			}
		}
		if len(vec.want) == 0 {
			t.Fatalf("%s: no test vector for %q", algo, TestKey)
		}

		start := time.Now()
		got := append([]byte(nil), h.Sum(vec.input, algo, 0, vec.key)...)
		if hex.EncodeToString(got) != vec.want {
			t.Fatalf("%s single hash = %x, want %s", algo, got, vec.want)
		}
		t.Logf("%s single hash ok in %v", algo, time.Since(start))

		blob := make([]byte, 76)
		for i := range blob {
			blob[i] = byte(i*13 + 7)
		}
		const nonceOffset = 39
		const nonceBase = uint32(0x10203040)
		const count = 4
		binary.LittleEndian.PutUint32(blob[nonceOffset:], nonceBase)

		start = time.Now()
		out, _, ok := h.SumMixBatch(blob, algo, 0, vec.key, count, nonceOffset)
		if !ok {
			t.Fatalf("%s batch: GPU path not used", algo)
		}
		gpuOut := append([]byte(nil), out...)
		if len(gpuOut) != count*32 {
			t.Fatalf("%s batch output length = %d, want %d", algo, len(gpuOut), count*32)
		}
		t.Logf("%s batch of %d ok in %v", algo, count, time.Since(start))

		for i := 0; i < count; i++ {
			ref := make([]byte, len(blob))
			copy(ref, blob)
			binary.LittleEndian.PutUint32(ref[nonceOffset:], nonceBase+uint32(i))
			want := h.sumRandomX(ref, algo, vec.key)
			if !bytes.Equal(gpuOut[i*32:(i+1)*32], want) {
				t.Fatalf("%s nonce %d = %x, want %x", algo, i, gpuOut[i*32:(i+1)*32], want)
			}
		}
	}
}
