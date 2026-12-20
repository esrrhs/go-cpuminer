package hash

import (
	"encoding/binary"
)

// jh512 implements the JH-512 hash as used by GhostRider (sphlib's
// sph_jh512). The constants below are sphlib's C64e() values already
// byte-swapped for little-endian hosts, which is what sphlib feeds into its
// bitsliced state.
var jhC = [168]uint64{
	0x67f815dfa2ded572, 0x571523b70a15847b, 0xf6875a4d90d6ab81, 0x402bd1c3c54f9f4e,
	0x9cfa455ce03a98ea, 0x9a99b26699d2c503, 0x8a53bbf2b4960266, 0x31a2db881a1456b5,
	0xdb0e199a5c5aa303, 0x1044c1870ab23f40, 0x1d959e848019051c, 0xdccde75eadeb336f,
	0x416bbf029213ba10, 0xd027bbf7156578dc, 0x5078aa3739812c0a, 0xd3910041d2bf1a3f,
	0x907eccf60d5a2d42, 0xce97c0929c9f62dd, 0xac442bc70ba75c18, 0x23fcc663d665dfd1,
	0x1ab8e09e036c6e97, 0xa8ec6c447e450521, 0xfa618e5dbb03f1ee, 0x97818394b29796fd,
	0x2f3003db37858e4a, 0x956a9ffb2d8d672a, 0x6c69b8f88173fe8a, 0x14427fc04672c78a,
	0xc45ec7bd8f15f4c5, 0x80bb118fa76f4475, 0xbc88e4aeb775de52, 0xf4a3a6981e00b882,
	0x1563a3a9338ff48e, 0x89f9b7d524565faa, 0xfde05a7c20edf1b6, 0x362c42065ae9ca36,
	0x3d98fe4e433529ce, 0xa74b9a7374f93a53, 0x86814e6f591ff5d0, 0x9f5ad8af81ad9d0e,
	0x6a6234ee670605a7, 0x2717b96ebe280b8b, 0x3f1080c626077447, 0x7b487ec66f7ea0e0,
	0xc0a4f84aa50a550d, 0x9ef18e979fe7e391, 0xd48d605081727686, 0x62b0e5f3415a9e7e,
	0x7a205440ec1f9ffc, 0x84c9f4ce001ae4e3, 0xd895fa9df594d74f, 0xa554c324117e2e55,
	0x286efebd2872df5b, 0xb2c4a50fe27ff578, 0x2ed349eeef7c8905, 0x7f5928eb85937e44,
	0x4a3124b337695f70, 0x65e4d61df128865e, 0xe720b95104771bc7, 0x8a87d423e843fe74,
	0xf2947692a3e8297d, 0xc1d9309b097acbdd, 0xe01bdc5bfb301b1d, 0xbf829cf24f4924da,
	0xffbf70b431bae7a4, 0x48bcf8de0544320d, 0x39d3bb5332fcae3b, 0xa08b29e0c1c39f45,
	0x0f09aef7fd05c9e5, 0x34f1904212347094, 0x95ed44e301b771a2, 0x4a982f4f368e3be9,
	0x15f66ca0631d4088, 0xffaf52874b44c147, 0x30c60ae2f14abb7e, 0xe68c6eccc5b67046,
	0x00ca4fbd56a4d5a4, 0xae183ec84b849dda, 0xadd1643045ce5773, 0x67255c1468cea6e8,
	0x16e10ecbf28cdaa3, 0x9a99949a5806e933, 0x7b846fc220b2601f, 0x1885d1a07facced1,
	0xd319dd8da15b5932, 0x46b4a5aac01c9a50, 0xba6b04e467633d9f, 0x7eee560bab19caf6,
	0x742128a9ea79b11f, 0xee51363b35f7bde9, 0x76d350755aac571d, 0x01707da3fec2463a,
	0x42d8a498afc135f7, 0x79676b9e20eced78, 0xa8db3aea15638341, 0x832c83324d3bc3fa,
	0xf347271c1f3b40a7, 0x9a762db734f04059, 0xfd4f21d26c4e3ee7, 0xef5957dc398dfdb8,
	0xdaeb492b490c9b8d, 0x0d70f36849d7a25b, 0x84558d7ad0ae3b7d, 0x658ef8e4f0e9a5f5,
	0x533b1036f4a2b8a0, 0x5aec3e759e07a80c, 0x4f88e85692946891, 0x4cbcbaf8555cb05b,
	0x7b9487f3993bbbe3, 0x5d1c6b72d6f4da75, 0x6db334dc28acae64, 0x71db28b850a5346c,
	0x2a518d10f2e261f8, 0xfc75dd593364dbe3, 0xa23fce43f1bcac1c, 0xb043e8023cd1bb67,
	0x75a12988ca5b0a33, 0x5c5316b44d19347f, 0x1e4d790ec3943b92, 0x3fafeeb6d7757479,
	0x21391abef7d4a8ea, 0x5127234c097ef45c, 0xd23c32ba5324a326, 0xadd5a66d4a17a344,
	0x08c9f2afa63e1db5, 0x563c6b91983d5983, 0x4d608672a17cf84c, 0xf6c76e08cc3ee246,
	0x5e76bcb1b333982f, 0x2ae6c4efa566d62b, 0x36d4c1bee8b6f406, 0x6321efbc1582ee74,
	0x69c953f40d4ec1fd, 0x26585806c45a7da7, 0x16fae0061614c17e, 0x3f9d63283daf907e,
	0x0cd29b00e3f2c9d2, 0x300cd4b730ceaa5f, 0x9832e0f216512a74, 0x9af8cee3d830eb0d,
	0x9279f1b57b9ec54b, 0xd36886046ee651ff, 0x316796e6574d239b, 0x05750a17f3a6e6cc,
	0xce6c3213d98176b1, 0x62a205f88452173c, 0x47154778b3cb2bf4, 0x486a9323825446ff,
	0x65655e4e0758df38, 0x8e5086fc897cfcf2, 0x86ca0bd0442e7031, 0x4e477830a20940f0,
	0x8338f7d139eea065, 0xbd3a2ce437e95ef7, 0x6ff8130126b29721, 0xe7de9fefd1ed44a3,
	0xd992257615dfa08b, 0xbe42dc12f6f7853c, 0x7eb027ab7ceca7d8, 0xdea83eaada7d8d53,
	0xd86902bd93ce25aa, 0xf908731afd43f65a, 0xa5194a17daef5fc0, 0x6a21fd4c33664d97,
	0x701541db3198b435, 0x9b54cdedbb0f1eea, 0x72409751a163d09a, 0xe26f4791bf9d75f6,
}

