// GhostRider CUDA kernel for go-cpuminer: 15 core hashes plus the core-group kernel.
typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
typedef unsigned long long u64;

// ---- CubeHash16/32-512 (sph_cubehash512) ----

__device__ __forceinline__ u32 gr_cube_rotl(u32 x, int n) {
    return (x << n) | (x >> (32 - n));
}

__device__ void gr_cubehalf(u32 x[32], const int add[16], const int xr[16], int rot) {
    for (int i = 0; i < 16; i++) {
        x[add[i]] += x[i];
    }
    for (int i = 0; i < 16; i++) {
        x[i] = gr_cube_rotl(x[i], rot);
    }
    for (int i = 0; i < 16; i++) {
        x[i] ^= x[xr[i]];
    }
}

__device__ void gr_cubesixteen(u32 x[32]) {
    static const int evenAdd1[16] = {16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31};
    static const int evenXor1[16] = {24, 25, 26, 27, 28, 29, 30, 31, 16, 17, 18, 19, 20, 21, 22, 23};
    static const int evenAdd2[16] = {26, 27, 24, 25, 30, 31, 28, 29, 18, 19, 16, 17, 22, 23, 20, 21};
    static const int evenXor2[16] = {30, 31, 28, 29, 26, 27, 24, 25, 22, 23, 20, 21, 18, 19, 16, 17};
    static const int oddAdd1[16] = {31, 30, 29, 28, 27, 26, 25, 24, 23, 22, 21, 20, 19, 18, 17, 16};
    static const int oddXor1[16] = {23, 22, 21, 20, 19, 18, 17, 16, 31, 30, 29, 28, 27, 26, 25, 24};
    static const int oddAdd2[16] = {21, 20, 23, 22, 17, 16, 19, 18, 29, 28, 31, 30, 25, 24, 27, 26};
    static const int oddXor2[16] = {17, 16, 19, 18, 21, 20, 23, 22, 25, 24, 27, 26, 29, 28, 31, 30};
    #pragma unroll 1
    for (int i = 0; i < 8; i++) {
        gr_cubehalf(x, evenAdd1, evenXor1, 7);
        gr_cubehalf(x, evenAdd2, evenXor2, 11);
        gr_cubehalf(x, oddAdd1, oddXor1, 7);
        gr_cubehalf(x, oddAdd2, oddXor2, 11);
    }
}

__device__ void gr_cubeabsorb(u32 x[32], const u8 *block) {
    for (int i = 0; i < 8; i++) {
        u32 v = (u32)block[i * 4] | ((u32)block[i * 4 + 1] << 8) |
                ((u32)block[i * 4 + 2] << 16) | ((u32)block[i * 4 + 3] << 24);
        x[i] ^= v;
    }
}

__device__ void gr_cubehash512(const u8 *in, u32 len, u8 out[64]) {
    static const u32 iv[32] = {
        0x2AEA2A61u, 0x50F494D4u, 0x2D538B8Bu, 0x4167D83Eu, 0x3FEE2313u, 0xC701CF8Cu, 0xCC39968Eu, 0x50AC5695u,
        0x4D42C787u, 0xA647A8B3u, 0x97CF0BEFu, 0x825B4537u, 0xEEF864D2u, 0xF22090C4u, 0xD0E5CD33u, 0xA23911AEu,
        0xFCD398D9u, 0x148FE485u, 0x1B017BEFu, 0xB6444532u, 0x6A536159u, 0x2FF5781Cu, 0x91FA7934u, 0x0DBADEA9u,
        0xD65C8A2Bu, 0xA5A70E75u, 0xB1C62456u, 0xBC796576u, 0x1921C8F7u, 0xE7989AF1u, 0x7795D246u, 0xD43E3B44u,
    };
    u32 x[32];
    for (int i = 0; i < 32; i++) {
        x[i] = iv[i];
    }
    u32 off = 0;
    while (len - off >= 32u) {
        gr_cubeabsorb(x, in + off);
        gr_cubesixteen(x);
        off += 32u;
    }
    u8 buf[32];
    for (int i = 0; i < 32; i++) {
        buf[i] = 0;
    }
    u32 rem = len - off;
    for (u32 i = 0; i < rem; i++) {
        buf[i] = in[off + i];
    }
    buf[rem] = 0x80;
    gr_cubeabsorb(x, buf);
    #pragma unroll 1
    for (int i = 0; i < 11; i++) {
        gr_cubesixteen(x);
        if (i == 0) {
            x[31] ^= 1u;
        }
    }
    for (int i = 0; i < 16; i++) {
        out[i * 4] = (u8)x[i];
        out[i * 4 + 1] = (u8)(x[i] >> 8);
        out[i * 4 + 2] = (u8)(x[i] >> 16);
        out[i * 4 + 3] = (u8)(x[i] >> 24);
    }
}

// ---- JH-512 (sph_jh512) ----

__device__ __forceinline__ void gr_jh_sb(u64 *x0, u64 *x1, u64 *x2, u64 *x3, u64 c) {
    *x3 = ~*x3;
    *x0 ^= c & ~*x2;
    u64 tmp = c ^ (*x0 & *x1);
    *x0 ^= *x2 & *x3;
    *x3 ^= ~*x1 & *x2;
    *x1 ^= *x0 & *x2;
    *x2 ^= *x0 & ~*x3;
    *x0 ^= *x1 | *x3;
    *x3 ^= *x1 & *x2;
    *x1 ^= tmp & *x0;
    *x2 ^= tmp;
}

__device__ __forceinline__ void gr_jh_lb(u64 *x0, u64 *x1, u64 *x2, u64 *x3,
                                         u64 *x4, u64 *x5, u64 *x6, u64 *x7) {
    *x4 ^= *x1;
    *x5 ^= *x2;
    *x6 ^= *x3 ^ *x0;
    *x7 ^= *x0;
    *x0 ^= *x5;
    *x1 ^= *x6;
    *x2 ^= *x7 ^ *x4;
    *x3 ^= *x4;
}

__device__ __forceinline__ void gr_jh_wordswap(u64 *x, u64 mask, int shift) {
    u64 t = (*x & mask) << shift;
    *x = ((*x >> shift) & mask) | t;
}

__device__ void gr_jh_w(u64 s[16], int base, int kind) {
    switch (kind) {
    case 0:
        gr_jh_wordswap(&s[base], 0x5555555555555555ULL, 1);
        gr_jh_wordswap(&s[base + 1], 0x5555555555555555ULL, 1);
        break;
    case 1:
        gr_jh_wordswap(&s[base], 0x3333333333333333ULL, 2);
        gr_jh_wordswap(&s[base + 1], 0x3333333333333333ULL, 2);
        break;
    case 2:
        gr_jh_wordswap(&s[base], 0x0F0F0F0F0F0F0F0FULL, 4);
        gr_jh_wordswap(&s[base + 1], 0x0F0F0F0F0F0F0F0FULL, 4);
        break;
    case 3:
        gr_jh_wordswap(&s[base], 0x00FF00FF00FF00FFULL, 8);
        gr_jh_wordswap(&s[base + 1], 0x00FF00FF00FF00FFULL, 8);
        break;
    case 4:
        gr_jh_wordswap(&s[base], 0x0000FFFF0000FFFFULL, 16);
        gr_jh_wordswap(&s[base + 1], 0x0000FFFF0000FFFFULL, 16);
        break;
    case 5:
        gr_jh_wordswap(&s[base], 0x00000000FFFFFFFFULL, 32);
        gr_jh_wordswap(&s[base + 1], 0x00000000FFFFFFFFULL, 32);
        break;
    default: {
        u64 t = s[base];
        s[base] = s[base + 1];
        s[base + 1] = t;
        break;
    }
    }
}

__device__ void gr_jh_e8(u64 s[16]) {
    static const u64 C[168] = {
        0x67f815dfa2ded572ULL, 0x571523b70a15847bULL, 0xf6875a4d90d6ab81ULL, 0x402bd1c3c54f9f4eULL,
        0x9cfa455ce03a98eaULL, 0x9a99b26699d2c503ULL, 0x8a53bbf2b4960266ULL, 0x31a2db881a1456b5ULL,
        0xdb0e199a5c5aa303ULL, 0x1044c1870ab23f40ULL, 0x1d959e848019051cULL, 0xdccde75eadeb336fULL,
        0x416bbf029213ba10ULL, 0xd027bbf7156578dcULL, 0x5078aa3739812c0aULL, 0xd3910041d2bf1a3fULL,
        0x907eccf60d5a2d42ULL, 0xce97c0929c9f62ddULL, 0xac442bc70ba75c18ULL, 0x23fcc663d665dfd1ULL,
        0x1ab8e09e036c6e97ULL, 0xa8ec6c447e450521ULL, 0xfa618e5dbb03f1eeULL, 0x97818394b29796fdULL,
        0x2f3003db37858e4aULL, 0x956a9ffb2d8d672aULL, 0x6c69b8f88173fe8aULL, 0x14427fc04672c78aULL,
        0xc45ec7bd8f15f4c5ULL, 0x80bb118fa76f4475ULL, 0xbc88e4aeb775de52ULL, 0xf4a3a6981e00b882ULL,
        0x1563a3a9338ff48eULL, 0x89f9b7d524565faaULL, 0xfde05a7c20edf1b6ULL, 0x362c42065ae9ca36ULL,
        0x3d98fe4e433529ceULL, 0xa74b9a7374f93a53ULL, 0x86814e6f591ff5d0ULL, 0x9f5ad8af81ad9d0eULL,
        0x6a6234ee670605a7ULL, 0x2717b96ebe280b8bULL, 0x3f1080c626077447ULL, 0x7b487ec66f7ea0e0ULL,
        0xc0a4f84aa50a550dULL, 0x9ef18e979fe7e391ULL, 0xd48d605081727686ULL, 0x62b0e5f3415a9e7eULL,
        0x7a205440ec1f9ffcULL, 0x84c9f4ce001ae4e3ULL, 0xd895fa9df594d74fULL, 0xa554c324117e2e55ULL,
        0x286efebd2872df5bULL, 0xb2c4a50fe27ff578ULL, 0x2ed349eeef7c8905ULL, 0x7f5928eb85937e44ULL,
        0x4a3124b337695f70ULL, 0x65e4d61df128865eULL, 0xe720b95104771bc7ULL, 0x8a87d423e843fe74ULL,
        0xf2947692a3e8297dULL, 0xc1d9309b097acbddULL, 0xe01bdc5bfb301b1dULL, 0xbf829cf24f4924daULL,
        0xffbf70b431bae7a4ULL, 0x48bcf8de0544320dULL, 0x39d3bb5332fcae3bULL, 0xa08b29e0c1c39f45ULL,
        0x0f09aef7fd05c9e5ULL, 0x34f1904212347094ULL, 0x95ed44e301b771a2ULL, 0x4a982f4f368e3be9ULL,
        0x15f66ca0631d4088ULL, 0xffaf52874b44c147ULL, 0x30c60ae2f14abb7eULL, 0xe68c6eccc5b67046ULL,
        0x00ca4fbd56a4d5a4ULL, 0xae183ec84b849ddaULL, 0xadd1643045ce5773ULL, 0x67255c1468cea6e8ULL,
        0x16e10ecbf28cdaa3ULL, 0x9a99949a5806e933ULL, 0x7b846fc220b2601fULL, 0x1885d1a07facced1ULL,
        0xd319dd8da15b5932ULL, 0x46b4a5aac01c9a50ULL, 0xba6b04e467633d9fULL, 0x7eee560bab19caf6ULL,
        0x742128a9ea79b11fULL, 0xee51363b35f7bde9ULL, 0x76d350755aac571dULL, 0x01707da3fec2463aULL,
        0x42d8a498afc135f7ULL, 0x79676b9e20eced78ULL, 0xa8db3aea15638341ULL, 0x832c83324d3bc3faULL,
        0xf347271c1f3b40a7ULL, 0x9a762db734f04059ULL, 0xfd4f21d26c4e3ee7ULL, 0xef5957dc398dfdb8ULL,
        0xdaeb492b490c9b8dULL, 0x0d70f36849d7a25bULL, 0x84558d7ad0ae3b7dULL, 0x658ef8e4f0e9a5f5ULL,
        0x533b1036f4a2b8a0ULL, 0x5aec3e759e07a80cULL, 0x4f88e85692946891ULL, 0x4cbcbaf8555cb05bULL,
        0x7b9487f3993bbbe3ULL, 0x5d1c6b72d6f4da75ULL, 0x6db334dc28acae64ULL, 0x71db28b850a5346cULL,
        0x2a518d10f2e261f8ULL, 0xfc75dd593364dbe3ULL, 0xa23fce43f1bcac1cULL, 0xb043e8023cd1bb67ULL,
        0x75a12988ca5b0a33ULL, 0x5c5316b44d19347fULL, 0x1e4d790ec3943b92ULL, 0x3fafeeb6d7757479ULL,
        0x21391abef7d4a8eaULL, 0x5127234c097ef45cULL, 0xd23c32ba5324a326ULL, 0xadd5a66d4a17a344ULL,
        0x08c9f2afa63e1db5ULL, 0x563c6b91983d5983ULL, 0x4d608672a17cf84cULL, 0xf6c76e08cc3ee246ULL,
        0x5e76bcb1b333982fULL, 0x2ae6c4efa566d62bULL, 0x36d4c1bee8b6f406ULL, 0x6321efbc1582ee74ULL,
        0x69c953f40d4ec1fdULL, 0x26585806c45a7da7ULL, 0x16fae0061614c17eULL, 0x3f9d63283daf907eULL,
        0x0cd29b00e3f2c9d2ULL, 0x300cd4b730ceaa5fULL, 0x9832e0f216512a74ULL, 0x9af8cee3d830eb0dULL,
        0x9279f1b57b9ec54bULL, 0xd36886046ee651ffULL, 0x316796e6574d239bULL, 0x05750a17f3a6e6ccULL,
        0xce6c3213d98176b1ULL, 0x62a205f88452173cULL, 0x47154778b3cb2bf4ULL, 0x486a9323825446ffULL,
        0x65655e4e0758df38ULL, 0x8e5086fc897cfcf2ULL, 0x86ca0bd0442e7031ULL, 0x4e477830a20940f0ULL,
        0x8338f7d139eea065ULL, 0xbd3a2ce437e95ef7ULL, 0x6ff8130126b29721ULL, 0xe7de9fefd1ed44a3ULL,
        0xd992257615dfa08bULL, 0xbe42dc12f6f7853cULL, 0x7eb027ab7ceca7d8ULL, 0xdea83eaada7d8d53ULL,
        0xd86902bd93ce25aaULL, 0xf908731afd43f65aULL, 0xa5194a17daef5fc0ULL, 0x6a21fd4c33664d97ULL,
        0x701541db3198b435ULL, 0x9b54cdedbb0f1eeaULL, 0x72409751a163d09aULL, 0xe26f4791bf9d75f6ULL,
    };
    #pragma unroll 1
    for (int r = 0; r < 42; r++) {
        const u64 *c = C + r * 4;
        gr_jh_sb(&s[0], &s[4], &s[8], &s[12], c[0]);
        gr_jh_sb(&s[1], &s[5], &s[9], &s[13], c[1]);
        gr_jh_sb(&s[2], &s[6], &s[10], &s[14], c[2]);
        gr_jh_sb(&s[3], &s[7], &s[11], &s[15], c[3]);
        gr_jh_lb(&s[0], &s[4], &s[8], &s[12], &s[2], &s[6], &s[10], &s[14]);
        gr_jh_lb(&s[1], &s[5], &s[9], &s[13], &s[3], &s[7], &s[11], &s[15]);
        int kind = r % 7;
        gr_jh_w(s, 2, kind);
        gr_jh_w(s, 6, kind);
        gr_jh_w(s, 10, kind);
        gr_jh_w(s, 14, kind);
    }
}

__device__ void gr_jh_absorb(u64 s[16], const u8 *block) {
    u64 m[8];
    for (int i = 0; i < 8; i++) {
        u64 v = 0;
        for (int k = 0; k < 8; k++) {
            v |= ((u64)block[i * 8 + k]) << (8 * k);
        }
        m[i] = v;
    }
    for (int i = 0; i < 8; i++) {
        s[i] ^= m[i];
    }
    gr_jh_e8(s);
    for (int i = 0; i < 8; i++) {
        s[8 + i] ^= m[i];
    }
}

__device__ void gr_jh512(const u8 *in, u32 len, u8 out[64]) {
    static const u64 iv[16] = {
        0x17aa003e964bd16fULL, 0x43d5157a052e6a63ULL, 0x0bef970c8d5e228aULL, 0x61c3b3f2591234e9ULL,
        0x1e806f53c1a01d89ULL, 0x806d2bea6b05a92aULL, 0xa6ba7520dbcc8e58ULL, 0xf73bf8ba763a0fa9ULL,
        0x694ae34105e66901ULL, 0x5ae66f2e8e8ab546ULL, 0x243c84c1d0a74710ULL, 0x99c15a2db1716e3bULL,
        0x56f8b19decf657cfULL, 0x56b116577c8806a7ULL, 0xfb1785e6dffcc2e3ULL, 0x4bdd8ccc78465a54ULL,
    };
    u64 s[16];
    for (int i = 0; i < 16; i++) {
        s[i] = iv[i];
    }
    u32 blocks = len / 64u;
    for (u32 i = 0; i < blocks; i++) {
        gr_jh_absorb(s, in + i * 64u);
    }
    u32 rem = len - blocks * 64u;
    u8 buf[128];
    for (int i = 0; i < 128; i++) {
        buf[i] = 0;
    }
    for (u32 i = 0; i < rem; i++) {
        buf[i] = in[blocks * 64u + i];
    }
    buf[rem] = 0x80;
    u32 numz = 47;
    if (rem != 0) {
        numz = 111 - rem;
    }
    u32 pos = rem + 1 + numz;
    u64 bitLen = ((u64)blocks << 9) + ((u64)rem << 3);
    u64 high = (u64)blocks >> 55;
    for (int k = 0; k < 8; k++) {
        buf[pos + k] = (u8)(high >> (56 - 8 * k));
        buf[pos + 8 + k] = (u8)(bitLen >> (56 - 8 * k));
    }
    u32 total = pos + 16u;
    for (u32 off = 0; off < total; off += 64u) {
        gr_jh_absorb(s, buf + off);
    }
    for (int i = 0; i < 8; i++) {
        for (int k = 0; k < 8; k++) {
            out[i * 8 + k] = (u8)(s[8 + i] >> (8 * k));
        }
    }
}

// ---- Keccak-512 (legacy padding 0x01) ----

__device__ __forceinline__ u64 gr_kec_rol(u64 x, int s) {
    return (x << s) | (x >> (64 - s));
}

__device__ void gr_keccakf(u64 st[25]) {
    static const u64 RC[24] = {
        0x0000000000000001ULL, 0x0000000000008082ULL, 0x800000000000808aULL, 0x8000000080008000ULL,
        0x000000000000808bULL, 0x0000000080000001ULL, 0x8000000080008081ULL, 0x8000000000008009ULL,
        0x000000000000008aULL, 0x0000000000000088ULL, 0x0000000080008009ULL, 0x000000008000000aULL,
        0x000000008000808bULL, 0x800000000000008bULL, 0x8000000000008089ULL, 0x8000000000008003ULL,
        0x8000000000008002ULL, 0x8000000000000080ULL, 0x000000000000800aULL, 0x800000008000000aULL,
        0x8000000080008081ULL, 0x8000000000008080ULL, 0x0000000080000001ULL, 0x8000000080008008ULL,
    };
    static const int rotc[24] = {1, 3, 6, 10, 15, 21, 28, 36, 45, 55, 2, 14, 27, 41, 56, 8, 25, 43, 62, 18, 39, 61, 20, 44};
    static const int piln[24] = {10, 7, 11, 17, 18, 3, 5, 16, 8, 21, 24, 4, 15, 23, 19, 13, 12, 2, 20, 14, 22, 9, 6, 1};
    u64 bc[5];
    #pragma unroll 1
    for (int r = 0; r < 24; r++) {
        for (int i = 0; i < 5; i++) {
            bc[i] = st[i] ^ st[i + 5] ^ st[i + 10] ^ st[i + 15] ^ st[i + 20];
        }
        for (int i = 0; i < 5; i++) {
            u64 t = bc[(i + 4) % 5] ^ gr_kec_rol(bc[(i + 1) % 5], 1);
            for (int j = 0; j < 25; j += 5) {
                st[j + i] ^= t;
            }
        }
        u64 t = st[1];
        for (int i = 0; i < 24; i++) {
            int j = piln[i];
            u64 tmp = st[j];
            st[j] = gr_kec_rol(t, rotc[i]);
            t = tmp;
        }
        for (int j = 0; j < 25; j += 5) {
            for (int i = 0; i < 5; i++) {
                bc[i] = st[j + i];
            }
            for (int i = 0; i < 5; i++) {
                st[j + i] ^= (~bc[(i + 1) % 5]) & bc[(i + 2) % 5];
            }
        }
        st[0] ^= RC[r];
    }
}

__device__ void gr_keccak512(const u8 *in, u32 len, u8 out[64]) {
    u64 st[25];
    for (int i = 0; i < 25; i++) {
        st[i] = 0;
    }
    u32 off = 0;
    while (len - off >= 72u) {
        for (int i = 0; i < 9; i++) {
            u64 v = 0;
            for (int k = 0; k < 8; k++) {
                v |= ((u64)in[off + i * 8 + k]) << (8 * k);
            }
            st[i] ^= v;
        }
        gr_keccakf(st);
        off += 72u;
    }
    u8 buf[72];
    for (int i = 0; i < 72; i++) {
        buf[i] = 0;
    }
    u32 rem = len - off;
    for (u32 i = 0; i < rem; i++) {
        buf[i] = in[off + i];
    }
    buf[rem] ^= 0x01;
    buf[71] ^= 0x80;
    for (int i = 0; i < 9; i++) {
        u64 v = 0;
        for (int k = 0; k < 8; k++) {
            v |= ((u64)buf[i * 8 + k]) << (8 * k);
        }
        st[i] ^= v;
    }
    gr_keccakf(st);
    for (int i = 0; i < 8; i++) {
        for (int k = 0; k < 8; k++) {
            out[i * 8 + k] = (u8)(st[i] >> (8 * k));
        }
    }
}
/* gr_a.cuh - portable device implementations of BLAKE-512, BMW-512 and Groestl-512.
 * One-shot hashing of arbitrary len bytes, 64-byte digest, matching
 * github.com/deatil/go-hash (blake512, bmw.Sum512, groestl.Sum512).
 * Portable C/C++: no CUDA intrinsics, no stdlib, no dynamic allocation.
 */
#ifndef GR_A_PORTABLE_CUH
#define GR_A_PORTABLE_CUH

typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
typedef unsigned long long u64;

/* =========================== BLAKE-512 =========================== */

static __device__ u64 gr_blake_rotr(u64 x, unsigned n) {
    return (x >> n) | (x << (64 - n));
}

static __device__ u64 gr_blake_load64be(const u8 *p) {
    return ((u64)p[0] << 56) | ((u64)p[1] << 48) | ((u64)p[2] << 40) | ((u64)p[3] << 32) |
           ((u64)p[4] << 24) | ((u64)p[5] << 16) | ((u64)p[6] << 8) | (u64)p[7];
}

static __device__ void gr_blake_store64be(u8 *p, u64 v) {
    p[0] = (u8)(v >> 56); p[1] = (u8)(v >> 48); p[2] = (u8)(v >> 40); p[3] = (u8)(v >> 32);
    p[4] = (u8)(v >> 24); p[5] = (u8)(v >> 16); p[6] = (u8)(v >> 8);  p[7] = (u8)v;
}

static __device__ void gr_blake_compress(u64 h[8], u64 *pt0, u64 *pt1, const u8 *data) {
    static const u64 cb[16] = {
        0x243F6A8885A308D3ULL, 0x13198A2E03707344ULL,
        0xA4093822299F31D0ULL, 0x082EFA98EC4E6C89ULL,
        0x452821E638D01377ULL, 0xBE5466CF34E90C6CULL,
        0xC0AC29B7C97C50DDULL, 0x3F84D5B5B5470917ULL,
        0x9216D5D98979FB1BULL, 0xD1310BA698DFB5ACULL,
        0x2FFD72DBD01ADFB7ULL, 0xB8E1AFED6A267E96ULL,
        0xBA7C9045F12C7F99ULL, 0x24A19947B3916CF7ULL,
        0x0801F2E2858EFC16ULL, 0x636920D871574E69ULL
    };
    static const u8 sigma[256] = {
         0,  1,  2,  3,  4,  5,  6,  7,  8,  9, 10, 11, 12, 13, 14, 15,
        14, 10,  4,  8,  9, 15, 13,  6,  1, 12,  0,  2, 11,  7,  5,  3,
        11,  8, 12,  0,  5,  2, 15, 13, 10, 14,  3,  6,  7,  1,  9,  4,
         7,  9,  3,  1, 13, 12, 11, 14,  2,  6,  5, 10,  4,  0, 15,  8,
         9,  0,  5,  7,  2,  4, 10, 15, 14,  1, 11, 12,  6,  8,  3, 13,
         2, 12,  6, 10,  0, 11,  8,  3,  4, 13,  7,  5, 15, 14,  1,  9,
        12,  5,  1, 15, 14, 13,  4, 10,  0,  7,  6,  3,  9,  2,  8, 11,
        13, 11,  7, 14, 12,  1,  3,  9,  5,  0, 15,  4,  8,  6,  2, 10,
         6, 15, 14,  9, 11,  3,  0,  8, 12,  2, 13,  7,  1,  4, 10,  5,
        10,  2,  8,  4,  7,  6,  1,  5, 15, 11,  9, 14,  3, 12, 13,  0,
         0,  1,  2,  3,  4,  5,  6,  7,  8,  9, 10, 11, 12, 13, 14, 15,
        14, 10,  4,  8,  9, 15, 13,  6,  1, 12,  0,  2, 11,  7,  5,  3,
        11,  8, 12,  0,  5,  2, 15, 13, 10, 14,  3,  6,  7,  1,  9,  4,
         7,  9,  3,  1, 13, 12, 11, 14,  2,  6,  5, 10,  4,  0, 15,  8,
         9,  0,  5,  7,  2,  4, 10, 15, 14,  1, 11, 12,  6,  8,  3, 13,
         2, 12,  6, 10,  0, 11,  8,  3,  4, 13,  7,  5, 15, 14,  1,  9
    };

    u64 t0 = *pt0 + 1024ULL;
    u64 t1 = *pt1;
    if ((t0 & 0xFFFFFFFFFFFFFC00ULL) == 0ULL) t1++;
    *pt0 = t0;
    *pt1 = t1;

    u64 m[16];
    for (int i = 0; i < 16; i++) m[i] = gr_blake_load64be(data + 8 * i);

    u64 v0 = h[0], v1 = h[1], v2 = h[2], v3 = h[3];
    u64 v4 = h[4], v5 = h[5], v6 = h[6], v7 = h[7];
    /* salt s[0..3] is zero for the unsalted BLAKE-512 */
    u64 v8  = cb[0];
    u64 v9  = cb[1];
    u64 vA  = cb[2];
    u64 vB  = cb[3];
    u64 vC  = t0 ^ cb[4];
    u64 vD  = t0 ^ cb[5];
    u64 vE  = t1 ^ cb[6];
    u64 vF  = t1 ^ cb[7];

    for (int r = 0; r < 16; r++) {
        const u8 *sg = sigma + (r << 4);
        u8 o0, o1;

        o0 = sg[0]; o1 = sg[1];
        v0 += v4 + (m[o0] ^ cb[o1]); vC = gr_blake_rotr(vC ^ v0, 32); v8 += vC; v4 = gr_blake_rotr(v4 ^ v8, 25);
        v0 += v4 + (m[o1] ^ cb[o0]); vC = gr_blake_rotr(vC ^ v0, 16); v8 += vC; v4 = gr_blake_rotr(v4 ^ v8, 11);

        o0 = sg[2]; o1 = sg[3];
        v1 += v5 + (m[o0] ^ cb[o1]); vD = gr_blake_rotr(vD ^ v1, 32); v9 += vD; v5 = gr_blake_rotr(v5 ^ v9, 25);
        v1 += v5 + (m[o1] ^ cb[o0]); vD = gr_blake_rotr(vD ^ v1, 16); v9 += vD; v5 = gr_blake_rotr(v5 ^ v9, 11);

        o0 = sg[4]; o1 = sg[5];
        v2 += v6 + (m[o0] ^ cb[o1]); vE = gr_blake_rotr(vE ^ v2, 32); vA += vE; v6 = gr_blake_rotr(v6 ^ vA, 25);
        v2 += v6 + (m[o1] ^ cb[o0]); vE = gr_blake_rotr(vE ^ v2, 16); vA += vE; v6 = gr_blake_rotr(v6 ^ vA, 11);

        o0 = sg[6]; o1 = sg[7];
        v3 += v7 + (m[o0] ^ cb[o1]); vF = gr_blake_rotr(vF ^ v3, 32); vB += vF; v7 = gr_blake_rotr(v7 ^ vB, 25);
        v3 += v7 + (m[o1] ^ cb[o0]); vF = gr_blake_rotr(vF ^ v3, 16); vB += vF; v7 = gr_blake_rotr(v7 ^ vB, 11);

        o0 = sg[8]; o1 = sg[9];
        v0 += v5 + (m[o0] ^ cb[o1]); vF = gr_blake_rotr(vF ^ v0, 32); vA += vF; v5 = gr_blake_rotr(v5 ^ vA, 25);
        v0 += v5 + (m[o1] ^ cb[o0]); vF = gr_blake_rotr(vF ^ v0, 16); vA += vF; v5 = gr_blake_rotr(v5 ^ vA, 11);

        o0 = sg[10]; o1 = sg[11];
        v1 += v6 + (m[o0] ^ cb[o1]); vC = gr_blake_rotr(vC ^ v1, 32); vB += vC; v6 = gr_blake_rotr(v6 ^ vB, 25);
        v1 += v6 + (m[o1] ^ cb[o0]); vC = gr_blake_rotr(vC ^ v1, 16); vB += vC; v6 = gr_blake_rotr(v6 ^ vB, 11);

        o0 = sg[12]; o1 = sg[13];
        v2 += v7 + (m[o0] ^ cb[o1]); vD = gr_blake_rotr(vD ^ v2, 32); v8 += vD; v7 = gr_blake_rotr(v7 ^ v8, 25);
        v2 += v7 + (m[o1] ^ cb[o0]); vD = gr_blake_rotr(vD ^ v2, 16); v8 += vD; v7 = gr_blake_rotr(v7 ^ v8, 11);

        o0 = sg[14]; o1 = sg[15];
        v3 += v4 + (m[o0] ^ cb[o1]); vE = gr_blake_rotr(vE ^ v3, 32); v9 += vE; v4 = gr_blake_rotr(v4 ^ v9, 25);
        v3 += v4 + (m[o1] ^ cb[o0]); vE = gr_blake_rotr(vE ^ v3, 16); v9 += vE; v4 = gr_blake_rotr(v4 ^ v9, 11);
    }

    h[0] ^= v0 ^ v8;
    h[1] ^= v1 ^ v9;
    h[2] ^= v2 ^ vA;
    h[3] ^= v3 ^ vB;
    h[4] ^= v4 ^ vC;
    h[5] ^= v5 ^ vD;
    h[6] ^= v6 ^ vE;
    h[7] ^= v7 ^ vF;
}

