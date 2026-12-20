package hash

import (
	"encoding/binary"
	"encoding/hex"
	"math/bits"
	"sync"

	"golang.org/x/crypto/sha3"
)

// KawPow is Ravencoin's ProgPoW variant. The implementation follows the
// portable C/C++ reference used by xmrig (KPHash.cpp, KPCache.cpp and the
// libethash helpers), kept here as pure Go.
//
// The mined input is the 32-byte header hash followed by the 8-byte
// little-endian nonce, which matches Job.nonceOffset()/nonceSize() for the
// KAWPOW family.
const (
	kawpowAlgo = "kawpow/rvn"

	kpEpochLength  = 7500 // Ravencoin halves the Ethereum epoch length
	kpPeriodLength = 3
	kpCntCache     = 11
	kpCntMath      = 18
	kpRegs         = 32
	kpLanes        = 16
	kpAccesses     = 64
	kpParents      = 512
	kpL1Words      = 4096
	kpCacheRounds  = 3
)

var kpKeyword = [15]uint32{
	0x00000072, 0x00000041, 0x00000056, 0x00000045, 0x0000004e,
	0x00000043, 0x0000004f, 0x00000049, 0x0000004e, 0x0000004b,
	0x00000041, 0x00000057, 0x00000050, 0x0000004f, 0x00000057,
}

const (
	kpFnvOffset = 0x811c9dc5
	kpFnvPrime  = 0x01000193
)

func kpFnv1a(u, v uint32) uint32 {
	return (u ^ v) * kpFnvPrime
}

// kpFnvHash is ethash's FNV-1 variant (multiply then xor), which differs from
// the KawPow mix FNV above.
func kpFnvHash(x, y uint32) uint32 {
	return x*kpFnvPrime ^ y
}

// kpIsPrime is only used while deriving epoch sizes, so trial division is
// enough: the inputs stay below 2^35.
func kpIsPrime(n uint64) bool {
	if n < 2 {
		return false
	}
	if n%2 == 0 {
		return n == 2
	}
	for d := uint64(3); d*d <= n; d += 2 {
		if n%d == 0 {
			return false
		}
	}
	return true
}

// kpCacheSize returns 16 MiB + 128 KiB per epoch, rounded down to the largest
// multiple of 64 whose quotient is prime. The values match the ethash
// cache_sizes table used by Ravencoin for all 2048 epochs.
func kpCacheSize(epoch uint32) uint64 {
	target := uint64(1)<<24 + uint64(epoch)*(uint64(1)<<17)
	p := target / 64
	for !kpIsPrime(p) {
		p--
	}
	return p * 64
}

// kpDagSize returns 1 GiB + 8 MiB per epoch, rounded down to the largest
// multiple of 128 whose quotient is prime. Matches the ethash dag_sizes table.
func kpDagSize(epoch uint32) uint64 {
	target := uint64(1)<<30 + uint64(epoch)*(uint64(1)<<23)
	p := target / 128
	for !kpIsPrime(p) {
		p--
	}
	return p * 128
}

func keccak512(data []byte) [64]byte {
	h := sha3.NewLegacyKeccak512()
	h.Write(data)
	var out [64]byte
	h.Sum(out[:0])
	return out
}

func kpSeed(epoch uint32) [32]byte {
	var seed [32]byte
	for i := uint32(0); i < epoch; i++ {
		seed = keccak256Sum(seed[:])
	}
	return seed
}

func keccak256Sum(data []byte) [32]byte {
	h := sha3.NewLegacyKeccak256()
	h.Write(data)
	var out [32]byte
	h.Sum(out[:0])
	return out
}

type kpLight struct {
	epoch      uint32
	cache      []uint32 // light cache nodes, 16 words each
	numParents uint32
	reciprocal uint32
	increment  uint32
	shift      uint32
	l1         []uint32 // first 4096 words of the DAG cache
	dagItems   uint32   // number of 256-byte DAG items
}

