package hash

import (
	"encoding/binary"
	"encoding/hex"
	"math"

	"github.com/esrrhs/gohome/crypto/cryptonight/inter/sha3"
)

// cnGPU is CryptoNight-GPU (Conceal, Ryo). It shares the scratchpad size with
// CryptoNight but uses a keccak based scratchpad and a float32 main loop.
const (
	cnGPUAlgo = "cn/gpu"
	cnGPUMem  = 2 * 1024 * 1024
)

type f4 [4]float32
type u4 [4]uint32

func (v u4) floats() f4 {
	return f4{float32(int32(v[0])), float32(int32(v[1])), float32(int32(v[2])), float32(int32(v[3]))}
}

func (v f4) add(o f4) f4 { return f4{v[0] + o[0], v[1] + o[1], v[2] + o[2], v[3] + o[3]} }
func (v f4) sub(o f4) f4 { return f4{v[0] - o[0], v[1] - o[1], v[2] - o[2], v[3] - o[3]} }
func (v f4) mul(o f4) f4 { return f4{v[0] * o[0], v[1] * o[1], v[2] * o[2], v[3] * o[3]} }
func (v f4) div(o f4) f4 { return f4{v[0] / o[0], v[1] / o[1], v[2] / o[2], v[3] / o[3]} }
func (v f4) splat() f4   { return f4{v[0], v[0], v[0], v[0]} }
func (v f4) fmask(and, or uint32) f4 {
	for i := range v {
		b := math.Float32bits(v[i])
		v[i] = math.Float32frombits(b&and | or)
	}
	return v
}

func (v u4) xor(o u4) u4 { return u4{v[0] ^ o[0], v[1] ^ o[1], v[2] ^ o[2], v[3] ^ o[3]} }

// gpuFmaBreak sets the exponent to ?????01 to break the dependency chain.
func gpuFmaBreak(v f4) f4 { return v.fmask(0xFEFFFFFF, 0x00800000) }

func gpuSubRound(n0, n1, n2, n3, rndC f4, n, d, c *f4) {
	n1 = n1.add(*c)
	nn := n0.mul(*c)
	nn = n1.mul(nn.mul(nn))
	nn = gpuFmaBreak(nn)
	*n = n.add(nn)

	n3 = n3.sub(*c)
	dd := n2.mul(*c)
	dd = n3.mul(dd.mul(dd))
	dd = gpuFmaBreak(dd)
	*d = d.add(dd)

	*c = c.add(rndC)
	*c = c.add(f4{0.734375, 0.734375, 0.734375, 0.734375})
	r := nn.add(dd).fmask(0x807FFFFF, 0x40000000)
	*c = c.add(r)
}

func gpuRoundCompute(n0, n1, n2, n3, rndC f4, c, r *f4) {
	var n, d f4
	gpuSubRound(n0, n1, n2, n3, rndC, &n, &d, c)
	gpuSubRound(n1, n2, n3, n0, rndC, &n, &d, c)
	gpuSubRound(n2, n3, n0, n1, rndC, &n, &d, c)
	gpuSubRound(n3, n0, n1, n2, rndC, &n, &d, c)
	gpuSubRound(n3, n2, n1, n0, rndC, &n, &d, c)
	gpuSubRound(n2, n1, n0, n3, rndC, &n, &d, c)
	gpuSubRound(n1, n0, n3, n2, rndC, &n, &d, c)
	gpuSubRound(n0, n3, n2, n1, rndC, &n, &d, c)

	d = d.fmask(0xFF7FFFFF, 0x40000000)
	*r = r.add(n.div(d))
}

func gpuSingleCompute(add bool, n0, n1, n2, n3 f4, cnt float32, rndC f4, sum *f4) u4 {
	c := f4{cnt, cnt, cnt, cnt}
	var r f4
	gpuRoundCompute(n0, n1, n2, n3, rndC, &c, &r)
	gpuRoundCompute(n0, n1, n2, n3, rndC, &c, &r)
	gpuRoundCompute(n0, n1, n2, n3, rndC, &c, &r)
	gpuRoundCompute(n0, n1, n2, n3, rndC, &c, &r)

	r = r.fmask(0x807FFFFF, 0x40000000)
	if add {
		*sum = sum.add(r)
	} else {
		*sum = r
	}
	r = r.mul(f4{536870880.0, 536870880.0, 536870880.0, 536870880.0})

	return u4{uint32(int32(r[0])), uint32(int32(r[1])), uint32(int32(r[2])), uint32(int32(r[3]))}
}