__device__ void gr_blake512(const u8 *in, u32 len, u8 out[64]) {
    u64 h[8] = {
        0x6A09E667F3BCC908ULL, 0xBB67AE8584CAA73BULL,
        0x3C6EF372FE94F82BULL, 0xA54FF53A5F1D36F1ULL,
        0x510E527FADE682D1ULL, 0x9B05688C2B3E6C1FULL,
        0x1F83D9ABFB41BD6BULL, 0x5BE0CD19137E2179ULL
    };
    u64 t0 = 0ULL, t1 = 0ULL;
    u32 off = 0;

    while (len - off >= 128) {
        gr_blake_compress(h, &t0, &t1, in + off);
        off += 128;
    }

    u32 ptr = len - off;
    u8 buf[128];
    for (u32 i = 0; i < ptr; i++) buf[i] = in[off + i];

    u64 bitLen = (u64)ptr << 3;
    u64 th = t1;
    u64 tl = t0 + bitLen;

    buf[ptr] = 0x80;
    if (ptr == 0) {
        t0 = 0xFFFFFFFFFFFFFC00ULL;
        t1 = 0xFFFFFFFFFFFFFFFFULL;
    } else if (t0 == 0ULL) {
        t0 = 0xFFFFFFFFFFFFFC00ULL + bitLen;
        t1--;
    } else {
        t0 -= 1024ULL - bitLen;
    }

    if (ptr < 112) {
        for (u32 i = ptr + 1; i < 112; i++) buf[i] = 0;
        buf[111] |= 0x01;
        gr_blake_store64be(buf + 112, th);
        gr_blake_store64be(buf + 120, tl);
        gr_blake_compress(h, &t0, &t1, buf);
    } else {
        for (u32 i = ptr + 1; i < 128; i++) buf[i] = 0;
        gr_blake_compress(h, &t0, &t1, buf);

        t0 = 0xFFFFFFFFFFFFFC00ULL;
        t1 = 0xFFFFFFFFFFFFFFFFULL;
        for (u32 i = 0; i < 112; i++) buf[i] = 0;
        buf[111] = 0x01;
        gr_blake_store64be(buf + 112, th);
        gr_blake_store64be(buf + 120, tl);
        gr_blake_compress(h, &t0, &t1, buf);
    }

    for (int i = 0; i < 8; i++) gr_blake_store64be(out + 8 * i, h[i]);
}

/* ============================ BMW-512 ============================ */

static __device__ u64 gr_bmw_rotl(u64 x, unsigned n) {
    return (x << n) | (x >> (64 - n));
}

static __device__ u64 gr_bmw_e1(u64 x) { return (x >> 1) ^ (x << 3) ^ gr_bmw_rotl(x, 4) ^ gr_bmw_rotl(x, 37); }
static __device__ u64 gr_bmw_e2(u64 x) { return (x >> 1) ^ (x << 2) ^ gr_bmw_rotl(x, 13) ^ gr_bmw_rotl(x, 43); }
static __device__ u64 gr_bmw_e3(u64 x) { return (x >> 2) ^ (x << 1) ^ gr_bmw_rotl(x, 19) ^ gr_bmw_rotl(x, 53); }
static __device__ u64 gr_bmw_e4(u64 x) { return (x >> 2) ^ (x << 2) ^ gr_bmw_rotl(x, 28) ^ gr_bmw_rotl(x, 59); }

static __device__ u64 gr_bmw_msg(const u64 m[16], const u64 h[16], u32 u) {
    u32 a = (u - 16 + 0) & 15;
    u32 b = (u - 16 + 3) & 15;
    u32 c = (u - 16 + 10) & 15;
    u64 k = (u64)u * 0x0555555555555555ULL; /* K512[u-16] = (16 + (u-16)) * 0x0555... */
    return (gr_bmw_rotl(m[a], a + 1) + gr_bmw_rotl(m[b], b + 1) - gr_bmw_rotl(m[c], c + 1) + k) ^ h[(u - 16 + 7) & 15];
}

static __device__ void gr_bmw_compress(u64 h[16], const u64 m[16]) {
    u64 q[32], w[16];

    w[0]  = (m[5] ^ h[5]) - (m[7] ^ h[7]) + (m[10] ^ h[10]) + (m[13] ^ h[13]) + (m[14] ^ h[14]);
    w[1]  = (m[6] ^ h[6]) - (m[8] ^ h[8]) + (m[11] ^ h[11]) + (m[14] ^ h[14]) - (m[15] ^ h[15]);
    w[2]  = (m[0] ^ h[0]) + (m[7] ^ h[7]) + (m[9] ^ h[9]) - (m[12] ^ h[12]) + (m[15] ^ h[15]);
    w[3]  = (m[0] ^ h[0]) - (m[1] ^ h[1]) + (m[8] ^ h[8]) - (m[10] ^ h[10]) + (m[13] ^ h[13]);
    w[4]  = (m[1] ^ h[1]) + (m[2] ^ h[2]) + (m[9] ^ h[9]) - (m[11] ^ h[11]) - (m[14] ^ h[14]);
    w[5]  = (m[3] ^ h[3]) - (m[2] ^ h[2]) + (m[10] ^ h[10]) - (m[12] ^ h[12]) + (m[15] ^ h[15]);
    w[6]  = (m[4] ^ h[4]) - (m[0] ^ h[0]) - (m[3] ^ h[3]) - (m[11] ^ h[11]) + (m[13] ^ h[13]);
    w[7]  = (m[1] ^ h[1]) - (m[4] ^ h[4]) - (m[5] ^ h[5]) - (m[12] ^ h[12]) - (m[14] ^ h[14]);
    w[8]  = (m[2] ^ h[2]) - (m[5] ^ h[5]) - (m[6] ^ h[6]) + (m[13] ^ h[13]) - (m[15] ^ h[15]);
    w[9]  = (m[0] ^ h[0]) - (m[3] ^ h[3]) + (m[6] ^ h[6]) - (m[7] ^ h[7]) + (m[14] ^ h[14]);
    w[10] = (m[8] ^ h[8]) - (m[1] ^ h[1]) - (m[4] ^ h[4]) - (m[7] ^ h[7]) + (m[15] ^ h[15]);
    w[11] = (m[8] ^ h[8]) - (m[0] ^ h[0]) - (m[2] ^ h[2]) - (m[5] ^ h[5]) + (m[9] ^ h[9]);
    w[12] = (m[1] ^ h[1]) + (m[3] ^ h[3]) - (m[6] ^ h[6]) - (m[9] ^ h[9]) + (m[10] ^ h[10]);
    w[13] = (m[2] ^ h[2]) + (m[4] ^ h[4]) + (m[7] ^ h[7]) + (m[10] ^ h[10]) + (m[11] ^ h[11]);
    w[14] = (m[3] ^ h[3]) - (m[5] ^ h[5]) + (m[8] ^ h[8]) - (m[11] ^ h[11]) - (m[12] ^ h[12]);
    w[15] = (m[12] ^ h[12]) - (m[4] ^ h[4]) - (m[6] ^ h[6]) - (m[9] ^ h[9]) + (m[13] ^ h[13]);

    for (u32 u = 0; u < 15; u += 5) {
        q[u + 0] = gr_bmw_e1(w[u + 0]) + h[u + 1];
        q[u + 1] = gr_bmw_e2(w[u + 1]) + h[u + 2];
        q[u + 2] = gr_bmw_e3(w[u + 2]) + h[u + 3];
        q[u + 3] = gr_bmw_e4(w[u + 3]) + h[u + 4];
        q[u + 4] = ((w[u + 4] >> 1) ^ w[u + 4]) + h[u + 5];
    }
    q[15] = gr_bmw_e1(w[15]) + h[0];

    for (u32 u = 16; u < 18; u++) {
        q[u] = gr_bmw_e2(q[u - 16]) + gr_bmw_e3(q[u - 15]) + gr_bmw_e4(q[u - 14]) + gr_bmw_e1(q[u - 13]) +
               gr_bmw_e2(q[u - 12]) + gr_bmw_e3(q[u - 11]) + gr_bmw_e4(q[u - 10]) + gr_bmw_e1(q[u - 9]) +
               gr_bmw_e2(q[u - 8])  + gr_bmw_e3(q[u - 7])  + gr_bmw_e4(q[u - 6])  + gr_bmw_e1(q[u - 5]) +
               gr_bmw_e2(q[u - 4])  + gr_bmw_e3(q[u - 3])  + gr_bmw_e4(q[u - 2])  + gr_bmw_e1(q[u - 1]) +
               gr_bmw_msg(m, h, u);
    }

    for (u32 u = 18; u < 32; u++) {
        q[u] = q[u - 16] + gr_bmw_rotl(q[u - 15], 5) +
               q[u - 14] + gr_bmw_rotl(q[u - 13], 11) +
               q[u - 12] + gr_bmw_rotl(q[u - 11], 27) +
               q[u - 10] + gr_bmw_rotl(q[u - 9], 32) +
               q[u - 8]  + gr_bmw_rotl(q[u - 7], 37) +
               q[u - 6]  + gr_bmw_rotl(q[u - 5], 43) +
               q[u - 4]  + gr_bmw_rotl(q[u - 3], 53) +
               ((q[u - 2] >> 1) ^ q[u - 2]) +
               ((q[u - 1] >> 2) ^ q[u - 1]) +
               gr_bmw_msg(m, h, u);
    }

    u64 xl = q[16] ^ q[17] ^ q[18] ^ q[19] ^ q[20] ^ q[21] ^ q[22] ^ q[23];
    u64 xh = xl ^ q[24] ^ q[25] ^ q[26] ^ q[27] ^ q[28] ^ q[29] ^ q[30] ^ q[31];

    h[0]  = ((xh << 5)  ^ (q[16] >> 5) ^ m[0])  + (xl ^ q[24] ^ q[0]);
    h[1]  = ((xh >> 7)  ^ (q[17] << 8) ^ m[1])  + (xl ^ q[25] ^ q[1]);
    h[2]  = ((xh >> 5)  ^ (q[18] << 5) ^ m[2])  + (xl ^ q[26] ^ q[2]);
    h[3]  = ((xh >> 1)  ^ (q[19] << 5) ^ m[3])  + (xl ^ q[27] ^ q[3]);
    h[4]  = ((xh >> 3)  ^ (q[20] << 0) ^ m[4])  + (xl ^ q[28] ^ q[4]);
    h[5]  = ((xh << 6)  ^ (q[21] >> 6) ^ m[5])  + (xl ^ q[29] ^ q[5]);
    h[6]  = ((xh >> 4)  ^ (q[22] << 6) ^ m[6])  + (xl ^ q[30] ^ q[6]);
    h[7]  = ((xh >> 11) ^ (q[23] << 2) ^ m[7])  + (xl ^ q[31] ^ q[7]);
    h[8]  = gr_bmw_rotl(h[4], 9)  + (xh ^ q[24] ^ m[8])  + ((xl << 8) ^ q[23] ^ q[8]);
    h[9]  = gr_bmw_rotl(h[5], 10) + (xh ^ q[25] ^ m[9])  + ((xl >> 6) ^ q[16] ^ q[9]);
    h[10] = gr_bmw_rotl(h[6], 11) + (xh ^ q[26] ^ m[10]) + ((xl << 6) ^ q[17] ^ q[10]);
    h[11] = gr_bmw_rotl(h[7], 12) + (xh ^ q[27] ^ m[11]) + ((xl << 4) ^ q[18] ^ q[11]);
    h[12] = gr_bmw_rotl(h[0], 13) + (xh ^ q[28] ^ m[12]) + ((xl >> 3) ^ q[19] ^ q[12]);
    h[13] = gr_bmw_rotl(h[1], 14) + (xh ^ q[29] ^ m[13]) + ((xl >> 4) ^ q[20] ^ q[13]);
    h[14] = gr_bmw_rotl(h[2], 15) + (xh ^ q[30] ^ m[14]) + ((xl >> 7) ^ q[21] ^ q[14]);
    h[15] = gr_bmw_rotl(h[3], 16) + (xh ^ q[31] ^ m[15]) + ((xl >> 2) ^ q[22] ^ q[15]);
}

__device__ void gr_bmw512(const u8 *in, u32 len, u8 out[64]) {
    u64 h[16];
    for (u32 i = 0; i < 16; i++)
        h[i] = 0x8081828384858687ULL + (u64)i * 0x0808080808080808ULL;

    u64 lenbits = 0;
    u32 off = 0;
    u64 m[16];

    while (len - off >= 128) {
        for (int i = 0; i < 16; i++) {
            const u8 *p = in + off + 8 * i;
            m[i] = (u64)p[0] | ((u64)p[1] << 8) | ((u64)p[2] << 16) | ((u64)p[3] << 24) |
                   ((u64)p[4] << 32) | ((u64)p[5] << 40) | ((u64)p[6] << 48) | ((u64)p[7] << 56);
        }
        gr_bmw_compress(h, m);
        lenbits += 1024ULL;
        off += 128;
    }

    u32 ptr = len - off;
    lenbits += (u64)ptr * 8ULL;
    u8 buf[128];
    for (u32 i = 0; i < ptr; i++) buf[i] = in[off + i];

    buf[ptr] = 0x80;
    u32 nx = ptr + 1;
    if (nx > 120) {
        for (u32 i = nx; i < 128; i++) buf[i] = 0;
        for (int i = 0; i < 16; i++) {
            const u8 *p = buf + 8 * i;
            m[i] = (u64)p[0] | ((u64)p[1] << 8) | ((u64)p[2] << 16) | ((u64)p[3] << 24) |
                   ((u64)p[4] << 32) | ((u64)p[5] << 40) | ((u64)p[6] << 48) | ((u64)p[7] << 56);
        }
        gr_bmw_compress(h, m);
        nx = 0;
    }
    for (u32 i = nx; i < 120; i++) buf[i] = 0;
    for (int i = 0; i < 8; i++) buf[120 + i] = (u8)(lenbits >> (8 * i));
    for (int i = 0; i < 16; i++) {
        const u8 *p = buf + 8 * i;
        m[i] = (u64)p[0] | ((u64)p[1] << 8) | ((u64)p[2] << 16) | ((u64)p[3] << 24) |
               ((u64)p[4] << 32) | ((u64)p[5] << 40) | ((u64)p[6] << 48) | ((u64)p[7] << 56);
    }
    gr_bmw_compress(h, m);

    /* final compression: h = final512, message = previous chaining value */
    u64 prev[16];
    for (int i = 0; i < 16; i++) prev[i] = h[i];
    for (int i = 0; i < 16; i++) h[i] = 0xAAAAAAAAAAAAAAA0ULL + (u64)i;
    gr_bmw_compress(h, prev);

    for (int i = 0; i < 8; i++) {
        u64 v = h[8 + i];
        out[8 * i + 0] = (u8)v;
        out[8 * i + 1] = (u8)(v >> 8);
        out[8 * i + 2] = (u8)(v >> 16);
        out[8 * i + 3] = (u8)(v >> 24);
        out[8 * i + 4] = (u8)(v >> 32);
        out[8 * i + 5] = (u8)(v >> 40);
        out[8 * i + 6] = (u8)(v >> 48);
        out[8 * i + 7] = (u8)(v >> 56);
    }
}

/* ========================== Groestl-512 ========================== */

static __device__ u64 gr_groestl_rotl(u64 x, unsigned n) {
    return (x << n) | (x >> (64 - n));
}

static __device__ u64 gr_groestl_t0(u8 s) {
    /* T0[s] = bytes (MSB..LSB): 2s, 3s, 4s, 5s, 3s, 5s, 7s, 2s in GF(2^8) */
    u8 s2 = (u8)((s << 1) ^ ((s & 0x80) ? 0x1b : 0));
    u8 s3 = (u8)(s2 ^ s);
    u8 s4 = (u8)((s2 << 1) ^ ((s2 & 0x80) ? 0x1b : 0));
    u8 s5 = (u8)(s4 ^ s);
    u8 s6 = (u8)((s3 << 1) ^ ((s3 & 0x80) ? 0x1b : 0));
    u8 s7 = (u8)(s6 ^ s);
    return ((u64)s2 << 56) | ((u64)s3 << 48) | ((u64)s4 << 40) | ((u64)s5 << 32) |
           ((u64)s3 << 24) | ((u64)s5 << 16) | ((u64)s7 << 8) | (u64)s2;
}

static __device__ u64 gr_groestl_tb(const u8 *sb, u64 x, unsigned bytepos, unsigned rot) {
    u64 t = gr_groestl_t0(sb[(x >> (8 * bytepos)) & 0xff]);
    return rot ? gr_groestl_rotl(t, rot) : t;
}

/* 1024-bit permutation P, rc = round constant (round index) */
static __device__ void gr_groestl_p512(const u8 *sb, u64 x[16], u64 y[16], u64 rc) {
    u64 xv[16];
    for (u32 k = 0; k < 16; k++) xv[k] = x[k] ^ ((u64)k << 4) ^ rc;
    for (u32 c = 0; c < 16; c++) {
        u64 r = 0;
        r ^= gr_groestl_tb(sb, xv[(c + 0) & 15], 0, 0);
        r ^= gr_groestl_tb(sb, xv[(c + 1) & 15], 1, 8);
        r ^= gr_groestl_tb(sb, xv[(c + 2) & 15], 2, 16);
        r ^= gr_groestl_tb(sb, xv[(c + 3) & 15], 3, 24);
        r ^= gr_groestl_tb(sb, xv[(c + 4) & 15], 4, 32);
        r ^= gr_groestl_tb(sb, xv[(c + 5) & 15], 5, 40);
        r ^= gr_groestl_tb(sb, xv[(c + 6) & 15], 6, 48);
        r ^= gr_groestl_tb(sb, xv[(c + 11) & 15], 7, 56);
        y[c] = r;
    }
}

/* 1024-bit permutation Q, rc = round constant (r << 56) */
static __device__ void gr_groestl_q512(const u8 *sb, u64 x[16], u64 y[16], u64 rc) {
    u64 xv[16];
    for (u32 k = 0; k < 16; k++)
        xv[k] = x[k] ^ (0xFFFFFFFFFFFFFFFFULL - ((u64)k << 60)) ^ rc;
    for (u32 c = 0; c < 16; c++) {
        u64 r = 0;
        r ^= gr_groestl_tb(sb, xv[(c + 1) & 15], 0, 0);
        r ^= gr_groestl_tb(sb, xv[(c + 3) & 15], 1, 8);
        r ^= gr_groestl_tb(sb, xv[(c + 5) & 15], 2, 16);
        r ^= gr_groestl_tb(sb, xv[(c + 11) & 15], 3, 24);
        r ^= gr_groestl_tb(sb, xv[(c + 0) & 15], 4, 32);
        r ^= gr_groestl_tb(sb, xv[(c + 2) & 15], 5, 40);
        r ^= gr_groestl_tb(sb, xv[(c + 4) & 15], 6, 48);
        r ^= gr_groestl_tb(sb, xv[(c + 6) & 15], 7, 56);
        y[c] = r;
    }
}

static __device__ void gr_groestl_transform512(const u8 *sb, u64 h[16], const u64 m[16]) {
    u64 AP1[16], AP2[16], AQ1[16], AQ2[16];
    for (u32 c = 0; c < 16; c++) {
        AP1[c] = h[c] ^ m[c];
        AQ1[c] = m[c];
    }
    for (u64 r = 0; r < 14; r += 2) {
        gr_groestl_p512(sb, AP1, AP2, r);
        gr_groestl_p512(sb, AP2, AP1, r + 1);
        gr_groestl_q512(sb, AQ1, AQ2, r << 56);
        gr_groestl_q512(sb, AQ2, AQ1, (r + 1) << 56);
    }
    for (u32 c = 0; c < 16; c++) h[c] = AP1[c] ^ AQ1[c] ^ h[c];
}

static __device__ void gr_groestl_output512(const u8 *sb, u64 h[16]) {
    u64 t1[16], t2[16];
    for (u32 c = 0; c < 16; c++) t1[c] = h[c];
    for (u64 r = 0; r < 14; r += 2) {
        gr_groestl_p512(sb, t1, t2, r);
        gr_groestl_p512(sb, t2, t1, r + 1);
    }
    for (u32 c = 0; c < 16; c++) h[c] ^= t1[c];
}

__device__ void gr_groestl512(const u8 *in, u32 len, u8 out[64]) {
    static const u8 gr_groestl_sbox[256] = {
        0x63,0x7c,0x77,0x7b,0xf2,0x6b,0x6f,0xc5,0x30,0x01,0x67,0x2b,0xfe,0xd7,0xab,0x76,
        0xca,0x82,0xc9,0x7d,0xfa,0x59,0x47,0xf0,0xad,0xd4,0xa2,0xaf,0x9c,0xa4,0x72,0xc0,
        0xb7,0xfd,0x93,0x26,0x36,0x3f,0xf7,0xcc,0x34,0xa5,0xe5,0xf1,0x71,0xd8,0x31,0x15,
        0x04,0xc7,0x23,0xc3,0x18,0x96,0x05,0x9a,0x07,0x12,0x80,0xe2,0xeb,0x27,0xb2,0x75,
        0x09,0x83,0x2c,0x1a,0x1b,0x6e,0x5a,0xa0,0x52,0x3b,0xd6,0xb3,0x29,0xe3,0x2f,0x84,
        0x53,0xd1,0x00,0xed,0x20,0xfc,0xb1,0x5b,0x6a,0xcb,0xbe,0x39,0x4a,0x4c,0x58,0xcf,
        0xd0,0xef,0xaa,0xfb,0x43,0x4d,0x33,0x85,0x45,0xf9,0x02,0x7f,0x50,0x3c,0x9f,0xa8,
        0x51,0xa3,0x40,0x8f,0x92,0x9d,0x38,0xf5,0xbc,0xb6,0xda,0x21,0x10,0xff,0xf3,0xd2,
        0xcd,0x0c,0x13,0xec,0x5f,0x97,0x44,0x17,0xc4,0xa7,0x7e,0x3d,0x64,0x5d,0x19,0x73,
        0x60,0x81,0x4f,0xdc,0x22,0x2a,0x90,0x88,0x46,0xee,0xb8,0x14,0xde,0x5e,0x0b,0xdb,
        0xe0,0x32,0x3a,0x0a,0x49,0x06,0x24,0x5c,0xc2,0xd3,0xac,0x62,0x91,0x95,0xe4,0x79,
        0xe7,0xc8,0x37,0x6d,0x8d,0xd5,0x4e,0xa9,0x6c,0x56,0xf4,0xea,0x65,0x7a,0xae,0x08,
        0xba,0x78,0x25,0x2e,0x1c,0xa6,0xb4,0xc6,0xe8,0xdd,0x74,0x1f,0x4b,0xbd,0x8b,0x8a,
        0x70,0x3e,0xb5,0x66,0x48,0x03,0xf6,0x0e,0x61,0x35,0x57,0xb9,0x86,0xc1,0x1d,0x9e,
        0xe1,0xf8,0x98,0x11,0x69,0xd9,0x8e,0x94,0x9b,0x1e,0x87,0xe9,0xce,0x55,0x28,0xdf,
        0x8c,0xa1,0x89,0x0d,0xbf,0xe6,0x42,0x68,0x41,0x99,0x2d,0x0f,0xb0,0x54,0xbb,0x16
    };

    u64 h[16];
    for (int i = 0; i < 16; i++) h[i] = 0ULL;
    h[15] = 0x0002000000000000ULL; /* swap_uint64(512) */

    u64 lenbits = 0;
    u32 off = 0;
    u64 m[16];
    u8 buf[128];

    while (len - off >= 128) {
        for (int i = 0; i < 16; i++) {
            const u8 *p = in + off + 8 * i;
            m[i] = (u64)p[0] | ((u64)p[1] << 8) | ((u64)p[2] << 16) | ((u64)p[3] << 24) |
                   ((u64)p[4] << 32) | ((u64)p[5] << 40) | ((u64)p[6] << 48) | ((u64)p[7] << 56);
        }
        gr_groestl_transform512(gr_groestl_sbox, h, m);
        lenbits += 1024ULL;
        off += 128;
    }

    u32 ptr = len - off;
    lenbits += (u64)ptr * 8ULL;
    for (u32 i = 0; i < ptr; i++) buf[i] = in[off + i];

    buf[ptr] = 0x80;
    u32 nx = ptr + 1;
    lenbits += 8ULL;

    if (nx > 120) {
        for (u32 i = nx; i < 128; i++) buf[i] = 0;
        for (int i = 0; i < 16; i++) {
            const u8 *p = buf + 8 * i;
            m[i] = (u64)p[0] | ((u64)p[1] << 8) | ((u64)p[2] << 16) | ((u64)p[3] << 24) |
                   ((u64)p[4] << 32) | ((u64)p[5] << 40) | ((u64)p[6] << 48) | ((u64)p[7] << 56);
        }
        gr_groestl_transform512(gr_groestl_sbox, h, m);
        lenbits += 1024ULL - (u64)nx * 8ULL;
        nx = 0;
    }
    for (u32 i = nx; i < 120; i++) buf[i] = 0;
    lenbits += 1024ULL - (u64)nx * 8ULL;

    /* block count, big-endian stored via little-endian put of byte-swapped value */
    u64 blocks = lenbits / 1024ULL;
    u64 mlen = ((blocks & 0x00000000000000ffULL) << 56) | ((blocks & 0x000000000000ff00ULL) << 40) |
               ((blocks & 0x0000000000ff0000ULL) << 24) | ((blocks & 0x00000000ff000000ULL) << 8) |
               ((blocks & 0x000000ff00000000ULL) >> 8)  | ((blocks & 0x0000ff0000000000ULL) >> 24) |
               ((blocks & 0x00ff000000000000ULL) >> 40) | ((blocks & 0xff00000000000000ULL) >> 56);
    for (int i = 0; i < 8; i++) buf[120 + i] = (u8)(mlen >> (8 * i));

    for (int i = 0; i < 16; i++) {
        const u8 *p = buf + 8 * i;
        m[i] = (u64)p[0] | ((u64)p[1] << 8) | ((u64)p[2] << 16) | ((u64)p[3] << 24) |
               ((u64)p[4] << 32) | ((u64)p[5] << 40) | ((u64)p[6] << 48) | ((u64)p[7] << 56);
    }
    gr_groestl_transform512(gr_groestl_sbox, h, m);
    gr_groestl_output512(gr_groestl_sbox, h);

    for (int i = 0; i < 8; i++) {
        u64 v = h[8 + i];
        out[8 * i + 0] = (u8)v;
        out[8 * i + 1] = (u8)(v >> 8);
        out[8 * i + 2] = (u8)(v >> 16);
        out[8 * i + 3] = (u8)(v >> 24);
        out[8 * i + 4] = (u8)(v >> 32);
        out[8 * i + 5] = (u8)(v >> 40);
        out[8 * i + 6] = (u8)(v >> 48);
        out[8 * i + 7] = (u8)(v >> 56);
    }
}

#endif /* GR_A_PORTABLE_CUH */
/* Portable CUDA/host implementation of Luffa-512, SHAvite-512 and SIMD-512.
 * Only __device__ functions and plain arrays; no includes or CUDA intrinsics. */

typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
typedef unsigned long long u64;

/* ---- Luffa-512 tables ---- */
static const u32 gr_luffa_iv[40] = {
    0x6d251e69, 0x44b051e0, 0x4eaa6fb4, 0xdbf78465, 0x6e292011, 0x90152df4, 0xee058139, 0xdef610bb, 
    0xc3b44b95, 0xd9d2f256, 0x70eee9a0, 0xde099fa3, 0x5d9b0557, 0x8fc944b3, 0xcf1ccf0e, 0x746cd581, 
    0xf7efc89d, 0x5dba5781, 0x04016ce5, 0xad659c05, 0x0306194f, 0x666d1836, 0x24aa230a, 0x8b264ae7, 
    0x858075d5, 0x36d79cce, 0xe571f7d7, 0x204b1f67, 0x35870c6a, 0x57e9e923, 0x14bcb808, 0x7cde72ce, 
    0x6c68e9be, 0x5ec41e22, 0xc825b7c7, 0xaffb4363, 0xf5df3999, 0x0fc688f1, 0xb07224cc, 0x03e86cea
};
static const u32 gr_luffa_rc[10][8] = {
    { 0x303994a6, 0xc0e65299, 0x6cc33a12, 0xdc56983e, 0x1e00108f, 0x7800423d, 0x8f5b7882, 0x96e1db12 },
    { 0xe0337818, 0x441ba90d, 0x7f34d442, 0x9389217f, 0xe5a8bce6, 0x5274baf4, 0x26889ba7, 0x9a226e9d },
    { 0xb6de10ed, 0x70f47aae, 0x0707a3d4, 0x1c1e8f51, 0x707a3d45, 0xaeb28562, 0xbaca1589, 0x40a46f3e },
    { 0x01685f3d, 0x05a17cf4, 0xbd09caca, 0xf4272b28, 0x144ae5cc, 0xfaa7ae2b, 0x2e48f1c1, 0xb923c704 },
    { 0xfc20d9d2, 0x34552e25, 0x7ad8818f, 0x8438764a, 0xbb6de032, 0xedb780c8, 0xd9847356, 0xa2c78434 },
    { 0xe25e72c1, 0xe623bb72, 0x5c58a4a4, 0x1e38e2e7, 0x78e38b9d, 0x27586719, 0x36eda57f, 0x703aace7 },
    { 0xb213afa5, 0xc84ebe95, 0x4e608a22, 0x56d858fe, 0x343b138f, 0xd0ec4e3d, 0x2ceb4882, 0xb3ad2208 },
    { 0xe028c9bf, 0x44756f91, 0x7e8fce32, 0x956548be, 0xfe191be2, 0x3cb226e5, 0x5944a28e, 0xa1c4c355 },
    { 0xf0d2e9e3, 0xac11d7fa, 0x1bcb66f2, 0x6f2d9bc9, 0x78602649, 0x8edae952, 0x3b6ba548, 0xedae9520 },
    { 0x5090d577, 0x2d1925ab, 0xb46496ac, 0xd1925ab0, 0x29131ab6, 0x0fc053c3, 0x3f014f0c, 0xfc053c31 }
};

