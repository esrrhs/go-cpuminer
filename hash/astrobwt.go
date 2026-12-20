package hash

import (
	"encoding/binary"
	"encoding/hex"

	"golang.org/x/crypto/sha3"
)

// AstroBWT (Dero) constants, see xmrig's AstroBWT.cpp.
const (
	astrobwtAlgo        = "astrobwt"
	astrobwtStage1Size  = 147253
	astrobwtSortBits    = 10
	astrobwtSortSize    = 1 << astrobwtSortBits
	astrobwtIndexMask   = (1 << 21) - 1
	astrobwtStage1Guard = 64
)

// astrobwtVector is xmrig's reference output for the 76 byte test blob.
const astrobwtVector = "7e8844f2d6b7a43498fe6d226527689023da8a52f9fc4ec69e5aaaa63edce1c1"

func astrobwtSum(blob []byte) []byte {
	key := sha3.Sum256(blob)

	stage1 := salsa20KeyStream(key[:], astrobwtStage1Size)
	indices, tmp := astrobwtSort(stage1)
	stage1Result := make([]byte, astrobwtStage1Size+1)
	astrobwtCollect(stage1, indices, stage1Result)

	key = sha3.Sum256(stage1Result)
	stage2Size := astrobwtStage1Size + int(binary.LittleEndian.Uint32(key[:4])&0xFFFFF)

	stage2 := salsa20KeyStream(key[:], stage2Size)
	indices, tmp = astrobwtSort(stage2)
	stage2Result := make([]byte, stage2Size+1)
	astrobwtCollect(stage2, indices, stage2Result)
	_ = tmp

	out := sha3.Sum256(stage2Result)
	return out[:]
}

// salsa20KeyStream returns the Salsa20/20 keystream for a 32 byte key and a
// zero 8 byte nonce.
func salsa20KeyStream(key []byte, size int) []byte {
	var keyWords [8]uint32
	for i := 0; i < 8; i++ {
		keyWords[i] = binary.LittleEndian.Uint32(key[i*4:])
	}
	out := make([]byte, size)
	var block [64]byte
	for counter, off := uint64(0), 0; off < size; counter++ {
		salsa20Block(&block, keyWords, counter)
		off += copy(out[off:], block[:])
	}
	return out
}

func salsa20Block(out *[64]byte, key [8]uint32, counter uint64) {
	x := [16]uint32{
		0x61707865, key[0], key[1], key[2],
		key[3], 0x3320646e, 0, 0,
		uint32(counter), uint32(counter >> 32), 0x79622d32, key[4],
		key[5], key[6], key[7], 0x6b206574,
	}
	s := x
	for i := 0; i < 10; i++ {
		s[4] ^= rotl32(s[0]+s[12], 7)
		s[8] ^= rotl32(s[4]+s[0], 9)
		s[12] ^= rotl32(s[8]+s[4], 13)
		s[0] ^= rotl32(s[12]+s[8], 18)

		s[9] ^= rotl32(s[5]+s[1], 7)
		s[13] ^= rotl32(s[9]+s[5], 9)
		s[1] ^= rotl32(s[13]+s[9], 13)
		s[5] ^= rotl32(s[1]+s[13], 18)

		s[14] ^= rotl32(s[10]+s[6], 7)
		s[2] ^= rotl32(s[14]+s[10], 9)
		s[6] ^= rotl32(s[2]+s[14], 13)
		s[10] ^= rotl32(s[6]+s[2], 18)

		s[3] ^= rotl32(s[15]+s[11], 7)
		s[7] ^= rotl32(s[3]+s[15], 9)
		s[11] ^= rotl32(s[7]+s[3], 13)
		s[15] ^= rotl32(s[11]+s[7], 18)

		s[1] ^= rotl32(s[0]+s[3], 7)
		s[2] ^= rotl32(s[1]+s[0], 9)
		s[3] ^= rotl32(s[2]+s[1], 13)
		s[0] ^= rotl32(s[3]+s[2], 18)

		s[6] ^= rotl32(s[5]+s[4], 7)
		s[7] ^= rotl32(s[6]+s[5], 9)
		s[4] ^= rotl32(s[7]+s[6], 13)
		s[5] ^= rotl32(s[4]+s[7], 18)

		s[11] ^= rotl32(s[10]+s[9], 7)
		s[8] ^= rotl32(s[11]+s[10], 9)
		s[9] ^= rotl32(s[8]+s[11], 13)
		s[10] ^= rotl32(s[9]+s[8], 18)

		s[12] ^= rotl32(s[15]+s[14], 7)
		s[13] ^= rotl32(s[12]+s[15], 9)
		s[14] ^= rotl32(s[13]+s[12], 13)
		s[15] ^= rotl32(s[14]+s[13], 18)
	}
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(out[i*4:], s[i]+x[i])
	}
}