var (
	kpMu     sync.Mutex
	kpCached *kpLight
)

// kpFastModData mirrors KPCache::calculate_fast_mod_data. The shift is based
// on a 32-bit clz even though the intermediate product is 64-bit.
func kpFastModData(divisor uint32) (reciprocal, increment, shift uint32) {
	if divisor&(divisor-1) == 0 {
		return 1, 0, 31 - uint32(bits.LeadingZeros32(divisor))
	}
	shift = 63 - uint32(bits.LeadingZeros32(divisor))
	n := uint64(1) << shift
	q := n / uint64(divisor)
	r := n - q*uint64(divisor)
	if r*2 < uint64(divisor) {
		return uint32(q), 1, shift
	}
	return uint32(q + 1), 0, shift
}

func kpFastMod(a uint64, d, r, inc, shift uint64) uint32 {
	q := ((a + inc) * r) >> shift
	return uint32(a - q*d)
}

func kpBuildLight(epoch uint32) *kpLight {
	csize := kpCacheSize(epoch)
	n := uint32(csize / 64)
	cache := make([]uint32, n*16)

	seed := kpSeed(epoch)
	d := keccak512(seed[:])
	for w := 0; w < 16; w++ {
		cache[w] = binary.LittleEndian.Uint32(d[w*4:])
	}
	var buf [64]byte
	for i := uint32(1); i < n; i++ {
		prev := cache[(i-1)*16 : (i-1)*16+16]
		for w := 0; w < 16; w++ {
			binary.LittleEndian.PutUint32(buf[w*4:], prev[w])
		}
		d = keccak512(buf[:])
		for w := 0; w < 16; w++ {
			cache[int(i)*16+w] = binary.LittleEndian.Uint32(d[w*4:])
		}
	}

	for round := 0; round < kpCacheRounds; round++ {
		for i := uint32(0); i < n; i++ {
			idx := cache[i*16] % n
			prev := (n - 1 + i) % n
			for w := 0; w < 16; w++ {
				binary.LittleEndian.PutUint32(buf[w*4:], cache[int(prev)*16+w]^cache[int(idx)*16+w])
			}
			d = keccak512(buf[:])
			for w := 0; w < 16; w++ {
				cache[int(i)*16+w] = binary.LittleEndian.Uint32(d[w*4:])
			}
		}
	}

	recip, inc, shift := kpFastModData(n)
	l := &kpLight{
		epoch:      epoch,
		cache:      cache,
		numParents: n,
		reciprocal: recip,
		increment:  inc,
		shift:      shift,
		l1:         make([]uint32, kpL1Words),
		dagItems:   uint32(kpDagSize(epoch) / 256),
	}

	// The l1 cache is the first 16 KiB of the DAG cache, i.e. DAG nodes
	// 0..255. Only those nodes are needed, so the remaining nodes are not
	// built.
	var item [64]uint32
	for j := uint32(0); j < kpL1Words/16; j += 4 {
		kpDagItem4(&item, j, l)
		copy(l.l1[j*16:], item[:])
	}
	return l
}

func kpGetLight(epoch uint32) *kpLight {
	kpMu.Lock()
	defer kpMu.Unlock()
	if kpCached != nil && kpCached.epoch == epoch {
		return kpCached
	}
	kpCached = kpBuildLight(epoch)
	return kpCached
}

