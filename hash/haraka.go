package hash

// Haraka v2 core, ported from VerusCoin's portable reference (haraka_portable.c)
// because its authors kept the reference implementation deliberately simple.
// The AES round below is the standard SubBytes, ShiftRows, MixColumns,
// AddRoundKey sequence; the constants in haraka_rc.go come from the same file.

var aesSbox [256]byte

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
}

func aesXt(a byte) byte {
	return (a << 1) ^ (0x1b & byte(int8(a)>>7))
}

// aesRound applies one AES round to the 16-byte state with the given key.
func aesRound(s, rk *[16]byte) {
	var t [16]byte
	for c := 0; c < 4; c++ {
		for r := 0; r < 4; r++ {
			t[c*4+r] = aesSbox[s[((c+r)&3)*4+r]]
		}
	}
	for c := 0; c < 4; c++ {
		a0, a1, a2, a3 := t[c*4], t[c*4+1], t[c*4+2], t[c*4+3]
		s[c*4] = aesXt(a0) ^ aesXt(a1) ^ a1 ^ a2 ^ a3 ^ rk[c*4]
		s[c*4+1] = a0 ^ aesXt(a1) ^ aesXt(a2) ^ a2 ^ a3 ^ rk[c*4+1]
		s[c*4+2] = a0 ^ a1 ^ aesXt(a2) ^ aesXt(a3) ^ a3 ^ rk[c*4+2]
		s[c*4+3] = aesXt(a0) ^ a0 ^ a1 ^ a2 ^ aesXt(a3) ^ rk[c*4+3]
	}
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
// split across four 16-byte blocks to out[0:64].
func haraka512Perm(out []byte, in []byte, rc *[40][16]byte) {
	var s [64]byte
	copy(s[:], in[:64])
	for i := 0; i < 5; i++ {
		for j := 0; j < 2; j++ {
			var k0, k1, k2, k3 [16]byte
			copy(k0[:], rc[4*2*i+4*j][:])
			copy(k1[:], rc[4*2*i+4*j+1][:])
			copy(k2[:], rc[4*2*i+4*j+2][:])
			copy(k3[:], rc[4*2*i+4*j+3][:])
			var b0, b1, b2, b3 [16]byte
			copy(b0[:], s[0:16])
			copy(b1[:], s[16:32])
			copy(b2[:], s[32:48])
			copy(b3[:], s[48:64])
			aesRound(&b0, &k0)
			aesRound(&b1, &k1)
			aesRound(&b2, &k2)
			aesRound(&b3, &k3)
			copy(s[0:16], b0[:])
			copy(s[16:32], b1[:])
			copy(s[32:48], b2[:])
			copy(s[48:64], b3[:])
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
	haraka512Perm(buf[:], in, &harakaRC)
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
	var keys [40][16]byte
	for i := 0; i < 40; i++ {
		copy(keys[i][:], rc[i*16:i*16+16])
	}
	haraka512Perm(buf[:], in, &keys)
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
	for i := 0; i < 5; i++ {
		for j := 0; j < 2; j++ {
			var k0, k1 [16]byte
			copy(k0[:], harakaRC[2*2*i+2*j][:])
			copy(k1[:], harakaRC[2*2*i+2*j+1][:])
			var b0, b1 [16]byte
			copy(b0[:], s[0:16])
			copy(b1[:], s[16:32])
			aesRound(&b0, &k0)
			aesRound(&b1, &k1)
			copy(s[0:16], b0[:])
			copy(s[16:32], b1[:])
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
