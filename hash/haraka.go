package hash

import (
	"encoding/binary"
	"math/bits"
)

// Haraka v2 core, ported from VerusCoin's portable reference (haraka_portable.c)
// because its authors kept the reference implementation deliberately simple.
// The AES round below is the standard SubBytes, ShiftRows, MixColumns,
// AddRoundKey sequence; the constants in haraka_rc.go come from the same file.

var aesSbox [256]byte

// aesTe0..aesTe3 are the Rijndael T-tables: SubBytes, ShiftRows and MixColumns
// folded into four 32-bit lookups per output column. Haraka spends nearly all
// of its time in the AES round, so the tables are built once at startup from
// the generated S-box instead of being transcribed by hand.
var aesTe0, aesTe1, aesTe2, aesTe3 [256]uint32

// harakaRCBytes is harakaRC flattened so the permutation loops can slice the
// round constants without copying each 16-byte key into a local array.
var harakaRCBytes = func() []byte {
	b := make([]byte, 0, len(harakaRC)*16)
	for i := range harakaRC {
		b = append(b, harakaRC[i][:]...)
	}
	return b
}()

func init() {
	// Generate the AES S-box: multiplicative inverse in GF(2^8) followed by the
	// affine transform. Building it avoids transcribing 256 bytes by hand.
	var exp [256]byte
	var log [256]byte
	x := 1
	for i := 0; i < 255; i++ {
		exp[i] = byte(x)
		log[byte(x)] = byte(i)
		x ^= x << 1
		if x&0x100 != 0 {
			x ^= 0x11b
		}
	}
	for i := 0; i < 256; i++ {
		var inv byte
		if i != 0 {
			inv = exp[(255-int(log[byte(i)]))%255]
		}
		s := inv
		var r byte
		for b := 0; b < 8; b++ {
			bit := (s>>b)&1 ^ (s>>((b+4)%8))&1 ^ (s>>((b+5)%8))&1 ^
				(s>>((b+6)%8))&1 ^ (s>>((b+7)%8))&1 ^ 0x63>>b&1
			r |= bit << b
		}
		aesSbox[i] = r
	}

	for i := 0; i < 256; i++ {
		s := aesSbox[i]
		// Column byte order is 2s, s, s, 3s (most significant byte first); the
		// three rotated tables supply the other three multiplier positions.
		w := uint32(aesXt(s))<<24 | uint32(s)<<16 | uint32(s)<<8 | uint32(aesXt(s)^s)
		aesTe0[i] = w
		aesTe1[i] = bits.RotateLeft32(w, -8)
		aesTe2[i] = bits.RotateLeft32(w, -16)
		aesTe3[i] = bits.RotateLeft32(w, -24)
	}
}

func aesXt(a byte) byte {
	return (a << 1) ^ (0x1b & byte(int8(a)>>7))
}

// aesRound applies one AES round to the 16-byte state with the given key. The
// state uses the AES column layout (bytes 4c..4c+3 are column c), matching the
// byte order the reference implementation feeds to AESENC.
func aesRound(s []byte, rk []byte) {
	w0 := binary.BigEndian.Uint32(s[0:4])
	w1 := binary.BigEndian.Uint32(s[4:8])
	w2 := binary.BigEndian.Uint32(s[8:12])
	w3 := binary.BigEndian.Uint32(s[12:16])

	t0 := aesTe0[byte(w0>>24)] ^ aesTe1[byte(w1>>16)] ^ aesTe2[byte(w2>>8)] ^ aesTe3[byte(w3)]
	t1 := aesTe0[byte(w1>>24)] ^ aesTe1[byte(w2>>16)] ^ aesTe2[byte(w3>>8)] ^ aesTe3[byte(w0)]
	t2 := aesTe0[byte(w2>>24)] ^ aesTe1[byte(w3>>16)] ^ aesTe2[byte(w0>>8)] ^ aesTe3[byte(w1)]
	t3 := aesTe0[byte(w3>>24)] ^ aesTe1[byte(w0>>16)] ^ aesTe2[byte(w1>>8)] ^ aesTe3[byte(w2)]

	binary.BigEndian.PutUint32(s[0:4], t0^binary.BigEndian.Uint32(rk[0:4]))
	binary.BigEndian.PutUint32(s[4:8], t1^binary.BigEndian.Uint32(rk[4:8]))
	binary.BigEndian.PutUint32(s[8:12], t2^binary.BigEndian.Uint32(rk[8:12]))
	binary.BigEndian.PutUint32(s[12:16], t3^binary.BigEndian.Uint32(rk[12:16]))
}