/* ---- SHAvite-512 tables ---- */
static const u32 gr_shavite_iv[16] = {
    0x72FCCDD8, 0x79CA4727, 0x128A077B, 0x40D55AEC, 0xD1901A06, 0x430AE307, 0xB29F5CD1, 0xDF07FBFC, 
    0x8E45D73D, 0x681AB538, 0xBDE86578, 0xDD577E47, 0xE275EADE, 0x502D9FCD, 0xB9357178, 0x022A4B9A
};
static const u32 gr_shavite_aes[4][256] = {
    {
        0xA56363C6, 0x847C7CF8, 0x997777EE, 0x8D7B7BF6, 0x0DF2F2FF, 0xBD6B6BD6, 0xB16F6FDE, 0x54C5C591,
        0x50303060, 0x03010102, 0xA96767CE, 0x7D2B2B56, 0x19FEFEE7, 0x62D7D7B5, 0xE6ABAB4D, 0x9A7676EC,
        0x45CACA8F, 0x9D82821F, 0x40C9C989, 0x877D7DFA, 0x15FAFAEF, 0xEB5959B2, 0xC947478E, 0x0BF0F0FB,
        0xECADAD41, 0x67D4D4B3, 0xFDA2A25F, 0xEAAFAF45, 0xBF9C9C23, 0xF7A4A453, 0x967272E4, 0x5BC0C09B,
        0xC2B7B775, 0x1CFDFDE1, 0xAE93933D, 0x6A26264C, 0x5A36366C, 0x413F3F7E, 0x02F7F7F5, 0x4FCCCC83,
        0x5C343468, 0xF4A5A551, 0x34E5E5D1, 0x08F1F1F9, 0x937171E2, 0x73D8D8AB, 0x53313162, 0x3F15152A,
        0x0C040408, 0x52C7C795, 0x65232346, 0x5EC3C39D, 0x28181830, 0xA1969637, 0x0F05050A, 0xB59A9A2F,
        0x0907070E, 0x36121224, 0x9B80801B, 0x3DE2E2DF, 0x26EBEBCD, 0x6927274E, 0xCDB2B27F, 0x9F7575EA,
        0x1B090912, 0x9E83831D, 0x742C2C58, 0x2E1A1A34, 0x2D1B1B36, 0xB26E6EDC, 0xEE5A5AB4, 0xFBA0A05B,
        0xF65252A4, 0x4D3B3B76, 0x61D6D6B7, 0xCEB3B37D, 0x7B292952, 0x3EE3E3DD, 0x712F2F5E, 0x97848413,
        0xF55353A6, 0x68D1D1B9, 0x00000000, 0x2CEDEDC1, 0x60202040, 0x1FFCFCE3, 0xC8B1B179, 0xED5B5BB6,
        0xBE6A6AD4, 0x46CBCB8D, 0xD9BEBE67, 0x4B393972, 0xDE4A4A94, 0xD44C4C98, 0xE85858B0, 0x4ACFCF85,
        0x6BD0D0BB, 0x2AEFEFC5, 0xE5AAAA4F, 0x16FBFBED, 0xC5434386, 0xD74D4D9A, 0x55333366, 0x94858511,
        0xCF45458A, 0x10F9F9E9, 0x06020204, 0x817F7FFE, 0xF05050A0, 0x443C3C78, 0xBA9F9F25, 0xE3A8A84B,
        0xF35151A2, 0xFEA3A35D, 0xC0404080, 0x8A8F8F05, 0xAD92923F, 0xBC9D9D21, 0x48383870, 0x04F5F5F1,
        0xDFBCBC63, 0xC1B6B677, 0x75DADAAF, 0x63212142, 0x30101020, 0x1AFFFFE5, 0x0EF3F3FD, 0x6DD2D2BF,
        0x4CCDCD81, 0x140C0C18, 0x35131326, 0x2FECECC3, 0xE15F5FBE, 0xA2979735, 0xCC444488, 0x3917172E,
        0x57C4C493, 0xF2A7A755, 0x827E7EFC, 0x473D3D7A, 0xAC6464C8, 0xE75D5DBA, 0x2B191932, 0x957373E6,
        0xA06060C0, 0x98818119, 0xD14F4F9E, 0x7FDCDCA3, 0x66222244, 0x7E2A2A54, 0xAB90903B, 0x8388880B,
        0xCA46468C, 0x29EEEEC7, 0xD3B8B86B, 0x3C141428, 0x79DEDEA7, 0xE25E5EBC, 0x1D0B0B16, 0x76DBDBAD,
        0x3BE0E0DB, 0x56323264, 0x4E3A3A74, 0x1E0A0A14, 0xDB494992, 0x0A06060C, 0x6C242448, 0xE45C5CB8,
        0x5DC2C29F, 0x6ED3D3BD, 0xEFACAC43, 0xA66262C4, 0xA8919139, 0xA4959531, 0x37E4E4D3, 0x8B7979F2,
        0x32E7E7D5, 0x43C8C88B, 0x5937376E, 0xB76D6DDA, 0x8C8D8D01, 0x64D5D5B1, 0xD24E4E9C, 0xE0A9A949,
        0xB46C6CD8, 0xFA5656AC, 0x07F4F4F3, 0x25EAEACF, 0xAF6565CA, 0x8E7A7AF4, 0xE9AEAE47, 0x18080810,
        0xD5BABA6F, 0x887878F0, 0x6F25254A, 0x722E2E5C, 0x241C1C38, 0xF1A6A657, 0xC7B4B473, 0x51C6C697,
        0x23E8E8CB, 0x7CDDDDA1, 0x9C7474E8, 0x211F1F3E, 0xDD4B4B96, 0xDCBDBD61, 0x868B8B0D, 0x858A8A0F,
        0x907070E0, 0x423E3E7C, 0xC4B5B571, 0xAA6666CC, 0xD8484890, 0x05030306, 0x01F6F6F7, 0x120E0E1C,
        0xA36161C2, 0x5F35356A, 0xF95757AE, 0xD0B9B969, 0x91868617, 0x58C1C199, 0x271D1D3A, 0xB99E9E27,
        0x38E1E1D9, 0x13F8F8EB, 0xB398982B, 0x33111122, 0xBB6969D2, 0x70D9D9A9, 0x898E8E07, 0xA7949433,
        0xB69B9B2D, 0x221E1E3C, 0x92878715, 0x20E9E9C9, 0x49CECE87, 0xFF5555AA, 0x78282850, 0x7ADFDFA5,
        0x8F8C8C03, 0xF8A1A159, 0x80898909, 0x170D0D1A, 0xDABFBF65, 0x31E6E6D7, 0xC6424284, 0xB86868D0,
        0xC3414182, 0xB0999929, 0x772D2D5A, 0x110F0F1E, 0xCBB0B07B, 0xFC5454A8, 0xD6BBBB6D, 0x3A16162C
    },
    {
        0x6363C6A5, 0x7C7CF884, 0x7777EE99, 0x7B7BF68D, 0xF2F2FF0D, 0x6B6BD6BD, 0x6F6FDEB1, 0xC5C59154,
        0x30306050, 0x01010203, 0x6767CEA9, 0x2B2B567D, 0xFEFEE719, 0xD7D7B562, 0xABAB4DE6, 0x7676EC9A,
        0xCACA8F45, 0x82821F9D, 0xC9C98940, 0x7D7DFA87, 0xFAFAEF15, 0x5959B2EB, 0x47478EC9, 0xF0F0FB0B,
        0xADAD41EC, 0xD4D4B367, 0xA2A25FFD, 0xAFAF45EA, 0x9C9C23BF, 0xA4A453F7, 0x7272E496, 0xC0C09B5B,
        0xB7B775C2, 0xFDFDE11C, 0x93933DAE, 0x26264C6A, 0x36366C5A, 0x3F3F7E41, 0xF7F7F502, 0xCCCC834F,
        0x3434685C, 0xA5A551F4, 0xE5E5D134, 0xF1F1F908, 0x7171E293, 0xD8D8AB73, 0x31316253, 0x15152A3F,
        0x0404080C, 0xC7C79552, 0x23234665, 0xC3C39D5E, 0x18183028, 0x969637A1, 0x05050A0F, 0x9A9A2FB5,
        0x07070E09, 0x12122436, 0x80801B9B, 0xE2E2DF3D, 0xEBEBCD26, 0x27274E69, 0xB2B27FCD, 0x7575EA9F,
        0x0909121B, 0x83831D9E, 0x2C2C5874, 0x1A1A342E, 0x1B1B362D, 0x6E6EDCB2, 0x5A5AB4EE, 0xA0A05BFB,
        0x5252A4F6, 0x3B3B764D, 0xD6D6B761, 0xB3B37DCE, 0x2929527B, 0xE3E3DD3E, 0x2F2F5E71, 0x84841397,
        0x5353A6F5, 0xD1D1B968, 0x00000000, 0xEDEDC12C, 0x20204060, 0xFCFCE31F, 0xB1B179C8, 0x5B5BB6ED,
        0x6A6AD4BE, 0xCBCB8D46, 0xBEBE67D9, 0x3939724B, 0x4A4A94DE, 0x4C4C98D4, 0x5858B0E8, 0xCFCF854A,
        0xD0D0BB6B, 0xEFEFC52A, 0xAAAA4FE5, 0xFBFBED16, 0x434386C5, 0x4D4D9AD7, 0x33336655, 0x85851194,
        0x45458ACF, 0xF9F9E910, 0x02020406, 0x7F7FFE81, 0x5050A0F0, 0x3C3C7844, 0x9F9F25BA, 0xA8A84BE3,
        0x5151A2F3, 0xA3A35DFE, 0x404080C0, 0x8F8F058A, 0x92923FAD, 0x9D9D21BC, 0x38387048, 0xF5F5F104,
        0xBCBC63DF, 0xB6B677C1, 0xDADAAF75, 0x21214263, 0x10102030, 0xFFFFE51A, 0xF3F3FD0E, 0xD2D2BF6D,
        0xCDCD814C, 0x0C0C1814, 0x13132635, 0xECECC32F, 0x5F5FBEE1, 0x979735A2, 0x444488CC, 0x17172E39,
        0xC4C49357, 0xA7A755F2, 0x7E7EFC82, 0x3D3D7A47, 0x6464C8AC, 0x5D5DBAE7, 0x1919322B, 0x7373E695,
        0x6060C0A0, 0x81811998, 0x4F4F9ED1, 0xDCDCA37F, 0x22224466, 0x2A2A547E, 0x90903BAB, 0x88880B83,
        0x46468CCA, 0xEEEEC729, 0xB8B86BD3, 0x1414283C, 0xDEDEA779, 0x5E5EBCE2, 0x0B0B161D, 0xDBDBAD76,
        0xE0E0DB3B, 0x32326456, 0x3A3A744E, 0x0A0A141E, 0x494992DB, 0x06060C0A, 0x2424486C, 0x5C5CB8E4,
        0xC2C29F5D, 0xD3D3BD6E, 0xACAC43EF, 0x6262C4A6, 0x919139A8, 0x959531A4, 0xE4E4D337, 0x7979F28B,
        0xE7E7D532, 0xC8C88B43, 0x37376E59, 0x6D6DDAB7, 0x8D8D018C, 0xD5D5B164, 0x4E4E9CD2, 0xA9A949E0,
        0x6C6CD8B4, 0x5656ACFA, 0xF4F4F307, 0xEAEACF25, 0x6565CAAF, 0x7A7AF48E, 0xAEAE47E9, 0x08081018,
        0xBABA6FD5, 0x7878F088, 0x25254A6F, 0x2E2E5C72, 0x1C1C3824, 0xA6A657F1, 0xB4B473C7, 0xC6C69751,
        0xE8E8CB23, 0xDDDDA17C, 0x7474E89C, 0x1F1F3E21, 0x4B4B96DD, 0xBDBD61DC, 0x8B8B0D86, 0x8A8A0F85,
        0x7070E090, 0x3E3E7C42, 0xB5B571C4, 0x6666CCAA, 0x484890D8, 0x03030605, 0xF6F6F701, 0x0E0E1C12,
        0x6161C2A3, 0x35356A5F, 0x5757AEF9, 0xB9B969D0, 0x86861791, 0xC1C19958, 0x1D1D3A27, 0x9E9E27B9,
        0xE1E1D938, 0xF8F8EB13, 0x98982BB3, 0x11112233, 0x6969D2BB, 0xD9D9A970, 0x8E8E0789, 0x949433A7,
        0x9B9B2DB6, 0x1E1E3C22, 0x87871592, 0xE9E9C920, 0xCECE8749, 0x5555AAFF, 0x28285078, 0xDFDFA57A,
        0x8C8C038F, 0xA1A159F8, 0x89890980, 0x0D0D1A17, 0xBFBF65DA, 0xE6E6D731, 0x424284C6, 0x6868D0B8,
        0x414182C3, 0x999929B0, 0x2D2D5A77, 0x0F0F1E11, 0xB0B07BCB, 0x5454A8FC, 0xBBBB6DD6, 0x16162C3A
    },
    {
        0x63C6A563, 0x7CF8847C, 0x77EE9977, 0x7BF68D7B, 0xF2FF0DF2, 0x6BD6BD6B, 0x6FDEB16F, 0xC59154C5,
        0x30605030, 0x01020301, 0x67CEA967, 0x2B567D2B, 0xFEE719FE, 0xD7B562D7, 0xAB4DE6AB, 0x76EC9A76,
        0xCA8F45CA, 0x821F9D82, 0xC98940C9, 0x7DFA877D, 0xFAEF15FA, 0x59B2EB59, 0x478EC947, 0xF0FB0BF0,
        0xAD41ECAD, 0xD4B367D4, 0xA25FFDA2, 0xAF45EAAF, 0x9C23BF9C, 0xA453F7A4, 0x72E49672, 0xC09B5BC0,
        0xB775C2B7, 0xFDE11CFD, 0x933DAE93, 0x264C6A26, 0x366C5A36, 0x3F7E413F, 0xF7F502F7, 0xCC834FCC,
        0x34685C34, 0xA551F4A5, 0xE5D134E5, 0xF1F908F1, 0x71E29371, 0xD8AB73D8, 0x31625331, 0x152A3F15,
        0x04080C04, 0xC79552C7, 0x23466523, 0xC39D5EC3, 0x18302818, 0x9637A196, 0x050A0F05, 0x9A2FB59A,
        0x070E0907, 0x12243612, 0x801B9B80, 0xE2DF3DE2, 0xEBCD26EB, 0x274E6927, 0xB27FCDB2, 0x75EA9F75,
        0x09121B09, 0x831D9E83, 0x2C58742C, 0x1A342E1A, 0x1B362D1B, 0x6EDCB26E, 0x5AB4EE5A, 0xA05BFBA0,
        0x52A4F652, 0x3B764D3B, 0xD6B761D6, 0xB37DCEB3, 0x29527B29, 0xE3DD3EE3, 0x2F5E712F, 0x84139784,
        0x53A6F553, 0xD1B968D1, 0x00000000, 0xEDC12CED, 0x20406020, 0xFCE31FFC, 0xB179C8B1, 0x5BB6ED5B,
        0x6AD4BE6A, 0xCB8D46CB, 0xBE67D9BE, 0x39724B39, 0x4A94DE4A, 0x4C98D44C, 0x58B0E858, 0xCF854ACF,
        0xD0BB6BD0, 0xEFC52AEF, 0xAA4FE5AA, 0xFBED16FB, 0x4386C543, 0x4D9AD74D, 0x33665533, 0x85119485,
        0x458ACF45, 0xF9E910F9, 0x02040602, 0x7FFE817F, 0x50A0F050, 0x3C78443C, 0x9F25BA9F, 0xA84BE3A8,
        0x51A2F351, 0xA35DFEA3, 0x4080C040, 0x8F058A8F, 0x923FAD92, 0x9D21BC9D, 0x38704838, 0xF5F104F5,
        0xBC63DFBC, 0xB677C1B6, 0xDAAF75DA, 0x21426321, 0x10203010, 0xFFE51AFF, 0xF3FD0EF3, 0xD2BF6DD2,
        0xCD814CCD, 0x0C18140C, 0x13263513, 0xECC32FEC, 0x5FBEE15F, 0x9735A297, 0x4488CC44, 0x172E3917,
        0xC49357C4, 0xA755F2A7, 0x7EFC827E, 0x3D7A473D, 0x64C8AC64, 0x5DBAE75D, 0x19322B19, 0x73E69573,
        0x60C0A060, 0x81199881, 0x4F9ED14F, 0xDCA37FDC, 0x22446622, 0x2A547E2A, 0x903BAB90, 0x880B8388,
        0x468CCA46, 0xEEC729EE, 0xB86BD3B8, 0x14283C14, 0xDEA779DE, 0x5EBCE25E, 0x0B161D0B, 0xDBAD76DB,
        0xE0DB3BE0, 0x32645632, 0x3A744E3A, 0x0A141E0A, 0x4992DB49, 0x060C0A06, 0x24486C24, 0x5CB8E45C,
        0xC29F5DC2, 0xD3BD6ED3, 0xAC43EFAC, 0x62C4A662, 0x9139A891, 0x9531A495, 0xE4D337E4, 0x79F28B79,
        0xE7D532E7, 0xC88B43C8, 0x376E5937, 0x6DDAB76D, 0x8D018C8D, 0xD5B164D5, 0x4E9CD24E, 0xA949E0A9,
        0x6CD8B46C, 0x56ACFA56, 0xF4F307F4, 0xEACF25EA, 0x65CAAF65, 0x7AF48E7A, 0xAE47E9AE, 0x08101808,
        0xBA6FD5BA, 0x78F08878, 0x254A6F25, 0x2E5C722E, 0x1C38241C, 0xA657F1A6, 0xB473C7B4, 0xC69751C6,
        0xE8CB23E8, 0xDDA17CDD, 0x74E89C74, 0x1F3E211F, 0x4B96DD4B, 0xBD61DCBD, 0x8B0D868B, 0x8A0F858A,
        0x70E09070, 0x3E7C423E, 0xB571C4B5, 0x66CCAA66, 0x4890D848, 0x03060503, 0xF6F701F6, 0x0E1C120E,
        0x61C2A361, 0x356A5F35, 0x57AEF957, 0xB969D0B9, 0x86179186, 0xC19958C1, 0x1D3A271D, 0x9E27B99E,
        0xE1D938E1, 0xF8EB13F8, 0x982BB398, 0x11223311, 0x69D2BB69, 0xD9A970D9, 0x8E07898E, 0x9433A794,
        0x9B2DB69B, 0x1E3C221E, 0x87159287, 0xE9C920E9, 0xCE8749CE, 0x55AAFF55, 0x28507828, 0xDFA57ADF,
        0x8C038F8C, 0xA159F8A1, 0x89098089, 0x0D1A170D, 0xBF65DABF, 0xE6D731E6, 0x4284C642, 0x68D0B868,
        0x4182C341, 0x9929B099, 0x2D5A772D, 0x0F1E110F, 0xB07BCBB0, 0x54A8FC54, 0xBB6DD6BB, 0x162C3A16
    },
    {
        0xC6A56363, 0xF8847C7C, 0xEE997777, 0xF68D7B7B, 0xFF0DF2F2, 0xD6BD6B6B, 0xDEB16F6F, 0x9154C5C5,
        0x60503030, 0x02030101, 0xCEA96767, 0x567D2B2B, 0xE719FEFE, 0xB562D7D7, 0x4DE6ABAB, 0xEC9A7676,
        0x8F45CACA, 0x1F9D8282, 0x8940C9C9, 0xFA877D7D, 0xEF15FAFA, 0xB2EB5959, 0x8EC94747, 0xFB0BF0F0,
        0x41ECADAD, 0xB367D4D4, 0x5FFDA2A2, 0x45EAAFAF, 0x23BF9C9C, 0x53F7A4A4, 0xE4967272, 0x9B5BC0C0,
        0x75C2B7B7, 0xE11CFDFD, 0x3DAE9393, 0x4C6A2626, 0x6C5A3636, 0x7E413F3F, 0xF502F7F7, 0x834FCCCC,
        0x685C3434, 0x51F4A5A5, 0xD134E5E5, 0xF908F1F1, 0xE2937171, 0xAB73D8D8, 0x62533131, 0x2A3F1515,
        0x080C0404, 0x9552C7C7, 0x46652323, 0x9D5EC3C3, 0x30281818, 0x37A19696, 0x0A0F0505, 0x2FB59A9A,
        0x0E090707, 0x24361212, 0x1B9B8080, 0xDF3DE2E2, 0xCD26EBEB, 0x4E692727, 0x7FCDB2B2, 0xEA9F7575,
        0x121B0909, 0x1D9E8383, 0x58742C2C, 0x342E1A1A, 0x362D1B1B, 0xDCB26E6E, 0xB4EE5A5A, 0x5BFBA0A0,
        0xA4F65252, 0x764D3B3B, 0xB761D6D6, 0x7DCEB3B3, 0x527B2929, 0xDD3EE3E3, 0x5E712F2F, 0x13978484,
        0xA6F55353, 0xB968D1D1, 0x00000000, 0xC12CEDED, 0x40602020, 0xE31FFCFC, 0x79C8B1B1, 0xB6ED5B5B,
        0xD4BE6A6A, 0x8D46CBCB, 0x67D9BEBE, 0x724B3939, 0x94DE4A4A, 0x98D44C4C, 0xB0E85858, 0x854ACFCF,
        0xBB6BD0D0, 0xC52AEFEF, 0x4FE5AAAA, 0xED16FBFB, 0x86C54343, 0x9AD74D4D, 0x66553333, 0x11948585,
        0x8ACF4545, 0xE910F9F9, 0x04060202, 0xFE817F7F, 0xA0F05050, 0x78443C3C, 0x25BA9F9F, 0x4BE3A8A8,
        0xA2F35151, 0x5DFEA3A3, 0x80C04040, 0x058A8F8F, 0x3FAD9292, 0x21BC9D9D, 0x70483838, 0xF104F5F5,
        0x63DFBCBC, 0x77C1B6B6, 0xAF75DADA, 0x42632121, 0x20301010, 0xE51AFFFF, 0xFD0EF3F3, 0xBF6DD2D2,
        0x814CCDCD, 0x18140C0C, 0x26351313, 0xC32FECEC, 0xBEE15F5F, 0x35A29797, 0x88CC4444, 0x2E391717,
        0x9357C4C4, 0x55F2A7A7, 0xFC827E7E, 0x7A473D3D, 0xC8AC6464, 0xBAE75D5D, 0x322B1919, 0xE6957373,
        0xC0A06060, 0x19988181, 0x9ED14F4F, 0xA37FDCDC, 0x44662222, 0x547E2A2A, 0x3BAB9090, 0x0B838888,
        0x8CCA4646, 0xC729EEEE, 0x6BD3B8B8, 0x283C1414, 0xA779DEDE, 0xBCE25E5E, 0x161D0B0B, 0xAD76DBDB,
        0xDB3BE0E0, 0x64563232, 0x744E3A3A, 0x141E0A0A, 0x92DB4949, 0x0C0A0606, 0x486C2424, 0xB8E45C5C,
        0x9F5DC2C2, 0xBD6ED3D3, 0x43EFACAC, 0xC4A66262, 0x39A89191, 0x31A49595, 0xD337E4E4, 0xF28B7979,
        0xD532E7E7, 0x8B43C8C8, 0x6E593737, 0xDAB76D6D, 0x018C8D8D, 0xB164D5D5, 0x9CD24E4E, 0x49E0A9A9,
        0xD8B46C6C, 0xACFA5656, 0xF307F4F4, 0xCF25EAEA, 0xCAAF6565, 0xF48E7A7A, 0x47E9AEAE, 0x10180808,
        0x6FD5BABA, 0xF0887878, 0x4A6F2525, 0x5C722E2E, 0x38241C1C, 0x57F1A6A6, 0x73C7B4B4, 0x9751C6C6,
        0xCB23E8E8, 0xA17CDDDD, 0xE89C7474, 0x3E211F1F, 0x96DD4B4B, 0x61DCBDBD, 0x0D868B8B, 0x0F858A8A,
        0xE0907070, 0x7C423E3E, 0x71C4B5B5, 0xCCAA6666, 0x90D84848, 0x06050303, 0xF701F6F6, 0x1C120E0E,
        0xC2A36161, 0x6A5F3535, 0xAEF95757, 0x69D0B9B9, 0x17918686, 0x9958C1C1, 0x3A271D1D, 0x27B99E9E,
        0xD938E1E1, 0xEB13F8F8, 0x2BB39898, 0x22331111, 0xD2BB6969, 0xA970D9D9, 0x07898E8E, 0x33A79494,
        0x2DB69B9B, 0x3C221E1E, 0x15928787, 0xC920E9E9, 0x8749CECE, 0xAAFF5555, 0x50782828, 0xA57ADFDF,
        0x038F8C8C, 0x59F8A1A1, 0x09808989, 0x1A170D0D, 0x65DABFBF, 0xD731E6E6, 0x84C64242, 0xD0B86868,
        0x82C34141, 0x29B09999, 0x5A772D2D, 0x1E110F0F, 0x7BCBB0B0, 0xA8FC5454, 0x6DD6BBBB, 0x2C3A1616
    }
};

/* ---- SIMD-512 tables ---- */
static const u32 gr_simd_iv[32] = {
    0x0BA16B95, 0x72F999AD, 0x9FECC2AE, 0xBA3264FC, 0x5E894929, 0x8E9F30E5, 0x2F1DAA37, 0xF0F2C558, 
    0xAC506643, 0xA90635A5, 0xE25B878B, 0xAAB7878F, 0x88817F7A, 0x0A02892B, 0x559A7550, 0x598F657E, 
    0x7EEF60A1, 0x6B70E3E8, 0x9C1714D1, 0xB958E2A8, 0xAB02675E, 0xED1C014F, 0xCD8D65BB, 0xFDB7A257, 
    0x09254899, 0xD699C7BC, 0x9019B6DC, 0x2B9022E4, 0x8FA14956, 0x21BF9BD3, 0xB94D0943, 0x6FFDDC22
};
static const u32 gr_simd_alpha[256] = {
    1, 41, 139, 45, 46, 87, 226, 14, 
    60, 147, 116, 130, 190, 80, 196, 69, 
    2, 82, 21, 90, 92, 174, 195, 28, 
    120, 37, 232, 3, 123, 160, 135, 138, 
    4, 164, 42, 180, 184, 91, 133, 56, 
    240, 74, 207, 6, 246, 63, 13, 19, 
    8, 71, 84, 103, 111, 182, 9, 112, 
    223, 148, 157, 12, 235, 126, 26, 38, 
    16, 142, 168, 206, 222, 107, 18, 224, 
    189, 39, 57, 24, 213, 252, 52, 76, 
    32, 27, 79, 155, 187, 214, 36, 191, 
    121, 78, 114, 48, 169, 247, 104, 152, 
    64, 54, 158, 53, 117, 171, 72, 125, 
    242, 156, 228, 96, 81, 237, 208, 47, 
    128, 108, 59, 106, 234, 85, 144, 250, 
    227, 55, 199, 192, 162, 217, 159, 94, 
    256, 216, 118, 212, 211, 170, 31, 243, 
    197, 110, 141, 127, 67, 177, 61, 188, 
    255, 175, 236, 167, 165, 83, 62, 229, 
    137, 220, 25, 254, 134, 97, 122, 119, 
    253, 93, 215, 77, 73, 166, 124, 201, 
    17, 183, 50, 251, 11, 194, 244, 238, 
    249, 186, 173, 154, 146, 75, 248, 145, 
    34, 109, 100, 245, 22, 131, 231, 219, 
    241, 115, 89, 51, 35, 150, 239, 33, 
    68, 218, 200, 233, 44, 5, 205, 181, 
    225, 230, 178, 102, 70, 43, 221, 66, 
    136, 179, 143, 209, 88, 10, 153, 105, 
    193, 203, 99, 204, 140, 86, 185, 132, 
    15, 101, 29, 161, 176, 20, 49, 210, 
    129, 149, 198, 151, 23, 172, 113, 7, 
    30, 202, 58, 65, 95, 40, 98, 163
};
static const u32 gr_simd_yoffN[256] = {
    1, 163, 98, 40, 95, 65, 58, 202, 
    30, 7, 113, 172, 23, 151, 198, 149, 
    129, 210, 49, 20, 176, 161, 29, 101, 
    15, 132, 185, 86, 140, 204, 99, 203, 
    193, 105, 153, 10, 88, 209, 143, 179, 
    136, 66, 221, 43, 70, 102, 178, 230, 
    225, 181, 205, 5, 44, 233, 200, 218, 
    68, 33, 239, 150, 35, 51, 89, 115, 
    241, 219, 231, 131, 22, 245, 100, 109, 
    34, 145, 248, 75, 146, 154, 173, 186, 
    249, 238, 244, 194, 11, 251, 50, 183, 
    17, 201, 124, 166, 73, 77, 215, 93, 
    253, 119, 122, 97, 134, 254, 25, 220, 
    137, 229, 62, 83, 165, 167, 236, 175, 
    255, 188, 61, 177, 67, 127, 141, 110, 
    197, 243, 31, 170, 211, 212, 118, 216, 
    256, 94, 159, 217, 162, 192, 199, 55, 
    227, 250, 144, 85, 234, 106, 59, 108, 
    128, 47, 208, 237, 81, 96, 228, 156, 
    242, 125, 72, 171, 117, 53, 158, 54, 
    64, 152, 104, 247, 169, 48, 114, 78, 
    121, 191, 36, 214, 187, 155, 79, 27, 
    32, 76, 52, 252, 213, 24, 57, 39, 
    189, 224, 18, 107, 222, 206, 168, 142, 
    16, 38, 26, 126, 235, 12, 157, 148, 
    223, 112, 9, 182, 111, 103, 84, 71, 
    8, 19, 13, 63, 246, 6, 207, 74, 
    240, 56, 133, 91, 184, 180, 42, 164, 
    4, 138, 135, 160, 123, 3, 232, 37, 
    120, 28, 195, 174, 92, 90, 21, 82, 
    2, 69, 196, 80, 190, 130, 116, 147, 
    60, 14, 226, 87, 46, 45, 139, 41
};
static const u32 gr_simd_yoffF[256] = {
    2, 203, 156, 47, 118, 214, 107, 106, 
    45, 93, 212, 20, 111, 73, 162, 251, 
    97, 215, 249, 53, 211, 19, 3, 89, 
    49, 207, 101, 67, 151, 130, 223, 23, 
    189, 202, 178, 239, 253, 127, 204, 49, 
    76, 236, 82, 137, 232, 157, 65, 79, 
    96, 161, 176, 130, 161, 30, 47, 9, 
    189, 247, 61, 226, 248, 90, 107, 64, 
    0, 88, 131, 243, 133, 59, 113, 115, 
    17, 236, 33, 213, 12, 191, 111, 19, 
    251, 61, 103, 208, 57, 35, 148, 248, 
    47, 116, 65, 119, 249, 178, 143, 40, 
    189, 129, 8, 163, 204, 227, 230, 196, 
    205, 122, 151, 45, 187, 19, 227, 72, 
    247, 125, 111, 121, 140, 220, 6, 107, 
    77, 69, 10, 101, 21, 65, 149, 171, 
    255, 54, 101, 210, 139, 43, 150, 151, 
    212, 164, 45, 237, 146, 184, 95, 6, 
    160, 42, 8, 204, 46, 238, 254, 168, 
    208, 50, 156, 190, 106, 127, 34, 234, 
    68, 55, 79, 18, 4, 130, 53, 208, 
    181, 21, 175, 120, 25, 100, 192, 178, 
    161, 96, 81, 127, 96, 227, 210, 248, 
    68, 10, 196, 31, 9, 167, 150, 193, 
    0, 169, 126, 14, 124, 198, 144, 142, 
    240, 21, 224, 44, 245, 66, 146, 238, 
    6, 196, 154, 49, 200, 222, 109, 9, 
    210, 141, 192, 138, 8, 79, 114, 217, 
    68, 128, 249, 94, 53, 30, 27, 61, 
    52, 135, 106, 212, 70, 238, 30, 185, 
    10, 132, 146, 136, 117, 37, 251, 150, 
    180, 188, 247, 156, 236, 192, 108, 86
};
static const int gr_simd_wbp[32] = {
    4 << 4, 6 << 4, 0 << 4, 2 << 4, 7 << 4, 5 << 4, 3 << 4, 1 << 4, 
    15 << 4, 11 << 4, 12 << 4, 8 << 4, 9 << 4, 13 << 4, 10 << 4, 14 << 4, 
    17 << 4, 18 << 4, 23 << 4, 20 << 4, 22 << 4, 21 << 4, 16 << 4, 19 << 4, 
    30 << 4, 24 << 4, 25 << 4, 31 << 4, 27 << 4, 29 << 4, 28 << 4, 26 << 4
};
static const int gr_simd_pp[11] = {
    1, 6, 2, 3, 5, 7, 4, 1, 6, 2, 3
};


/* ===================== Luffa-512 ===================== */

static __device__ u32 gr_luffa_rotl(u32 x, int n) { return (x << n) | (x >> (32 - n)); }

static __device__ void gr_luffa_rotxor(u32 *v) {
    u32 t = v[7];
    v[7] = v[6]; v[6] = v[5]; v[5] = v[4];
    v[4] = v[3] ^ t; v[3] = v[2] ^ t; v[2] = v[1]; v[1] = v[0] ^ t; v[0] = t;
}

