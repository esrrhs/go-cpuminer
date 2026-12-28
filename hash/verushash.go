package hash

import (
	"encoding/binary"
	"encoding/hex"
)

// VerusHash 2.2, the proof of work of Verus (VRSC) and its PBaaS chains.
//
// A block header is absorbed through Haraka-512; the last 64-byte buffer then
// seeds a 8832-byte key through Haraka-256, the key feeds the Verus variant of
// CLHash (solution version 2.2) and the resulting 64-bit value both selects a
// keyed Haraka-512 round constant block and fills the nonce lanes of the final
// block. The code below is a port of VerusCoin's own reference implementation
// (src/crypto/verus_hash.h, haraka_portable.c, verus_clhash.cpp); the vectors
// in verushash_test.go come from compiling that code.

const (
	verusKeyBytes = 8832 // (VERUSKEYSIZE >> 5) << 5
	verusKeyMask  = 8191 // keymask(verusKeyBytes)

	verusHashAlgo = "verushash"
)

// u128 mirrors one SSE register: lo is the low 64 bits as stored first in
// memory, which is what the reference code reads through uint64_t pointers.
type u128 struct {
	lo uint64
	hi uint64
}

func (a u128) xor(b u128) u128 {
	return u128{a.lo ^ b.lo, a.hi ^ b.hi}
}

func (a u128) bytes() [16]byte {
	var b [16]byte
	for i := 0; i < 8; i++ {
		b[i] = byte(a.lo >> (8 * uint(i)))
		b[8+i] = byte(a.hi >> (8 * uint(i)))
	}
	return b
}

func u128FromBytes(b []byte) u128 {
	var a u128
	for i := 0; i < 8; i++ {
		a.lo |= uint64(b[i]) << (8 * uint(i))
		a.hi |= uint64(b[8+i]) << (8 * uint(i))
	}
	return a
}

// clmul64 multiplies a and b without carries in GF(2), returning the 128-bit
// product as lo and hi. This is the 4-bit window algorithm of the reference.
func clmul64(a, b uint64) (lo, hi uint64) {
	const s = 4
	var u [16]uint64
	u[1] = b
	for i := 2; i < 16; i += 2 {
		u[i] = u[i>>1] << 1
		u[i+1] = u[i] ^ b
	}
	lo = u[a&0xf]
	for i := s; i < 64; i += s {
		tmp := u[(a>>uint(i))&0xf]
		lo ^= tmp << uint(i)
		hi ^= tmp >> uint(64-i)
	}
	m := uint64(0xEEEEEEEEEEEEEEEE)
	for i := 1; i < s; i++ {
		tmp := (a & m) >> uint(i)
		m &= m << 1
		ifmask := -((b >> uint(64-i)) & 1)
		hi ^= tmp & ifmask
	}
	return lo, hi
}

// clmulEpi is _mm_clmulepi64_si128: imm bit 0 picks a's high half, imm bit 4
// picks b's high half.
func clmulEpi(a, b u128, imm int) u128 {
	x := a.lo
	if imm&1 != 0 {
		x = a.hi
	}
	y := b.lo
	if imm&0x10 != 0 {
		y = b.hi
	}
	lo, hi := clmul64(x, y)
	return u128{lo, hi}
}

// mulhrs is _mm_mulhrs_epi16: signed 16-bit lanes, (a*b + 0x4000) >> 15.
func mulhrs(a, b u128) u128 {
	var out u128
	for half := 0; half < 2; half++ {
		var av, bv uint64 = a.lo, b.lo
		if half == 1 {
			av, bv = a.hi, b.hi
		}
		var r uint64
		for i := 0; i < 4; i++ {
			x := int16(av >> (16 * uint(i)))
			y := int16(bv >> (16 * uint(i)))
			v := int16((int32(x)*int32(y) + 0x4000) >> 15)
			r |= uint64(uint16(v)) << (16 * uint(i))
		}
		if half == 0 {
			out.lo = r
		} else {
			out.hi = r
		}
	}
	return out
}