// kpDagItem4 fills 4 consecutive DAG nodes starting at nodeIndex. It mirrors
// ethash_calculate_dag_item4_opt with KPCache::num_dataset_parents parents.
func kpDagItem4(ret *[64]uint32, nodeIndex uint32, l *kpLight) {
	d := l.numParents
	for i := uint32(0); i < 4; i++ {
		parent := kpFastMod(uint64(nodeIndex+i), uint64(d), uint64(l.reciprocal), uint64(l.increment), uint64(l.shift))
		copy(ret[int(i)*16:int(i+1)*16], l.cache[int(parent)*16:int(parent+1)*16])
		ret[int(i)*16] ^= nodeIndex + i
		var buf [64]byte
		for w := 0; w < 16; w++ {
			binary.LittleEndian.PutUint32(buf[w*4:], ret[int(i)*16+w])
		}
		digest := keccak512(buf[:])
		for w := 0; w < 16; w++ {
			ret[int(i)*16+w] = binary.LittleEndian.Uint32(digest[w*4:])
		}
	}

	for i := uint32(0); i < kpParents; i++ {
		for j := uint32(0); j < 4; j++ {
			parent := kpFastMod(uint64(kpFnvHash((nodeIndex+j)^i, ret[int(j)*16+int(i)%16])), uint64(d), uint64(l.reciprocal), uint64(l.increment), uint64(l.shift))
			for w := 0; w < 16; w++ {
				ret[int(j)*16+w] = kpFnvHash(ret[int(j)*16+w], l.cache[int(parent)*16+w])
			}
		}
	}

	for j := uint32(0); j < 4; j++ {
		var buf [64]byte
		for w := 0; w < 16; w++ {
			binary.LittleEndian.PutUint32(buf[w*4:], ret[int(j)*16+w])
		}
		digest := keccak512(buf[:])
		for w := 0; w < 16; w++ {
			ret[int(j)*16+w] = binary.LittleEndian.Uint32(digest[w*4:])
		}
	}
}

func kpRotl(n, c uint32) uint32 {
	c &= 31
	return bits.RotateLeft32(n, int(c))
}

func kpRotr(n, c uint32) uint32 {
	c &= 31
	return bits.RotateLeft32(n, -int(c))
}

func kpClz(a uint32) uint32 {
	return uint32(bits.LeadingZeros32(a))
}

func kpPopcount(a uint32) uint32 {
	return uint32(bits.OnesCount32(a))
}

func kpRandomMerge(a *uint32, b, selector uint32) {
	x := (selector>>16)%31 + 1
	switch selector % 4 {
	case 0:
		*a = *a*33 + b
	case 1:
		*a = (*a ^ b) * 33
	case 2:
		*a = kpRotl(*a, x) ^ b
	case 3:
		*a = kpRotr(*a, x) ^ b
	}
}

func kpRandomMath(a, b, selector uint32) uint32 {
	switch selector % 11 {
	case 0:
		return a + b
	case 1:
		return a * b
	case 2:
		return uint32((uint64(a) * uint64(b)) >> 32)
	case 3:
		if a < b {
			return a
		}
		return b
	case 4:
		return kpRotl(a, b)
	case 5:
		return kpRotr(a, b)
	case 6:
		return a & b
	case 7:
		return a | b
	case 8:
		return a ^ b
	case 9:
		return kpClz(a) + kpClz(b)
	default:
		return kpPopcount(a) + kpPopcount(b)
	}
}

func kpKiss99(z, w, jsr, jcong *uint32) uint32 {
	*z = 36969*(*z&0xffff) + (*z >> 16)
	*w = 18000*(*w&0xffff) + (*w >> 16)
	*jcong = 69069**jcong + 1234567
	*jsr ^= *jsr << 17
	*jsr ^= *jsr >> 13
	*jsr ^= *jsr << 5
	return (((*z << 16) + *w) ^ *jcong) + *jsr
}