var jhIV512 = [16]uint64{
	0x17aa003e964bd16f, 0x43d5157a052e6a63, 0x0bef970c8d5e228a, 0x61c3b3f2591234e9,
	0x1e806f53c1a01d89, 0x806d2bea6b05a92a, 0xa6ba7520dbcc8e58, 0xf73bf8ba763a0fa9,
	0x694ae34105e66901, 0x5ae66f2e8e8ab546, 0x243c84c1d0a74710, 0x99c15a2db1716e3b,
	0x56f8b19decf657cf, 0x56b116577c8806a7, 0xfb1785e6dffcc2e3, 0x4bdd8ccc78465a54,
}

func jhSb(x0, x1, x2, x3 *uint64, c uint64) {
	*x3 = ^*x3
	*x0 ^= c & ^*x2
	tmp := c ^ (*x0 & *x1)
	*x0 ^= *x2 & *x3
	*x3 ^= ^*x1 & *x2
	*x1 ^= *x0 & *x2
	*x2 ^= *x0 & ^*x3
	*x0 ^= *x1 | *x3
	*x3 ^= *x1 & *x2
	*x1 ^= tmp & *x0
	*x2 ^= tmp
}

func jhLb(x0, x1, x2, x3, x4, x5, x6, x7 *uint64) {
	*x4 ^= *x1
	*x5 ^= *x2
	*x6 ^= *x3 ^ *x0
	*x7 ^= *x0
	*x0 ^= *x5
	*x1 ^= *x6
	*x2 ^= *x7 ^ *x4
	*x3 ^= *x4
}