// shuffleEpi8 is _mm_shuffle_epi8: every byte of a is selected by the low
// nibble of the matching byte of b, or zeroed when that byte has bit 7 set.
func shuffleEpi8(a, b u128) u128 {
	ab := a.bytes()
	bb := b.bytes()
	var out [16]byte
	for i := 0; i < 16; i++ {
		if bb[i]&0x80 != 0 {
			out[i] = 0
		} else {
			out[i] = ab[bb[i]&0xf]
		}
	}
	return u128FromBytes(out[:])
}

// srliBytes shifts the register right by whole bytes, filling with zeros.
func srliBytes(a u128, shift int) u128 {
	if shift >= 16 {
		return u128{}
	}
	var out [16]byte
	b := a.bytes()
	copy(out[:], b[shift:])
	return u128FromBytes(out[:])
}

func aesEncU(s, k u128) u128 {
	sb := s.bytes()
	kb := k.bytes()
	aesRound(sb[:], kb[:])
	return u128FromBytes(sb[:])
}

func unpackLo32U(a, b u128) u128 {
	ab, bb := a.bytes(), b.bytes()
	var t [16]byte
	copy(t[0:4], ab[0:4])
	copy(t[4:8], bb[0:4])
	copy(t[8:12], ab[4:8])
	copy(t[12:16], bb[4:8])
	return u128FromBytes(t[:])
}

func unpackHi32U(a, b u128) u128 {
	ab, bb := a.bytes(), b.bytes()
	var t [16]byte
	copy(t[0:4], ab[8:12])
	copy(t[4:8], bb[8:12])
	copy(t[8:12], ab[12:16])
	copy(t[12:16], bb[12:16])
	return u128FromBytes(t[:])
}

func mix2(s0, s1 *u128) {
	tmp := unpackLo32U(*s0, *s1)
	*s1 = unpackHi32U(*s0, *s1)
	*s0 = tmp
}

var precompTable = [16]byte{0, 27, 54, 45, 108, 119, 90, 65, 216, 195, 238, 245, 180, 175, 130, 153}

// precompReduction64 reduces A modulo the CLHash polynomial x^64+x^4+x^3+x+1
// and returns the low 64 bits of the result.
func precompReduction64(a u128) uint64 {
	poly := u128{lo: (1 << 4) + (1 << 3) + (1 << 1) + 1}
	q2 := clmulEpi(a, poly, 0x01)
	q3 := shuffleEpi8(u128FromBytes(precompTable[:]), srliBytes(q2, 8))
	return q3.xor(q2.xor(a)).lo
}

func lazyLengthHash(keyLength, length uint64) u128 {
	v := u128{lo: length, hi: keyLength}
	return clmulEpi(v, v, 0x10)
}