// kpKeccakf800 is the 22-round Keccak-f[800] permutation used by ProgPoW. It
// is a literal translation of ethash's keccakf800.c; the rotation schedule is
// part of the algorithm and must not be replaced by a generic Keccak-f[800].
func kpKeccakf800(state *[25]uint32) {
	rc := [22]uint32{
		0x00000001, 0x00008082, 0x0000808a, 0x80008000, 0x0000808b,
		0x80000001, 0x80008081, 0x00008009, 0x0000008a, 0x00000088,
		0x80008009, 0x8000000a, 0x8000808b, 0x0000008b, 0x00008089,
		0x00008003, 0x00008002, 0x00000080, 0x0000800a, 0x8000000a,
		0x80008081, 0x00008080,
	}

	rol := func(x uint32, s uint) uint32 { return bits.RotateLeft32(x, int(s)) }

	aba, abe, abi, abo, abu := state[0], state[1], state[2], state[3], state[4]
	aga, age, agi, ago, agu := state[5], state[6], state[7], state[8], state[9]
	aka, ake, aki, ako, aku := state[10], state[11], state[12], state[13], state[14]
	ama, ame, ami, amo, amu := state[15], state[16], state[17], state[18], state[19]
	asa, ase, asi, aso, asu := state[20], state[21], state[22], state[23], state[24]

	var eba, ebe, ebi, ebo, ebu uint32
	var ega, ege, egi, ego, egu uint32
	var eka, eke, eki, eko, eku uint32
	var ema, eme, emi, emo, emu uint32
	var esa, ese, esi, eso, esu uint32

	var ba, be, bi, bo, bu uint32
	var da, de, di, do_, du uint32

	for round := 0; round < 22; round += 2 {
		ba = aba ^ aga ^ aka ^ ama ^ asa
		be = abe ^ age ^ ake ^ ame ^ ase
		bi = abi ^ agi ^ aki ^ ami ^ asi
		bo = abo ^ ago ^ ako ^ amo ^ aso
		bu = abu ^ agu ^ aku ^ amu ^ asu

		da = bu ^ rol(be, 1)
		de = ba ^ rol(bi, 1)
		di = be ^ rol(bo, 1)
		do_ = bi ^ rol(bu, 1)
		du = bo ^ rol(ba, 1)

		ba = aba ^ da
		be = rol(age^de, 12)
		bi = rol(aki^di, 11)
		bo = rol(amo^do_, 21)
		bu = rol(asu^du, 14)
		eba = ba ^ (^be & bi) ^ rc[round]
		ebe = be ^ (^bi & bo)
		ebi = bi ^ (^bo & bu)
		ebo = bo ^ (^bu & ba)
		ebu = bu ^ (^ba & be)

		ba = rol(abo^do_, 28)
		be = rol(agu^du, 20)
		bi = rol(aka^da, 3)
		bo = rol(ame^de, 13)
		bu = rol(asi^di, 29)
		ega = ba ^ (^be & bi)
		ege = be ^ (^bi & bo)
		egi = bi ^ (^bo & bu)
		ego = bo ^ (^bu & ba)
		egu = bu ^ (^ba & be)

		ba = rol(abe^de, 1)
		be = rol(agi^di, 6)
		bi = rol(ako^do_, 25)
		bo = rol(amu^du, 8)
		bu = rol(asa^da, 18)
		eka = ba ^ (^be & bi)
		eke = be ^ (^bi & bo)
		eki = bi ^ (^bo & bu)
		eko = bo ^ (^bu & ba)
		eku = bu ^ (^ba & be)

		ba = rol(abu^du, 27)
		be = rol(aga^da, 4)
		bi = rol(ake^de, 10)
		bo = rol(ami^di, 15)
		bu = rol(aso^do_, 24)
		ema = ba ^ (^be & bi)
		eme = be ^ (^bi & bo)
		emi = bi ^ (^bo & bu)
		emo = bo ^ (^bu & ba)
		emu = bu ^ (^ba & be)

		ba = rol(abi^di, 30)
		be = rol(ago^do_, 23)
		bi = rol(aku^du, 7)
		bo = rol(ama^da, 9)
		bu = rol(ase^de, 2)
		esa = ba ^ (^be & bi)
		ese = be ^ (^bi & bo)
		esi = bi ^ (^bo & bu)
		eso = bo ^ (^bu & ba)
		esu = bu ^ (^ba & be)

		ba = eba ^ ega ^ eka ^ ema ^ esa
		be = ebe ^ ege ^ eke ^ eme ^ ese
		bi = ebi ^ egi ^ eki ^ emi ^ esi
		bo = ebo ^ ego ^ eko ^ emo ^ eso
		bu = ebu ^ egu ^ eku ^ emu ^ esu

		da = bu ^ rol(be, 1)
		de = ba ^ rol(bi, 1)
		di = be ^ rol(bo, 1)
		do_ = bi ^ rol(bu, 1)
		du = bo ^ rol(ba, 1)

		ba = eba ^ da
		be = rol(ege^de, 12)
		bi = rol(eki^di, 11)
		bo = rol(emo^do_, 21)
		bu = rol(esu^du, 14)
		aba = ba ^ (^be & bi) ^ rc[round+1]
		abe = be ^ (^bi & bo)
		abi = bi ^ (^bo & bu)
		abo = bo ^ (^bu & ba)
		abu = bu ^ (^ba & be)

		ba = rol(ebo^do_, 28)
		be = rol(egu^du, 20)
		bi = rol(eka^da, 3)
		bo = rol(eme^de, 13)
		bu = rol(esi^di, 29)
		aga = ba ^ (^be & bi)
		age = be ^ (^bi & bo)
		agi = bi ^ (^bo & bu)
		ago = bo ^ (^bu & ba)
		agu = bu ^ (^ba & be)

		ba = rol(ebe^de, 1)
		be = rol(egi^di, 6)
		bi = rol(eko^do_, 25)
		bo = rol(emu^du, 8)
		bu = rol(esa^da, 18)
		aka = ba ^ (^be & bi)
		ake = be ^ (^bi & bo)
		aki = bi ^ (^bo & bu)
		ako = bo ^ (^bu & ba)
		aku = bu ^ (^ba & be)

		ba = rol(ebu^du, 27)
		be = rol(ega^da, 4)
		bi = rol(eke^de, 10)
		bo = rol(emi^di, 15)
		bu = rol(eso^do_, 24)
		ama = ba ^ (^be & bi)
		ame = be ^ (^bi & bo)
		ami = bi ^ (^bo & bu)
		amo = bo ^ (^bu & ba)
		amu = bu ^ (^ba & be)

		ba = rol(ebi^di, 30)
		be = rol(ego^do_, 23)
		bi = rol(eku^du, 7)
		bo = rol(ema^da, 9)
		bu = rol(ese^de, 2)
		asa = ba ^ (^be & bi)
		ase = be ^ (^bi & bo)
		asi = bi ^ (^bo & bu)
		aso = bo ^ (^bu & ba)
		asu = bu ^ (^ba & be)
	}

	state[0], state[1], state[2], state[3], state[4] = aba, abe, abi, abo, abu
	state[5], state[6], state[7], state[8], state[9] = aga, age, agi, ago, agu
	state[10], state[11], state[12], state[13], state[14] = aka, ake, aki, ako, aku
	state[15], state[16], state[17], state[18], state[19] = ama, ame, ami, amo, amu
	state[20], state[21], state[22], state[23], state[24] = asa, ase, asi, aso, asu
}
func kawpowCalculate(header [32]byte, nonce uint64, height uint32, l *kpLight) ([32]byte, [32]byte) {
	var state [25]uint32
	for i := 0; i < 8; i++ {
		state[i] = binary.LittleEndian.Uint32(header[i*4:])
	}
	state[8] = uint32(nonce)
	state[9] = uint32(nonce >> 32)
	copy(state[10:25], kpKeyword[:])

	kpKeccakf800(&state)

	z := kpFnv1a(kpFnvOffset, state[0])
	w := kpFnv1a(z, state[1])

	var mix [kpLanes][kpRegs]uint32
	var jsr, jcong uint32
	for lane := uint32(0); lane < kpLanes; lane++ {
		z1 := z
		w1 := w
		jsr = kpFnv1a(w, lane)
		jcong = kpFnv1a(jsr, lane)
		for reg := uint32(0); reg < kpRegs; reg++ {
			mix[lane][reg] = kpKiss99(&z1, &w1, &jsr, &jcong)
		}
	}

	progNumber := height / kpPeriodLength

	var dstSeq, srcSeq [kpRegs]uint32
	z = kpFnv1a(kpFnvOffset, progNumber)
	w = kpFnv1a(z, 0)
	jsr = kpFnv1a(w, progNumber)
	jcong = kpFnv1a(jsr, 0)

	for i := uint32(0); i < kpRegs; i++ {
		dstSeq[i] = i
		srcSeq[i] = i
	}
	for i := uint32(kpRegs); i > 1; i-- {
		j := kpKiss99(&z, &w, &jsr, &jcong) % i
		dstSeq[i-1], dstSeq[j] = dstSeq[j], dstSeq[i-1]
		j = kpKiss99(&z, &w, &jsr, &jcong) % i
		srcSeq[i-1], srcSeq[j] = srcSeq[j], srcSeq[i-1]
	}

	z0, w0, jsr0, jcong0 := z, w, jsr, jcong

	maxOperations := kpCntCache
	if kpCntMath > maxOperations {
		maxOperations = kpCntMath
	}

	var item [64]uint32
	for r := uint32(0); r < kpAccesses; r++ {
		itemIndex := (mix[r%kpLanes][0] % l.dagItems) * 4
		kpDagItem4(&item, itemIndex, l)

		var dstCounter, srcCounter uint32
		z, w, jsr, jcong = z0, w0, jsr0, jcong0

		for i := 0; i < maxOperations; i++ {
			if i < kpCntCache {
				src := srcSeq[srcCounter%kpRegs]
				srcCounter++
				dst := dstSeq[dstCounter%kpRegs]
				dstCounter++
				sel := kpKiss99(&z, &w, &jsr, &jcong)
				for j := uint32(0); j < kpLanes; j++ {
					kpRandomMerge(&mix[j][dst], l.l1[mix[j][src]%kpL1Words], sel)
				}
			}
			if i < kpCntMath {
				srcRnd := kpKiss99(&z, &w, &jsr, &jcong) % (kpRegs * (kpRegs - 1))
				src1 := srcRnd % kpRegs
				src2 := srcRnd / kpRegs
				if src2 >= src1 {
					src2++
				}
				sel1 := kpKiss99(&z, &w, &jsr, &jcong)
				dst := dstSeq[dstCounter%kpRegs]
				dstCounter++
				sel2 := kpKiss99(&z, &w, &jsr, &jcong)
				for lane := uint32(0); lane < kpLanes; lane++ {
					data := kpRandomMath(mix[lane][src1], mix[lane][src2], sel1)
					kpRandomMerge(&mix[lane][dst], data, sel2)
				}
			}
		}

		var dsts, sels [4]uint32
		for i := uint32(0); i < 4; i++ {
			if i == 0 {
				dsts[i] = 0
			} else {
				dsts[i] = dstSeq[dstCounter%kpRegs]
				dstCounter++
			}
			sels[i] = kpKiss99(&z, &w, &jsr, &jcong)
		}

		for lane := uint32(0); lane < kpLanes; lane++ {
			offset := ((lane ^ r) % kpLanes) * 4
			for i := uint32(0); i < 4; i++ {
				kpRandomMerge(&mix[lane][dsts[i]], item[offset+i], sels[i])
			}
		}
	}

	var laneHash [kpLanes]uint32
	for lane := uint32(0); lane < kpLanes; lane++ {
		laneHash[lane] = kpFnvOffset
		for i := uint32(0); i < kpRegs; i++ {
			laneHash[lane] = kpFnv1a(laneHash[lane], mix[lane][i])
		}
	}

	var mixHash [8]uint32
	for i := range mixHash {
		mixHash[i] = kpFnvOffset
	}
	for lane := uint32(0); lane < kpLanes; lane++ {
		mixHash[lane%8] = kpFnv1a(mixHash[lane%8], laneHash[lane])
	}

	copy(state[8:16], mixHash[:])
	copy(state[16:25], kpKeyword[:9])
	kpKeccakf800(&state)

	var out, mixOut [32]byte
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint32(out[i*4:], state[i])
		binary.LittleEndian.PutUint32(mixOut[i*4:], mixHash[i])
	}
	return out, mixOut
}

