package hash

import (
	"encoding/binary"
	"encoding/hex"
	"hash"
	"math"
	"math/bits"
	"sync"
	"unsafe"

	"github.com/esrrhs/gohome/crypto/cryptonight/inter/aes"
	"github.com/esrrhs/gohome/crypto/cryptonight/inter/blake256"
	"github.com/esrrhs/gohome/crypto/cryptonight/inter/groestl"
	"github.com/esrrhs/gohome/crypto/cryptonight/inter/jh"
	"github.com/esrrhs/gohome/crypto/cryptonight/inter/sha3"
	"github.com/esrrhs/gohome/crypto/cryptonight/inter/skein"
)

// cnVariant describes the CryptoNight extensions that are not provided by
// gohome's crypto/cryptonight package. Parameters follow xmrig's CnAlgo.
type cnVariant struct {
	memBytes   int
	iterations int
	base       int // 0: original, 2: CryptoNight variant 2
	conceal    bool
	reverse    bool // reversed VARIANT2_SHUFFLE, as in cn/rwz and cn/upx2
}

var cnExtVariants = map[string]cnVariant{
	// Conceal (CCX). CryptoNight original with a float tweak on every memory
	// read and half the iterations.
	"cn/ccx": {memBytes: 2 * 1024 * 1024, iterations: 0x40000, base: 0, conceal: true},
	// uPlexa (UPX2). CryptoNight variant 2 with 128 KiB scratchpad, 1/32
	// iterations and the reversed shuffle.
	"cn/upx2": {memBytes: 128 * 1024, iterations: 0x4000, base: 2, reverse: true},
}

type cnExtState struct {
	scratchpad []uint64
	finalState [25]uint64
	blocks     [16]uint64
	rkeys      [40]uint32
}

func newCNExtState(memBytes int) *cnExtState {
	return &cnExtState{scratchpad: make([]uint64, memBytes/8)}
}

func (h *Hasher) cnExtState(memBytes int) *cnExtState {
	if h.cnExt == nil {
		h.cnExt = make(map[int]*cnExtState)
	}
	s := h.cnExt[memBytes]
	if s == nil {
		s = newCNExtState(memBytes)
		h.cnExt[memBytes] = s
	}
	return s
}

// The gohome AES-NI assembly requires 16-byte aligned operands, but the
// temporaries below live on the Go stack. Use the pure Go soft variants, which
// have no alignment requirements and produce identical results.
func cnExpandKey(key []uint64, rkeys *[40]uint32) {
	aes.CnExpandKeyGoSoft(key, rkeys)
}

func cnRounds(dst, src []uint64, rkeys *[40]uint32) {
	aes.CnRoundsGoSoft(dst, src, rkeys)
}

func cnSingleRound(dst, src []uint64, rkey *[2]uint64) {
	aes.CnSingleRoundGoSoft(dst, src, rkey)
}