func unpackLo32(a, b *[16]byte) [16]byte {
	var t [16]byte
	copy(t[0:4], a[0:4])
	copy(t[4:8], b[0:4])
	copy(t[8:12], a[4:8])
	copy(t[12:16], b[4:8])
	return t
}

func unpackHi32(a, b *[16]byte) [16]byte {
	var t [16]byte
	copy(t[0:4], a[8:12])
	copy(t[4:8], b[8:12])
	copy(t[8:12], a[12:16])
	copy(t[12:16], b[12:16])
	return t
}

// haraka512Perm applies the Haraka-512 permutation to in, writing the state
// split across four 16-byte blocks to out[0:64]. rc holds ten groups of four
// 16-byte round constants.
func haraka512Perm(out []byte, in []byte, rc []byte) {
	var s [64]byte
	copy(s[:], in[:64])
	for t := 0; t < 10; t++ {
		rk := rc[t*64 : (t+1)*64]
		aesRound(s[0:16], rk[0:16])
		aesRound(s[16:32], rk[16:32])
		aesRound(s[32:48], rk[32:48])
		aesRound(s[48:64], rk[48:64])
		if t%2 == 0 {
			continue
		}
		var a, b, c, d [16]byte
		copy(a[:], s[0:16])
		copy(b[:], s[16:32])
		copy(c[:], s[32:48])
		copy(d[:], s[48:64])
		lo01 := unpackLo32(&a, &b)
		hi01 := unpackHi32(&a, &b)
		lo23 := unpackLo32(&c, &d)
		hi23 := unpackHi32(&c, &d)
		s48 := unpackLo32(&hi01, &hi23)
		s0 := unpackHi32(&hi01, &hi23)
		s32 := unpackHi32(&lo23, &lo01)
		s16 := unpackLo32(&lo23, &lo01)
		copy(s[0:16], s0[:])
		copy(s[16:32], s16[:])
		copy(s[32:48], s32[:])
		copy(s[48:64], s48[:])
	}
	copy(out[:64], s[:])
}

func haraka512Port(out []byte, in []byte) {
	var buf [64]byte
	haraka512Perm(buf[:], in, harakaRCBytes)
	for i := 0; i < 64; i++ {
		buf[i] ^= in[i]
	}
	copy(out[0:8], buf[8:16])
	copy(out[8:16], buf[24:32])
	copy(out[16:24], buf[32:40])
	copy(out[24:32], buf[48:56])
}

func haraka512PortKeyed(out []byte, in []byte, rc []byte) {
	var buf [64]byte
	haraka512Perm(buf[:], in, rc)
	for i := 0; i < 64; i++ {
		buf[i] ^= in[i]
	}
	copy(out[0:8], buf[8:16])
	copy(out[8:16], buf[24:32])
	copy(out[16:24], buf[32:40])
	copy(out[24:32], buf[48:56])
}

func haraka256Port(out []byte, in []byte) {
	var s [32]byte
	copy(s[:], in[:32])
	for t := 0; t < 10; t++ {
		rk := harakaRCBytes[t*32 : (t+1)*32]
		aesRound(s[0:16], rk[0:16])
		aesRound(s[16:32], rk[16:32])
		if t%2 == 0 {
			continue
		}
		var a, b [16]byte
		copy(a[:], s[0:16])
		copy(b[:], s[16:32])
		tmp := unpackLo32(&a, &b)
		hi := unpackHi32(&a, &b)
		copy(s[0:16], tmp[:])
		copy(s[16:32], hi[:])
	}
	for i := 0; i < 32; i++ {
		out[i] = in[i] ^ s[i]
	}
}