static __device__ void gr_luffa_block(u32 V[5][8], const u8 *data) {
    u32 M[8], a[8], b[8], tmp;
    int j, k;

    for (j = 0; j < 8; j++)
        M[j] = ((u32)data[4 * j] << 24) | ((u32)data[4 * j + 1] << 16) |
               ((u32)data[4 * j + 2] << 8) | (u32)data[4 * j + 3];

    for (j = 0; j < 8; j++)
        a[j] = V[0][j] ^ V[1][j] ^ V[2][j] ^ V[3][j] ^ V[4][j];
    tmp = a[7];
    a[7] = a[6]; a[6] = a[5]; a[5] = a[4]; a[4] = a[3] ^ tmp;
    a[3] = a[2] ^ tmp; a[2] = a[1]; a[1] = a[0] ^ tmp; a[0] = tmp;
    for (k = 0; k < 5; k++)
        for (j = 0; j < 8; j++) V[k][j] ^= a[j];

    for (j = 0; j < 8; j++) b[j] = V[0][j];
    gr_luffa_rotxor(b);
    for (j = 0; j < 8; j++) b[j] ^= V[1][j];
    gr_luffa_rotxor(V[1]); for (j = 0; j < 8; j++) V[1][j] ^= V[2][j];
    gr_luffa_rotxor(V[2]); for (j = 0; j < 8; j++) V[2][j] ^= V[3][j];
    gr_luffa_rotxor(V[3]); for (j = 0; j < 8; j++) V[3][j] ^= V[4][j];
    gr_luffa_rotxor(V[4]); for (j = 0; j < 8; j++) V[4][j] ^= V[0][j];
    for (j = 0; j < 8; j++) V[0][j] = b[j];
    gr_luffa_rotxor(V[0]); for (j = 0; j < 8; j++) V[0][j] ^= V[4][j];
    gr_luffa_rotxor(V[4]); for (j = 0; j < 8; j++) V[4][j] ^= V[3][j];
    gr_luffa_rotxor(V[3]); for (j = 0; j < 8; j++) V[3][j] ^= V[2][j];
    gr_luffa_rotxor(V[2]); for (j = 0; j < 8; j++) V[2][j] ^= V[1][j];
    gr_luffa_rotxor(V[1]); for (j = 0; j < 8; j++) V[1][j] ^= b[j];

    for (j = 0; j < 8; j++) V[0][j] ^= M[j];
    gr_luffa_rotxor(M); for (j = 0; j < 8; j++) V[1][j] ^= M[j];
    gr_luffa_rotxor(M); for (j = 0; j < 8; j++) V[2][j] ^= M[j];
    gr_luffa_rotxor(M); for (j = 0; j < 8; j++) V[3][j] ^= M[j];
    gr_luffa_rotxor(M); for (j = 0; j < 8; j++) V[4][j] ^= M[j];

    for (j = 4; j < 8; j++) {
        V[1][j] = gr_luffa_rotl(V[1][j], 1);
        V[2][j] = gr_luffa_rotl(V[2][j], 2);
        V[3][j] = gr_luffa_rotl(V[3][j], 3);
        V[4][j] = gr_luffa_rotl(V[4][j], 4);
    }

    for (k = 0; k < 5; k++) {
        u32 *x = V[k];
        int r;
        for (r = 0; r < 8; r++) {
            tmp = x[0];
            x[0] |= x[1]; x[2] ^= x[3]; x[1] = ~x[1]; x[0] ^= x[3]; x[3] &= tmp;
            x[1] ^= x[3]; x[3] ^= x[2]; x[2] &= x[0]; x[0] = ~x[0]; x[2] ^= x[1];
            x[1] |= x[3]; tmp ^= x[1]; x[3] ^= x[2]; x[2] &= x[1]; x[1] ^= x[0]; x[0] = tmp;
            tmp = x[5];
            x[5] |= x[6]; x[7] ^= x[4]; x[6] = ~x[6]; x[5] ^= x[4]; x[4] &= tmp;
            x[6] ^= x[4]; x[4] ^= x[7]; x[7] &= x[5]; x[5] = ~x[5]; x[7] ^= x[6];
            x[6] |= x[4]; tmp ^= x[6]; x[4] ^= x[7]; x[7] &= x[6]; x[6] ^= x[5]; x[5] = tmp;
            x[4] ^= x[0];
            x[0] = gr_luffa_rotl(x[0], 2) ^ x[4];
            x[4] = gr_luffa_rotl(x[4], 14) ^ x[0];
            x[0] = gr_luffa_rotl(x[0], 10) ^ x[4];
            x[4] = gr_luffa_rotl(x[4], 1);
            x[5] ^= x[1];
            x[1] = gr_luffa_rotl(x[1], 2) ^ x[5];
            x[5] = gr_luffa_rotl(x[5], 14) ^ x[1];
            x[1] = gr_luffa_rotl(x[1], 10) ^ x[5];
            x[5] = gr_luffa_rotl(x[5], 1);
            x[6] ^= x[2];
            x[2] = gr_luffa_rotl(x[2], 2) ^ x[6];
            x[6] = gr_luffa_rotl(x[6], 14) ^ x[2];
            x[2] = gr_luffa_rotl(x[2], 10) ^ x[6];
            x[6] = gr_luffa_rotl(x[6], 1);
            x[7] ^= x[3];
            x[3] = gr_luffa_rotl(x[3], 2) ^ x[7];
            x[7] = gr_luffa_rotl(x[7], 14) ^ x[3];
            x[3] = gr_luffa_rotl(x[3], 10) ^ x[7];
            x[7] = gr_luffa_rotl(x[7], 1);
            x[0] ^= gr_luffa_rc[2 * k][r];
            x[4] ^= gr_luffa_rc[2 * k + 1][r];
        }
    }
}

static __device__ void gr_luffa_out(u32 V[5][8], u8 *out) {
    int j;
    for (j = 0; j < 8; j++) {
        u32 v = V[0][j] ^ V[1][j] ^ V[2][j] ^ V[3][j] ^ V[4][j];
        out[4 * j] = (u8)(v >> 24);
        out[4 * j + 1] = (u8)(v >> 16);
        out[4 * j + 2] = (u8)(v >> 8);
        out[4 * j + 3] = (u8)v;
    }
}

static __device__ void gr_luffa512(const u8 *in, u32 len, u8 out[64]) {
    u32 V[5][8];
    u8 blk[32];
    u32 pos = 0, rem, i;
    int k, j;

    for (k = 0; k < 5; k++)
        for (j = 0; j < 8; j++) V[k][j] = gr_luffa_iv[k * 8 + j];

    while (len - pos >= 32) {
        gr_luffa_block(V, in + pos);
        pos += 32;
    }
    rem = len - pos;
    for (i = 0; i < rem; i++) blk[i] = in[pos + i];
    for (i = rem; i < 32; i++) blk[i] = 0;
    blk[rem] = 0x80;
    gr_luffa_block(V, blk);
    for (i = 0; i < 32; i++) blk[i] = 0;
    gr_luffa_block(V, blk);
    gr_luffa_out(V, out);
    gr_luffa_block(V, blk);
    gr_luffa_out(V, out + 32);
}

/* ===================== SHAvite-512 ===================== */

static __device__ u32 gr_shavite_le32(const u8 *p) {
    return (u32)p[0] | ((u32)p[1] << 8) | ((u32)p[2] << 16) | ((u32)p[3] << 24);
}
static __device__ void gr_shavite_putle(u8 *p, u32 v) {
    p[0] = (u8)v; p[1] = (u8)(v >> 8); p[2] = (u8)(v >> 16); p[3] = (u8)(v >> 24);
}

static __device__ void gr_shavite_f4(u32 x0, u32 x1, u32 x2, u32 x3,
                                     u32 *t0, u32 *t1, u32 *t2, u32 *t3) {
    const u32 *A0 = gr_shavite_aes[0];
    const u32 *A1 = gr_shavite_aes[1];
    const u32 *A2 = gr_shavite_aes[2];
    const u32 *A3 = gr_shavite_aes[3];
    *t0 = A0[x0 & 0xFF] ^ A1[(x1 >> 8) & 0xFF] ^ A2[(x2 >> 16) & 0xFF] ^ A3[x3 >> 24];
    *t1 = A0[x1 & 0xFF] ^ A1[(x2 >> 8) & 0xFF] ^ A2[(x3 >> 16) & 0xFF] ^ A3[x0 >> 24];
    *t2 = A0[x2 & 0xFF] ^ A1[(x3 >> 8) & 0xFF] ^ A2[(x0 >> 16) & 0xFF] ^ A3[x1 >> 24];
    *t3 = A0[x3 & 0xFF] ^ A1[(x0 >> 8) & 0xFF] ^ A2[(x1 >> 16) & 0xFF] ^ A3[x2 >> 24];
}

#define GR_SHAVITE_MIX4(a0, a1, a2, a3, o0, o1, o2, o3) do { \
    u32 _a = (a0) ^ rk[u + 0]; \
    u32 _b = (a1) ^ rk[u + 1]; \
    u32 _c = (a2) ^ rk[u + 2]; \
    u32 _d = (a3) ^ rk[u + 3]; \
    u += 4; \
    gr_shavite_f4(_a, _b, _c, _d, &_a, &_b, &_c, &_d); \
    _a ^= rk[u + 0]; _b ^= rk[u + 1]; _c ^= rk[u + 2]; _d ^= rk[u + 3]; u += 4; \
    gr_shavite_f4(_a, _b, _c, _d, &_a, &_b, &_c, &_d); \
    _a ^= rk[u + 0]; _b ^= rk[u + 1]; _c ^= rk[u + 2]; _d ^= rk[u + 3]; u += 4; \
    gr_shavite_f4(_a, _b, _c, _d, &_a, &_b, &_c, &_d); \
    _a ^= rk[u + 0]; _b ^= rk[u + 1]; _c ^= rk[u + 2]; _d ^= rk[u + 3]; u += 4; \
    gr_shavite_f4(_a, _b, _c, _d, &_a, &_b, &_c, &_d); \
    (o0) = _a; (o1) = _b; (o2) = _c; (o3) = _d; \
} while (0)

static __device__ void gr_shavite_process(u32 *s, const u8 *data, u32 cnt0, u32 cnt1, u32 cnt2) {
    u32 rk[448];
    u32 u, t0, t1, t2, t3;
    u32 p0, p1, p2, p3, p4, p5, p6, p7, p8, p9, pA, pB, pC, pD, pE, pF;
    int si, r;

    for (u = 0; u < 32; u += 4) {
        rk[u + 0] = gr_shavite_le32(data + (u << 2) + 0);
        rk[u + 1] = gr_shavite_le32(data + (u << 2) + 4);
        rk[u + 2] = gr_shavite_le32(data + (u << 2) + 8);
        rk[u + 3] = gr_shavite_le32(data + (u << 2) + 12);
    }

    for (;;) {
        for (si = 0; si < 4; si++) {
            u32 x0, x1, x2, x3;
            x0 = rk[u - 31]; x1 = rk[u - 30]; x2 = rk[u - 29]; x3 = rk[u - 32];
            gr_shavite_f4(x0, x1, x2, x3, &t0, &t1, &t2, &t3);
            rk[u + 0] = t0 ^ rk[u - 4];
            rk[u + 1] = t1 ^ rk[u - 3];
            rk[u + 2] = t2 ^ rk[u - 2];
            rk[u + 3] = t3 ^ rk[u - 1];
            if (u == 32) {
                rk[32] ^= cnt0; rk[33] ^= cnt1; rk[34] ^= cnt2; rk[35] ^= 0xFFFFFFFFu;
            } else if (u == 440) {
                rk[440] ^= cnt1; rk[441] ^= cnt0; rk[443] ^= ~cnt2;
            }
            u += 4;

            x0 = rk[u - 31]; x1 = rk[u - 30]; x2 = rk[u - 29]; x3 = rk[u - 32];
            gr_shavite_f4(x0, x1, x2, x3, &t0, &t1, &t2, &t3);
            rk[u + 0] = t0 ^ rk[u - 4];
            rk[u + 1] = t1 ^ rk[u - 3];
            rk[u + 2] = t2 ^ rk[u - 2];
            rk[u + 3] = t3 ^ rk[u - 1];
            if (u == 164) {
                rk[165] ^= cnt2; rk[166] ^= cnt1; rk[167] ^= ~cnt0;
            } else if (u == 316) {
                rk[316] ^= cnt2; rk[318] ^= cnt0; rk[319] ^= ~cnt1;
            }
            u += 4;
        }
        if (u == 448) break;
        for (si = 0; si < 8; si++) {
            rk[u + 0] = rk[u - 32] ^ rk[u - 7];
            rk[u + 1] = rk[u - 31] ^ rk[u - 6];
            rk[u + 2] = rk[u - 30] ^ rk[u - 5];
            rk[u + 3] = rk[u - 29] ^ rk[u - 4];
            u += 4;
        }
    }

    p0 = s[0x0]; p1 = s[0x1]; p2 = s[0x2]; p3 = s[0x3];
    p4 = s[0x4]; p5 = s[0x5]; p6 = s[0x6]; p7 = s[0x7];
    p8 = s[0x8]; p9 = s[0x9]; pA = s[0xA]; pB = s[0xB];
    pC = s[0xC]; pD = s[0xD]; pE = s[0xE]; pF = s[0xF];
    u = 0;
    for (r = 0; r < 14; r++) {
        u32 tmp;
        GR_SHAVITE_MIX4(p4, p5, p6, p7, t0, t1, t2, t3);
        p0 ^= t0; p1 ^= t1; p2 ^= t2; p3 ^= t3;
        GR_SHAVITE_MIX4(pC, pD, pE, pF, t0, t1, t2, t3);
        p8 ^= t0; p9 ^= t1; pA ^= t2; pB ^= t3;

        tmp = pC; pC = p8; p8 = p4; p4 = p0; p0 = tmp;
        tmp = pD; pD = p9; p9 = p5; p5 = p1; p1 = tmp;
        tmp = pE; pE = pA; pA = p6; p6 = p2; p2 = tmp;
        tmp = pF; pF = pB; pB = p7; p7 = p3; p3 = tmp;
    }
    s[0x0] ^= p0; s[0x1] ^= p1; s[0x2] ^= p2; s[0x3] ^= p3;
    s[0x4] ^= p4; s[0x5] ^= p5; s[0x6] ^= p6; s[0x7] ^= p7;
    s[0x8] ^= p8; s[0x9] ^= p9; s[0xA] ^= pA; s[0xB] ^= pB;
    s[0xC] ^= pC; s[0xD] ^= pD; s[0xE] ^= pE; s[0xF] ^= pF;
}
#undef GR_SHAVITE_MIX4

static __device__ void gr_shavite512(const u8 *in, u32 len, u8 out[64]) {
    u32 s[16];
    u8 buf[128];
    u32 full = len >> 7;
    u32 rem = len & 127;
    u32 k, i, cnt0, cnt1, cnt2;
    u64 bc, bitLen;

    for (i = 0; i < 16; i++) s[i] = gr_shavite_iv[i];

    for (k = 0; k < full; k++) {
        bitLen = ((u64)(k + 1)) << 10;
        cnt0 = (u32)bitLen;
        cnt1 = (u32)(bitLen >> 32);
        cnt2 = (u32)(((u64)(k + 1)) >> 54);
        gr_shavite_process(s, in + (k << 7), cnt0, cnt1, cnt2);
    }

    for (i = 0; i < rem; i++) buf[i] = in[(full << 7) + i];
    bc = (u64)full;
    bitLen = (bc << 10) + ((u64)rem << 3);
    cnt0 = (u32)bitLen;
    cnt1 = (u32)(bitLen >> 32);
    cnt2 = (u32)(bc >> 54);

    if (rem == 0) {
        buf[0] = 0x80;
        for (i = 1; i < 110; i++) buf[i] = 0;
        cnt0 = 0; cnt1 = 0; cnt2 = 0;
    } else if (rem < 110) {
        buf[rem] = 0x80;
        for (i = rem + 1; i < 110; i++) buf[i] = 0;
    } else {
        buf[rem] = 0x80;
        for (i = rem + 1; i < 128; i++) buf[i] = 0;
        gr_shavite_process(s, buf, cnt0, cnt1, cnt2);
        for (i = 0; i < 110; i++) buf[i] = 0;
        cnt0 = 0; cnt1 = 0; cnt2 = 0;
    }

    gr_shavite_putle(buf + 110, (u32)bitLen);
    gr_shavite_putle(buf + 114, (u32)(bitLen >> 32));
    gr_shavite_putle(buf + 118, (u32)(bc >> 54));
    buf[122] = 0; buf[123] = 0; buf[124] = 0; buf[125] = 0;
    buf[126] = (u8)(64 << 3);
    buf[127] = (u8)(64 >> 5);
    gr_shavite_process(s, buf, cnt0, cnt1, cnt2);

    for (i = 0; i < 16; i++) gr_shavite_putle(out + (i << 2), s[i]);
}

/* ===================== SIMD-512 ===================== */

static __device__ u32 gr_simd_rotl(u32 x, int n) { return (x << n) | (x >> (32 - n)); }
static __device__ u32 gr_simd_le32(const u8 *p) {
    return (u32)p[0] | ((u32)p[1] << 8) | ((u32)p[2] << 16) | ((u32)p[3] << 24);
}
static __device__ void gr_simd_putle(u8 *p, u32 v) {
    p[0] = (u8)v; p[1] = (u8)(v >> 8); p[2] = (u8)(v >> 16); p[3] = (u8)(v >> 24);
}
/* arithmetic right shift of a 32-bit value, returned as u32 bit pattern */
static __device__ u32 gr_simd_asr(u32 v, int n) {
    u32 r = v >> n;
    if (v & 0x80000000u) r |= (0xFFFFFFFFu << (32 - n));
    return r;
}
/* t = ((n * a) & 0xFFFF) + ((n * a) >> 16) with signed int32 semantics */
static __device__ u32 gr_simd_tmul(u32 n, u32 a) {
    u32 prod = n * a;
    u32 hi = prod >> 16;
    if (prod & 0x80000000u) hi |= 0xFFFF0000u;
    return (prod & 0xFFFFu) + hi;
}
static __device__ u32 gr_simd_reduce(u32 qv, u32 yoff) {
    u32 tq = qv + yoff;
    tq = (tq & 0xFFFFu) + gr_simd_asr(tq, 16);
    tq = (tq & 0xFFu) - gr_simd_asr(tq, 8);
    tq = (tq & 0xFFu) - gr_simd_asr(tq, 8);
    if ((int)tq <= 128) return tq;
    return tq - 257u;
}
static __device__ u32 gr_simd_reds1(u32 v) { return (v & 0xFFu) - (v >> 8); }

static __device__ void gr_simd_fft4(const u8 *x, int i0, int i1, int i2, int i3, u32 *d) {
    u32 x0 = x[i0], x1 = x[i1], x2 = x[i2], x3 = x[i3];
    u32 a0 = x0 + x2;
    u32 a1 = x0 + (x2 << 4);
    u32 a2 = x0 - x2;
    u32 a3 = x0 - (x2 << 4);
    u32 b0 = x1 + x3;
    u32 b1 = gr_simd_reds1((x1 << 2) + (x3 << 6));
    u32 b2 = (x1 << 4) - (x3 << 4);
    u32 b3 = gr_simd_reds1((x1 << 6) + (x3 << 2));
    d[0] = a0 + b0;
    d[1] = a1 + b1;
    d[2] = a2 + b2;
    d[3] = a3 + b3;
    d[4] = a0 - b0;
    d[5] = a1 - b1;
    d[6] = a2 - b2;
    d[7] = a3 - b3;
}

static __device__ void gr_simd_fft64(const u8 *x, int xb, int xs, u32 *q, int qoff) {
    int xd = xs << 1;
    u32 d1[8], d2[8];
    int base, j, i;

    for (base = 0; base < 2; base++) {
        int b = xb + base * xs;
        int o = qoff + base * 32;
        gr_simd_fft4(x, b + 0 * xd, b + 4 * xd, b + 8 * xd, b + 12 * xd, d1);
        gr_simd_fft4(x, b + 2 * xd, b + 6 * xd, b + 10 * xd, b + 14 * xd, d2);
        for (j = 0; j < 8; j++) {
            u32 t = d2[j] << j;
            q[o + j] = d1[j] + t;
            q[o + 8 + j] = d1[j] - t;
        }
        gr_simd_fft4(x, b + 1 * xd, b + 5 * xd, b + 9 * xd, b + 13 * xd, d1);
        gr_simd_fft4(x, b + 3 * xd, b + 7 * xd, b + 11 * xd, b + 15 * xd, d2);
        for (j = 0; j < 8; j++) {
            u32 t = d2[j] << j;
            q[o + 16 + j] = d1[j] + t;
            q[o + 24 + j] = d1[j] - t;
        }
        {
            u32 m = q[o], n = q[o + 16];
            q[o] = m + n;
            q[o + 16] = m - n;
            for (i = 1; i < 16; i++) {
                m = q[o + i]; n = q[o + i + 16];
                u32 t = gr_simd_tmul(n, gr_simd_alpha[8 * i]);
                q[o + i] = m + t;
                q[o + i + 16] = m - t;
            }
        }
    }
    {
        u32 m = q[qoff], n = q[qoff + 32];
        q[qoff] = m + n;
        q[qoff + 32] = m - n;
        for (i = 1; i < 32; i++) {
            m = q[qoff + i]; n = q[qoff + i + 32];
            u32 t = gr_simd_tmul(n, gr_simd_alpha[4 * i]);
            q[qoff + i] = m + t;
            q[qoff + i + 32] = m - t;
        }
    }
}

static __device__ void gr_simd_mkw(u32 *w, const u32 *q, int stage) {
    int u, k;
    int wb = stage * 8;
    u32 mul = (stage < 2) ? 185u : 233u;
    int loff, hoff;
    if (stage == 0 || stage == 1) { loff = 0; hoff = 1; }
    else if (stage == 2) { loff = -256; hoff = -128; }
    else { loff = -383; hoff = -255; }
    for (u = 0; u < 64; u += 8) {
        int v = gr_simd_wbp[(u >> 3) + wb];
        for (k = 0; k < 8; k++) {
            u32 a = q[v + 2 * k + loff];
            u32 b = q[v + 2 * k + hoff];
            w[u + k] = ((a * mul) & 0xFFFFu) | (((b * mul) & 0xFFFFu) << 16);
        }
    }
}

static __device__ void gr_simd_oneround(u32 *state, const u32 *w, u32 *tA,
                                        int isp, int p0, int p1, int p2, int p3) {
    int rots[4];
    int sr, i;
    rots[0] = p0; rots[1] = p1; rots[2] = p2; rots[3] = p3;
    for (sr = 0; sr < 8; sr++) {
        int rotA = rots[sr & 3];
        int rotB = rots[(sr + 1) & 3];
        int pp = gr_simd_pp[isp + sr];
        int woff = sr * 8;
        for (i = 0; i < 8; i++) tA[i] = gr_simd_rotl(state[i], rotA);
        for (i = 0; i < 8; i++) {
            u32 a = state[i], b = state[8 + i], c = state[16 + i], d = state[24 + i];
            u32 f;
            if (sr < 4) f = ((b ^ c) & a) ^ c;
            else f = (a & b) | ((a | b) & c);
            u32 tmp = d + w[woff + i] + f;
            state[i] = gr_simd_rotl(tmp, rotB) + tA[pp ^ i];
            state[24 + i] = c;
            state[16 + i] = b;
            state[8 + i] = tA[i];
        }
    }
}

static __device__ void gr_simd_final_round(u32 *state, const u32 *tmpState, u32 *tA,
                                           int rotA, int rotB, int pp, int toff) {
    int i;
    for (i = 0; i < 8; i++) tA[i] = gr_simd_rotl(state[i], rotA);
    for (i = 0; i < 8; i++) {
        u32 a = state[i], b = state[8 + i], c = state[16 + i], d = state[24 + i];
        u32 tmp = d + tmpState[toff + i] + (((b ^ c) & a) ^ c);
        state[i] = gr_simd_rotl(tmp, rotB) + tA[pp ^ i];
        state[24 + i] = c;
        state[16 + i] = b;
        state[8 + i] = tA[i];
    }
}

static __device__ void gr_simd_compress(u32 *state, const u8 *x, int last) {
    u32 q[256], w[64], tA[8], tmpState[32];
    int i;

    gr_simd_fft64(x, 0, 4, q, 0);
    gr_simd_fft64(x, 2, 4, q, 64);
    gr_simd_fft64(x, 1, 4, q, 128);
    gr_simd_fft64(x, 3, 4, q, 192);

    {
        u32 m = q[0], n = q[64];
        q[0] = m + n; q[64] = m - n;
    }
    for (i = 1; i < 64; i++) {
        u32 m = q[i], n = q[i + 64];
        u32 t = gr_simd_tmul(n, gr_simd_alpha[2 * i]);
        q[i] = m + t; q[i + 64] = m - t;
    }
    {
        u32 m = q[128], n = q[192];
        q[128] = m + n; q[192] = m - n;
    }
    for (i = 1; i < 64; i++) {
        u32 m = q[128 + i], n = q[192 + i];
        u32 t = gr_simd_tmul(n, gr_simd_alpha[2 * i]);
        q[128 + i] = m + t; q[192 + i] = m - t;
    }
    {
        u32 m = q[0], n = q[128];
        q[0] = m + n; q[128] = m - n;
    }
    for (i = 1; i < 128; i++) {
        u32 m = q[i], n = q[i + 128];
        u32 t = gr_simd_tmul(n, gr_simd_alpha[i]);
        q[i] = m + t; q[i + 128] = m - t;
    }

    if (last) {
        for (i = 0; i < 256; i++) q[i] = gr_simd_reduce(q[i], gr_simd_yoffF[i]);
    } else {
        for (i = 0; i < 256; i++) q[i] = gr_simd_reduce(q[i], gr_simd_yoffN[i]);
    }

    for (i = 0; i < 32; i++) tmpState[i] = state[i];
    for (i = 0; i < 32; i++) state[i] ^= gr_simd_le32(x + 4 * i);

    gr_simd_mkw(w, q, 0);
    gr_simd_oneround(state, w, tA, 0, 3, 23, 17, 27);
    gr_simd_mkw(w, q, 1);
    gr_simd_oneround(state, w, tA, 1, 28, 19, 22, 7);
    gr_simd_mkw(w, q, 2);
    gr_simd_oneround(state, w, tA, 2, 29, 9, 15, 5);
    gr_simd_mkw(w, q, 3);
    gr_simd_oneround(state, w, tA, 3, 4, 13, 10, 25);

    gr_simd_final_round(state, tmpState, tA, 4, 13, 5, 0);
    gr_simd_final_round(state, tmpState, tA, 13, 10, 7, 8);
    gr_simd_final_round(state, tmpState, tA, 10, 25, 4, 16);
    gr_simd_final_round(state, tmpState, tA, 25, 4, 1, 24);
}

static __device__ void gr_simd512(const u8 *in, u32 len, u8 out[64]) {
    u32 state[32];
    u8 buf[128];
    u32 full = len >> 7;
    u32 ptr = len & 127;
    u32 k, i;
    u64 count;

    for (i = 0; i < 32; i++) state[i] = gr_simd_iv[i];

    for (k = 0; k < full; k++)
        gr_simd_compress(state, in + (k << 7), 0);

    for (i = 0; i < ptr; i++) buf[i] = in[(full << 7) + i];
    if (ptr != 0) {
        for (i = ptr; i < 128; i++) buf[i] = 0;
        gr_simd_compress(state, buf, 0);
    }

    count = (((u64)full) << 10) + ((u64)ptr << 3);
    gr_simd_putle(buf, (u32)count);
    gr_simd_putle(buf + 4, (u32)(count >> 32));
    for (i = 8; i < 128; i++) buf[i] = 0;
    gr_simd_compress(state, buf, 1);

    for (i = 0; i < 16; i++) gr_simd_putle(out + (i << 2), state[i]);
}
/* gr_c.cuh - portable CUDA device C/C++ port of ECHO-512, HAMSI-512 and FUGUE-512.
 * Self-contained: no includes, no CUDA intrinsics, no dynamic allocation.
 * Usable both under NVRTC (device code) and host C++ (with `#define __device__`).
 */
#ifndef GR_C_CUH
#define GR_C_CUH

typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
typedef unsigned long long u64;

/* ====================================================================== */
/* ECHO-512                                                               */
/* ====================================================================== */

#define GR_ECHO_FIRSTBITS 0xfefefefefefefefeULL
#define GR_ECHO_LASTBIT   0x0101010101010101ULL