func (s *cnExtState) sum(v cnVariant, data []byte) []byte {
	mask := uint64(v.memBytes - 16)
	sp := s.scratchpad

	sha3.Keccak1600State(&s.finalState, data)

	cnExpandKey(s.finalState[:4], &s.rkeys)
	copy(s.blocks[:], s.finalState[8:24])
	for i := 0; i < v.memBytes/8; i += 16 {
		for j := 0; j < 16; j += 2 {
			cnRounds(s.blocks[j:j+2], s.blocks[j:j+2], &s.rkeys)
		}
		copy(sp[i:i+16], s.blocks[:16])
	}

	var a, b, c, d, _a, e [2]uint64
	a[0] = s.finalState[0] ^ s.finalState[4]
	a[1] = s.finalState[1] ^ s.finalState[5]
	b[0] = s.finalState[2] ^ s.finalState[6]
	b[1] = s.finalState[3] ^ s.finalState[7]

	var (
		divResult  uint64
		sqrtResult uint64
	)
	if v.base == 2 {
		e[0] = s.finalState[8] ^ s.finalState[10]
		e[1] = s.finalState[9] ^ s.finalState[11]
		divResult = s.finalState[12]
		sqrtResult = s.finalState[13]
	}

	var conc [4]float32

	for i := 0; i < v.iterations; i++ {
		_a[0] = a[0]
		_a[1] = a[1]

		addr := (a[0] & mask) >> 3
		if v.conceal {
			var cx [4]uint32
			cx[0] = uint32(sp[addr])
			cx[1] = uint32(sp[addr] >> 32)
			cx[2] = uint32(sp[addr+1])
			cx[3] = uint32(sp[addr+1] >> 32)
			concealTweak(&cx, &conc)
			var src [2]uint64
			src[0] = uint64(cx[0]) | uint64(cx[1])<<32
			src[1] = uint64(cx[2]) | uint64(cx[3])<<32
			cnSingleRound(c[:2], src[:], &a)
		} else {
			cnSingleRound(c[:2], sp[addr:addr+2], &a)
		}

		if v.base == 2 {
			o0 := addr ^ 0x02
			o1 := addr ^ 0x04
			o2 := addr ^ 0x06

			if v.reverse {
				c0_0, c0_1 := sp[o2], sp[o2+1]
				c1_0, c1_1 := sp[o1], sp[o1+1]
				c2_0, c2_1 := sp[o0], sp[o0+1]
				sp[o0], sp[o0+1] = c2_0+e[0], c2_1+e[1]
				sp[o2], sp[o2+1] = c1_0+_a[0], c1_1+_a[1]
				sp[o1], sp[o1+1] = c0_0+b[0], c0_1+b[1]
			} else {
				c0_0, c0_1 := sp[o0], sp[o0+1]
				c1_0, c1_1 := sp[o1], sp[o1+1]
				c2_0, c2_1 := sp[o2], sp[o2+1]
				sp[o0], sp[o0+1] = c2_0+e[0], c2_1+e[1]
				sp[o2], sp[o2+1] = c1_0+_a[0], c1_1+_a[1]
				sp[o1], sp[o1+1] = c0_0+b[0], c0_1+b[1]
			}
		}

		sp[addr], sp[addr+1] = b[0]^c[0], b[1]^c[1]

		addr = (c[0] & mask) >> 3
		d[0] = sp[addr]
		d[1] = sp[addr+1]

		if v.base == 2 {
			d[0] ^= divResult ^ (sqrtResult << 32)
			divisor := (c[0]+(sqrtResult<<1))&0xffffffff | 0x80000001
			divResult = (c[1]/divisor)&0xffffffff | (c[1]%divisor)<<32
			sqrtResult = v2Sqrt(c[0] + divResult)
		}

		hi, lo := bits.Mul64(c[0], d[0])

		if v.base == 2 {
			o0 := addr ^ 0x02
			o1 := addr ^ 0x04
			o2 := addr ^ 0x06

			c0_0, c0_1 := sp[o0], sp[o0+1]
			c1_0, c1_1 := sp[o1], sp[o1+1]
			c2_0, c2_1 := sp[o2], sp[o2+1]

			c0_0 ^= hi
			c0_1 ^= lo
			hi ^= c1_0
			lo ^= c1_1

			if v.reverse {
				sp[o0], sp[o0+1] = c0_0+e[0], c0_1+e[1]
				sp[o2], sp[o2+1] = c1_0+_a[0], c1_1+_a[1]
				sp[o1], sp[o1+1] = c2_0+b[0], c2_1+b[1]
			} else {
				sp[o0], sp[o0+1] = c2_0+e[0], c2_1+e[1]
				sp[o2], sp[o2+1] = c1_0+_a[0], c1_1+_a[1]
				sp[o1], sp[o1+1] = c0_0+b[0], c0_1+b[1]
			}
		}

		a[0] += hi
		a[1] += lo

		sp[addr], sp[addr+1] = a[0], a[1]
		a[0] ^= d[0]
		a[1] ^= d[1]

		if v.base == 2 {
			e[0] = b[0]
			e[1] = b[1]
		}

		b[0] = c[0]
		b[1] = c[1]
	}

	cnExpandKey(s.finalState[4:8], &s.rkeys)
	tmp := s.finalState[8:24]
	for i := 0; i < v.memBytes/8; i += 16 {
		for j := 0; j < 16; j += 2 {
			sp[i+j+0] ^= tmp[j+0]
			sp[i+j+1] ^= tmp[j+1]
			cnRounds(sp[i+j:i+j+2], sp[i+j:i+j+2], &s.rkeys)
		}
		tmp = sp[i : i+16]
	}

	copy(s.finalState[8:24], tmp)
	sha3.Keccak1600Permute(&s.finalState)

	return cnFinalHash(&s.finalState)
}