func gpuShiftLeftBytes(v u4, k int) u4 {
	var b [16]byte
	binary.LittleEndian.PutUint32(b[0:], v[0])
	binary.LittleEndian.PutUint32(b[4:], v[1])
	binary.LittleEndian.PutUint32(b[8:], v[2])
	binary.LittleEndian.PutUint32(b[12:], v[3])
	var r [16]byte
	copy(r[k:], b[:16-k])
	return u4{binary.LittleEndian.Uint32(r[0:]), binary.LittleEndian.Uint32(r[4:]), binary.LittleEndian.Uint32(r[8:]), binary.LittleEndian.Uint32(r[12:])}
}

func gpuShiftRightBytes(v u4, k int) u4 {
	var b [16]byte
	binary.LittleEndian.PutUint32(b[0:], v[0])
	binary.LittleEndian.PutUint32(b[4:], v[1])
	binary.LittleEndian.PutUint32(b[8:], v[2])
	binary.LittleEndian.PutUint32(b[12:], v[3])
	var r [16]byte
	copy(r[:16-k], b[k:])
	return u4{binary.LittleEndian.Uint32(r[0:]), binary.LittleEndian.Uint32(r[4:]), binary.LittleEndian.Uint32(r[8:]), binary.LittleEndian.Uint32(r[12:])}
}

func gpuSingleComputeWrap(rot int, n0, n1, n2, n3 f4, cnt float32, rndC f4, sum *f4, out *u4) {
	r := gpuSingleCompute(rot%2 != 0, n0, n1, n2, n3, cnt, rndC, sum)
	if rot != 0 {
		r = gpuShiftLeftBytes(r, 16-rot).xor(gpuShiftRightBytes(r, rot))
	}
	*out = out.xor(r)
}

func (s *cnExtState) gpuLoad(sp []uint64, idx uint32, lane int) u4 {
	i := int(idx&0x1FFFC0)/8 + lane*2
	return u4{uint32(sp[i]), uint32(sp[i] >> 32), uint32(sp[i+1]), uint32(sp[i+1] >> 32)}
}

func (s *cnExtState) gpuStore(sp []uint64, idx uint32, lane int, v u4) {
	i := int(idx&0x1FFFC0)/8 + lane*2
	sp[i] = uint64(v[0]) | uint64(v[1])<<32
	sp[i+1] = uint64(v[2]) | uint64(v[3])<<32
}