__device__ static inline void gr_echo_transform(u64 s[32], const u8 *blk, u64 counter)
{
    static const u32 T[4][256] = {
        {
            0xa56363c6u, 0x847c7cf8u, 0x997777eeu, 0x8d7b7bf6u, 0x0df2f2ffu, 0xbd6b6bd6u, 0xb16f6fdeu, 0x54c5c591u,
            0x50303060u, 0x03010102u, 0xa96767ceu, 0x7d2b2b56u, 0x19fefee7u, 0x62d7d7b5u, 0xe6abab4du, 0x9a7676ecu,
            0x45caca8fu, 0x9d82821fu, 0x40c9c989u, 0x877d7dfau, 0x15fafaefu, 0xeb5959b2u, 0xc947478eu, 0x0bf0f0fbu,
            0xecadad41u, 0x67d4d4b3u, 0xfda2a25fu, 0xeaafaf45u, 0xbf9c9c23u, 0xf7a4a453u, 0x967272e4u, 0x5bc0c09bu,
            0xc2b7b775u, 0x1cfdfde1u, 0xae93933du, 0x6a26264cu, 0x5a36366cu, 0x413f3f7eu, 0x02f7f7f5u, 0x4fcccc83u,
            0x5c343468u, 0xf4a5a551u, 0x34e5e5d1u, 0x08f1f1f9u, 0x937171e2u, 0x73d8d8abu, 0x53313162u, 0x3f15152au,
            0x0c040408u, 0x52c7c795u, 0x65232346u, 0x5ec3c39du, 0x28181830u, 0xa1969637u, 0x0f05050au, 0xb59a9a2fu,
            0x0907070eu, 0x36121224u, 0x9b80801bu, 0x3de2e2dfu, 0x26ebebcdu, 0x6927274eu, 0xcdb2b27fu, 0x9f7575eau,
            0x1b090912u, 0x9e83831du, 0x742c2c58u, 0x2e1a1a34u, 0x2d1b1b36u, 0xb26e6edcu, 0xee5a5ab4u, 0xfba0a05bu,
            0xf65252a4u, 0x4d3b3b76u, 0x61d6d6b7u, 0xceb3b37du, 0x7b292952u, 0x3ee3e3ddu, 0x712f2f5eu, 0x97848413u,
            0xf55353a6u, 0x68d1d1b9u, 0x00000000u, 0x2cededc1u, 0x60202040u, 0x1ffcfce3u, 0xc8b1b179u, 0xed5b5bb6u,
            0xbe6a6ad4u, 0x46cbcb8du, 0xd9bebe67u, 0x4b393972u, 0xde4a4a94u, 0xd44c4c98u, 0xe85858b0u, 0x4acfcf85u,
            0x6bd0d0bbu, 0x2aefefc5u, 0xe5aaaa4fu, 0x16fbfbedu, 0xc5434386u, 0xd74d4d9au, 0x55333366u, 0x94858511u,
            0xcf45458au, 0x10f9f9e9u, 0x06020204u, 0x817f7ffeu, 0xf05050a0u, 0x443c3c78u, 0xba9f9f25u, 0xe3a8a84bu,
            0xf35151a2u, 0xfea3a35du, 0xc0404080u, 0x8a8f8f05u, 0xad92923fu, 0xbc9d9d21u, 0x48383870u, 0x04f5f5f1u,
            0xdfbcbc63u, 0xc1b6b677u, 0x75dadaafu, 0x63212142u, 0x30101020u, 0x1affffe5u, 0x0ef3f3fdu, 0x6dd2d2bfu,
            0x4ccdcd81u, 0x140c0c18u, 0x35131326u, 0x2fececc3u, 0xe15f5fbeu, 0xa2979735u, 0xcc444488u, 0x3917172eu,
            0x57c4c493u, 0xf2a7a755u, 0x827e7efcu, 0x473d3d7au, 0xac6464c8u, 0xe75d5dbau, 0x2b191932u, 0x957373e6u,
            0xa06060c0u, 0x98818119u, 0xd14f4f9eu, 0x7fdcdca3u, 0x66222244u, 0x7e2a2a54u, 0xab90903bu, 0x8388880bu,
            0xca46468cu, 0x29eeeec7u, 0xd3b8b86bu, 0x3c141428u, 0x79dedea7u, 0xe25e5ebcu, 0x1d0b0b16u, 0x76dbdbadu,
            0x3be0e0dbu, 0x56323264u, 0x4e3a3a74u, 0x1e0a0a14u, 0xdb494992u, 0x0a06060cu, 0x6c242448u, 0xe45c5cb8u,
            0x5dc2c29fu, 0x6ed3d3bdu, 0xefacac43u, 0xa66262c4u, 0xa8919139u, 0xa4959531u, 0x37e4e4d3u, 0x8b7979f2u,
            0x32e7e7d5u, 0x43c8c88bu, 0x5937376eu, 0xb76d6ddau, 0x8c8d8d01u, 0x64d5d5b1u, 0xd24e4e9cu, 0xe0a9a949u,
            0xb46c6cd8u, 0xfa5656acu, 0x07f4f4f3u, 0x25eaeacfu, 0xaf6565cau, 0x8e7a7af4u, 0xe9aeae47u, 0x18080810u,
            0xd5baba6fu, 0x887878f0u, 0x6f25254au, 0x722e2e5cu, 0x241c1c38u, 0xf1a6a657u, 0xc7b4b473u, 0x51c6c697u,
            0x23e8e8cbu, 0x7cdddda1u, 0x9c7474e8u, 0x211f1f3eu, 0xdd4b4b96u, 0xdcbdbd61u, 0x868b8b0du, 0x858a8a0fu,
            0x907070e0u, 0x423e3e7cu, 0xc4b5b571u, 0xaa6666ccu, 0xd8484890u, 0x05030306u, 0x01f6f6f7u, 0x120e0e1cu,
            0xa36161c2u, 0x5f35356au, 0xf95757aeu, 0xd0b9b969u, 0x91868617u, 0x58c1c199u, 0x271d1d3au, 0xb99e9e27u,
            0x38e1e1d9u, 0x13f8f8ebu, 0xb398982bu, 0x33111122u, 0xbb6969d2u, 0x70d9d9a9u, 0x898e8e07u, 0xa7949433u,
            0xb69b9b2du, 0x221e1e3cu, 0x92878715u, 0x20e9e9c9u, 0x49cece87u, 0xff5555aau, 0x78282850u, 0x7adfdfa5u,
            0x8f8c8c03u, 0xf8a1a159u, 0x80898909u, 0x170d0d1au, 0xdabfbf65u, 0x31e6e6d7u, 0xc6424284u, 0xb86868d0u,
            0xc3414182u, 0xb0999929u, 0x772d2d5au, 0x110f0f1eu, 0xcbb0b07bu, 0xfc5454a8u, 0xd6bbbb6du, 0x3a16162cu,
        },
        {
            0x6363c6a5u, 0x7c7cf884u, 0x7777ee99u, 0x7b7bf68du, 0xf2f2ff0du, 0x6b6bd6bdu, 0x6f6fdeb1u, 0xc5c59154u,
            0x30306050u, 0x01010203u, 0x6767cea9u, 0x2b2b567du, 0xfefee719u, 0xd7d7b562u, 0xabab4de6u, 0x7676ec9au,
            0xcaca8f45u, 0x82821f9du, 0xc9c98940u, 0x7d7dfa87u, 0xfafaef15u, 0x5959b2ebu, 0x47478ec9u, 0xf0f0fb0bu,
            0xadad41ecu, 0xd4d4b367u, 0xa2a25ffdu, 0xafaf45eau, 0x9c9c23bfu, 0xa4a453f7u, 0x7272e496u, 0xc0c09b5bu,
            0xb7b775c2u, 0xfdfde11cu, 0x93933daeu, 0x26264c6au, 0x36366c5au, 0x3f3f7e41u, 0xf7f7f502u, 0xcccc834fu,
            0x3434685cu, 0xa5a551f4u, 0xe5e5d134u, 0xf1f1f908u, 0x7171e293u, 0xd8d8ab73u, 0x31316253u, 0x15152a3fu,
            0x0404080cu, 0xc7c79552u, 0x23234665u, 0xc3c39d5eu, 0x18183028u, 0x969637a1u, 0x05050a0fu, 0x9a9a2fb5u,
            0x07070e09u, 0x12122436u, 0x80801b9bu, 0xe2e2df3du, 0xebebcd26u, 0x27274e69u, 0xb2b27fcdu, 0x7575ea9fu,
            0x0909121bu, 0x83831d9eu, 0x2c2c5874u, 0x1a1a342eu, 0x1b1b362du, 0x6e6edcb2u, 0x5a5ab4eeu, 0xa0a05bfbu,
            0x5252a4f6u, 0x3b3b764du, 0xd6d6b761u, 0xb3b37dceu, 0x2929527bu, 0xe3e3dd3eu, 0x2f2f5e71u, 0x84841397u,
            0x5353a6f5u, 0xd1d1b968u, 0x00000000u, 0xededc12cu, 0x20204060u, 0xfcfce31fu, 0xb1b179c8u, 0x5b5bb6edu,
            0x6a6ad4beu, 0xcbcb8d46u, 0xbebe67d9u, 0x3939724bu, 0x4a4a94deu, 0x4c4c98d4u, 0x5858b0e8u, 0xcfcf854au,
            0xd0d0bb6bu, 0xefefc52au, 0xaaaa4fe5u, 0xfbfbed16u, 0x434386c5u, 0x4d4d9ad7u, 0x33336655u, 0x85851194u,
            0x45458acfu, 0xf9f9e910u, 0x02020406u, 0x7f7ffe81u, 0x5050a0f0u, 0x3c3c7844u, 0x9f9f25bau, 0xa8a84be3u,
            0x5151a2f3u, 0xa3a35dfeu, 0x404080c0u, 0x8f8f058au, 0x92923fadu, 0x9d9d21bcu, 0x38387048u, 0xf5f5f104u,
            0xbcbc63dfu, 0xb6b677c1u, 0xdadaaf75u, 0x21214263u, 0x10102030u, 0xffffe51au, 0xf3f3fd0eu, 0xd2d2bf6du,
            0xcdcd814cu, 0x0c0c1814u, 0x13132635u, 0xececc32fu, 0x5f5fbee1u, 0x979735a2u, 0x444488ccu, 0x17172e39u,
            0xc4c49357u, 0xa7a755f2u, 0x7e7efc82u, 0x3d3d7a47u, 0x6464c8acu, 0x5d5dbae7u, 0x1919322bu, 0x7373e695u,
            0x6060c0a0u, 0x81811998u, 0x4f4f9ed1u, 0xdcdca37fu, 0x22224466u, 0x2a2a547eu, 0x90903babu, 0x88880b83u,
            0x46468ccau, 0xeeeec729u, 0xb8b86bd3u, 0x1414283cu, 0xdedea779u, 0x5e5ebce2u, 0x0b0b161du, 0xdbdbad76u,
            0xe0e0db3bu, 0x32326456u, 0x3a3a744eu, 0x0a0a141eu, 0x494992dbu, 0x06060c0au, 0x2424486cu, 0x5c5cb8e4u,
            0xc2c29f5du, 0xd3d3bd6eu, 0xacac43efu, 0x6262c4a6u, 0x919139a8u, 0x959531a4u, 0xe4e4d337u, 0x7979f28bu,
            0xe7e7d532u, 0xc8c88b43u, 0x37376e59u, 0x6d6ddab7u, 0x8d8d018cu, 0xd5d5b164u, 0x4e4e9cd2u, 0xa9a949e0u,
            0x6c6cd8b4u, 0x5656acfau, 0xf4f4f307u, 0xeaeacf25u, 0x6565caafu, 0x7a7af48eu, 0xaeae47e9u, 0x08081018u,
            0xbaba6fd5u, 0x7878f088u, 0x25254a6fu, 0x2e2e5c72u, 0x1c1c3824u, 0xa6a657f1u, 0xb4b473c7u, 0xc6c69751u,
            0xe8e8cb23u, 0xdddda17cu, 0x7474e89cu, 0x1f1f3e21u, 0x4b4b96ddu, 0xbdbd61dcu, 0x8b8b0d86u, 0x8a8a0f85u,
            0x7070e090u, 0x3e3e7c42u, 0xb5b571c4u, 0x6666ccaau, 0x484890d8u, 0x03030605u, 0xf6f6f701u, 0x0e0e1c12u,
            0x6161c2a3u, 0x35356a5fu, 0x5757aef9u, 0xb9b969d0u, 0x86861791u, 0xc1c19958u, 0x1d1d3a27u, 0x9e9e27b9u,
            0xe1e1d938u, 0xf8f8eb13u, 0x98982bb3u, 0x11112233u, 0x6969d2bbu, 0xd9d9a970u, 0x8e8e0789u, 0x949433a7u,
            0x9b9b2db6u, 0x1e1e3c22u, 0x87871592u, 0xe9e9c920u, 0xcece8749u, 0x5555aaffu, 0x28285078u, 0xdfdfa57au,
            0x8c8c038fu, 0xa1a159f8u, 0x89890980u, 0x0d0d1a17u, 0xbfbf65dau, 0xe6e6d731u, 0x424284c6u, 0x6868d0b8u,
            0x414182c3u, 0x999929b0u, 0x2d2d5a77u, 0x0f0f1e11u, 0xb0b07bcbu, 0x5454a8fcu, 0xbbbb6dd6u, 0x16162c3au,
        },
        {
            0x63c6a563u, 0x7cf8847cu, 0x77ee9977u, 0x7bf68d7bu, 0xf2ff0df2u, 0x6bd6bd6bu, 0x6fdeb16fu, 0xc59154c5u,
            0x30605030u, 0x01020301u, 0x67cea967u, 0x2b567d2bu, 0xfee719feu, 0xd7b562d7u, 0xab4de6abu, 0x76ec9a76u,
            0xca8f45cau, 0x821f9d82u, 0xc98940c9u, 0x7dfa877du, 0xfaef15fau, 0x59b2eb59u, 0x478ec947u, 0xf0fb0bf0u,
            0xad41ecadu, 0xd4b367d4u, 0xa25ffda2u, 0xaf45eaafu, 0x9c23bf9cu, 0xa453f7a4u, 0x72e49672u, 0xc09b5bc0u,
            0xb775c2b7u, 0xfde11cfdu, 0x933dae93u, 0x264c6a26u, 0x366c5a36u, 0x3f7e413fu, 0xf7f502f7u, 0xcc834fccu,
            0x34685c34u, 0xa551f4a5u, 0xe5d134e5u, 0xf1f908f1u, 0x71e29371u, 0xd8ab73d8u, 0x31625331u, 0x152a3f15u,
            0x04080c04u, 0xc79552c7u, 0x23466523u, 0xc39d5ec3u, 0x18302818u, 0x9637a196u, 0x050a0f05u, 0x9a2fb59au,
            0x070e0907u, 0x12243612u, 0x801b9b80u, 0xe2df3de2u, 0xebcd26ebu, 0x274e6927u, 0xb27fcdb2u, 0x75ea9f75u,
            0x09121b09u, 0x831d9e83u, 0x2c58742cu, 0x1a342e1au, 0x1b362d1bu, 0x6edcb26eu, 0x5ab4ee5au, 0xa05bfba0u,
            0x52a4f652u, 0x3b764d3bu, 0xd6b761d6u, 0xb37dceb3u, 0x29527b29u, 0xe3dd3ee3u, 0x2f5e712fu, 0x84139784u,
            0x53a6f553u, 0xd1b968d1u, 0x00000000u, 0xedc12cedu, 0x20406020u, 0xfce31ffcu, 0xb179c8b1u, 0x5bb6ed5bu,
            0x6ad4be6au, 0xcb8d46cbu, 0xbe67d9beu, 0x39724b39u, 0x4a94de4au, 0x4c98d44cu, 0x58b0e858u, 0xcf854acfu,
            0xd0bb6bd0u, 0xefc52aefu, 0xaa4fe5aau, 0xfbed16fbu, 0x4386c543u, 0x4d9ad74du, 0x33665533u, 0x85119485u,
            0x458acf45u, 0xf9e910f9u, 0x02040602u, 0x7ffe817fu, 0x50a0f050u, 0x3c78443cu, 0x9f25ba9fu, 0xa84be3a8u,
            0x51a2f351u, 0xa35dfea3u, 0x4080c040u, 0x8f058a8fu, 0x923fad92u, 0x9d21bc9du, 0x38704838u, 0xf5f104f5u,
            0xbc63dfbcu, 0xb677c1b6u, 0xdaaf75dau, 0x21426321u, 0x10203010u, 0xffe51affu, 0xf3fd0ef3u, 0xd2bf6dd2u,
            0xcd814ccdu, 0x0c18140cu, 0x13263513u, 0xecc32fecu, 0x5fbee15fu, 0x9735a297u, 0x4488cc44u, 0x172e3917u,
            0xc49357c4u, 0xa755f2a7u, 0x7efc827eu, 0x3d7a473du, 0x64c8ac64u, 0x5dbae75du, 0x19322b19u, 0x73e69573u,
            0x60c0a060u, 0x81199881u, 0x4f9ed14fu, 0xdca37fdcu, 0x22446622u, 0x2a547e2au, 0x903bab90u, 0x880b8388u,
            0x468cca46u, 0xeec729eeu, 0xb86bd3b8u, 0x14283c14u, 0xdea779deu, 0x5ebce25eu, 0x0b161d0bu, 0xdbad76dbu,
            0xe0db3be0u, 0x32645632u, 0x3a744e3au, 0x0a141e0au, 0x4992db49u, 0x060c0a06u, 0x24486c24u, 0x5cb8e45cu,
            0xc29f5dc2u, 0xd3bd6ed3u, 0xac43efacu, 0x62c4a662u, 0x9139a891u, 0x9531a495u, 0xe4d337e4u, 0x79f28b79u,
            0xe7d532e7u, 0xc88b43c8u, 0x376e5937u, 0x6ddab76du, 0x8d018c8du, 0xd5b164d5u, 0x4e9cd24eu, 0xa949e0a9u,
            0x6cd8b46cu, 0x56acfa56u, 0xf4f307f4u, 0xeacf25eau, 0x65caaf65u, 0x7af48e7au, 0xae47e9aeu, 0x08101808u,
            0xba6fd5bau, 0x78f08878u, 0x254a6f25u, 0x2e5c722eu, 0x1c38241cu, 0xa657f1a6u, 0xb473c7b4u, 0xc69751c6u,
            0xe8cb23e8u, 0xdda17cddu, 0x74e89c74u, 0x1f3e211fu, 0x4b96dd4bu, 0xbd61dcbdu, 0x8b0d868bu, 0x8a0f858au,
            0x70e09070u, 0x3e7c423eu, 0xb571c4b5u, 0x66ccaa66u, 0x4890d848u, 0x03060503u, 0xf6f701f6u, 0x0e1c120eu,
            0x61c2a361u, 0x356a5f35u, 0x57aef957u, 0xb969d0b9u, 0x86179186u, 0xc19958c1u, 0x1d3a271du, 0x9e27b99eu,
            0xe1d938e1u, 0xf8eb13f8u, 0x982bb398u, 0x11223311u, 0x69d2bb69u, 0xd9a970d9u, 0x8e07898eu, 0x9433a794u,
            0x9b2db69bu, 0x1e3c221eu, 0x87159287u, 0xe9c920e9u, 0xce8749ceu, 0x55aaff55u, 0x28507828u, 0xdfa57adfu,
            0x8c038f8cu, 0xa159f8a1u, 0x89098089u, 0x0d1a170du, 0xbf65dabfu, 0xe6d731e6u, 0x4284c642u, 0x68d0b868u,
            0x4182c341u, 0x9929b099u, 0x2d5a772du, 0x0f1e110fu, 0xb07bcbb0u, 0x54a8fc54u, 0xbb6dd6bbu, 0x162c3a16u,
        },
        {
            0xc6a56363u, 0xf8847c7cu, 0xee997777u, 0xf68d7b7bu, 0xff0df2f2u, 0xd6bd6b6bu, 0xdeb16f6fu, 0x9154c5c5u,
            0x60503030u, 0x02030101u, 0xcea96767u, 0x567d2b2bu, 0xe719fefeu, 0xb562d7d7u, 0x4de6ababu, 0xec9a7676u,
            0x8f45cacau, 0x1f9d8282u, 0x8940c9c9u, 0xfa877d7du, 0xef15fafau, 0xb2eb5959u, 0x8ec94747u, 0xfb0bf0f0u,
            0x41ecadadu, 0xb367d4d4u, 0x5ffda2a2u, 0x45eaafafu, 0x23bf9c9cu, 0x53f7a4a4u, 0xe4967272u, 0x9b5bc0c0u,
            0x75c2b7b7u, 0xe11cfdfdu, 0x3dae9393u, 0x4c6a2626u, 0x6c5a3636u, 0x7e413f3fu, 0xf502f7f7u, 0x834fccccu,
            0x685c3434u, 0x51f4a5a5u, 0xd134e5e5u, 0xf908f1f1u, 0xe2937171u, 0xab73d8d8u, 0x62533131u, 0x2a3f1515u,
            0x080c0404u, 0x9552c7c7u, 0x46652323u, 0x9d5ec3c3u, 0x30281818u, 0x37a19696u, 0x0a0f0505u, 0x2fb59a9au,
            0x0e090707u, 0x24361212u, 0x1b9b8080u, 0xdf3de2e2u, 0xcd26ebebu, 0x4e692727u, 0x7fcdb2b2u, 0xea9f7575u,
            0x121b0909u, 0x1d9e8383u, 0x58742c2cu, 0x342e1a1au, 0x362d1b1bu, 0xdcb26e6eu, 0xb4ee5a5au, 0x5bfba0a0u,
            0xa4f65252u, 0x764d3b3bu, 0xb761d6d6u, 0x7dceb3b3u, 0x527b2929u, 0xdd3ee3e3u, 0x5e712f2fu, 0x13978484u,
            0xa6f55353u, 0xb968d1d1u, 0x00000000u, 0xc12cededu, 0x40602020u, 0xe31ffcfcu, 0x79c8b1b1u, 0xb6ed5b5bu,
            0xd4be6a6au, 0x8d46cbcbu, 0x67d9bebeu, 0x724b3939u, 0x94de4a4au, 0x98d44c4cu, 0xb0e85858u, 0x854acfcfu,
            0xbb6bd0d0u, 0xc52aefefu, 0x4fe5aaaau, 0xed16fbfbu, 0x86c54343u, 0x9ad74d4du, 0x66553333u, 0x11948585u,
            0x8acf4545u, 0xe910f9f9u, 0x04060202u, 0xfe817f7fu, 0xa0f05050u, 0x78443c3cu, 0x25ba9f9fu, 0x4be3a8a8u,
            0xa2f35151u, 0x5dfea3a3u, 0x80c04040u, 0x058a8f8fu, 0x3fad9292u, 0x21bc9d9du, 0x70483838u, 0xf104f5f5u,
            0x63dfbcbcu, 0x77c1b6b6u, 0xaf75dadau, 0x42632121u, 0x20301010u, 0xe51affffu, 0xfd0ef3f3u, 0xbf6dd2d2u,
            0x814ccdcdu, 0x18140c0cu, 0x26351313u, 0xc32fececu, 0xbee15f5fu, 0x35a29797u, 0x88cc4444u, 0x2e391717u,
            0x9357c4c4u, 0x55f2a7a7u, 0xfc827e7eu, 0x7a473d3du, 0xc8ac6464u, 0xbae75d5du, 0x322b1919u, 0xe6957373u,
            0xc0a06060u, 0x19988181u, 0x9ed14f4fu, 0xa37fdcdcu, 0x44662222u, 0x547e2a2au, 0x3bab9090u, 0x0b838888u,
            0x8cca4646u, 0xc729eeeeu, 0x6bd3b8b8u, 0x283c1414u, 0xa779dedeu, 0xbce25e5eu, 0x161d0b0bu, 0xad76dbdbu,
            0xdb3be0e0u, 0x64563232u, 0x744e3a3au, 0x141e0a0au, 0x92db4949u, 0x0c0a0606u, 0x486c2424u, 0xb8e45c5cu,
            0x9f5dc2c2u, 0xbd6ed3d3u, 0x43efacacu, 0xc4a66262u, 0x39a89191u, 0x31a49595u, 0xd337e4e4u, 0xf28b7979u,
            0xd532e7e7u, 0x8b43c8c8u, 0x6e593737u, 0xdab76d6du, 0x018c8d8du, 0xb164d5d5u, 0x9cd24e4eu, 0x49e0a9a9u,
            0xd8b46c6cu, 0xacfa5656u, 0xf307f4f4u, 0xcf25eaeau, 0xcaaf6565u, 0xf48e7a7au, 0x47e9aeaeu, 0x10180808u,
            0x6fd5babau, 0xf0887878u, 0x4a6f2525u, 0x5c722e2eu, 0x38241c1cu, 0x57f1a6a6u, 0x73c7b4b4u, 0x9751c6c6u,
            0xcb23e8e8u, 0xa17cddddu, 0xe89c7474u, 0x3e211f1fu, 0x96dd4b4bu, 0x61dcbdbdu, 0x0d868b8bu, 0x0f858a8au,
            0xe0907070u, 0x7c423e3eu, 0x71c4b5b5u, 0xccaa6666u, 0x90d84848u, 0x06050303u, 0xf701f6f6u, 0x1c120e0eu,
            0xc2a36161u, 0x6a5f3535u, 0xaef95757u, 0x69d0b9b9u, 0x17918686u, 0x9958c1c1u, 0x3a271d1du, 0x27b99e9eu,
            0xd938e1e1u, 0xeb13f8f8u, 0x2bb39898u, 0x22331111u, 0xd2bb6969u, 0xa970d9d9u, 0x07898e8eu, 0x33a79494u,
            0x2db69b9bu, 0x3c221e1eu, 0x15928787u, 0xc920e9e9u, 0x8749ceceu, 0xaaff5555u, 0x50782828u, 0xa57adfdfu,
            0x038f8c8cu, 0x59f8a1a1u, 0x09808989u, 0x1a170d0du, 0x65dabfbfu, 0xd731e6e6u, 0x84c64242u, 0xd0b86868u,
            0x82c34141u, 0x29b09999u, 0x5a772d2du, 0x1e110f0fu, 0x7bcbb0b0u, 0xa8fc5454u, 0x6dd6bbbbu, 0x2c3a1616u,
        },
    };
    u64 w[32];
    int i, j, l, r;

    /* feed-forward block words (little-endian) into s[16..31] */
    for (i = 0; i < 16; i++) {
        u64 v = 0;
        for (j = 0; j < 8; j++) v |= ((u64)blk[i * 8 + j]) << (8 * j);
        s[16 + i] = v;
    }
    for (i = 0; i < 32; i++) w[i] = s[i];

    for (l = 0; l < 10; l++) {
        for (r = 0; r < 16; r++) {
            int idx = r * 2, idx1 = r * 2 + 1;
            u64 a = w[idx], b = w[idx1];
            u32 t0, t1, t2, t3;
            t0 = (u32)counter
                ^ T[0][(u8)a]
                ^ T[1][(u8)(a >> 40)]
                ^ T[2][(u8)(b >> 16)]
                ^ T[3][(u8)(b >> 56)];
            t1 = (u32)(counter >> 32)
                ^ T[0][(u8)(a >> 32)]
                ^ T[1][(u8)(b >> 8)]
                ^ T[2][(u8)(b >> 48)]
                ^ T[3][(u8)(a >> 24)];
            t2 = T[0][(u8)b]
                ^ T[1][(u8)(b >> 40)]
                ^ T[2][(u8)(a >> 16)]
                ^ T[3][(u8)(a >> 56)];
            t3 = T[0][(u8)(b >> 32)]
                ^ T[1][(u8)(a >> 8)]
                ^ T[2][(u8)(a >> 48)]
                ^ T[3][(u8)(b >> 24)];
            counter++;
            w[idx] = (u64)(T[0][(u8)t0] ^ T[1][(u8)(t1 >> 8)] ^ T[2][(u8)(t2 >> 16)] ^ T[3][(u8)(t3 >> 24)])
                   ^ ((u64)(T[0][(u8)t1] ^ T[1][(u8)(t2 >> 8)] ^ T[2][(u8)(t3 >> 16)] ^ T[3][(u8)(t0 >> 24)]) << 32);
            w[idx + 1] = (u64)(T[0][(u8)t2] ^ T[1][(u8)(t3 >> 8)] ^ T[2][(u8)(t0 >> 16)] ^ T[3][(u8)(t1 >> 24)])
                       ^ ((u64)(T[0][(u8)t3] ^ T[1][(u8)(t0 >> 8)] ^ T[2][(u8)(t1 >> 16)] ^ T[3][(u8)(t2 >> 24)]) << 32);
        }

        /* shuffle */
        {
            u64 sw;
#define GR_ECHO_SWAP(x, y) do { sw = w[x]; w[x] = w[y]; w[y] = sw; } while (0)
            GR_ECHO_SWAP(2, 10);  GR_ECHO_SWAP(3, 11);
            GR_ECHO_SWAP(4, 20);  GR_ECHO_SWAP(5, 21);
            GR_ECHO_SWAP(6, 30);  GR_ECHO_SWAP(7, 31);
            GR_ECHO_SWAP(12, 28); GR_ECHO_SWAP(13, 29);
            GR_ECHO_SWAP(22, 14); GR_ECHO_SWAP(23, 15);
            GR_ECHO_SWAP(30, 14); GR_ECHO_SWAP(31, 15);
            GR_ECHO_SWAP(26, 18); GR_ECHO_SWAP(27, 19);
            GR_ECHO_SWAP(26, 10); GR_ECHO_SWAP(27, 11);
#undef GR_ECHO_SWAP
        }

        /* diffusion layer */
        for (i = 0; i < 4; i++) {
            for (j = 0; j < 2; j++) {
                int idx = i * 8 + j;
                u64 a = w[idx], b = w[idx + 2], c = w[idx + 4], d = w[idx + 6];
                u64 da = ((a << 1) & GR_ECHO_FIRSTBITS) ^ (((a >> 7) & GR_ECHO_LASTBIT) * 0x1bULL);
                u64 db = ((b << 1) & GR_ECHO_FIRSTBITS) ^ (((b >> 7) & GR_ECHO_LASTBIT) * 0x1bULL);
                u64 dc = ((c << 1) & GR_ECHO_FIRSTBITS) ^ (((c >> 7) & GR_ECHO_LASTBIT) * 0x1bULL);
                u64 dd = ((d << 1) & GR_ECHO_FIRSTBITS) ^ (((d >> 7) & GR_ECHO_LASTBIT) * 0x1bULL);
                w[idx]     = da ^ db ^ b ^ c ^ d;
                w[idx + 2] = db ^ dc ^ c ^ d ^ a;
                w[idx + 4] = dc ^ dd ^ d ^ a ^ b;
                w[idx + 6] = dd ^ da ^ a ^ b ^ c;
            }
        }
    }

    for (i = 0; i < 16; i++)
        s[i] = s[i] ^ s[i + 16] ^ w[i] ^ w[i + 16];
}

__device__ void gr_echo512(const u8 *in, u32 len, u8 out[64])
{
    u64 s[32];
    u8 tail[128];
    u32 i, j, nb, rem;
    u64 bits = (u64)len * 8;
    u64 counter2;

    for (i = 0; i < 32; i++) s[i] = 0;
    for (i = 0; i < 8; i++) { s[2 * i] = 512; s[2 * i + 1] = 0; }

    nb = len >> 7;
    for (i = 0; i < nb; i++)
        gr_echo_transform(s, in + i * 128, (u64)(i + 1) * 1024);
    rem = len & 127;

    for (i = 0; i < 128; i++) tail[i] = 0;
    for (i = 0; i < rem; i++) tail[i] = in[nb * 128 + i];
    tail[rem] = 0x80;

    if (rem + 1 > 110) {
        gr_echo_transform(s, tail, bits);
        for (i = 0; i < 128; i++) tail[i] = 0;
        counter2 = 0;
    } else {
        counter2 = (rem >= 1) ? bits : 0;
    }
    tail[110] = 0x00; tail[111] = 0x02;           /* u16 LE(512) */
    for (i = 0; i < 8; i++) tail[112 + i] = (u8)(bits >> (8 * i));
    for (i = 120; i < 128; i++) tail[i] = 0;
    gr_echo_transform(s, tail, counter2);

    for (i = 0; i < 8; i++) {
        u64 v = s[i];
        for (j = 0; j < 8; j++) out[i * 8 + j] = (u8)(v >> (8 * j));
    }
}

/* ====================================================================== */
/* HAMSI-512                                                              */
/* ====================================================================== */

#define GR_HAMSI_ROL(x, n) (((x) << (n)) | ((x) >> (32 - (n))))

/* m[0..15] ^= T512_x[b], with T512 generated on the fly from the 64x16 source rows */
__device__ static inline void gr_hamsi_addt(u32 m[16], const u32 *src, u32 b)
{
    int z;
    for (z = 0; z < 16; z++) {
        u32 a = 0;
        if (b & 0x80) a ^= src[0 * 16 + z];
        if (b & 0x40) a ^= src[1 * 16 + z];
        if (b & 0x20) a ^= src[2 * 16 + z];
        if (b & 0x10) a ^= src[3 * 16 + z];
        if (b & 0x08) a ^= src[4 * 16 + z];
        if (b & 0x04) a ^= src[5 * 16 + z];
        if (b & 0x02) a ^= src[6 * 16 + z];
        if (b & 0x01) a ^= src[7 * 16 + z];
        m[z] ^= a;
    }
}

#define GR_HAMSI_SBOX(x0, x1, x2, x3) do { \
    t = (x0); (x0) &= (x1); (x0) ^= (x2); (x1) ^= (x3); (x1) ^= (x0); \
    (x2) |= t; (x2) ^= (x3); t ^= (x1); \
    (x3) = (x2); (x2) |= t; (x2) ^= (x0); (x0) &= (x3); t ^= (x0); \
    (x3) ^= (x2); (x3) ^= t; \
    (x0) = (x1); (x1) = (x3); (x3) = (x2); (x2) = ~t; \
} while (0)

#define GR_HAMSI_LIN(a, b, x, y) do { \
    (a) = GR_HAMSI_ROL(a, 13); (b) = GR_HAMSI_ROL(b, 3); \
    (x) ^= (a) ^ (b); (y) ^= (b) ^ ((a) << 3); \
    (x) = GR_HAMSI_ROL(x, 1); (y) = GR_HAMSI_ROL(y, 7); \
    (a) ^= (x) ^ (y); (b) ^= (y) ^ ((x) << 7); \
    (a) = GR_HAMSI_ROL(a, 5); (b) = GR_HAMSI_ROL(b, 22); \
} while (0)