// verusCLHash is verusclhash_sv2_2_port / sv2_3_port: it consumes the 64-byte
// buffer and mutates the key copy the way the reference does, returning the
// 64-bit hash. v23 adds the extra per-round accumulation from the reference's
// verusclhash_sv2_2_loop with the v2_3 flag set.
func verusCLHash(key []u128, buf *[64]byte, v23 bool) uint64 {
	var b [4]u128
	for i := 0; i < 4; i++ {
		b[i] = u128FromBytes(buf[i*16 : i*16+16])
	}
	pbufCopy := [4]u128{b[0].xor(b[2]), b[1].xor(b[3]), b[2], b[3]}
	keyMask := uint64(verusKeyMask >> 4)

	acc := key[keyMask+2]
	for i := 0; i < 32; i++ {
		selector := acc.lo
		prand := int((selector >> 5) & keyMask)
		prandex := int((selector >> 32) & keyMask)
		p := pbufCopy[selector&3]
		q := pbufCopy[(selector&3)^1]

		switch selector & 0x1c {
		case 0:
			temp1 := key[prandex]
			temp2 := q
			add1 := temp1.xor(temp2)
			acc = clmulEpi(add1, add1, 0x10).xor(acc)

			tempa2 := mulhrs(acc, temp1).xor(temp1)
			temp12 := key[prand]
			key[prand] = tempa2

			add12 := temp12.xor(p)
			acc = clmulEpi(add12, add12, 0x10).xor(acc)
			key[prandex] = mulhrs(acc, temp12).xor(temp12)
		case 4:
			temp1 := key[prand]
			temp2 := p
			add1 := temp1.xor(temp2)
			acc = clmulEpi(add1, add1, 0x10).xor(acc)
			acc = clmulEpi(temp2, temp2, 0x10).xor(acc)

			tempa2 := mulhrs(acc, temp1).xor(temp1)
			temp12 := key[prandex]
			key[prandex] = tempa2
			acc = temp12.xor(q).xor(acc)
			key[prand] = mulhrs(acc, temp12).xor(temp12)
		case 8:
			temp1 := key[prandex]
			temp2 := p
			acc = temp1.xor(temp2).xor(acc)

			tempa2 := mulhrs(acc, temp1).xor(temp1)
			temp12 := key[prand]
			key[prand] = tempa2
			add12 := temp12.xor(q)
			acc = clmulEpi(add12, add12, 0x10).xor(acc)
			acc = clmulEpi(q, q, 0x10).xor(acc)
			key[prandex] = mulhrs(acc, temp12).xor(temp12)
		case 0xc:
			temp1 := key[prand]
			temp2 := q
			add1 := temp1.xor(temp2)
			divisor := int32(uint32(selector))
			acc = add1.xor(acc)

			dividend := int64(acc.lo)
			modulo := uint64(uint32(int32(dividend % int64(divisor))))
			acc = u128{lo: modulo}.xor(acc)

			tempa2 := mulhrs(acc, temp1).xor(temp1)
			if dividend&1 != 0 {
				temp12 := key[prandex]
				key[prandex] = tempa2
				add12 := temp12.xor(p)
				acc = clmulEpi(add12, add12, 0x10).xor(acc)
				acc = clmulEpi(p, p, 0x10).xor(acc)
				key[prand] = mulhrs(acc, temp12).xor(temp12)
			} else {
				tempb3 := key[prandex]
				key[prandex] = tempa2
				key[prand] = tempb3
				acc = p.xor(acc)
			}
		case 0x10:
			temp1 := q
			temp2 := p
			for r := 0; r < 3; r++ {
				base := prand + 4*r
				temp1 = aesEncU(temp1, key[base])
				temp2 = aesEncU(temp2, key[base+1])
				temp1 = aesEncU(temp1, key[base+2])
				temp2 = aesEncU(temp2, key[base+3])
				mix2(&temp1, &temp2)
			}
			acc = temp1.xor(acc)
			acc = temp2.xor(acc)

			tempa1 := key[prand]
			tempa3 := tempa1.xor(mulhrs(acc, tempa1))
			tempa4 := key[prandex]
			key[prandex] = tempa3
			key[prand] = tempa4
		case 0x14:
			buftmp := q
			rounds := selector >> 61
			rcIdx := prand
			aesround := uint64(0)
			var onekey u128
			for {
				if selector&(uint64(0x10000000)<<rounds) != 0 {
					onekey = key[rcIdx]
					rcIdx++
					var temp2 u128
					if rounds&1 != 0 {
						temp2 = p
					} else {
						temp2 = buftmp
					}
					add1 := onekey.xor(temp2)
					acc = clmulEpi(add1, add1, 0x10).xor(acc)
				} else {
					onekey = key[rcIdx]
					rcIdx++
					var temp2 u128
					if rounds&1 != 0 {
						temp2 = buftmp
					} else {
						temp2 = p
					}
					roundidx := int(aesround << 2)
					aesround++
					onekey = aesEncU(onekey, key[rcIdx+roundidx])
					temp2 = aesEncU(temp2, key[rcIdx+roundidx+1])
					onekey = aesEncU(onekey, key[rcIdx+roundidx+2])
					temp2 = aesEncU(temp2, key[rcIdx+roundidx+3])
					mix2(&onekey, &temp2)
					acc = onekey.xor(acc)
					acc = temp2.xor(acc)
				}
				if rounds == 0 {
					break
				}
				rounds--
			}
			tempa1 := key[prand]
			tempa3 := tempa1.xor(mulhrs(acc, tempa1))
			tempa4 := key[prandex]
			key[prandex] = tempa3
			key[prand] = tempa4
		case 0x18:
			buftmp := q
			rounds := selector >> 61
			rcIdx := prand
			var onekey u128
			for {
				if selector&(uint64(0x10000000)<<rounds) != 0 {
					onekey = key[rcIdx]
					rcIdx++
					var temp2 u128
					if rounds&1 != 0 {
						temp2 = p
					} else {
						temp2 = buftmp
					}
					onekey = onekey.xor(temp2)
					divisor := int32(uint32(selector))
					dividend := int64(onekey.lo)
					modulo := uint64(uint32(int32(dividend % int64(divisor))))
					acc = u128{lo: modulo}.xor(acc)
				} else {
					onekey = key[rcIdx]
					rcIdx++
					var temp2 u128
					if rounds&1 != 0 {
						temp2 = buftmp
					} else {
						temp2 = p
					}
					add1 := onekey.xor(temp2)
					onekey = clmulEpi(add1, add1, 0x10)
					acc = mulhrs(acc, onekey).xor(acc)
				}
				if rounds == 0 {
					break
				}
				rounds--
			}
			tempa3 := key[prandex]
			tempa4 := tempa3.xor(acc)
			key[prandex] = onekey
			key[prand] = tempa4
		case 0x1c:
			temp1 := p
			temp2 := key[prandex]
			add1 := temp1.xor(temp2)
			acc = clmulEpi(add1, add1, 0x10).xor(acc)

			tempa2 := mulhrs(acc, temp2).xor(temp2)
			tempa3 := key[prand]
			key[prand] = tempa2
			acc = tempa3.xor(acc)
			acc = q.xor(acc)
			key[prandex] = mulhrs(acc, tempa3).xor(tempa3)
		}
		if v23 {
			pi := selector & 3
			p := pbufCopy[pi]
			q := pbufCopy[pi^1]
			px := pbufCopy[pi^2]
			qx := pbufCopy[pi^3]
			rcst := u128{lo: uint64(i + 1), hi: ^uint64(0)}

			addp := p.xor(qx).xor(key[prand]).xor(key[prandex])
			clp := clmulEpi(addp, addp, 0x10)
			p2 := p.xor(clp).xor(rcst)

			addq := q.xor(px).xor(p2)
			clq := clmulEpi(addq, addq, 0x10)

			acc = acc.xor(clp.xor(clq).xor(rcst))
		}
	}
	acc = acc.xor(lazyLengthHash(1024, 64))
	return precompReduction64(acc)
}

