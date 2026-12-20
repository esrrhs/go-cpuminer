package hash

import (
	"encoding/hex"
	"hash"

	"github.com/deatil/go-hash/blake512"
	"github.com/deatil/go-hash/bmw"
	"github.com/deatil/go-hash/echo"
	"github.com/deatil/go-hash/fugue"
	"github.com/deatil/go-hash/groestl"
	"github.com/deatil/go-hash/hamsi"
	"github.com/deatil/go-hash/luffa"
	"github.com/deatil/go-hash/shabal"
	"github.com/deatil/go-hash/shavite"
	"github.com/deatil/go-hash/simd"
	"github.com/deatil/go-hash/skein512"
	"github.com/deatil/go-hash/whirlpool"
	"golang.org/x/crypto/sha3"
)

// GhostRider (Raptoreum) hashes an 80 byte header by running 18 rounds: in
// each group of six, five 512-bit core hashes and then one GhostRider
// CryptoNight variant. The core hash and CN variant are picked from the
// previous block hash. See Raptoreum's HashGR() in src/hash.h.
const grAlgo = "gr"

func grWrap(newFn func() hash.Hash) func([]byte) []byte {
	return func(data []byte) []byte {
		h := newFn()
		h.Write(data)
		return h.Sum(nil)
	}
}

// grCoreHashes follows Raptoreum's coreHash() switch.
var grCoreHashes = []func([]byte) []byte{
	grWrap(blake512.New),   // 0 Blake
	grWrap(bmw.New512),     // 1 Bmw
	grWrap(groestl.New512), // 2 Groestl
	jh512Sum,               // 3 Jh
	grWrap(func() hash.Hash { return sha3.NewLegacyKeccak512() }), // 4 Keccak
	grWrap(func() hash.Hash { return skein512.NewHash(64) }),      // 5 Skein
	grWrap(luffa.New512),   // 6 Luffa
	cubehash512Sum,         // 7 Cubehash
	grWrap(shavite.New512), // 8 Shavite
	grWrap(simd.New512),    // 9 Simd
	grWrap(echo.New512),    // 10 Echo
	grWrap(hamsi.New512),   // 11 Hamsi
	grWrap(fugue.New512),   // 12 Fugue
	grWrap(func() hash.Hash {
		h, err := shabal.New(512)
		if err != nil {
			panic(err)
		}
		return h
	}), // 13 Shabal
	grWrap(whirlpool.New), // 14 Whirlpool
}

// grCNAlgos follows Raptoreum's cnHash() switch.
var grCNAlgos = []string{
	"cn/gr-dark",        // 0
	"cn/gr-dark-lite",   // 1
	"cn/gr-fast",        // 2
	"cn/gr-lite",        // 3
	"cn/gr-turtle",      // 4
	"cn/gr-turtle-lite", // 5
}

// grNibble mirrors uint256::GetNibble for an internal (little endian) hash.
func grNibble(prev []byte, i int) int {
	idx := 63 - i
	if idx%2 == 1 {
		return int(prev[idx/2] >> 4)
	}
	return int(prev[idx/2] & 0x0f)
}

// grRandomIndexes mirrors HashSelection::getRandomIndexes: walk nibbles from
// the most significant down, mapping each to the candidate list and skipping
// already selected entries.
func grRandomIndexes(prev []byte, candidates []int) []int {
	n := len(candidates)
	out := make([]int, 0, n)
	used := make([]bool, n)
	i := 63
	for ; i >= 0; i-- {
		sel := grNibble(prev, i)
		if sel >= n {
			sel %= n
		}
		if !used[sel] {
			used[sel] = true
			out = append(out, candidates[sel])
			if len(out) == n {
				break
			}
		}
	}
	if i < 0 && len(out) < n {
		for j, c := range candidates {
			if !used[j] {
				out = append(out, c)
			}
		}
	}
	return out
}

func grSelect(prev []byte) (cn []int, core []int) {
	cnList := make([]int, 6)
	coreList := make([]int, 15)
	for i := range cnList {
		cnList[i] = i
	}
	for i := range coreList {
		coreList[i] = i
	}
	cn = grRandomIndexes(prev, cnList)
	core = grRandomIndexes(prev, coreList)
	return cn, core
}

// ghostRiderSum computes GhostRider's 256-bit result for an 80 byte header.
func (h *Hasher) ghostRiderSum(blob []byte) []byte {
	if len(blob) < 80 {
		return nil
	}
	prev := blob[4:36]
	cnSel, coreSel := grSelect(prev)

	var ring [18][64]byte
	var data []byte

	for i := 0; i < 18; i++ {
		if i == 0 {
			data = blob
		} else {
			data = ring[i-1][:]
		}

		core := -1
		cn := -1
		switch {
		case i < 5:
			core = coreSel[i]
		case i == 5:
			cn = cnSel[0]
		case i < 11:
			core = coreSel[i-1]
		case i == 11:
			cn = cnSel[1]
		case i < 17:
			core = coreSel[i-2]
		case i == 17:
			cn = cnSel[2]
		}

		if core >= 0 {
			copy(ring[i][:], grCoreHashes[core](data))
		}
		if cn >= 0 {
			v := cnExtVariants[grCNAlgos[cn]]
			copy(ring[i][:], h.cnExtState(v.memBytes).sum(v, data))
		}
	}
	out := make([]byte, 32)
	copy(out, ring[17][:32])
	return out
}

func testGhostRider() bool {
	// xmrig's reference: GHOSTRIDER_RTM is verified as the XOR of two hashes
	// over synthetic headers whose prevhash nibbles differ.
	blob := make([]byte, 80)
	blob[4] = 0x10
	blob[5] = 0x02
	h := New()
	hash1 := h.ghostRiderSum(blob)

	blob[4] = 0x43
	blob[5] = 0x05
	hash2 := h.ghostRiderSum(blob)

	want := "42170cc185e6763cc7cb27c417392de2296b406685a4e3d38ce9a58f10fc81e4"
	got := make([]byte, 32)
	for i := range got {
		got[i] = hash1[i] ^ hash2[i]
	}
	return hex.EncodeToString(got) == want
}