__device__ static inline void gr_hamsi_compress(u32 s[16], const u8 *b, const u32 *alpha, int rounds)
{
    static const u32 src[64][16] = {
        { 0x466d0c00u, 0x08620000u, 0xdd5d0000u, 0xbadd0000u, 0x6a927942u, 0x441f2b93u, 0x218ace6fu, 0xbf2c0be2u, 0x6f299000u, 0x6c850000u, 0x2f160000u, 0x782e0000u, 0x644c37cdu, 0x12dd1cd6u, 0xd26a8c36u, 0x32219526u },
        { 0x29449c00u, 0x64e70000u, 0xf24b0000u, 0xc2f30000u, 0x0ede4e8fu, 0x56c23745u, 0xf3e04259u, 0x8d0d9ec4u, 0x466d0c00u, 0x08620000u, 0xdd5d0000u, 0xbadd0000u, 0x6a927942u, 0x441f2b93u, 0x218ace6fu, 0xbf2c0be2u },
        { 0x9cbb1800u, 0xb0d30000u, 0x92510000u, 0xed930000u, 0x593a4345u, 0xe114d5f4u, 0x430633dau, 0x78cace29u, 0xc8934400u, 0x5a3e0000u, 0x57870000u, 0x4c560000u, 0xea982435u, 0x75b11115u, 0x28b67247u, 0x2dd1f9abu },
        { 0x54285c00u, 0xeaed0000u, 0xc5d60000u, 0xa1c50000u, 0xb3a26770u, 0x94a5c4e1u, 0x6bb0419du, 0x551b3782u, 0x9cbb1800u, 0xb0d30000u, 0x92510000u, 0xed930000u, 0x593a4345u, 0xe114d5f4u, 0x430633dau, 0x78cace29u },
        { 0x23671400u, 0xc8b90000u, 0xf4c70000u, 0xfb750000u, 0x73cd2465u, 0xf8a6a549u, 0x02c40a3fu, 0xdc24e61fu, 0x373d2800u, 0x71500000u, 0x95e00000u, 0x0a140000u, 0xbdac1909u, 0x48ef9831u, 0x456d6d1fu, 0x3daac2dau },
        { 0x145a3c00u, 0xb9e90000u, 0x61270000u, 0xf1610000u, 0xce613d6cu, 0xb0493d78u, 0x47a96720u, 0xe18e24c5u, 0x23671400u, 0xc8b90000u, 0xf4c70000u, 0xfb750000u, 0x73cd2465u, 0xf8a6a549u, 0x02c40a3fu, 0xdc24e61fu },
        { 0xc96b0030u, 0xe7250000u, 0x2f840000u, 0x264f0000u, 0x08695bf9u, 0x6dfcf137u, 0x509f6984u, 0x9e69af68u, 0x26600240u, 0xddd80000u, 0x722a0000u, 0x4f060000u, 0x936667ffu, 0x29f944ceu, 0x368b63d5u, 0x0c26f262u },
        { 0xef0b0270u, 0x3afd0000u, 0x5dae0000u, 0x69490000u, 0x9b0f3c06u, 0x4405b5f9u, 0x66140a51u, 0x924f5d0au, 0xc96b0030u, 0xe7250000u, 0x2f840000u, 0x264f0000u, 0x08695bf9u, 0x6dfcf137u, 0x509f6984u, 0x9e69af68u },
        { 0xb4370060u, 0x0c4c0000u, 0x56c20000u, 0x5cae0000u, 0x94541f3fu, 0x3b3ef825u, 0x1b365f3du, 0xf3d45758u, 0x5cb00110u, 0x913e0000u, 0x44190000u, 0x888c0000u, 0x66dc7418u, 0x921f1d66u, 0x55ceea25u, 0x925c44e9u },
        { 0xe8870170u, 0x9d720000u, 0x12db0000u, 0xd4220000u, 0xf2886b27u, 0xa921e543u, 0x4ef8b518u, 0x618813b1u, 0xb4370060u, 0x0c4c0000u, 0x56c20000u, 0x5cae0000u, 0x94541f3fu, 0x3b3ef825u, 0x1b365f3du, 0xf3d45758u },
        { 0xf46c0050u, 0x96180000u, 0x14a50000u, 0x031f0000u, 0x42947eb8u, 0x66bf7e19u, 0x9ca470d2u, 0x8a341574u, 0x832800a0u, 0x67420000u, 0xe1170000u, 0x370b0000u, 0xcba30034u, 0x3c34923cu, 0x9767bdccu, 0x450360bfu },
        { 0x774400f0u, 0xf15a0000u, 0xf5b20000u, 0x34140000u, 0x89377e8cu, 0x5a8bec25u, 0x0bc3cd1eu, 0xcf3775cbu, 0xf46c0050u, 0x96180000u, 0x14a50000u, 0x031f0000u, 0x42947eb8u, 0x66bf7e19u, 0x9ca470d2u, 0x8a341574u },
        { 0xd46a0000u, 0x8dc8c000u, 0xa5af0000u, 0x4a290000u, 0xfc4e427au, 0xc9b4866cu, 0x98369604u, 0xf746c320u, 0x231f0009u, 0x42f40000u, 0x66790000u, 0x4ebb0000u, 0xfedb5bd3u, 0x315cb0d6u, 0xe2b1674au, 0x69505b3au },
        { 0xf7750009u, 0xcf3cc000u, 0xc3d60000u, 0x04920000u, 0x029519a9u, 0xf8e836bau, 0x7a87f14eu, 0x9e16981au, 0xd46a0000u, 0x8dc8c000u, 0xa5af0000u, 0x4a290000u, 0xfc4e427au, 0xc9b4866cu, 0x98369604u, 0xf746c320u },
        { 0xa67f0001u, 0x71378000u, 0x19fc0000u, 0x96db0000u, 0x3a8b6dfdu, 0xebcaaef3u, 0x2c6d478fu, 0xac8e6c88u, 0x50ff0004u, 0x45744000u, 0x3dfb0000u, 0x19e60000u, 0x1bbc5606u, 0xe1727b5du, 0xe1a8cc96u, 0x7b1bd6b9u },
        { 0xf6800005u, 0x3443c000u, 0x24070000u, 0x8f3d0000u, 0x21373bfbu, 0x0ab8d5aeu, 0xcdc58b19u, 0xd795ba31u, 0xa67f0001u, 0x71378000u, 0x19fc0000u, 0x96db0000u, 0x3a8b6dfdu, 0xebcaaef3u, 0x2c6d478fu, 0xac8e6c88u },
        { 0xeecf0001u, 0x6f564000u, 0xf33e0000u, 0xa79e0000u, 0xbdb57219u, 0xb711ebc5u, 0x4a3b40bau, 0xfeabf254u, 0x9b060002u, 0x61468000u, 0x221e0000u, 0x1d740000u, 0x36715d27u, 0x30495c92u, 0xf11336a7u, 0xfe1cdc7fu },
        { 0x75c90003u, 0x0e10c000u, 0xd1200000u, 0xbaea0000u, 0x8bc42f3eu, 0x8758b757u, 0xbb28761du, 0x00b72e2bu, 0xeecf0001u, 0x6f564000u, 0xf33e0000u, 0xa79e0000u, 0xbdb57219u, 0xb711ebc5u, 0x4a3b40bau, 0xfeabf254u },
        { 0xd1660000u, 0x1bbc0300u, 0x9eec0000u, 0xf6940000u, 0x03024527u, 0xcf70fcf2u, 0xb4431b17u, 0x857f3c2bu, 0xa4c20000u, 0xd9372400u, 0x0a480000u, 0x66610000u, 0xf87a12c7u, 0x86bef75cu, 0xa324df94u, 0x2ba05a55u },
        { 0x75a40000u, 0xc28b2700u, 0x94a40000u, 0x90f50000u, 0xfb7857e0u, 0x49ce0baeu, 0x1767c483u, 0xaedf667eu, 0xd1660000u, 0x1bbc0300u, 0x9eec0000u, 0xf6940000u, 0x03024527u, 0xcf70fcf2u, 0xb4431b17u, 0x857f3c2bu },
        { 0xb83d0000u, 0x16710600u, 0x379a0000u, 0xf5b10000u, 0x228161acu, 0xae48f145u, 0x66241616u, 0xc5c1eb3eu, 0xfd250000u, 0xb3c41100u, 0xcef00000u, 0xcef90000u, 0x3c4d7580u, 0x8d5b6493u, 0x7098b0a6u, 0x1af21fe1u },
        { 0x45180000u, 0xa5b51700u, 0xf96a0000u, 0x3b480000u, 0x1ecc142cu, 0x231395d6u, 0x16bca6b0u, 0xdf33f4dfu, 0xb83d0000u, 0x16710600u, 0x379a0000u, 0xf5b10000u, 0x228161acu, 0xae48f145u, 0x66241616u, 0xc5c1eb3eu },
        { 0xfe220000u, 0xa7580500u, 0x25d10000u, 0xf7600000u, 0x893178dau, 0x1fd4f860u, 0x4ed0a315u, 0xa123ff9fu, 0xf2500000u, 0xeebd0a00u, 0x67a80000u, 0xab8a0000u, 0xba9b48c0u, 0x0a56dd74u, 0xdb73e86eu, 0x1568ff0fu },
        { 0x0c720000u, 0x49e50f00u, 0x42790000u, 0x5cea0000u, 0x33aa301au, 0x15822514u, 0x95a34b7bu, 0xb44b0090u, 0xfe220000u, 0xa7580500u, 0x25d10000u, 0xf7600000u, 0x893178dau, 0x1fd4f860u, 0x4ed0a315u, 0xa123ff9fu },
        { 0xc6730000u, 0xaf8d000cu, 0xa4c10000u, 0x218d0000u, 0x23111587u, 0x7913512fu, 0x1d28ac88u, 0x378dd173u, 0xaf220000u, 0x7b6c0090u, 0x67e20000u, 0x8da20000u, 0xc7841e29u, 0xb7b744f3u, 0x9ac484f4u, 0x8b6c72bdu },
        { 0x69510000u, 0xd4e1009cu, 0xc3230000u, 0xac2f0000u, 0xe4950baeu, 0xcea415dcu, 0x87ec287cu, 0xbce1a3ceu, 0xc6730000u, 0xaf8d000cu, 0xa4c10000u, 0x218d0000u, 0x23111587u, 0x7913512fu, 0x1d28ac88u, 0x378dd173u },
        { 0xbc8d0000u, 0xfc3b0018u, 0x19830000u, 0xd10b0000u, 0xae1878c4u, 0x42a69856u, 0x0012da37u, 0x2c3b504eu, 0xe8dd0000u, 0xfa4a0044u, 0x3c2d0000u, 0xbb150000u, 0x80bd361bu, 0x24e81d44u, 0xbfa8c2f4u, 0x524a0d59u },
        { 0x54500000u, 0x0671005cu, 0x25ae0000u, 0x6a1e0000u, 0x2ea54edfu, 0x664e8512u, 0xbfba18c3u, 0x7e715d17u, 0xbc8d0000u, 0xfc3b0018u, 0x19830000u, 0xd10b0000u, 0xae1878c4u, 0x42a69856u, 0x0012da37u, 0x2c3b504eu },
        { 0xe3430000u, 0x3a4e0014u, 0xf2c60000u, 0xaa4e0000u, 0xdb1e42a6u, 0x256bbe15u, 0x123db156u, 0x3a4e99d7u, 0xf75a0000u, 0x19840028u, 0xa2190000u, 0xeef80000u, 0xc0722516u, 0x19981260u, 0x73dba1e6u, 0xe1844257u },
        { 0x14190000u, 0x23ca003cu, 0x50df0000u, 0x44b60000u, 0x1b6c67b0u, 0x3cf3ac75u, 0x61e610b0u, 0xdbcadb80u, 0xe3430000u, 0x3a4e0014u, 0xf2c60000u, 0xaa4e0000u, 0xdb1e42a6u, 0x256bbe15u, 0x123db156u, 0x3a4e99d7u },
        { 0x30b70000u, 0xe5d00000u, 0xf4f46000u, 0x42c40000u, 0x63b83d6au, 0x78ba9460u, 0x21afa1eau, 0xb0a51834u, 0xb6ce0000u, 0xdae90002u, 0x156e8000u, 0xda920000u, 0xf6dd5a64u, 0x36325c8au, 0xf272e8aeu, 0xa6b8c28du },
        { 0x86790000u, 0x3f390002u, 0xe19ae000u, 0x98560000u, 0x9565670eu, 0x4e88c8eau, 0xd3dd4944u, 0x161ddab9u, 0x30b70000u, 0xe5d00000u, 0xf4f46000u, 0x42c40000u, 0x63b83d6au, 0x78ba9460u, 0x21afa1eau, 0xb0a51834u },
        { 0xdb250000u, 0x09290000u, 0x49aac000u, 0x81e10000u, 0xcafe6b59u, 0x42793431u, 0x43566b76u, 0xe86cba2eu, 0x75e60000u, 0x95660001u, 0x307b2000u, 0xadf40000u, 0x8f321eeau, 0x24298307u, 0xe8c49cf9u, 0x4b7eec55u },
        { 0xaec30000u, 0x9c4f0001u, 0x79d1e000u, 0x2c150000u, 0x45cc75b3u, 0x6650b736u, 0xab92f78fu, 0xa312567bu, 0xdb250000u, 0x09290000u, 0x49aac000u, 0x81e10000u, 0xcafe6b59u, 0x42793431u, 0x43566b76u, 0xe86cba2eu },
        { 0x1e4e0000u, 0xdecf0000u, 0x6df80180u, 0x77240000u, 0xec47079eu, 0xf4a0694eu, 0xcda31812u, 0x98aa496eu, 0xb2060000u, 0xc5690000u, 0x28031200u, 0x74670000u, 0xb6c236f4u, 0xeb1239f8u, 0x33d1dfecu, 0x094e3198u },
        { 0xac480000u, 0x1ba60000u, 0x45fb1380u, 0x03430000u, 0x5a85316au, 0x1fb250b6u, 0xfe72c7feu, 0x91e478f6u, 0x1e4e0000u, 0xdecf0000u, 0x6df80180u, 0x77240000u, 0xec47079eu, 0xf4a0694eu, 0xcda31812u, 0x98aa496eu },
        { 0x02af0000u, 0xb7280000u, 0xba1c0300u, 0x56980000u, 0xba8d45d3u, 0x8048c667u, 0xa95c149au, 0xf4f6ea7bu, 0x7a8c0000u, 0xa5d40000u, 0x13260880u, 0xc63d0000u, 0xcbb36daau, 0xfea14f43u, 0x59d0b4f8u, 0x979961d0u },
        { 0x78230000u, 0x12fc0000u, 0xa93a0b80u, 0x90a50000u, 0x713e2879u, 0x7ee98924u, 0xf08ca062u, 0x636f8babu, 0x02af0000u, 0xb7280000u, 0xba1c0300u, 0x56980000u, 0xba8d45d3u, 0x8048c667u, 0xa95c149au, 0xf4f6ea7bu },
        { 0x819e0000u, 0xec570000u, 0x66320280u, 0x95f30000u, 0x5da92802u, 0x48f43cbcu, 0xe65aa22du, 0x8e67b7fau, 0x4d8a0000u, 0x49340000u, 0x3c8b0500u, 0xaea30000u, 0x16793bfdu, 0xcf6f08a4u, 0x8f19eaecu, 0x443d3004u },
        { 0xcc140000u, 0xa5630000u, 0x5ab90780u, 0x3b500000u, 0x4bd013ffu, 0x879b3418u, 0x694348c1u, 0xca5a87feu, 0x819e0000u, 0xec570000u, 0x66320280u, 0x95f30000u, 0x5da92802u, 0x48f43cbcu, 0xe65aa22du, 0x8e67b7fau },
        { 0x538d0000u, 0xa9fc0000u, 0x9ef70006u, 0x56ff0000u, 0x0ae4004eu, 0x92c5cdf9u, 0xa9444018u, 0x7f975691u, 0x01dd0000u, 0x80a80000u, 0xf4960048u, 0xa6000000u, 0x90d57ea2u, 0xd7e68c37u, 0x6612cffdu, 0x2c94459eu },
        { 0x52500000u, 0x29540000u, 0x6a61004eu, 0xf0ff0000u, 0x9a317eecu, 0x452341ceu, 0xcf568fe5u, 0x5303130fu, 0x538d0000u, 0xa9fc0000u, 0x9ef70006u, 0x56ff0000u, 0x0ae4004eu, 0x92c5cdf9u, 0xa9444018u, 0x7f975691u },
        { 0x0bc20000u, 0xdb630000u, 0x7e88000cu, 0x15860000u, 0x91fd48f3u, 0x7581bb43u, 0xf460449eu, 0xd8b61463u, 0x835a0000u, 0xc4f70000u, 0x01470022u, 0xeec80000u, 0x60a54f69u, 0x142f2a24u, 0x5cf534f2u, 0x3ea660f7u },
        { 0x88980000u, 0x1f940000u, 0x7fcf002eu, 0xfb4e0000u, 0xf158079au, 0x61ae9167u, 0xa895706cu, 0xe6107494u, 0x0bc20000u, 0xdb630000u, 0x7e88000cu, 0x15860000u, 0x91fd48f3u, 0x7581bb43u, 0xf460449eu, 0xd8b61463u },
        { 0x07ed0000u, 0xb2500000u, 0x8774000au, 0x970d0000u, 0x437223aeu, 0x48c76ea4u, 0xf4786222u, 0x9075b1ceu, 0xa2d60000u, 0xa6760000u, 0xc9440014u, 0xeba30000u, 0xccec2e7bu, 0x3018c499u, 0x03490afau, 0x9b6ef888u },
        { 0xa53b0000u, 0x14260000u, 0x4e30001eu, 0x7cae0000u, 0x8f9e0dd5u, 0x78dfaa3du, 0xf73168d8u, 0x0b1b4946u, 0x07ed0000u, 0xb2500000u, 0x8774000au, 0x970d0000u, 0x437223aeu, 0x48c76ea4u, 0xf4786222u, 0x9075b1ceu },
        { 0x1d5a0000u, 0x2b720000u, 0x488d0000u, 0xaf611800u, 0x25cb2ec5u, 0xc879bfd0u, 0x81a20429u, 0x1e7536a6u, 0x45190000u, 0xab0c0000u, 0x30be0001u, 0x690a2000u, 0xc2fc7219u, 0xb1d4800du, 0x2dd1fa46u, 0x24314f17u },
        { 0x58430000u, 0x807e0000u, 0x78330001u, 0xc66b3800u, 0xe7375cdcu, 0x79ad3fddu, 0xac73fe6fu, 0x3a4479b1u, 0x1d5a0000u, 0x2b720000u, 0x488d0000u, 0xaf611800u, 0x25cb2ec5u, 0xc879bfd0u, 0x81a20429u, 0x1e7536a6u },
        { 0x92560000u, 0x1eda0000u, 0xea510000u, 0xe8b13000u, 0xa93556a5u, 0xebfb6199u, 0xb15c2254u, 0x33c5244fu, 0x8c3a0000u, 0xda980000u, 0x607f0000u, 0x54078800u, 0x85714513u, 0x6006b243u, 0xdb50399cu, 0x8a58e6a4u },
        { 0x1e6c0000u, 0xc4420000u, 0x8a2e0000u, 0xbcb6b800u, 0x2c4413b6u, 0x8bfdd3dau, 0x6a0c1bc8u, 0xb99dc2ebu, 0x92560000u, 0x1eda0000u, 0xea510000u, 0xe8b13000u, 0xa93556a5u, 0xebfb6199u, 0xb15c2254u, 0x33c5244fu },
        { 0xbadd0000u, 0x13ad0000u, 0xb7e70000u, 0xf7282800u, 0xdf45144du, 0x361ac33au, 0xea5a8d14u, 0x2a2c18f0u, 0xb82f0000u, 0xb12c0000u, 0x30d80000u, 0x14445000u, 0xc15860a2u, 0x3127e8ecu, 0x2e98bf23u, 0x551e3d6eu },
        { 0x02f20000u, 0xa2810000u, 0x873f0000u, 0xe36c7800u, 0x1e1d74efu, 0x073d2bd6u, 0xc4c23237u, 0x7f32259eu, 0xbadd0000u, 0x13ad0000u, 0xb7e70000u, 0xf7282800u, 0xdf45144du, 0x361ac33au, 0xea5a8d14u, 0x2a2c18f0u },
        { 0xe3060000u, 0xbdc10000u, 0x87130000u, 0xbff20060u, 0x2eba0a1au, 0x8db53751u, 0x73c5ab06u, 0x5bd61539u, 0x57370000u, 0xcaf20000u, 0x364e0000u, 0xc0220480u, 0x56186b22u, 0x5ca3f40cu, 0xa1937f8fu, 0x15b961e7u },
        { 0xb4310000u, 0x77330000u, 0xb15d0000u, 0x7fd004e0u, 0x78a26138u, 0xd116c35du, 0xd256d489u, 0x4e6f74deu, 0xe3060000u, 0xbdc10000u, 0x87130000u, 0xbff20060u, 0x2eba0a1au, 0x8db53751u, 0x73c5ab06u, 0x5bd61539u },
        { 0xf0c50000u, 0x59230000u, 0x45820000u, 0xe18d00c0u, 0x3b6d0631u, 0xc2ed5699u, 0xcbe0fe1cu, 0x56a7b19fu, 0x16ed0000u, 0x15680000u, 0xedd70000u, 0x325d0220u, 0xe30c3689u, 0x5a4ae643u, 0xe375f8a8u, 0x81fdf908u },
        { 0xe6280000u, 0x4c4b0000u, 0xa8550000u, 0xd3d002e0u, 0xd86130b8u, 0x98a7b0dau, 0x289506b4u, 0xd75a4897u, 0xf0c50000u, 0x59230000u, 0x45820000u, 0xe18d00c0u, 0x3b6d0631u, 0xc2ed5699u, 0xcbe0fe1cu, 0x56a7b19fu },
        { 0x7b280000u, 0x57420000u, 0xa9e50000u, 0x634300a0u, 0x9edb442fu, 0x6d9995bbu, 0x27f83b03u, 0xc7ff60f0u, 0x95bb0000u, 0x81450000u, 0x3b240000u, 0x48db0140u, 0x0a8a6c53u, 0x56f56eecu, 0x62c91877u, 0xe7e00a94u },
        { 0xee930000u, 0xd6070000u, 0x92c10000u, 0x2b9801e0u, 0x9451287cu, 0x3b6cfb57u, 0x45312374u, 0x201f6a64u, 0x7b280000u, 0x57420000u, 0xa9e50000u, 0x634300a0u, 0x9edb442fu, 0x6d9995bbu, 0x27f83b03u, 0xc7ff60f0u },
        { 0x00440000u, 0x7f480000u, 0xda7c0000u, 0x2a230001u, 0x3badc9ccu, 0xa9b69c87u, 0x030a9e60u, 0xbe0a679eu, 0x5fec0000u, 0x294b0000u, 0x99d20000u, 0x4ed00012u, 0x1ed34f73u, 0xbaa708c9u, 0x57140bdfu, 0x30aebcf7u },
        { 0x5fa80000u, 0x56030000u, 0x43ae0000u, 0x64f30013u, 0x257e86bfu, 0x1311944eu, 0x541e95bfu, 0x8ea4db69u, 0x00440000u, 0x7f480000u, 0xda7c0000u, 0x2a230001u, 0x3badc9ccu, 0xa9b69c87u, 0x030a9e60u, 0xbe0a679eu },
        { 0x92280000u, 0xdc850000u, 0x57fa0000u, 0x56dc0003u, 0xbae92316u, 0x5aefa30cu, 0x90cef752u, 0x7b1675d7u, 0x93bb0000u, 0x3b070000u, 0xba010000u, 0x99d00008u, 0x3739ae4eu, 0xe64c1722u, 0x96f896b3u, 0x2879ebacu },
        { 0x01930000u, 0xe7820000u, 0xedfb0000u, 0xcf0c000bu, 0x8dd08d58u, 0xbca3b42eu, 0x063661e1u, 0x536f9e7bu, 0x92280000u, 0xdc850000u, 0x57fa0000u, 0x56dc0003u, 0xbae92316u, 0x5aefa30cu, 0x90cef752u, 0x7b1675d7u },
        { 0xa8da0000u, 0x96be0000u, 0x5c1d0000u, 0x07da0002u, 0x7d669583u, 0x1f98708au, 0xbb668808u, 0xda878000u, 0xabe70000u, 0x9e0d0000u, 0xaf270000u, 0x3d180005u, 0x2c4f1fd3u, 0x74f61695u, 0xb5c347ebu, 0x3c5dfffeu },
        { 0x033d0000u, 0x08b30000u, 0xf33a0000u, 0x3ac20007u, 0x51298a50u, 0x6b6e661fu, 0x0ea5cfe3u, 0xe6da7ffeu, 0xa8da0000u, 0x96be0000u, 0x5c1d0000u, 0x07da0002u, 0x7d669583u, 0x1f98708au, 0xbb668808u, 0xda878000u },
    };
    u32 m[16], c[16];
    u32 t;
    int i, r;

    for (i = 0; i < 16; i++) { m[i] = 0; c[i] = s[i]; }
    gr_hamsi_addt(m, &src[0][0],  b[0]);
    gr_hamsi_addt(m, &src[8][0],  b[1]);
    gr_hamsi_addt(m, &src[16][0], b[2]);
    gr_hamsi_addt(m, &src[24][0], b[3]);
    gr_hamsi_addt(m, &src[32][0], b[4]);
    gr_hamsi_addt(m, &src[40][0], b[5]);
    gr_hamsi_addt(m, &src[48][0], b[6]);
    gr_hamsi_addt(m, &src[56][0], b[7]);

    for (r = 0; r < rounds; r++) {
        m[0]  ^= alpha[0x00]; m[1]  ^= alpha[0x01] ^ (u32)r;
        c[0]  ^= alpha[0x02]; c[1]  ^= alpha[0x03];
        m[2]  ^= alpha[0x04]; m[3]  ^= alpha[0x05];
        c[2]  ^= alpha[0x06]; c[3]  ^= alpha[0x07];
        c[4]  ^= alpha[0x08]; c[5]  ^= alpha[0x09];
        m[4]  ^= alpha[0x0A]; m[5]  ^= alpha[0x0B];
        c[6]  ^= alpha[0x0C]; c[7]  ^= alpha[0x0D];
        m[6]  ^= alpha[0x0E]; m[7]  ^= alpha[0x0F];
        m[8]  ^= alpha[0x10]; m[9]  ^= alpha[0x11];
        c[8]  ^= alpha[0x12]; c[9]  ^= alpha[0x13];
        m[10] ^= alpha[0x14]; m[11] ^= alpha[0x15];
        c[10] ^= alpha[0x16]; c[11] ^= alpha[0x17];
        c[12] ^= alpha[0x18]; c[13] ^= alpha[0x19];
        m[12] ^= alpha[0x1A]; m[13] ^= alpha[0x1B];
        c[14] ^= alpha[0x1C]; c[15] ^= alpha[0x1D];
        m[14] ^= alpha[0x1E]; m[15] ^= alpha[0x1F];

        GR_HAMSI_SBOX(m[0],  m[8],  c[12], c[4]);
        GR_HAMSI_SBOX(m[1],  m[9],  c[13], c[5]);
        GR_HAMSI_SBOX(c[0],  c[8],  m[12], m[4]);
        GR_HAMSI_SBOX(c[1],  c[9],  m[13], m[5]);
        GR_HAMSI_SBOX(m[2],  m[10], c[14], c[6]);
        GR_HAMSI_SBOX(m[3],  m[11], c[15], c[7]);
        GR_HAMSI_SBOX(c[2],  c[10], m[14], m[6]);
        GR_HAMSI_SBOX(c[3],  c[11], m[15], m[7]);

        GR_HAMSI_LIN(m[0],  c[8],  c[5],  m[13]);
        GR_HAMSI_LIN(m[1],  c[9],  m[4],  c[14]);
        GR_HAMSI_LIN(c[0],  m[10], m[5],  c[15]);
        GR_HAMSI_LIN(c[1],  m[11], c[6],  m[14]);
        GR_HAMSI_LIN(m[2],  c[10], c[7],  m[15]);
        GR_HAMSI_LIN(m[3],  c[11], m[6],  c[12]);
        GR_HAMSI_LIN(c[2],  m[8],  m[7],  c[13]);
        GR_HAMSI_LIN(c[3],  m[9],  c[4],  m[12]);
        GR_HAMSI_LIN(m[0],  m[3],  c[0],  c[3]);
        GR_HAMSI_LIN(m[8],  m[11], c[9],  c[10]);
        GR_HAMSI_LIN(c[5],  c[6],  m[5],  m[6]);
        GR_HAMSI_LIN(c[13], c[14], m[12], m[15]);
    }

    s[15] ^= c[11]; s[14] ^= c[10]; s[13] ^= m[11]; s[12] ^= m[10];
    s[11] ^= c[9];  s[10] ^= c[8];  s[9]  ^= m[9];  s[8]  ^= m[8];
    s[7]  ^= c[3];  s[6]  ^= c[2];  s[5]  ^= m[3];  s[4]  ^= m[2];
    s[3]  ^= c[1];  s[2]  ^= c[0];  s[1]  ^= m[1];  s[0]  ^= m[0];
}

__device__ void gr_hamsi512(const u8 *in, u32 len, u8 out[64])
{
    static const u32 alpha_n[32] = {
        0xff00f0f0u, 0xccccaaaau, 0xf0f0ccccu, 0xff00aaaau,
        0xccccaaaau, 0xf0f0ff00u, 0xaaaaccccu, 0xf0f0ff00u,
        0xf0f0ccccu, 0xaaaaff00u, 0xccccff00u, 0xaaaaf0f0u,
        0xaaaaf0f0u, 0xff00ccccu, 0xccccf0f0u, 0xff00aaaau,
        0xccccaaaau, 0xff00f0f0u, 0xff00aaaau, 0xf0f0ccccu,
        0xf0f0ff00u, 0xccccaaaau, 0xf0f0ff00u, 0xaaaaccccu,
        0xaaaaff00u, 0xf0f0ccccu, 0xaaaaf0f0u, 0xccccff00u,
        0xff00ccccu, 0xaaaaf0f0u, 0xff00aaaau, 0xccccf0f0u,
    };
    static const u32 alpha_f[32] = {
        0xcaf9639cu, 0x0ff0f9c0u, 0x639c0ff0u, 0xcaf9f9c0u,
        0x0ff0f9c0u, 0x639ccaf9u, 0xf9c00ff0u, 0x639ccaf9u,
        0x639c0ff0u, 0xf9c0caf9u, 0x0ff0caf9u, 0xf9c0639cu,
        0xf9c0639cu, 0xcaf90ff0u, 0x0ff0639cu, 0xcaf9f9c0u,
        0x0ff0f9c0u, 0xcaf9639cu, 0xcaf9f9c0u, 0x639c0ff0u,
        0x639ccaf9u, 0x0ff0f9c0u, 0x639ccaf9u, 0xf9c00ff0u,
        0xf9c0caf9u, 0x639c0ff0u, 0xf9c0639cu, 0x0ff0caf9u,
        0xcaf90ff0u, 0xf9c0639cu, 0xcaf9f9c0u, 0x0ff0639cu,
    };
    static const u32 iv[16] = {
        0x73746565u, 0x6c706172u, 0x6b204172u, 0x656e6265u,
        0x72672031u, 0x302c2062u, 0x75732032u, 0x3434362cu,
        0x20422d33u, 0x30303120u, 0x4c657576u, 0x656e2d48u,
        0x65766572u, 0x6c65652cu, 0x2042656cu, 0x6769756du,
    };
    u32 s[16];
    u8 last[8], fb[8];
    u32 i, nb, rem;
    u64 bits = (u64)len * 8;

    for (i = 0; i < 16; i++) s[i] = iv[i];

    nb = len >> 3;
    for (i = 0; i < nb; i++)
        gr_hamsi_compress(s, in + i * 8, alpha_n, 6);
    rem = len & 7;
    for (i = 0; i < 8; i++) last[i] = (i < rem) ? in[nb * 8 + i] : 0;
    last[rem] = 0x80;
    gr_hamsi_compress(s, last, alpha_n, 6);

    for (i = 0; i < 8; i++) fb[i] = (u8)(bits >> (56 - 8 * i));
    gr_hamsi_compress(s, fb, alpha_f, 12);

    for (i = 0; i < 16; i++) {
        u32 v = s[i];
        out[4 * i + 0] = (u8)(v >> 24);
        out[4 * i + 1] = (u8)(v >> 16);
        out[4 * i + 2] = (u8)(v >> 8);
        out[4 * i + 3] = (u8)v;
    }
}

/* ====================================================================== */
/* FUGUE-512                                                              */
/* ====================================================================== */