func (s *cnExtState) gpuMainLoop() {
	const iterations = 0xC000
	sp := s.scratchpad

	idx := uint32(s.finalState[0]) >> 8
	var sum0 f4

	for i := 0; i < iterations; i++ {
		v0 := s.gpuLoad(sp, idx, 0)
		v1 := s.gpuLoad(sp, idx, 1)
		v2 := s.gpuLoad(sp, idx, 2)
		v3 := s.gpuLoad(sp, idx, 3)
		n0, n1, n2, n3 := v0.floats(), v1.floats(), v2.floats(), v3.floats()
		rc := sum0

		var suma, sumb, sum1, sum2, sum3 f4
		var out2, outv u4
		gpuSingleComputeWrap(0, n0, n1, n2, n3, 1.3437500, rc, &suma, &outv)
		gpuSingleComputeWrap(1, n0, n2, n3, n1, 1.2812500, rc, &suma, &outv)
		gpuSingleComputeWrap(2, n0, n3, n1, n2, 1.3593750, rc, &sumb, &outv)
		gpuSingleComputeWrap(3, n0, n3, n2, n1, 1.3671875, rc, &sumb, &outv)
		sum0 = suma.add(sumb)
		s.gpuStore(sp, idx, 0, v0.xor(outv))
		out2 = outv

		outv = u4{}
		gpuSingleComputeWrap(0, n1, n0, n2, n3, 1.4296875, rc, &suma, &outv)
		gpuSingleComputeWrap(1, n1, n2, n3, n0, 1.3984375, rc, &suma, &outv)
		gpuSingleComputeWrap(2, n1, n3, n0, n2, 1.3828125, rc, &sumb, &outv)
		gpuSingleComputeWrap(3, n1, n3, n2, n0, 1.3046875, rc, &sumb, &outv)
		sum1 = suma.add(sumb)
		s.gpuStore(sp, idx, 1, v1.xor(outv))
		out2 = out2.xor(outv)

		outv = u4{}
		gpuSingleComputeWrap(0, n2, n1, n0, n3, 1.4140625, rc, &suma, &outv)
		gpuSingleComputeWrap(1, n2, n0, n3, n1, 1.2734375, rc, &suma, &outv)
		gpuSingleComputeWrap(2, n2, n3, n1, n0, 1.2578125, rc, &sumb, &outv)
		gpuSingleComputeWrap(3, n2, n3, n0, n1, 1.2890625, rc, &sumb, &outv)
		sum2 = suma.add(sumb)
		s.gpuStore(sp, idx, 2, v2.xor(outv))
		out2 = out2.xor(outv)

		outv = u4{}
		gpuSingleComputeWrap(0, n3, n1, n2, n0, 1.3203125, rc, &suma, &outv)
		gpuSingleComputeWrap(1, n3, n2, n0, n1, 1.3515625, rc, &suma, &outv)
		gpuSingleComputeWrap(2, n3, n0, n1, n2, 1.3359375, rc, &sumb, &outv)
		gpuSingleComputeWrap(3, n3, n0, n2, n1, 1.4609375, rc, &sumb, &outv)
		sum3 = suma.add(sumb)
		s.gpuStore(sp, idx, 3, v3.xor(outv))
		out2 = out2.xor(outv)

		sum0 = sum0.add(sum1)
		sum2 = sum2.add(sum3)
		sum0 = sum0.add(sum2)

		sum0 = sum0.fmask(0x7FFFFFFF, 0)
		n0 = sum0.mul(f4{16777216.0, 16777216.0, 16777216.0, 16777216.0})
		v0 = u4{uint32(int32(n0[0])), uint32(int32(n0[1])), uint32(int32(n0[2])), uint32(int32(n0[3]))}
		v0 = v0.xor(out2)
		v1 = u4{v0[3], v0[2], v0[1], v0[0]}
		v0 = v0.xor(v1)
		v1 = u4{v0[1], v0[0], v0[1], v0[0]}
		v0 = v0.xor(v1)

		sum0 = sum0.div(f4{64.0, 64.0, 64.0, 64.0})
		idx = v0[0]
	}
}

func (s *cnExtState) sumGPU(data []byte) []byte {
	const block = 512
	sp := s.scratchpad

	sha3.Keccak1600State(&s.finalState, data)

	start := s.finalState
	off := 0
	for i := 0; i < cnGPUMem/block; i++ {
		hash := start
		hash[0] ^= uint64(i)

		sha3.Keccak1600Permute(&hash)
		copy(sp[off:], hash[:160/8])
		off += 160 / 8

		sha3.Keccak1600Permute(&hash)
		copy(sp[off:], hash[:176/8])
		off += 176 / 8

		sha3.Keccak1600Permute(&hash)
		copy(sp[off:], hash[:176/8])
		off += 176 / 8
	}

	s.gpuMainLoop()

	// Heavy implode: two passes over the scratchpad, then 16 extra rounds.
	cnExpandKey(s.finalState[4:8], &s.rkeys)
	var lanes [16]uint64
	copy(lanes[:], s.finalState[8:24])

	mixAndPropagate := func() {
		tmp0, tmp1 := lanes[0], lanes[1]
		for j := 0; j < 14; j += 2 {
			lanes[j], lanes[j+1] = lanes[j]^lanes[j+2], lanes[j+1]^lanes[j+3]
		}
		lanes[14], lanes[15] = lanes[14]^tmp0, lanes[15]^tmp1
	}
	aesRound := func() {
		for j := 0; j < 16; j += 2 {
			cnRounds(lanes[j:j+2], lanes[j:j+2], &s.rkeys)
		}
	}

	for pass := 0; pass < 2; pass++ {
		for i := 0; i < len(sp); i += 16 {
			for j := 0; j < 16; j++ {
				lanes[j] ^= sp[i+j]
			}
			aesRound()
			mixAndPropagate()
		}
	}
	for i := 0; i < 16; i++ {
		aesRound()
		mixAndPropagate()
	}

	copy(s.finalState[8:24], lanes[:])
	sha3.Keccak1600Permute(&s.finalState)

	out := make([]byte, 32)
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint64(out[i*8:], s.finalState[i])
	}
	return out
}

func testCNGPU() bool {
	h := New()
	return hex.EncodeToString(h.cnExtState(cnGPUMem).sumGPU(cnTestInput)) == cnGPUVector
}

const cnGPUVector = "e55cb23e51649a59b127b96b515f2bf7bfea199741a0216cf838ded06eff82df"