// kawpowSum hashes a KawPow job. blob must hold the 32-byte header hash
// followed by the 8-byte little-endian nonce.
func kawpowSum(blob []byte, height uint64) []byte {
	out, _ := kawpowSumMix(blob, height)
	return out
}

// kawpowSumMix returns the KawPow hash and the mix hash that pools require in
// mining.submit.
func kawpowSumMix(blob []byte, height uint64) ([]byte, []byte) {
	if len(blob) < 40 {
		return nil, nil
	}
	var header [32]byte
	copy(header[:], blob[:32])
	nonce := binary.LittleEndian.Uint64(blob[32:40])
	epoch := uint32(height / kpEpochLength)
	l := kpGetLight(epoch)
	out, mix := kawpowCalculate(header, nonce, uint32(height), l)
	return out[:], mix[:]
}

type kawpowVector struct {
	header [32]byte
	nonce  uint64
	height uint32
	hash   string
	mix    string
}

// Generated with the portable reference used by xmrig (KPHash.cpp plus the
// libethash DAG/cache helpers, with KPCache backed by the first 256 DAG items
// so that l1_cache() is the 16 KiB ProgPoW lookaside table). vector 4 uses a
// height of 7500 so that epoch 1 cache and DAG sizes are covered as well.
var kawpowVectors = []kawpowVector{
	{
		header: kpHeaderPattern(0x00),
		nonce:  0x1122334455667788,
		height: 0,
		hash:   "c5695f8e27481b4bdad67ccd81562ca67082a4c6fbbe905745787aec836c08a0",
		mix:    "064502491cda8d546242625d4c62190573fa496414ffb7f91228521777adb572",
	},
	{
		header: kpHeaderPattern(0x00),
		nonce:  0,
		height: 0,
		hash:   "36f46e89d5b460a3561615cbb03db147dc4ebf789a81ef8ab5e2ad728efa3beb",
		mix:    "075be35fb7c01a758c83fd054fc99738b977017412506fcea26ed93440c04a9a",
	},
	{
		header: kpHeaderPattern(0x00),
		nonce:  0x2b2b2b2b2b2b2b2b,
		height: 3,
		hash:   "61fc962bdd96c588fae69628b647953745d8441bd7034e046d44b0ebe2ce9e88",
		mix:    "3be5916c4579409446f0bd4b0e4ee1397e0a8e0139cb724b3322aa2196725b27",
	},
	{
		header: kpHeaderPattern(0x20),
		nonce:  0xdeadbeefcafebabe,
		height: 7500,
		hash:   "81ba276bc0ff31bd58571b85c9e26ce38d6a0d3ee6f048ed7e42f0eb552a438f",
		mix:    "687fe5dc18d5d855b98de9ee16081a73008bff8959dae1db8338b85a7399f30e",
	},
}

func kpHeaderPattern(start byte) [32]byte {
	var h [32]byte
	for i := range h {
		h[i] = start + byte(i)
	}
	return h
}

func testKawPow() bool {
	for _, v := range kawpowVectors {
		l := kpGetLight(v.height / kpEpochLength)
		out, mix := kawpowCalculate(v.header, v.nonce, v.height, l)
		if hex.EncodeToString(out[:]) != v.hash || hex.EncodeToString(mix[:]) != v.mix {
			return false
		}
	}
	return true
}