__device__ static inline void gr_fugue_smix(u32 *S, int i0, int i1, int i2, int i3)
{
    static const u32 mt0[256] = {
        0x63633297u, 0x7c7c6febu, 0x77775ec7u, 0x7b7b7af7u, 0xf2f2e8e5u, 0x6b6b0ab7u, 0x6f6f16a7u, 0xc5c56d39u,
        0x303090c0u, 0x01010704u, 0x67672e87u, 0x2b2bd1acu, 0xfefeccd5u, 0xd7d71371u, 0xabab7c9au, 0x767659c3u,
        0xcaca4005u, 0x8282a33eu, 0xc9c94909u, 0x7d7d68efu, 0xfafad0c5u, 0x5959947fu, 0x4747ce07u, 0xf0f0e6edu,
        0xadad6e82u, 0xd4d41a7du, 0xa2a243beu, 0xafaf608au, 0x9c9cf946u, 0xa4a451a6u, 0x727245d3u, 0xc0c0762du,
        0xb7b728eau, 0xfdfdc5d9u, 0x9393d47au, 0x2626f298u, 0x363682d8u, 0x3f3fbdfcu, 0xf7f7f3f1u, 0xcccc521du,
        0x34348cd0u, 0xa5a556a2u, 0xe5e58db9u, 0xf1f1e1e9u, 0x71714cdfu, 0xd8d83e4du, 0x313197c4u, 0x15156b54u,
        0x04041c10u, 0xc7c76331u, 0x2323e98cu, 0xc3c37f21u, 0x18184860u, 0x9696cf6eu, 0x05051b14u, 0x9a9aeb5eu,
        0x0707151cu, 0x12127e48u, 0x8080ad36u, 0xe2e298a5u, 0xebeba781u, 0x2727f59cu, 0xb2b233feu, 0x757550cfu,
        0x09093f24u, 0x8383a43au, 0x2c2cc4b0u, 0x1a1a4668u, 0x1b1b416cu, 0x6e6e11a3u, 0x5a5a9d73u, 0xa0a04db6u,
        0x5252a553u, 0x3b3ba1ecu, 0xd6d61475u, 0xb3b334fau, 0x2929dfa4u, 0xe3e39fa1u, 0x2f2fcdbcu, 0x8484b126u,
        0x5353a257u, 0xd1d10169u, 0x00000000u, 0xededb599u, 0x2020e080u, 0xfcfcc2ddu, 0xb1b13af2u, 0x5b5b9a77u,
        0x6a6a0db3u, 0xcbcb4701u, 0xbebe17ceu, 0x3939afe4u, 0x4a4aed33u, 0x4c4cff2bu, 0x5858937bu, 0xcfcf5b11u,
        0xd0d0066du, 0xefefbb91u, 0xaaaa7b9eu, 0xfbfbd7c1u, 0x4343d217u, 0x4d4df82fu, 0x333399ccu, 0x8585b622u,
        0x4545c00fu, 0xf9f9d9c9u, 0x02020e08u, 0x7f7f66e7u, 0x5050ab5bu, 0x3c3cb4f0u, 0x9f9ff04au, 0xa8a87596u,
        0x5151ac5fu, 0xa3a344bau, 0x4040db1bu, 0x8f8f800au, 0x9292d37eu, 0x9d9dfe42u, 0x3838a8e0u, 0xf5f5fdf9u,
        0xbcbc19c6u, 0xb6b62feeu, 0xdada3045u, 0x2121e784u, 0x10107040u, 0xffffcbd1u, 0xf3f3efe1u, 0xd2d20865u,
        0xcdcd5519u, 0x0c0c2430u, 0x1313794cu, 0xececb29du, 0x5f5f8667u, 0x9797c86au, 0x4444c70bu, 0x1717655cu,
        0xc4c46a3du, 0xa7a758aau, 0x7e7e61e3u, 0x3d3db3f4u, 0x6464278bu, 0x5d5d886fu, 0x19194f64u, 0x737342d7u,
        0x60603b9bu, 0x8181aa32u, 0x4f4ff627u, 0xdcdc225du, 0x2222ee88u, 0x2a2ad6a8u, 0x9090dd76u, 0x88889516u,
        0x4646c903u, 0xeeeebc95u, 0xb8b805d6u, 0x14146c50u, 0xdede2c55u, 0x5e5e8163u, 0x0b0b312cu, 0xdbdb3741u,
        0xe0e096adu, 0x32329ec8u, 0x3a3aa6e8u, 0x0a0a3628u, 0x4949e43fu, 0x06061218u, 0x2424fc90u, 0x5c5c8f6bu,
        0xc2c27825u, 0xd3d30f61u, 0xacac6986u, 0x62623593u, 0x9191da72u, 0x9595c662u, 0xe4e48abdu, 0x797974ffu,
        0xe7e783b1u, 0xc8c84e0du, 0x373785dcu, 0x6d6d18afu, 0x8d8d8e02u, 0xd5d51d79u, 0x4e4ef123u, 0xa9a97292u,
        0x6c6c1fabu, 0x5656b943u, 0xf4f4fafdu, 0xeaeaa085u, 0x6565208fu, 0x7a7a7df3u, 0xaeae678eu, 0x08083820u,
        0xbaba0bdeu, 0x787873fbu, 0x2525fb94u, 0x2e2ecab8u, 0x1c1c5470u, 0xa6a65faeu, 0xb4b421e6u, 0xc6c66435u,
        0xe8e8ae8du, 0xdddd2559u, 0x747457cbu, 0x1f1f5d7cu, 0x4b4bea37u, 0xbdbd1ec2u, 0x8b8b9c1au, 0x8a8a9b1eu,
        0x70704bdbu, 0x3e3ebaf8u, 0xb5b526e2u, 0x66662983u, 0x4848e33bu, 0x0303090cu, 0xf6f6f4f5u, 0x0e0e2a38u,
        0x61613c9fu, 0x35358bd4u, 0x5757be47u, 0xb9b902d2u, 0x8686bf2eu, 0xc1c17129u, 0x1d1d5374u, 0x9e9ef74eu,
        0xe1e191a9u, 0xf8f8decdu, 0x9898e556u, 0x11117744u, 0x696904bfu, 0xd9d93949u, 0x8e8e870eu, 0x9494c166u,
        0x9b9bec5au, 0x1e1e5a78u, 0x8787b82au, 0xe9e9a989u, 0xcece5c15u, 0x5555b04fu, 0x2828d8a0u, 0xdfdf2b51u,
        0x8c8c8906u, 0xa1a14ab2u, 0x89899212u, 0x0d0d2334u, 0xbfbf10cau, 0xe6e684b5u, 0x4242d513u, 0x686803bbu,
        0x4141dc1fu, 0x9999e252u, 0x2d2dc3b4u, 0x0f0f2d3cu, 0xb0b03df6u, 0x5454b74bu, 0xbbbb0cdau, 0x16166258u,
    };
    static const u32 mt1[256] = {
        0x97636332u, 0xeb7c7c6fu, 0xc777775eu, 0xf77b7b7au, 0xe5f2f2e8u, 0xb76b6b0au, 0xa76f6f16u, 0x39c5c56du,
        0xc0303090u, 0x04010107u, 0x8767672eu, 0xac2b2bd1u, 0xd5fefeccu, 0x71d7d713u, 0x9aabab7cu, 0xc3767659u,
        0x05caca40u, 0x3e8282a3u, 0x09c9c949u, 0xef7d7d68u, 0xc5fafad0u, 0x7f595994u, 0x074747ceu, 0xedf0f0e6u,
        0x82adad6eu, 0x7dd4d41au, 0xbea2a243u, 0x8aafaf60u, 0x469c9cf9u, 0xa6a4a451u, 0xd3727245u, 0x2dc0c076u,
        0xeab7b728u, 0xd9fdfdc5u, 0x7a9393d4u, 0x982626f2u, 0xd8363682u, 0xfc3f3fbdu, 0xf1f7f7f3u, 0x1dcccc52u,
        0xd034348cu, 0xa2a5a556u, 0xb9e5e58du, 0xe9f1f1e1u, 0xdf71714cu, 0x4dd8d83eu, 0xc4313197u, 0x5415156bu,
        0x1004041cu, 0x31c7c763u, 0x8c2323e9u, 0x21c3c37fu, 0x60181848u, 0x6e9696cfu, 0x1405051bu, 0x5e9a9aebu,
        0x1c070715u, 0x4812127eu, 0x368080adu, 0xa5e2e298u, 0x81ebeba7u, 0x9c2727f5u, 0xfeb2b233u, 0xcf757550u,
        0x2409093fu, 0x3a8383a4u, 0xb02c2cc4u, 0x681a1a46u, 0x6c1b1b41u, 0xa36e6e11u, 0x735a5a9du, 0xb6a0a04du,
        0x535252a5u, 0xec3b3ba1u, 0x75d6d614u, 0xfab3b334u, 0xa42929dfu, 0xa1e3e39fu, 0xbc2f2fcdu, 0x268484b1u,
        0x575353a2u, 0x69d1d101u, 0x00000000u, 0x99ededb5u, 0x802020e0u, 0xddfcfcc2u, 0xf2b1b13au, 0x775b5b9au,
        0xb36a6a0du, 0x01cbcb47u, 0xcebebe17u, 0xe43939afu, 0x334a4aedu, 0x2b4c4cffu, 0x7b585893u, 0x11cfcf5bu,
        0x6dd0d006u, 0x91efefbbu, 0x9eaaaa7bu, 0xc1fbfbd7u, 0x174343d2u, 0x2f4d4df8u, 0xcc333399u, 0x228585b6u,
        0x0f4545c0u, 0xc9f9f9d9u, 0x0802020eu, 0xe77f7f66u, 0x5b5050abu, 0xf03c3cb4u, 0x4a9f9ff0u, 0x96a8a875u,
        0x5f5151acu, 0xbaa3a344u, 0x1b4040dbu, 0x0a8f8f80u, 0x7e9292d3u, 0x429d9dfeu, 0xe03838a8u, 0xf9f5f5fdu,
        0xc6bcbc19u, 0xeeb6b62fu, 0x45dada30u, 0x842121e7u, 0x40101070u, 0xd1ffffcbu, 0xe1f3f3efu, 0x65d2d208u,
        0x19cdcd55u, 0x300c0c24u, 0x4c131379u, 0x9dececb2u, 0x675f5f86u, 0x6a9797c8u, 0x0b4444c7u, 0x5c171765u,
        0x3dc4c46au, 0xaaa7a758u, 0xe37e7e61u, 0xf43d3db3u, 0x8b646427u, 0x6f5d5d88u, 0x6419194fu, 0xd7737342u,
        0x9b60603bu, 0x328181aau, 0x274f4ff6u, 0x5ddcdc22u, 0x882222eeu, 0xa82a2ad6u, 0x769090ddu, 0x16888895u,
        0x034646c9u, 0x95eeeebcu, 0xd6b8b805u, 0x5014146cu, 0x55dede2cu, 0x635e5e81u, 0x2c0b0b31u, 0x41dbdb37u,
        0xade0e096u, 0xc832329eu, 0xe83a3aa6u, 0x280a0a36u, 0x3f4949e4u, 0x18060612u, 0x902424fcu, 0x6b5c5c8fu,
        0x25c2c278u, 0x61d3d30fu, 0x86acac69u, 0x93626235u, 0x729191dau, 0x629595c6u, 0xbde4e48au, 0xff797974u,
        0xb1e7e783u, 0x0dc8c84eu, 0xdc373785u, 0xaf6d6d18u, 0x028d8d8eu, 0x79d5d51du, 0x234e4ef1u, 0x92a9a972u,
        0xab6c6c1fu, 0x435656b9u, 0xfdf4f4fau, 0x85eaeaa0u, 0x8f656520u, 0xf37a7a7du, 0x8eaeae67u, 0x20080838u,
        0xdebaba0bu, 0xfb787873u, 0x942525fbu, 0xb82e2ecau, 0x701c1c54u, 0xaea6a65fu, 0xe6b4b421u, 0x35c6c664u,
        0x8de8e8aeu, 0x59dddd25u, 0xcb747457u, 0x7c1f1f5du, 0x374b4beau, 0xc2bdbd1eu, 0x1a8b8b9cu, 0x1e8a8a9bu,
        0xdb70704bu, 0xf83e3ebau, 0xe2b5b526u, 0x83666629u, 0x3b4848e3u, 0x0c030309u, 0xf5f6f6f4u, 0x380e0e2au,
        0x9f61613cu, 0xd435358bu, 0x475757beu, 0xd2b9b902u, 0x2e8686bfu, 0x29c1c171u, 0x741d1d53u, 0x4e9e9ef7u,
        0xa9e1e191u, 0xcdf8f8deu, 0x569898e5u, 0x44111177u, 0xbf696904u, 0x49d9d939u, 0x0e8e8e87u, 0x669494c1u,
        0x5a9b9becu, 0x781e1e5au, 0x2a8787b8u, 0x89e9e9a9u, 0x15cece5cu, 0x4f5555b0u, 0xa02828d8u, 0x51dfdf2bu,
        0x068c8c89u, 0xb2a1a14au, 0x12898992u, 0x340d0d23u, 0xcabfbf10u, 0xb5e6e684u, 0x134242d5u, 0xbb686803u,
        0x1f4141dcu, 0x529999e2u, 0xb42d2dc3u, 0x3c0f0f2du, 0xf6b0b03du, 0x4b5454b7u, 0xdabbbb0cu, 0x58161662u,
    };
    static const u32 mt2[256] = {
        0x32976363u, 0x6feb7c7cu, 0x5ec77777u, 0x7af77b7bu, 0xe8e5f2f2u, 0x0ab76b6bu, 0x16a76f6fu, 0x6d39c5c5u,
        0x90c03030u, 0x07040101u, 0x2e876767u, 0xd1ac2b2bu, 0xccd5fefeu, 0x1371d7d7u, 0x7c9aababu, 0x59c37676u,
        0x4005cacau, 0xa33e8282u, 0x4909c9c9u, 0x68ef7d7du, 0xd0c5fafau, 0x947f5959u, 0xce074747u, 0xe6edf0f0u,
        0x6e82adadu, 0x1a7dd4d4u, 0x43bea2a2u, 0x608aafafu, 0xf9469c9cu, 0x51a6a4a4u, 0x45d37272u, 0x762dc0c0u,
        0x28eab7b7u, 0xc5d9fdfdu, 0xd47a9393u, 0xf2982626u, 0x82d83636u, 0xbdfc3f3fu, 0xf3f1f7f7u, 0x521dccccu,
        0x8cd03434u, 0x56a2a5a5u, 0x8db9e5e5u, 0xe1e9f1f1u, 0x4cdf7171u, 0x3e4dd8d8u, 0x97c43131u, 0x6b541515u,
        0x1c100404u, 0x6331c7c7u, 0xe98c2323u, 0x7f21c3c3u, 0x48601818u, 0xcf6e9696u, 0x1b140505u, 0xeb5e9a9au,
        0x151c0707u, 0x7e481212u, 0xad368080u, 0x98a5e2e2u, 0xa781ebebu, 0xf59c2727u, 0x33feb2b2u, 0x50cf7575u,
        0x3f240909u, 0xa43a8383u, 0xc4b02c2cu, 0x46681a1au, 0x416c1b1bu, 0x11a36e6eu, 0x9d735a5au, 0x4db6a0a0u,
        0xa5535252u, 0xa1ec3b3bu, 0x1475d6d6u, 0x34fab3b3u, 0xdfa42929u, 0x9fa1e3e3u, 0xcdbc2f2fu, 0xb1268484u,
        0xa2575353u, 0x0169d1d1u, 0x00000000u, 0xb599ededu, 0xe0802020u, 0xc2ddfcfcu, 0x3af2b1b1u, 0x9a775b5bu,
        0x0db36a6au, 0x4701cbcbu, 0x17cebebeu, 0xafe43939u, 0xed334a4au, 0xff2b4c4cu, 0x937b5858u, 0x5b11cfcfu,
        0x066dd0d0u, 0xbb91efefu, 0x7b9eaaaau, 0xd7c1fbfbu, 0xd2174343u, 0xf82f4d4du, 0x99cc3333u, 0xb6228585u,
        0xc00f4545u, 0xd9c9f9f9u, 0x0e080202u, 0x66e77f7fu, 0xab5b5050u, 0xb4f03c3cu, 0xf04a9f9fu, 0x7596a8a8u,
        0xac5f5151u, 0x44baa3a3u, 0xdb1b4040u, 0x800a8f8fu, 0xd37e9292u, 0xfe429d9du, 0xa8e03838u, 0xfdf9f5f5u,
        0x19c6bcbcu, 0x2feeb6b6u, 0x3045dadau, 0xe7842121u, 0x70401010u, 0xcbd1ffffu, 0xefe1f3f3u, 0x0865d2d2u,
        0x5519cdcdu, 0x24300c0cu, 0x794c1313u, 0xb29dececu, 0x86675f5fu, 0xc86a9797u, 0xc70b4444u, 0x655c1717u,
        0x6a3dc4c4u, 0x58aaa7a7u, 0x61e37e7eu, 0xb3f43d3du, 0x278b6464u, 0x886f5d5du, 0x4f641919u, 0x42d77373u,
        0x3b9b6060u, 0xaa328181u, 0xf6274f4fu, 0x225ddcdcu, 0xee882222u, 0xd6a82a2au, 0xdd769090u, 0x95168888u,
        0xc9034646u, 0xbc95eeeeu, 0x05d6b8b8u, 0x6c501414u, 0x2c55dedeu, 0x81635e5eu, 0x312c0b0bu, 0x3741dbdbu,
        0x96ade0e0u, 0x9ec83232u, 0xa6e83a3au, 0x36280a0au, 0xe43f4949u, 0x12180606u, 0xfc902424u, 0x8f6b5c5cu,
        0x7825c2c2u, 0x0f61d3d3u, 0x6986acacu, 0x35936262u, 0xda729191u, 0xc6629595u, 0x8abde4e4u, 0x74ff7979u,
        0x83b1e7e7u, 0x4e0dc8c8u, 0x85dc3737u, 0x18af6d6du, 0x8e028d8du, 0x1d79d5d5u, 0xf1234e4eu, 0x7292a9a9u,
        0x1fab6c6cu, 0xb9435656u, 0xfafdf4f4u, 0xa085eaeau, 0x208f6565u, 0x7df37a7au, 0x678eaeaeu, 0x38200808u,
        0x0bdebabau, 0x73fb7878u, 0xfb942525u, 0xcab82e2eu, 0x54701c1cu, 0x5faea6a6u, 0x21e6b4b4u, 0x6435c6c6u,
        0xae8de8e8u, 0x2559ddddu, 0x57cb7474u, 0x5d7c1f1fu, 0xea374b4bu, 0x1ec2bdbdu, 0x9c1a8b8bu, 0x9b1e8a8au,
        0x4bdb7070u, 0xbaf83e3eu, 0x26e2b5b5u, 0x29836666u, 0xe33b4848u, 0x090c0303u, 0xf4f5f6f6u, 0x2a380e0eu,
        0x3c9f6161u, 0x8bd43535u, 0xbe475757u, 0x02d2b9b9u, 0xbf2e8686u, 0x7129c1c1u, 0x53741d1du, 0xf74e9e9eu,
        0x91a9e1e1u, 0xdecdf8f8u, 0xe5569898u, 0x77441111u, 0x04bf6969u, 0x3949d9d9u, 0x870e8e8eu, 0xc1669494u,
        0xec5a9b9bu, 0x5a781e1eu, 0xb82a8787u, 0xa989e9e9u, 0x5c15ceceu, 0xb04f5555u, 0xd8a02828u, 0x2b51dfdfu,
        0x89068c8cu, 0x4ab2a1a1u, 0x92128989u, 0x23340d0du, 0x10cabfbfu, 0x84b5e6e6u, 0xd5134242u, 0x03bb6868u,
        0xdc1f4141u, 0xe2529999u, 0xc3b42d2du, 0x2d3c0f0fu, 0x3df6b0b0u, 0xb74b5454u, 0x0cdabbbbu, 0x62581616u,
    };
    static const u32 mt3[256] = {
        0x63329763u, 0x7c6feb7cu, 0x775ec777u, 0x7b7af77bu, 0xf2e8e5f2u, 0x6b0ab76bu, 0x6f16a76fu, 0xc56d39c5u,
        0x3090c030u, 0x01070401u, 0x672e8767u, 0x2bd1ac2bu, 0xfeccd5feu, 0xd71371d7u, 0xab7c9aabu, 0x7659c376u,
        0xca4005cau, 0x82a33e82u, 0xc94909c9u, 0x7d68ef7du, 0xfad0c5fau, 0x59947f59u, 0x47ce0747u, 0xf0e6edf0u,
        0xad6e82adu, 0xd41a7dd4u, 0xa243bea2u, 0xaf608aafu, 0x9cf9469cu, 0xa451a6a4u, 0x7245d372u, 0xc0762dc0u,
        0xb728eab7u, 0xfdc5d9fdu, 0x93d47a93u, 0x26f29826u, 0x3682d836u, 0x3fbdfc3fu, 0xf7f3f1f7u, 0xcc521dccu,
        0x348cd034u, 0xa556a2a5u, 0xe58db9e5u, 0xf1e1e9f1u, 0x714cdf71u, 0xd83e4dd8u, 0x3197c431u, 0x156b5415u,
        0x041c1004u, 0xc76331c7u, 0x23e98c23u, 0xc37f21c3u, 0x18486018u, 0x96cf6e96u, 0x051b1405u, 0x9aeb5e9au,
        0x07151c07u, 0x127e4812u, 0x80ad3680u, 0xe298a5e2u, 0xeba781ebu, 0x27f59c27u, 0xb233feb2u, 0x7550cf75u,
        0x093f2409u, 0x83a43a83u, 0x2cc4b02cu, 0x1a46681au, 0x1b416c1bu, 0x6e11a36eu, 0x5a9d735au, 0xa04db6a0u,
        0x52a55352u, 0x3ba1ec3bu, 0xd61475d6u, 0xb334fab3u, 0x29dfa429u, 0xe39fa1e3u, 0x2fcdbc2fu, 0x84b12684u,
        0x53a25753u, 0xd10169d1u, 0x00000000u, 0xedb599edu, 0x20e08020u, 0xfcc2ddfcu, 0xb13af2b1u, 0x5b9a775bu,
        0x6a0db36au, 0xcb4701cbu, 0xbe17cebeu, 0x39afe439u, 0x4aed334au, 0x4cff2b4cu, 0x58937b58u, 0xcf5b11cfu,
        0xd0066dd0u, 0xefbb91efu, 0xaa7b9eaau, 0xfbd7c1fbu, 0x43d21743u, 0x4df82f4du, 0x3399cc33u, 0x85b62285u,
        0x45c00f45u, 0xf9d9c9f9u, 0x020e0802u, 0x7f66e77fu, 0x50ab5b50u, 0x3cb4f03cu, 0x9ff04a9fu, 0xa87596a8u,
        0x51ac5f51u, 0xa344baa3u, 0x40db1b40u, 0x8f800a8fu, 0x92d37e92u, 0x9dfe429du, 0x38a8e038u, 0xf5fdf9f5u,
        0xbc19c6bcu, 0xb62feeb6u, 0xda3045dau, 0x21e78421u, 0x10704010u, 0xffcbd1ffu, 0xf3efe1f3u, 0xd20865d2u,
        0xcd5519cdu, 0x0c24300cu, 0x13794c13u, 0xecb29decu, 0x5f86675fu, 0x97c86a97u, 0x44c70b44u, 0x17655c17u,
        0xc46a3dc4u, 0xa758aaa7u, 0x7e61e37eu, 0x3db3f43du, 0x64278b64u, 0x5d886f5du, 0x194f6419u, 0x7342d773u,
        0x603b9b60u, 0x81aa3281u, 0x4ff6274fu, 0xdc225ddcu, 0x22ee8822u, 0x2ad6a82au, 0x90dd7690u, 0x88951688u,
        0x46c90346u, 0xeebc95eeu, 0xb805d6b8u, 0x146c5014u, 0xde2c55deu, 0x5e81635eu, 0x0b312c0bu, 0xdb3741dbu,
        0xe096ade0u, 0x329ec832u, 0x3aa6e83au, 0x0a36280au, 0x49e43f49u, 0x06121806u, 0x24fc9024u, 0x5c8f6b5cu,
        0xc27825c2u, 0xd30f61d3u, 0xac6986acu, 0x62359362u, 0x91da7291u, 0x95c66295u, 0xe48abde4u, 0x7974ff79u,
        0xe783b1e7u, 0xc84e0dc8u, 0x3785dc37u, 0x6d18af6du, 0x8d8e028du, 0xd51d79d5u, 0x4ef1234eu, 0xa97292a9u,
        0x6c1fab6cu, 0x56b94356u, 0xf4fafdf4u, 0xeaa085eau, 0x65208f65u, 0x7a7df37au, 0xae678eaeu, 0x08382008u,
        0xba0bdebau, 0x7873fb78u, 0x25fb9425u, 0x2ecab82eu, 0x1c54701cu, 0xa65faea6u, 0xb421e6b4u, 0xc66435c6u,
        0xe8ae8de8u, 0xdd2559ddu, 0x7457cb74u, 0x1f5d7c1fu, 0x4bea374bu, 0xbd1ec2bdu, 0x8b9c1a8bu, 0x8a9b1e8au,
        0x704bdb70u, 0x3ebaf83eu, 0xb526e2b5u, 0x66298366u, 0x48e33b48u, 0x03090c03u, 0xf6f4f5f6u, 0x0e2a380eu,
        0x613c9f61u, 0x358bd435u, 0x57be4757u, 0xb902d2b9u, 0x86bf2e86u, 0xc17129c1u, 0x1d53741du, 0x9ef74e9eu,
        0xe191a9e1u, 0xf8decdf8u, 0x98e55698u, 0x11774411u, 0x6904bf69u, 0xd93949d9u, 0x8e870e8eu, 0x94c16694u,
        0x9bec5a9bu, 0x1e5a781eu, 0x87b82a87u, 0xe9a989e9u, 0xce5c15ceu, 0x55b04f55u, 0x28d8a028u, 0xdf2b51dfu,
        0x8c89068cu, 0xa14ab2a1u, 0x89921289u, 0x0d23340du, 0xbf10cabfu, 0xe684b5e6u, 0x42d51342u, 0x6803bb68u,
        0x41dc1f41u, 0x99e25299u, 0x2dc3b42du, 0x0f2d3c0fu, 0xb03df6b0u, 0x54b74b54u, 0xbb0cdabbu, 0x16625816u,
    };
    u32 c0 = 0, c1 = 0, c2 = 0, c3 = 0;
    u32 r0 = 0, r1 = 0, r2 = 0, r3 = 0;
    u32 tmp, xt;

    xt = S[i0];
    tmp = mt0[(xt >> 24) & 0xff]; c0 ^= tmp;
    tmp = mt1[(xt >> 16) & 0xff]; c0 ^= tmp; r1 ^= tmp;
    tmp = mt2[(xt >>  8) & 0xff]; c0 ^= tmp; r2 ^= tmp;
    tmp = mt3[(xt >>  0) & 0xff]; c0 ^= tmp; r3 ^= tmp;
    xt = S[i1];
    tmp = mt0[(xt >> 24) & 0xff]; c1 ^= tmp; r0 ^= tmp;
    tmp = mt1[(xt >> 16) & 0xff]; c1 ^= tmp;
    tmp = mt2[(xt >>  8) & 0xff]; c1 ^= tmp; r2 ^= tmp;
    tmp = mt3[(xt >>  0) & 0xff]; c1 ^= tmp; r3 ^= tmp;
    xt = S[i2];
    tmp = mt0[(xt >> 24) & 0xff]; c2 ^= tmp; r0 ^= tmp;
    tmp = mt1[(xt >> 16) & 0xff]; c2 ^= tmp; r1 ^= tmp;
    tmp = mt2[(xt >>  8) & 0xff]; c2 ^= tmp;
    tmp = mt3[(xt >>  0) & 0xff]; c2 ^= tmp; r3 ^= tmp;
    xt = S[i3];
    tmp = mt0[(xt >> 24) & 0xff]; c3 ^= tmp; r0 ^= tmp;
    tmp = mt1[(xt >> 16) & 0xff]; c3 ^= tmp; r1 ^= tmp;
    tmp = mt2[(xt >>  8) & 0xff]; c3 ^= tmp; r2 ^= tmp;
    tmp = mt3[(xt >>  0) & 0xff]; c3 ^= tmp;

    S[i0] = ((c0 ^ (r0 <<  0)) & 0xFF000000u) |
            ((c1 ^ (r1 <<  0)) & 0x00FF0000u) |
            ((c2 ^ (r2 <<  0)) & 0x0000FF00u) |
            ((c3 ^ (r3 <<  0)) & 0x000000FFu);
    S[i1] = ((c1 ^ (r0 <<  8)) & 0xFF000000u) |
            ((c2 ^ (r1 <<  8)) & 0x00FF0000u) |
            ((c3 ^ (r2 <<  8)) & 0x0000FF00u) |
            ((c0 ^ (r3 >> 24)) & 0x000000FFu);
    S[i2] = ((c2 ^ (r0 << 16)) & 0xFF000000u) |
            ((c3 ^ (r1 << 16)) & 0x00FF0000u) |
            ((c0 ^ (r2 >> 16)) & 0x0000FF00u) |
            ((c1 ^ (r3 >> 16)) & 0x000000FFu);
    S[i3] = ((c3 ^ (r0 << 24)) & 0xFF000000u) |
            ((c0 ^ (r1 >>  8)) & 0x00FF0000u) |
            ((c1 ^ (r2 >>  8)) & 0x0000FF00u) |
            ((c2 ^ (r3 >>  8)) & 0x000000FFu);
}

/* rotate state array (36 words) right by rc positions */
__device__ static inline void gr_fugue_ror36(u32 *S, int rc)
{
    u32 tmp[36];
    int i;
    if (rc == 0) return;
    for (i = 0; i < 36; i++) tmp[i] = S[i];
    for (i = 0; i < 36; i++) S[(i + rc) % 36] = tmp[i];
}

/* one message word; *rshift is the round phase (0, 1 or 2 for FUGUE-512) */
__device__ static inline void gr_fugue_word512(u32 *S, int *rshift, u32 w)
{
    int rs = *rshift;
    if (rs == 0) {
        S[22] ^= S[ 0];
        S[ 0] = w;
        S[ 8] ^= S[ 0];
        S[ 1] ^= S[24];
        S[ 4] ^= S[27];
        S[ 7] ^= S[30];
        S[33] ^= S[ 1];
        S[34] ^= S[ 2];
        S[35] ^= S[ 3];
        S[15] ^= S[ 1];
        S[16] ^= S[ 2];
        S[17] ^= S[ 3];
        gr_fugue_smix(S, 33, 34, 35,  0);
        S[30] ^= S[34];
        S[31] ^= S[35];
        S[32] ^= S[ 0];
        S[12] ^= S[34];
        S[13] ^= S[35];
        S[14] ^= S[ 0];
        gr_fugue_smix(S, 30, 31, 32, 33);
        S[27] ^= S[31];
        S[28] ^= S[32];
        S[29] ^= S[33];
        S[ 9] ^= S[31];
        S[10] ^= S[32];
        S[11] ^= S[33];
        gr_fugue_smix(S, 27, 28, 29, 30);
        S[24] ^= S[28];
        S[25] ^= S[29];
        S[26] ^= S[30];
        S[ 6] ^= S[28];
        S[ 7] ^= S[29];
        S[ 8] ^= S[30];
        gr_fugue_smix(S, 24, 25, 26, 27);
        *rshift = 1;
    } else if (rs == 1) {
        S[10] ^= S[24];
        S[24] = w;
        S[32] ^= S[24];
        S[25] ^= S[12];
        S[28] ^= S[15];
        S[31] ^= S[18];
        S[21] ^= S[25];
        S[22] ^= S[26];
        S[23] ^= S[27];
        S[ 3] ^= S[25];
        S[ 4] ^= S[26];
        S[ 5] ^= S[27];
        gr_fugue_smix(S, 21, 22, 23, 24);
        S[18] ^= S[22];
        S[19] ^= S[23];
        S[20] ^= S[24];
        S[ 0] ^= S[22];
        S[ 1] ^= S[23];
        S[ 2] ^= S[24];
        gr_fugue_smix(S, 18, 19, 20, 21);
        S[15] ^= S[19];
        S[16] ^= S[20];
        S[17] ^= S[21];
        S[33] ^= S[19];
        S[34] ^= S[20];
        S[35] ^= S[21];
        gr_fugue_smix(S, 15, 16, 17, 18);
        S[12] ^= S[16];
        S[13] ^= S[17];
        S[14] ^= S[18];
        S[30] ^= S[16];
        S[31] ^= S[17];
        S[32] ^= S[18];
        gr_fugue_smix(S, 12, 13, 14, 15);
        *rshift = 2;
    } else {
        S[34] ^= S[12];
        S[12] = w;
        S[20] ^= S[12];
        S[13] ^= S[ 0];
        S[16] ^= S[ 3];
        S[19] ^= S[ 6];
        S[ 9] ^= S[13];
        S[10] ^= S[14];
        S[11] ^= S[15];
        S[27] ^= S[13];
        S[28] ^= S[14];
        S[29] ^= S[15];
        gr_fugue_smix(S,  9, 10, 11, 12);
        S[ 6] ^= S[10];
        S[ 7] ^= S[11];
        S[ 8] ^= S[12];
        S[24] ^= S[10];
        S[25] ^= S[11];
        S[26] ^= S[12];
        gr_fugue_smix(S,  6,  7,  8,  9);
        S[ 3] ^= S[ 7];
        S[ 4] ^= S[ 8];
        S[ 5] ^= S[ 9];
        S[21] ^= S[ 7];
        S[22] ^= S[ 8];
        S[23] ^= S[ 9];
        gr_fugue_smix(S,  3,  4,  5,  6);
        S[ 0] ^= S[ 4];
        S[ 1] ^= S[ 5];
        S[ 2] ^= S[ 6];
        S[18] ^= S[ 4];
        S[19] ^= S[ 5];
        S[20] ^= S[ 6];
        gr_fugue_smix(S,  0,  1,  2,  3);
        *rshift = 0;
    }
}