// concealTweak is xmrig's cryptonight_conceal_tweak: a float32 based tweak of
// the 16 bytes read from the scratchpad. It must keep exact float32 semantics.
func concealTweak(cx *[4]uint32, conc *[4]float32) {
	var r [4]float32
	for i := range cx {
		f := float32(int32(cx[i])) + conc[i]
		f = f * (f * f)
		b := math.Float32bits(f)
		b = b&0x807FFFFF | 0x40000000
		r[i] = math.Float32frombits(b)
	}
	var old [4]float32
	copy(old[:], conc[:])
	for i := range conc {
		conc[i] = old[i] + r[i]
		b := math.Float32bits(old[i])
		b = b&0x807FFFFF | 0x40000000
		old[i] = math.Float32frombits(b)
	}
	for i := range cx {
		n := old[i] * 536870880.0
		cx[i] ^= uint32(int32(n))
	}
}

// v2Sqrt is the integer square root step of CryptoNight variant 2.
func v2Sqrt(in uint64) uint64 {
	out := uint64(math.Sqrt(float64(in)+(1<<64))*2 - 1<<33)
	s := out >> 1
	b := out & 1
	r := s*(s+b) + (out << 32)
	if r+b > in {
		out--
	}
	return out
}

var cnHashPool = [...]*sync.Pool{
	{New: func() interface{} { return blake256.New() }},
	{New: func() interface{} { return groestl.New256() }},
	{New: func() interface{} { return jh.New256() }},
	{New: func() interface{} { return skein.New256(nil) }},
}

func cnFinalHash(state *[25]uint64) []byte {
	hp := cnHashPool[state[0]&0x03]
	h := hp.Get().(hash.Hash)
	h.Reset()
	if isBigEndian() {
		buf := make([]byte, 200)
		for i, v := range state {
			binary.LittleEndian.PutUint64(buf[i*8:i*8+8], v)
		}
		h.Write(buf)
	} else {
		h.Write((*[200]byte)(unsafe.Pointer(state))[:])
	}
	sum := h.Sum(nil)
	hp.Put(h)
	return sum
}

func isBigEndian() bool {
	var i uint16 = 1
	return *(*byte)(unsafe.Pointer(&i)) == 0
}

// cnTestInput is xmrig's 76 byte test blob (test_input in CryptoNight_test.h).
var cnTestInput = rxHex("0305a0dbd6bf05cf16e503f3a66f7800" +
	"7cbf34144332ecbfc22ed95c8700383b" +
	"309ace1923a0964b00000008ba939a62" +
	"724c0d7581fce5761e9d8a0e6a1c3f92" +
	"4fdd8493d1115649c05eb601")

// cnExtVectors holds the xmrig reference outputs for the first 32 bytes.
var cnExtVectors = map[string]string{
	"cn/ccx":  "b3a16786d2c985ecadc45f910527c7a196f0e1e97c8709381d7d419335f81672",
	"cn/upx2": "aabbb8ed14a835fa22cfb1b5dea872b0a1d6cbd846f4391c0f01f3875e3a3761",
}

func testCNExt(algo string) bool {
	if _, ok := cnExtVariants[algo]; !ok {
		return false
	}
	want, ok := cnExtVectors[algo]
	if !ok {
		return false
	}
	h := New()
	return hex.EncodeToString(h.Sum(cnTestInput, algo, 0, nil)) == want
}