// verusKey expands a 32-byte seed into the 8832-byte clhash key using the same
// Haraka-256 chain as VerusHash's GenNewCLKey.
func verusKey(seed []byte) []u128 {
	var raw [verusKeyBytes]byte
	prev := seed[:32]
	for off := 0; off < verusKeyBytes; off += 32 {
		haraka256Port(raw[off:off+32], prev)
		prev = raw[off : off+32]
	}
	// The reference keeps a copy of the first 8192 bytes right after the key so
	// mutated entries can be restored; a fresh copy per hash has the same effect.
	key := make([]u128, verusKeyBytes/16)
	for i := range key {
		key[i] = u128FromBytes(raw[i*16 : i*16+16])
	}
	return key
}

// verusHashVectors holds reference digests of VerusHash 2.2. They were produced
// by compiling VerusCoin's src/crypto with the AES-NI/PCLMUL/SSE4.1 CLHash loop
// and are used both by Test() and by verushash_test.go.
var verusHashVectors = []struct {
	name string
	in   []byte
	want string
}{
	{"00112233", []byte{0x00, 0x11, 0x22, 0x33}, "ced07121e05ae373205ec0769236c3c1396a787a06a282cf6aa68c341bdca222"},
	{"zeros32", make([]byte, 32), "4954b42d01349c76e07b665426587754f8a7e6ad669a0de7a8fcd2aacec3391a"},
	{"seq80", verusCounter(80), "b670b52b5d8afbbe5418a2e1a6465f58f1ccf6a9d3a167fb888c956505d2d3a7"},
	{"seq160", verusCounter(160), "40cd756efb89fda8edc8a5c81aedc8713d9da610a3e06da84755ec99c8bab497"},
}

