package hash

import (
	"encoding/binary"
	"math/bits"
)

// cubehash512 implements CubeHash16/32-512 as used by GhostRider (sphlib's
// sph_cubehash512).
var cubeIV512 = [32]uint32{
	0x2AEA2A61, 0x50F494D4, 0x2D538B8B, 0x4167D83E, 0x3FEE2313, 0xC701CF8C, 0xCC39968E, 0x50AC5695,
	0x4D42C787, 0xA647A8B3, 0x97CF0BEF, 0x825B4537, 0xEEF864D2, 0xF22090C4, 0xD0E5CD33, 0xA23911AE,
	0xFCD398D9, 0x148FE485, 0x1B017BEF, 0xB6444532, 0x6A536159, 0x2FF5781C, 0x91FA7934, 0x0DBADEA9,
	0xD65C8A2B, 0xA5A70E75, 0xB1C62456, 0xBC796576, 0x1921C8F7, 0xE7989AF1, 0x7795D246, 0xD43E3B44,
}

var (
	cubeEvenAdd1 = [16]int{16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31}
	cubeEvenXor1 = [16]int{24, 25, 26, 27, 28, 29, 30, 31, 16, 17, 18, 19, 20, 21, 22, 23}
	cubeEvenAdd2 = [16]int{26, 27, 24, 25, 30, 31, 28, 29, 18, 19, 16, 17, 22, 23, 20, 21}
	cubeEvenXor2 = [16]int{30, 31, 28, 29, 26, 27, 24, 25, 22, 23, 20, 21, 18, 19, 16, 17}
	cubeOddAdd1  = [16]int{31, 30, 29, 28, 27, 26, 25, 24, 23, 22, 21, 20, 19, 18, 17, 16}
	cubeOddXor1  = [16]int{23, 22, 21, 20, 19, 18, 17, 16, 31, 30, 29, 28, 27, 26, 25, 24}
	cubeOddAdd2  = [16]int{21, 20, 23, 22, 17, 16, 19, 18, 29, 28, 31, 30, 25, 24, 27, 26}
	cubeOddXor2  = [16]int{17, 16, 19, 18, 21, 20, 23, 22, 25, 24, 27, 26, 29, 28, 31, 30}
)

func cubeHalfRound(x *[32]uint32, add, xor [16]int, rot int) {
	for i := 0; i < 16; i++ {
		x[add[i]] += x[i]
	}
	for i := 0; i < 16; i++ {
		x[i] = bits.RotateLeft32(x[i], rot)
	}
	for i := 0; i < 16; i++ {
		x[i] ^= x[xor[i]]
	}
}

func cubeSixteenRounds(x *[32]uint32) {
	for i := 0; i < 8; i++ {
		cubeHalfRound(x, cubeEvenAdd1, cubeEvenXor1, 7)
		cubeHalfRound(x, cubeEvenAdd2, cubeEvenXor2, 11)
		cubeHalfRound(x, cubeOddAdd1, cubeOddXor1, 7)
		cubeHalfRound(x, cubeOddAdd2, cubeOddXor2, 11)
	}
}

func cubeAbsorb(x *[32]uint32, block []byte) {
	for i := 0; i < 8; i++ {
		x[i] ^= binary.LittleEndian.Uint32(block[i*4:])
	}
}

func cubehash512Sum(data []byte) []byte {
	x := cubeIV512
	for len(data) >= 32 {
		cubeAbsorb(&x, data[:32])
		cubeSixteenRounds(&x)
		data = data[32:]
	}
	var buf [32]byte
	copy(buf[:], data)
	buf[len(data)] = 0x80
	cubeAbsorb(&x, buf[:])
	for i := 0; i < 11; i++ {
		cubeSixteenRounds(&x)
		if i == 0 {
			x[31] ^= 1
		}
	}
	out := make([]byte, 64)
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(out[i*4:], x[i])
	}
	return out
}