__device__ void gr_fugue512(const u8 *in, u32 len, u8 out[64])
{
    static const u32 iv[16] = {
        0x8807a57eu, 0xe616af75u, 0xc5d3e4dbu, 0xac9ab027u,
        0xd915f117u, 0xb6eecc54u, 0x06e8020bu, 0x4a92efd1u,
        0xaac6e2c9u, 0xddb21398u, 0xcae65838u, 0x437f203fu,
        0x25ea78e7u, 0x951fddd6u, 0xda6ed11du, 0xe13e3567u,
    };
    static const int oidx[16] = { 1, 2, 3, 4, 9, 10, 11, 12, 18, 19, 20, 21, 27, 28, 29, 30 };
    u32 S[36];
    u32 i, nb, rem, p;
    int rshift = 0;
    u64 bits = (u64)len * 8;

    for (i = 0; i < 36; i++) S[i] = 0;
    for (i = 0; i < 16; i++) S[20 + i] = iv[i];

    nb = len >> 2;
    for (i = 0; i < nb; i++) {
        const u8 *q = in + i * 4;
        p = ((u32)q[0] << 24) | ((u32)q[1] << 16) | ((u32)q[2] << 8) | (u32)q[3];
        gr_fugue_word512(S, &rshift, p);
    }
    rem = len & 3;
    if (rem) {
        p = 0;
        for (i = 0; i < rem; i++) p = (p << 8) | (u32)in[nb * 4 + i];
        for (i = rem; i < 4; i++) p <<= 8;
        gr_fugue_word512(S, &rshift, p);
    }
    gr_fugue_word512(S, &rshift, (u32)(bits >> 32));
    gr_fugue_word512(S, &rshift, (u32)bits);

    /* final transformation */
    gr_fugue_ror36(S, 12 * rshift);
    for (i = 0; i < 32; i++) {
        gr_fugue_ror36(S, 3);
        S[ 0] ^= S[4];
        S[ 1] ^= S[5];
        S[ 2] ^= S[6];
        S[18] ^= S[4];
        S[19] ^= S[5];
        S[20] ^= S[6];
        gr_fugue_smix(S, 0, 1, 2, 3);
    }
    for (i = 0; i < 13; i++) {
        S[ 4] ^= S[0]; S[ 9] ^= S[0]; S[18] ^= S[0]; S[27] ^= S[0];
        gr_fugue_ror36(S, 9); gr_fugue_smix(S, 0, 1, 2, 3);
        S[ 4] ^= S[0]; S[10] ^= S[0]; S[18] ^= S[0]; S[27] ^= S[0];
        gr_fugue_ror36(S, 9); gr_fugue_smix(S, 0, 1, 2, 3);
        S[ 4] ^= S[0]; S[10] ^= S[0]; S[19] ^= S[0]; S[27] ^= S[0];
        gr_fugue_ror36(S, 9); gr_fugue_smix(S, 0, 1, 2, 3);
        S[ 4] ^= S[0]; S[10] ^= S[0]; S[19] ^= S[0]; S[28] ^= S[0];
        gr_fugue_ror36(S, 8); gr_fugue_smix(S, 0, 1, 2, 3);
    }
    S[ 4] ^= S[0]; S[ 9] ^= S[0]; S[18] ^= S[0]; S[27] ^= S[0];

    for (i = 0; i < 16; i++) {
        u32 v = S[oidx[i]];
        out[4 * i + 0] = (u8)(v >> 24);
        out[4 * i + 1] = (u8)(v >> 16);
        out[4 * i + 2] = (u8)(v >> 8);
        out[4 * i + 3] = (u8)v;
    }
}

#endif /* GR_C_CUH */
/*
 * gr_d.cuh - portable CUDA device implementations of GhostRider's
 *            Shabal-512, Skein-512 (512-bit output) and Whirlpool.
 *
 * One-shot hashing of arbitrary len bytes; output matches the Go
 * deatil/go-hash packages (shabal.New(512), skein512.NewHash(64),
 * whirlpool.New) after h.Write(in); h.Sum(nil).
 *
 * Only plain C/C++ is used: no CUDA intrinsics, no includes, no stdlib.
 * All helper symbols are prefixed with gr_shabal_, gr_skein_, gr_whirlpool_.
 */
#ifndef GR_SHABAL_GR_D_CUH
#define GR_SHABAL_GR_D_CUH

typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
typedef unsigned long long u64;

/* =========================================================================
 * Shabal-512
 * ========================================================================= */

__device__ static inline u32 gr_shabal_rotl(u32 x, u32 n)
{
    return (x << n) | (x >> (32u - n));
}

/* Processes one 64-byte block; *wp is the 64-bit block counter W. */
__device__ static void gr_shabal_core(u32 st[44], u64 *wp, const u8 *data)
{
    u32 A[12], B[16], C[16], M[16];
    u32 i, k;
    u64 w;

    for (i = 0; i < 12; i++) A[i] = st[i];
    for (i = 0; i < 16; i++) B[i] = st[12 + i];
    for (i = 0; i < 16; i++) C[i] = st[28 + i];
    for (i = 0; i < 16; i++) {
        M[i] = (u32)data[4u * i]
             | ((u32)data[4u * i + 1u] << 8)
             | ((u32)data[4u * i + 2u] << 16)
             | ((u32)data[4u * i + 3u] << 24);
    }

    for (i = 0; i < 16; i++) {
        B[i] += M[i];
        B[i] = gr_shabal_rotl(B[i], 17u);
    }

    w = *wp;
    A[0] ^= (u32)w;
    A[1] ^= (u32)(w >> 32);
    *wp = w + 1ULL;

    for (k = 0; k < 48u; k++) {
        u32 ai = k % 12u;
        u32 ap = (k + 11u) % 12u;
        u32 bi = k & 15u;
        u32 ci = (24u - (k & 15u)) & 15u;
        u32 bj = (13u + k) & 15u;
        u32 b1 = (9u + k) & 15u;
        u32 b2 = (6u + k) & 15u;
        u32 mi = k & 15u;
        A[ai] = ((A[ai] ^ (gr_shabal_rotl(A[ap], 15u) * 5u) ^ C[ci]) * 3u)
              ^ B[bj] ^ (B[b1] & ~B[b2]) ^ M[mi];
        B[bi] = ~gr_shabal_rotl(B[bi], 1u) ^ A[ai];
    }

    A[11] += C[6] + C[10] + C[14];
    A[10] += C[5] + C[9] + C[13];
    A[9]  += C[4] + C[8] + C[12];
    A[8]  += C[3] + C[7] + C[11];
    A[7]  += C[2] + C[6] + C[10];
    A[6]  += C[1] + C[5] + C[9];
    A[5]  += C[0] + C[4] + C[8];
    A[4]  += C[15] + C[3] + C[7];
    A[3]  += C[14] + C[2] + C[6];
    A[2]  += C[13] + C[1] + C[5];
    A[1]  += C[12] + C[0] + C[4];
    A[0]  += C[11] + C[15] + C[3];

    for (i = 0; i < 16; i++) {
        u32 tmp = B[i];
        B[i] = C[i] - M[i];
        C[i] = tmp;
    }

    for (i = 0; i < 12; i++) st[i] = A[i];
    for (i = 0; i < 16; i++) st[12 + i] = B[i];
    for (i = 0; i < 16; i++) st[28 + i] = C[i];
}

__device__ void gr_shabal512(const u8 *in, u32 len, u8 out[64])
{
    static const u32 iv[44] = {
        0x20728DFDu, 0x46C0BD53u, 0xE782B699u, 0x55304632u,
        0x71B4EF90u, 0x0EA9E82Cu, 0xDBB930F1u, 0xFAD06B8Bu,
        0xBE0CAE40u, 0x8BD14410u, 0x76D2ADACu, 0x28ACAB7Fu,
        0xC1099CB7u, 0x07B385F3u, 0xE7442C26u, 0xCC8AD640u,
        0xEB6F56C7u, 0x1EA81AA9u, 0x73B9D314u, 0x1DE85D08u,
        0x48910A5Au, 0x893B22DBu, 0xC5A0DF44u, 0xBBC4324Eu,
        0x72D2F240u, 0x75941D99u, 0x6D8BDE82u, 0xA1A7502Bu,
        0xD9BF68D1u, 0x58BAD750u, 0x56028CB2u, 0x8134F359u,
        0xB5D469D8u, 0x941A8CC2u, 0x418B2A6Eu, 0x04052780u,
        0x7F07D787u, 0x5194358Fu, 0x3C60D665u, 0xBE97D79Au,
        0x950C3434u, 0xAED9A06Du, 0x2537DC8Du, 0x7CDB5969u
    };
    u32 st[44];
    u8 buf[64];
    u64 W = 1ULL;
    u32 i, off = 0, rem = len;

    for (i = 0; i < 44; i++) st[i] = iv[i];

    while (rem >= 64u) {
        gr_shabal_core(st, &W, in + off);
        off += 64u;
        rem -= 64u;
    }

    for (i = 0; i < rem; i++) buf[i] = in[off + i];
    buf[rem] = 0x80;
    for (i = rem + 1u; i < 64u; i++) buf[i] = 0;

    for (i = 0; i < 4u; i++) {
        gr_shabal_core(st, &W, buf);
        W--;
    }

    for (i = 0; i < 16u; i++) {
        u32 v = st[28u + i];
        out[4u * i]      = (u8)v;
        out[4u * i + 1u] = (u8)(v >> 8);
        out[4u * i + 2u] = (u8)(v >> 16);
        out[4u * i + 3u] = (u8)(v >> 24);
    }
}

/* =========================================================================
 * Skein-512 (Threefish-512 UBI, 512-bit output / 512-bit state)
 * ========================================================================= */

__device__ static inline u64 gr_skein_rotl(u64 x, u32 n)
{
    return (x << n) | (x >> (64u - n));
}

__device__ static inline u64 gr_skein_load64(const u8 *p)
{
    return (u64)p[0]
         | ((u64)p[1] << 8)
         | ((u64)p[2] << 16)
         | ((u64)p[3] << 24)
         | ((u64)p[4] << 32)
         | ((u64)p[5] << 40)
         | ((u64)p[6] << 48)
         | ((u64)p[7] << 56);
}

/* One Threefish-512 UBI block: dst = src ^ E_k,t(src).  dst may alias src. */
__device__ static void gr_skein_block(u64 k[8], const u64 t[2], u64 dst[8], const u64 src[8])
{
    static const u8 rotA[4][4] = {
        { 46, 36, 19, 37 },
        { 33, 27, 14, 42 },
        { 17, 49, 36, 39 },
        { 44,  9, 54, 56 }
    };
    static const u8 rotB[4][4] = {
        { 39, 30, 34, 24 },
        { 13, 50, 10, 17 },
        { 25, 29, 39, 43 },
        {  8, 35, 56, 22 }
    };
    static const u8 pr[4][4][2] = {
        { { 0, 1 }, { 2, 3 }, { 4, 5 }, { 6, 7 } },
        { { 2, 1 }, { 4, 7 }, { 6, 5 }, { 0, 3 } },
        { { 4, 1 }, { 6, 3 }, { 0, 5 }, { 2, 7 } },
        { { 6, 1 }, { 0, 7 }, { 2, 5 }, { 4, 3 } }
    };
    u64 x[8], kw[9], tw[3];
    int i, s, r, j;

    for (i = 0; i < 8; i++) x[i] = src[i];
    for (i = 0; i < 8; i++) kw[i] = k[i];
    kw[8] = 0x1bd11bdaa9fc1a22ULL;
    for (i = 0; i < 8; i++) kw[8] ^= k[i];
    tw[0] = t[0];
    tw[1] = t[1];
    tw[2] = t[0] ^ t[1];

    for (s = 0; s <= 18; s++) {
        for (i = 0; i < 8; i++) x[i] += kw[(s + i) % 9];
        x[5] += tw[s % 3];
        x[6] += tw[(s + 1) % 3];
        x[7] += (u64)s;
        if (s == 18) break;
        for (r = 0; r < 4; r++) {
            const u8 *rot = (s & 1) ? rotB[r] : rotA[r];
            for (j = 0; j < 4; j++) {
                int a = pr[r][j][0];
                int b = pr[r][j][1];
                x[a] += x[b];
                x[b] = gr_skein_rotl(x[b], rot[j]) ^ x[a];
            }
        }
    }

    for (i = 0; i < 8; i++) dst[i] = src[i] ^ x[i];
}

__device__ void gr_skein512(const u8 *in, u32 len, u8 out[64])
{
    static const u64 iv[8] = {
        0x4903ADFF749C51CEULL, 0x0D95DE399746DF03ULL,
        0x8FD1934127C79BCEULL, 0x9A255629FF352CB1ULL,
        0x5DB62599DF6CA7B0ULL, 0xEABE394CA9D5C3F4ULL,
        0x991112C71A75B523ULL, 0xAE18A40B660FCC33ULL
    };
    u64 k[8], t[2], u[8];
    u8 x[64];
    u32 i, j, off = 0, rem = len;

    for (i = 0; i < 8; i++) k[i] = iv[i];
    t[0] = 0;
    t[1] = ((u64)48 << 56) | (1ULL << 62); /* message type, first block */

    while (rem > 64u) {
        for (j = 0; j < 8; j++) u[j] = gr_skein_load64(in + off + 8u * j);
        t[0] += 64ULL;
        gr_skein_block(k, t, k, u);
        t[1] &= ~(1ULL << 62);
        off += 64u;
        rem -= 64u;
    }

    for (i = 0; i < rem; i++) x[i] = in[off + i];
    for (i = rem; i < 64u; i++) x[i] = 0;
    t[1] |= (1ULL << 63); /* last block */
    t[0] += (u64)rem;
    for (j = 0; j < 8; j++) u[j] = gr_skein_load64(x + 8u * j);
    gr_skein_block(k, t, k, u);
    t[1] &= ~(1ULL << 62);

    {
        u64 ot[2];
        ot[0] = 8ULL;
        ot[1] = ((u64)63 << 56) | (1ULL << 62) | (1ULL << 63);
        for (j = 0; j < 8; j++) u[j] = 0;
        u[0] = 0; /* output block counter 0 */
        gr_skein_block(k, ot, u, u);
    }

    for (j = 0; j < 8; j++) {
        u64 v = u[j];
        for (i = 0; i < 8; i++) out[8u * j + i] = (u8)(v >> (8u * i));
    }
}

/* =========================================================================
 * Whirlpool (final 2003 revision, as in deatil/go-hash/whirlpool)
 * ========================================================================= */

__device__ static inline u64 gr_whirlpool_ror(u64 x, u32 n)
{
    return (x >> n) | (x << (64u - n));
}

__device__ static inline u64 gr_whirlpool_load_be64(const u8 *p)
{
    return ((u64)p[0] << 56)
         | ((u64)p[1] << 48)
         | ((u64)p[2] << 40)
         | ((u64)p[3] << 32)
         | ((u64)p[4] << 24)
         | ((u64)p[5] << 16)
         | ((u64)p[6] << 8)
         | (u64)p[7];
}

__device__ static void gr_whirlpool_transform(u64 hash[8], const u8 *blk)
{
    static const u64 C0[256] = {
        0x18186018c07830d8ULL, 0x23238c2305af4626ULL, 0xc6c63fc67ef991b8ULL, 0xe8e887e8136fcdfbULL,
    0x878726874ca113cbULL, 0xb8b8dab8a9626d11ULL, 0x0101040108050209ULL, 0x4f4f214f426e9e0dULL,
    0x3636d836adee6c9bULL, 0xa6a6a2a6590451ffULL, 0xd2d26fd2debdb90cULL, 0xf5f5f3f5fb06f70eULL,
    0x7979f979ef80f296ULL, 0x6f6fa16f5fcede30ULL, 0x91917e91fcef3f6dULL, 0x52525552aa07a4f8ULL,
    0x60609d6027fdc047ULL, 0xbcbccabc89766535ULL, 0x9b9b569baccd2b37ULL, 0x8e8e028e048c018aULL,
    0xa3a3b6a371155bd2ULL, 0x0c0c300c603c186cULL, 0x7b7bf17bff8af684ULL, 0x3535d435b5e16a80ULL,
    0x1d1d741de8693af5ULL, 0xe0e0a7e05347ddb3ULL, 0xd7d77bd7f6acb321ULL, 0xc2c22fc25eed999cULL,
    0x2e2eb82e6d965c43ULL, 0x4b4b314b627a9629ULL, 0xfefedffea321e15dULL, 0x575741578216aed5ULL,
    0x15155415a8412abdULL, 0x7777c1779fb6eee8ULL, 0x3737dc37a5eb6e92ULL, 0xe5e5b3e57b56d79eULL,
    0x9f9f469f8cd92313ULL, 0xf0f0e7f0d317fd23ULL, 0x4a4a354a6a7f9420ULL, 0xdada4fda9e95a944ULL,
    0x58587d58fa25b0a2ULL, 0xc9c903c906ca8fcfULL, 0x2929a429558d527cULL, 0x0a0a280a5022145aULL,
    0xb1b1feb1e14f7f50ULL, 0xa0a0baa0691a5dc9ULL, 0x6b6bb16b7fdad614ULL, 0x85852e855cab17d9ULL,
    0xbdbdcebd8173673cULL, 0x5d5d695dd234ba8fULL, 0x1010401080502090ULL, 0xf4f4f7f4f303f507ULL,
    0xcbcb0bcb16c08bddULL, 0x3e3ef83eedc67cd3ULL, 0x0505140528110a2dULL, 0x676781671fe6ce78ULL,
    0xe4e4b7e47353d597ULL, 0x27279c2725bb4e02ULL, 0x4141194132588273ULL, 0x8b8b168b2c9d0ba7ULL,
    0xa7a7a6a7510153f6ULL, 0x7d7de97dcf94fab2ULL, 0x95956e95dcfb3749ULL, 0xd8d847d88e9fad56ULL,
    0xfbfbcbfb8b30eb70ULL, 0xeeee9fee2371c1cdULL, 0x7c7ced7cc791f8bbULL, 0x6666856617e3cc71ULL,
    0xdddd53dda68ea77bULL, 0x17175c17b84b2eafULL, 0x4747014702468e45ULL, 0x9e9e429e84dc211aULL,
    0xcaca0fca1ec589d4ULL, 0x2d2db42d75995a58ULL, 0xbfbfc6bf9179632eULL, 0x07071c07381b0e3fULL,
    0xadad8ead012347acULL, 0x5a5a755aea2fb4b0ULL, 0x838336836cb51befULL, 0x3333cc3385ff66b6ULL,
    0x636391633ff2c65cULL, 0x02020802100a0412ULL, 0xaaaa92aa39384993ULL, 0x7171d971afa8e2deULL,
    0xc8c807c80ecf8dc6ULL, 0x19196419c87d32d1ULL, 0x494939497270923bULL, 0xd9d943d9869aaf5fULL,
    0xf2f2eff2c31df931ULL, 0xe3e3abe34b48dba8ULL, 0x5b5b715be22ab6b9ULL, 0x88881a8834920dbcULL,
    0x9a9a529aa4c8293eULL, 0x262698262dbe4c0bULL, 0x3232c8328dfa64bfULL, 0xb0b0fab0e94a7d59ULL,
    0xe9e983e91b6acff2ULL, 0x0f0f3c0f78331e77ULL, 0xd5d573d5e6a6b733ULL, 0x80803a8074ba1df4ULL,
    0xbebec2be997c6127ULL, 0xcdcd13cd26de87ebULL, 0x3434d034bde46889ULL, 0x48483d487a759032ULL,
    0xffffdbffab24e354ULL, 0x7a7af57af78ff48dULL, 0x90907a90f4ea3d64ULL, 0x5f5f615fc23ebe9dULL,
    0x202080201da0403dULL, 0x6868bd6867d5d00fULL, 0x1a1a681ad07234caULL, 0xaeae82ae192c41b7ULL,
    0xb4b4eab4c95e757dULL, 0x54544d549a19a8ceULL, 0x93937693ece53b7fULL, 0x222288220daa442fULL,
    0x64648d6407e9c863ULL, 0xf1f1e3f1db12ff2aULL, 0x7373d173bfa2e6ccULL, 0x12124812905a2482ULL,
    0x40401d403a5d807aULL, 0x0808200840281048ULL, 0xc3c32bc356e89b95ULL, 0xecec97ec337bc5dfULL,
    0xdbdb4bdb9690ab4dULL, 0xa1a1bea1611f5fc0ULL, 0x8d8d0e8d1c830791ULL, 0x3d3df43df5c97ac8ULL,
    0x97976697ccf1335bULL, 0x0000000000000000ULL, 0xcfcf1bcf36d483f9ULL, 0x2b2bac2b4587566eULL,
    0x7676c57697b3ece1ULL, 0x8282328264b019e6ULL, 0xd6d67fd6fea9b128ULL, 0x1b1b6c1bd87736c3ULL,
    0xb5b5eeb5c15b7774ULL, 0xafaf86af112943beULL, 0x6a6ab56a77dfd41dULL, 0x50505d50ba0da0eaULL,
    0x45450945124c8a57ULL, 0xf3f3ebf3cb18fb38ULL, 0x3030c0309df060adULL, 0xefef9bef2b74c3c4ULL,
    0x3f3ffc3fe5c37edaULL, 0x55554955921caac7ULL, 0xa2a2b2a2791059dbULL, 0xeaea8fea0365c9e9ULL,
    0x656589650fecca6aULL, 0xbabad2bab9686903ULL, 0x2f2fbc2f65935e4aULL, 0xc0c027c04ee79d8eULL,
    0xdede5fdebe81a160ULL, 0x1c1c701ce06c38fcULL, 0xfdfdd3fdbb2ee746ULL, 0x4d4d294d52649a1fULL,
    0x92927292e4e03976ULL, 0x7575c9758fbceafaULL, 0x06061806301e0c36ULL, 0x8a8a128a249809aeULL,
    0xb2b2f2b2f940794bULL, 0xe6e6bfe66359d185ULL, 0x0e0e380e70361c7eULL, 0x1f1f7c1ff8633ee7ULL,
    0x6262956237f7c455ULL, 0xd4d477d4eea3b53aULL, 0xa8a89aa829324d81ULL, 0x96966296c4f43152ULL,
    0xf9f9c3f99b3aef62ULL, 0xc5c533c566f697a3ULL, 0x2525942535b14a10ULL, 0x59597959f220b2abULL,
    0x84842a8454ae15d0ULL, 0x7272d572b7a7e4c5ULL, 0x3939e439d5dd72ecULL, 0x4c4c2d4c5a619816ULL,
    0x5e5e655eca3bbc94ULL, 0x7878fd78e785f09fULL, 0x3838e038ddd870e5ULL, 0x8c8c0a8c14860598ULL,
    0xd1d163d1c6b2bf17ULL, 0xa5a5aea5410b57e4ULL, 0xe2e2afe2434dd9a1ULL, 0x616199612ff8c24eULL,
    0xb3b3f6b3f1457b42ULL, 0x2121842115a54234ULL, 0x9c9c4a9c94d62508ULL, 0x1e1e781ef0663ceeULL,
    0x4343114322528661ULL, 0xc7c73bc776fc93b1ULL, 0xfcfcd7fcb32be54fULL, 0x0404100420140824ULL,
    0x51515951b208a2e3ULL, 0x99995e99bcc72f25ULL, 0x6d6da96d4fc4da22ULL, 0x0d0d340d68391a65ULL,
    0xfafacffa8335e979ULL, 0xdfdf5bdfb684a369ULL, 0x7e7ee57ed79bfca9ULL, 0x242490243db44819ULL,
    0x3b3bec3bc5d776feULL, 0xabab96ab313d4b9aULL, 0xcece1fce3ed181f0ULL, 0x1111441188552299ULL,
    0x8f8f068f0c890383ULL, 0x4e4e254e4a6b9c04ULL, 0xb7b7e6b7d1517366ULL, 0xebeb8beb0b60cbe0ULL,
    0x3c3cf03cfdcc78c1ULL, 0x81813e817cbf1ffdULL, 0x94946a94d4fe3540ULL, 0xf7f7fbf7eb0cf31cULL,
    0xb9b9deb9a1676f18ULL, 0x13134c13985f268bULL, 0x2c2cb02c7d9c5851ULL, 0xd3d36bd3d6b8bb05ULL,
    0xe7e7bbe76b5cd38cULL, 0x6e6ea56e57cbdc39ULL, 0xc4c437c46ef395aaULL, 0x03030c03180f061bULL,
    0x565645568a13acdcULL, 0x44440d441a49885eULL, 0x7f7fe17fdf9efea0ULL, 0xa9a99ea921374f88ULL,
    0x2a2aa82a4d825467ULL, 0xbbbbd6bbb16d6b0aULL, 0xc1c123c146e29f87ULL, 0x53535153a202a6f1ULL,
    0xdcdc57dcae8ba572ULL, 0x0b0b2c0b58271653ULL, 0x9d9d4e9d9cd32701ULL, 0x6c6cad6c47c1d82bULL,
    0x3131c43195f562a4ULL, 0x7474cd7487b9e8f3ULL, 0xf6f6fff6e309f115ULL, 0x464605460a438c4cULL,
    0xacac8aac092645a5ULL, 0x89891e893c970fb5ULL, 0x14145014a04428b4ULL, 0xe1e1a3e15b42dfbaULL,
    0x16165816b04e2ca6ULL, 0x3a3ae83acdd274f7ULL, 0x6969b9696fd0d206ULL, 0x09092409482d1241ULL,
    0x7070dd70a7ade0d7ULL, 0xb6b6e2b6d954716fULL, 0xd0d067d0ceb7bd1eULL, 0xeded93ed3b7ec7d6ULL,
    0xcccc17cc2edb85e2ULL, 0x424215422a578468ULL, 0x98985a98b4c22d2cULL, 0xa4a4aaa4490e55edULL,
    0x2828a0285d885075ULL, 0x5c5c6d5cda31b886ULL, 0xf8f8c7f8933fed6bULL, 0x8686228644a411c2ULL,
    };
    static const u64 rc[11] = {
        0x0000000000000000ULL,
        0x1823c6e887b8014fULL,
        0x36a6d2f5796f9152ULL,
        0x60bc9b8ea30c7b35ULL,
        0x1de0d7c22e4bfe57ULL,
        0x157737e59ff04adaULL,
        0x58c9290ab1a06b85ULL,
        0xbd5d10f4cb3e0567ULL,
        0xe427418ba77d95d8ULL,
        0xfbee7c66dd17479eULL,
        0xca2dbf07ad5a8333ULL
    };
    u64 K[8], state[8], L[8], block[8];
    int i, r;

    for (i = 0; i < 8; i++) {
        block[i] = gr_whirlpool_load_be64(blk + 8 * i);
        K[i] = hash[i];
        state[i] = block[i] ^ K[i];
    }

    for (r = 1; r <= 10; r++) {
        for (i = 0; i < 8; i++) {
            L[i] = C0[(K[i] >> 56) & 0xffu]
                 ^ gr_whirlpool_ror(C0[(K[(i + 7) & 7] >> 48) & 0xffu], 8)
                 ^ gr_whirlpool_ror(C0[(K[(i + 6) & 7] >> 40) & 0xffu], 16)
                 ^ gr_whirlpool_ror(C0[(K[(i + 5) & 7] >> 32) & 0xffu], 24)
                 ^ gr_whirlpool_ror(C0[(K[(i + 4) & 7] >> 24) & 0xffu], 32)
                 ^ gr_whirlpool_ror(C0[(K[(i + 3) & 7] >> 16) & 0xffu], 40)
                 ^ gr_whirlpool_ror(C0[(K[(i + 2) & 7] >> 8) & 0xffu], 48)
                 ^ gr_whirlpool_ror(C0[K[(i + 1) & 7] & 0xffu], 56);
        }
        L[0] ^= rc[r];
        for (i = 0; i < 8; i++) K[i] = L[i];

        for (i = 0; i < 8; i++) {
            L[i] = C0[(state[i] >> 56) & 0xffu]
                 ^ gr_whirlpool_ror(C0[(state[(i + 7) & 7] >> 48) & 0xffu], 8)
                 ^ gr_whirlpool_ror(C0[(state[(i + 6) & 7] >> 40) & 0xffu], 16)
                 ^ gr_whirlpool_ror(C0[(state[(i + 5) & 7] >> 32) & 0xffu], 24)
                 ^ gr_whirlpool_ror(C0[(state[(i + 4) & 7] >> 24) & 0xffu], 32)
                 ^ gr_whirlpool_ror(C0[(state[(i + 3) & 7] >> 16) & 0xffu], 40)
                 ^ gr_whirlpool_ror(C0[(state[(i + 2) & 7] >> 8) & 0xffu], 48)
                 ^ gr_whirlpool_ror(C0[state[(i + 1) & 7] & 0xffu], 56)
                 ^ K[i];
        }
        for (i = 0; i < 8; i++) state[i] = L[i];
    }

    for (i = 0; i < 8; i++) hash[i] ^= state[i] ^ block[i];
}

__device__ void gr_whirlpool(const u8 *in, u32 len, u8 out[64])
{
    u64 hash[8];
    u8 x[64];
    u32 i, j, off = 0, rem = len;
    u64 bits;

    for (i = 0; i < 8; i++) hash[i] = 0;

    while (rem >= 64u) {
        gr_whirlpool_transform(hash, in + off);
        off += 64u;
        rem -= 64u;
    }

    for (i = 0; i < rem; i++) x[i] = in[off + i];
    x[rem] = 0x80;
    for (i = rem + 1u; i < 64u; i++) x[i] = 0;

    if (rem + 1u > 32u) {
        gr_whirlpool_transform(hash, x);
        for (i = 0; i < 32u; i++) x[i] = 0;
    }

    /* 256-bit big-endian bit length in the last 32 bytes; for u32 len only
       the low 64 bits are non-zero. */
    for (i = 0; i < 24u; i++) x[32u + i] = 0;
    bits = (u64)len * 8ULL;
    for (i = 0; i < 8u; i++) x[56u + i] = (u8)(bits >> (56u - 8u * i));

    gr_whirlpool_transform(hash, x);

    for (i = 0; i < 8u; i++) {
        u64 v = hash[i];
        for (j = 0; j < 8u; j++) out[8u * i + j] = (u8)(v >> (56u - 8u * j));
    }
}

#endif /* GR_SHABAL_GR_D_CUH */
// GhostRider core hash dispatch and kernel.
// Core hash index order follows hash/ghostrider.go grCoreHashes:
// 0 Blake, 1 BMW, 2 Groestl, 3 JH, 4 Keccak, 5 Skein, 6 Luffa, 7 CubeHash,
// 8 Shavite, 9 SIMD, 10 Echo, 11 Hamsi, 12 Fugue, 13 Shabal, 14 Whirlpool.

__device__ void gr_core_dispatch(int core, const u8 *in, u32 len, u8 out[64]) {
    switch (core) {
    case 0:
        gr_blake512(in, len, out);
        break;
    case 1:
        gr_bmw512(in, len, out);
        break;
    case 2:
        gr_groestl512(in, len, out);
        break;
    case 3:
        gr_jh512(in, len, out);
        break;
    case 4:
        gr_keccak512(in, len, out);
        break;
    case 5:
        gr_skein512(in, len, out);
        break;
    case 6:
        gr_luffa512(in, len, out);
        break;
    case 7:
        gr_cubehash512(in, len, out);
        break;
    case 8:
        gr_shavite512(in, len, out);
        break;
    case 9:
        gr_simd512(in, len, out);
        break;
    case 10:
        gr_echo512(in, len, out);
        break;
    case 11:
        gr_hamsi512(in, len, out);
        break;
    case 12:
        gr_fugue512(in, len, out);
        break;
    case 13:
        gr_shabal512(in, len, out);
        break;
    default:
        gr_whirlpool(in, len, out);
        break;
    }
}

// ghostrider_core runs one group of five core hashes for every nonce in the
// batch. The ring buffer is laid out as ring[slot][idx][64], so each round's
// input is contiguous for the per-slot CryptoNight kernel.
// phase 0: rounds 0..4 (input blob for round 0, ring[0..3] afterwards)
// phase 1: rounds 6..10 (input ring[5])
// phase 2: rounds 12..16 (input ring[11])
extern "C" __global__ void ghostrider_core(const u8 *blob, u32 blobLen, int nonceOffset,
                                           u32 nonceBase, u32 count, int phase,
                                           u64 coreSel, u8 *ring) {
    u32 idx = blockIdx.x * blockDim.x + threadIdx.x;
    if (idx >= count) {
        return;
    }
    u64 ringStride = (u64)count * 64ULL;
    u8 inbuf[80];
    u8 buf[64];
    u8 out[64];
    if (phase == 0) {
        for (u32 i = 0; i < blobLen && i < 80u; i++) {
            u8 b = blob[i];
            if (nonceOffset >= 0 && i >= (u32)nonceOffset && i < (u32)nonceOffset + 4u) {
                b = (u8)((nonceBase + idx) >> (8u * (i - (u32)nonceOffset)));
            }
            inbuf[i] = b;
        }
    } else {
        u32 prevSlot = (phase == 1) ? 5u : 11u;
        const u8 *src = ring + (u64)prevSlot * ringStride + (u64)idx * 64ULL;
        for (int i = 0; i < 64; i++) {
            buf[i] = src[i];
        }
    }
    #pragma unroll 1
    for (int j = 0; j < 5; j++) {
        int core = (int)((coreSel >> (u64)((phase * 5 + j) * 4)) & 15ULL);
        if (phase == 0 && j == 0) {
            gr_core_dispatch(core, inbuf, blobLen, out);
        } else {
            gr_core_dispatch(core, buf, 64u, out);
        }
        u32 slot = (u32)(phase * 6 + j);
        u8 *dst = ring + (u64)slot * ringStride + (u64)idx * 64ULL;
        for (int k = 0; k < 64; k++) {
            dst[k] = out[k];
            buf[k] = out[k];
        }
    }
}