func jhWordSwap(x *uint64, mask uint64, shift uint) {
	t := (*x & mask) << shift
	*x = ((*x >> shift) & mask) | t
}

// jhW applies one of the seven bit permutations W0..W6 to the logical word
// stored in s[base] (high half) and s[base+1] (low half).
func jhW(s *[16]uint64, base, kind int) {
	switch kind {
	case 0:
		jhWordSwap(&s[base], 0x5555555555555555, 1)
		jhWordSwap(&s[base+1], 0x5555555555555555, 1)
	case 1:
		jhWordSwap(&s[base], 0x3333333333333333, 2)
		jhWordSwap(&s[base+1], 0x3333333333333333, 2)
	case 2:
		jhWordSwap(&s[base], 0x0F0F0F0F0F0F0F0F, 4)
		jhWordSwap(&s[base+1], 0x0F0F0F0F0F0F0F0F, 4)
	case 3:
		jhWordSwap(&s[base], 0x00FF00FF00FF00FF, 8)
		jhWordSwap(&s[base+1], 0x00FF00FF00FF00FF, 8)
	case 4:
		jhWordSwap(&s[base], 0x0000FFFF0000FFFF, 16)
		jhWordSwap(&s[base+1], 0x0000FFFF0000FFFF, 16)
	case 5:
		jhWordSwap(&s[base], 0x00000000FFFFFFFF, 32)
		jhWordSwap(&s[base+1], 0x00000000FFFFFFFF, 32)
	case 6:
		s[base], s[base+1] = s[base+1], s[base]
	}
}

func jhE8(s *[16]uint64) {
	for r := 0; r < 42; r++ {
		c := jhC[r*4 : r*4+4]
		jhSb(&s[0], &s[4], &s[8], &s[12], c[0])
		jhSb(&s[1], &s[5], &s[9], &s[13], c[1])
		jhSb(&s[2], &s[6], &s[10], &s[14], c[2])
		jhSb(&s[3], &s[7], &s[11], &s[15], c[3])
		jhLb(&s[0], &s[4], &s[8], &s[12], &s[2], &s[6], &s[10], &s[14])
		jhLb(&s[1], &s[5], &s[9], &s[13], &s[3], &s[7], &s[11], &s[15])
		kind := r % 7
		jhW(s, 2, kind)
		jhW(s, 6, kind)
		jhW(s, 10, kind)
		jhW(s, 14, kind)
	}
}

func jhAbsorb(s *[16]uint64, block []byte) {
	var m [8]uint64
	for i := 0; i < 8; i++ {
		m[i] = binary.LittleEndian.Uint64(block[i*8:])
	}
	for i := 0; i < 8; i++ {
		s[i] ^= m[i]
	}
	jhE8(s)
	for i := 0; i < 8; i++ {
		s[8+i] ^= m[i]
	}
}

func jh512Sum(data []byte) []byte {
	s := jhIV512
	blocks := len(data) / 64
	for i := 0; i < blocks; i++ {
		jhAbsorb(&s, data[i*64:])
	}
	rem := data[blocks*64:]

	// Final block(s): 0x80, zeros, then the 128-bit big-endian bit length.
	var buf [128]byte
	copy(buf[:], rem)
	buf[len(rem)] = 0x80
	numz := 47
	if len(rem) != 0 {
		numz = 111 - len(rem)
	}
	// buf[len(rem)+1 : len(rem)+1+numz] stays zero.
	pos := len(rem) + 1 + numz
	bitLen := uint64(blocks)<<9 + uint64(len(rem))<<3
	binary.BigEndian.PutUint64(buf[pos:], uint64(blocks)>>55)
	binary.BigEndian.PutUint64(buf[pos+8:], bitLen)
	total := pos + 16
	for off := 0; off < total; off += 64 {
		jhAbsorb(&s, buf[off:off+64])
	}

	out := make([]byte, 64)
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint64(out[i*8:], s[8+i])
	}
	return out
}