func rotl32(v uint32, n uint) uint32 { return v<<n | v>>(32-n) }

// astrobwtSort is a port of xmrig's sort_indices: a two pass counting sort on
// the top 20 bits of the big endian 64 bit window, followed by an insertion
// sort on the full prefix and the next 16 bytes.
func astrobwtSort(stage []byte) ([]uint64, []uint64) {
	n := len(stage) + 1
	v := make([]byte, n+astrobwtStage1Guard)
	copy(v, stage)

	indices := make([]uint64, n)
	tmp := make([]uint64, n)

	var counters [2][astrobwtSortSize]uint32
	for i := 0; i < n; i++ {
		k := binary.BigEndian.Uint64(v[i:])
		counters[0][(k>>(64-astrobwtSortBits*2))&(astrobwtSortSize-1)]++
		counters[1][k>>(64-astrobwtSortBits)]++
	}

	prev0, prev1 := counters[0][0], counters[1][0]
	counters[0][0], counters[1][0] = prev0-1, prev1-1
	for i := 1; i < astrobwtSortSize; i++ {
		cur0 := counters[0][i] + prev0
		cur1 := counters[1][i] + prev1
		counters[0][i], counters[1][i] = cur0-1, cur1-1
		prev0, prev1 = cur0, cur1
	}

	for i := n - 1; i >= 0; i-- {
		k := binary.BigEndian.Uint64(v[i:])
		idx := (k >> (64 - astrobwtSortBits*2)) & (astrobwtSortSize - 1)
		tmp[counters[0][idx]] = (k &^ uint64(astrobwtIndexMask)) | uint64(i)
		counters[0][idx]--
	}
	for i := n - 1; i >= 0; i-- {
		data := tmp[i]
		idx := data >> (64 - astrobwtSortBits)
		indices[counters[1][idx]] = data
		counters[1][idx]--
	}

	smaller := func(a, b uint64) bool {
		valueA, valueB := a>>21, b>>21
		if valueA != valueB {
			return valueA < valueB
		}
		posA := int(a & astrobwtIndexMask)
		posB := int(b & astrobwtIndexMask)
		return binary.BigEndian.Uint64(v[posA+5:]) < binary.BigEndian.Uint64(v[posB+5:])
	}

	prevT := indices[0]
	for i := 1; i < n; i++ {
		t := indices[i]
		if smaller(t, prevT) {
			t2 := prevT
			j := i - 1
			for {
				indices[j+1] = prevT
				j--
				if j < 0 {
					break
				}
				prevT = indices[j]
				if !smaller(t, prevT) {
					break
				}
			}
			indices[j+1] = t
			t = t2
		}
		prevT = t
	}

	return indices, tmp
}

// astrobwtCollect writes stage[pos-1] for every sorted suffix position. The
// byte before the stage buffer is the zero guard, matching xmrig.
func astrobwtCollect(stage []byte, indices []uint64, out []byte) {
	for i, idx := range indices {
		pos := int(idx & astrobwtIndexMask)
		if pos == 0 {
			out[i] = 0
		} else {
			out[i] = stage[pos-1]
		}
	}
}

func testAstroBWT() bool {
	return hex.EncodeToString(astrobwtSum(cnTestInput)) == astrobwtVector
}