func verusCounter(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

func testVerusHash() bool {
	for _, v := range verusHashVectors {
		if hex.EncodeToString(verusHash(v.in)) != v.want {
			return false
		}
	}
	return true
}

// verusSolutionVersion returns the Verus solution descriptor version when data
// is a serialized mainnet block header followed by the CompactSize-prefixed
// 1344-byte solution vector, or V2_2 (4) for every other input.
func verusSolutionVersion(data []byte) uint32 {
	const headerSize = 140
	const solutionSize = 1344
	if len(data) == headerSize+3+solutionSize && data[headerSize] == 0xfd &&
		data[headerSize+1] == 0x40 && data[headerSize+2] == 0x05 {
		return binary.LittleEndian.Uint32(data[headerSize+3:])
	}
	return 4
}

// verusPrepareBlob returns the bytes that are actually hashed for a serialized
// Verus block header plus solution. For V2_3 PBaaS blocks (solution version 9+
// with one or more PBaaS headers) the daemon and the pool hash a canonical copy
// with the non-canonical header fields (previous block, merkle root, sapling
// root, bits, nonce) and the descriptor MMR roots cleared, while the original
// solution is still what gets submitted.
func verusPrepareBlob(data []byte) ([]byte, bool) {
	v23 := verusSolutionVersion(data) >= 9
	if !v23 || len(data) != 140+3+1344 || data[143+5] == 0 {
		return data, v23
	}
	needClear := false
	for i := 4; i < 100; i++ {
		if data[i] != 0 {
			needClear = true
			break
		}
	}
	if !needClear {
		for i := 104; i < 140; i++ {
			if data[i] != 0 {
				needClear = true
				break
			}
		}
	}
	if !needClear {
		for i := 143 + 8; i < 143+72; i++ {
			if data[i] != 0 {
				needClear = true
				break
			}
		}
	}
	if !needClear {
		return data, true
	}
	out := append([]byte(nil), data...)
	for i := 4; i < 100; i++ {
		out[i] = 0
	}
	for i := 104; i < 140; i++ {
		out[i] = 0
	}
	for i := 143 + 8; i < 143+72; i++ {
		out[i] = 0
	}
	return out, true
}

// verusHash sums data with VerusHash 2.2, or VerusHash 2.3 when data is a
// serialized header plus solution whose descriptor version selects V2_3.
func verusHash(data []byte) []byte {
	prepared, v23 := verusPrepareBlob(data)
	return verusHashWith(prepared, v23)
}

func verusHashWith(data []byte, v23 bool) []byte {
	var buf1, buf2 [64]byte
	cur, res := buf1[:], buf2[:]
	pos := 0
	for off := 0; off < len(data); {
		room := 32 - pos
		if len(data)-off >= room {
			copy(cur[32+pos:], data[off:off+room])
			haraka512Port(res, cur)
			cur, res = res, cur
			off += room
			pos = 0
		} else {
			copy(cur[32+pos:], data[off:])
			pos += len(data) - off
			off = len(data)
		}
	}
	if pos > 0 {
		for i := 32 + pos; i < 64; i++ {
			cur[i] = 0
		}
	}
	// FillExtra<u128>: repeat the first 16 bytes over the unused nonce lanes.
	for p := pos; p < 32; {
		n := 32 - p
		if n > 16 {
			n = 16
		}
		copy(cur[32+p:], cur[0:n])
		p += n
	}
	key := verusKey(cur[0:32])
	intermediate := verusCLHash(key, (*[64]byte)(cur), v23)
	// FillExtra<uint64_t>: repeat the 64-bit intermediate over the lanes.
	var ib [8]byte
	for i := 0; i < 8; i++ {
		ib[i] = byte(intermediate >> (8 * uint(i)))
	}
	for p := pos; p < 32; {
		n := 32 - p
		if n > 8 {
			n = 8
		}
		copy(cur[32+p:], ib[:n])
		p += n
	}
	idx := int(intermediate & (verusKeyMask >> 4))
	rc := make([]byte, 40*16)
	for i := 0; i < 40; i++ {
		k := key[idx+i]
		b := k.bytes()
		copy(rc[i*16:], b[:])
	}
	out := make([]byte, 32)
	haraka512PortKeyed(out, cur, rc)
	return out
}
