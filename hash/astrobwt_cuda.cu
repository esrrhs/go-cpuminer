// AstroBWT CUDA kernel for go-cpuminer's astrobwt algorithm (Dero).
//
// This is a port of hash/astrobwt.go / xmrig's AstroBWT: two Salsa20/20
// keystream stages, each sorted by the suffix comparator (top 43 bits of the
// 8-byte big-endian window, then the 8 bytes starting at pos+5), then
// collected and hashed with SHA3-256. Like the CPU implementation, the kernel
// first groups positions by the top 20 bits of P with two 10-bit counting
// passes (1024 buckets each), then insertion-sorts each bucket by (P, S, pos);
// the buckets are tiny on average, so the sort is nearly linear.
//
// Each hash owns a ~10.3 MiB workspace in global memory: the stage buffer v
// and two u32 index arrays (the second one doubles as the collected byte
// buffer). One block of 256 threads handles one hash.

typedef unsigned int u32;
typedef unsigned long long u64;
typedef unsigned char u8;

#define AB_THREADS 256
#define AB_STAGE1 147253u
#define AB_MAX_STAGE2 (147253u + 1048575u)
#define AB_MAX_N (AB_MAX_STAGE2 + 1u)
#define AB_VSIZE ((AB_MAX_N + 64u + 255u) & ~255u)
#define AB_IDXSIZE ((AB_MAX_N * 4u + 255u) & ~255u)
#define AB_SCRATCH_BYTES (AB_VSIZE + 2u * AB_IDXSIZE)

__device__ __constant__ u64 AB_KECCAK_RC[24] = {
    0x0000000000000001ULL, 0x0000000000008082ULL, 0x800000000000808aULL, 0x8000000080008000ULL,
    0x000000000000808bULL, 0x0000000080000001ULL, 0x8000000080008081ULL, 0x8000000000008009ULL,
    0x000000000000008aULL, 0x0000000000000088ULL, 0x0000000080008009ULL, 0x000000008000000aULL,
    0x000000008000808bULL, 0x800000000000008bULL, 0x8000000000008089ULL, 0x8000000000008003ULL,
    0x8000000000008002ULL, 0x8000000000000080ULL, 0x000000000000800aULL, 0x800000008000000aULL,
    0x8000000080008081ULL, 0x8000000000008080ULL, 0x0000000080000001ULL, 0x8000000080008008ULL
};

__device__ __constant__ int AB_KECCAK_PILN[24] = {
    10, 7, 11, 17, 18, 3, 5, 16, 8, 21, 24, 4,
    15, 23, 19, 13, 12, 2, 20, 14, 22, 9, 6, 1
};

__device__ __constant__ int AB_KECCAK_ROTC[24] = {
    1, 3, 6, 10, 15, 21, 28, 36, 45, 55, 2, 14,
    27, 41, 56, 8, 25, 43, 62, 18, 39, 61, 20, 44
};

__device__ __forceinline__ u64 ab_rol64(u64 x, int s) {
    return (x << s) | (x >> (64 - s));
}

__device__ __forceinline__ void ab_keccakf(u64 st[25]) {
    for (int round = 0; round < 24; round++) {
        u64 bc[5];
        #pragma unroll
        for (int i = 0; i < 5; i++) {
            bc[i] = st[i] ^ st[i + 5] ^ st[i + 10] ^ st[i + 15] ^ st[i + 20];
        }
        #pragma unroll
        for (int i = 0; i < 5; i++) {
            u64 t = bc[(i + 4) % 5] ^ ab_rol64(bc[(i + 1) % 5], 1);
            #pragma unroll
            for (int j = 0; j < 25; j += 5) {
                st[j + i] ^= t;
            }
        }
        u64 t = st[1];
        #pragma unroll
        for (int i = 0; i < 24; i++) {
            int j = AB_KECCAK_PILN[i];
            bc[0] = st[j];
            st[j] = ab_rol64(t, AB_KECCAK_ROTC[i]);
            t = bc[0];
        }
        #pragma unroll
        for (int j = 0; j < 25; j += 5) {
            #pragma unroll
            for (int i = 0; i < 5; i++) {
                bc[i] = st[j + i];
            }
            #pragma unroll
            for (int i = 0; i < 5; i++) {
                st[j + i] ^= (~bc[(i + 1) % 5]) & bc[(i + 2) % 5];
            }
        }
        st[0] ^= AB_KECCAK_RC[round];
    }
}

struct ab_sha3 {
    u64 st[25];
    u32 pos;
};

__device__ void ab_sha3_init(ab_sha3 *c) {
    for (int i = 0; i < 25; i++) {
        c->st[i] = 0;
    }
    c->pos = 0;
}

__device__ __forceinline__ void ab_sha3_put(ab_sha3 *c, u8 b) {
    c->st[c->pos >> 3] ^= (u64)b << ((c->pos & 7u) * 8u);
    c->pos++;
    if (c->pos == 136u) {
        ab_keccakf(c->st);
        c->pos = 0;
    }
}

__device__ void ab_sha3_absorb(ab_sha3 *c, const u8 *data, u32 len) {
    u32 i = 0;
    while (i < len) {
        if ((c->pos & 7u) == 0u && len - i >= 8u) {
            u64 w = (u64)data[i] | ((u64)data[i + 1] << 8) | ((u64)data[i + 2] << 16) |
                    ((u64)data[i + 3] << 24) | ((u64)data[i + 4] << 32) | ((u64)data[i + 5] << 40) |
                    ((u64)data[i + 6] << 48) | ((u64)data[i + 7] << 56);
            c->st[c->pos >> 3] ^= w;
            c->pos += 8u;
            i += 8u;
            if (c->pos == 136u) {
                ab_keccakf(c->st);
                c->pos = 0;
            }
        } else {
            ab_sha3_put(c, data[i]);
            i++;
        }
    }
}

__device__ void ab_sha3_final(ab_sha3 *c, u8 *out) {
    c->st[c->pos >> 3] ^= 0x06ULL << ((c->pos & 7u) * 8u);
    c->st[16] ^= 0x80ULL << 56;
    ab_keccakf(c->st);
    for (int i = 0; i < 4; i++) {
        u64 w = c->st[i];
        for (int k = 0; k < 8; k++) {
            out[i * 8 + k] = (u8)(w >> (8 * k));
        }
    }
}

#define AB_KECCAK_ROUND(rc) do { \
    u64 c0 = s0 ^ s5 ^ s10 ^ s15 ^ s20; \
    u64 c1 = s1 ^ s6 ^ s11 ^ s16 ^ s21; \
    u64 c2 = s2 ^ s7 ^ s12 ^ s17 ^ s22; \
    u64 c3 = s3 ^ s8 ^ s13 ^ s18 ^ s23; \
    u64 c4 = s4 ^ s9 ^ s14 ^ s19 ^ s24; \
    u64 d0 = c4 ^ ab_rol64(c1, 1); \
    u64 d1 = c0 ^ ab_rol64(c2, 1); \
    u64 d2 = c1 ^ ab_rol64(c3, 1); \
    u64 d3 = c2 ^ ab_rol64(c4, 1); \
    u64 d4 = c3 ^ ab_rol64(c0, 1); \
    s0 ^= d0; s5 ^= d0; s10 ^= d0; s15 ^= d0; s20 ^= d0; \
    s1 ^= d1; s6 ^= d1; s11 ^= d1; s16 ^= d1; s21 ^= d1; \
    s2 ^= d2; s7 ^= d2; s12 ^= d2; s17 ^= d2; s22 ^= d2; \
    s3 ^= d3; s8 ^= d3; s13 ^= d3; s18 ^= d3; s23 ^= d3; \
    s4 ^= d4; s9 ^= d4; s14 ^= d4; s19 ^= d4; s24 ^= d4; \
    u64 b0 = s0; \
    u64 t = s1; \
    u64 b10 = ab_rol64(t, 1); t = s10; \
    u64 b7 = ab_rol64(t, 3); t = s7; \
    u64 b11 = ab_rol64(t, 6); t = s11; \
    u64 b17 = ab_rol64(t, 10); t = s17; \
    u64 b18 = ab_rol64(t, 15); t = s18; \
    u64 b3 = ab_rol64(t, 21); t = s3; \
    u64 b5 = ab_rol64(t, 28); t = s5; \
    u64 b16 = ab_rol64(t, 36); t = s16; \
    u64 b8 = ab_rol64(t, 45); t = s8; \
    u64 b21 = ab_rol64(t, 55); t = s21; \
    u64 b24 = ab_rol64(t, 2); t = s24; \
    u64 b4 = ab_rol64(t, 14); t = s4; \
    u64 b15 = ab_rol64(t, 27); t = s15; \
    u64 b23 = ab_rol64(t, 41); t = s23; \
    u64 b19 = ab_rol64(t, 56); t = s19; \
    u64 b13 = ab_rol64(t, 8); t = s13; \
    u64 b12 = ab_rol64(t, 25); t = s12; \
    u64 b2 = ab_rol64(t, 43); t = s2; \
    u64 b20 = ab_rol64(t, 62); t = s20; \
    u64 b14 = ab_rol64(t, 18); t = s14; \
    u64 b22 = ab_rol64(t, 39); t = s22; \
    u64 b9 = ab_rol64(t, 61); t = s9; \
    u64 b6 = ab_rol64(t, 20); t = s6; \
    u64 b1 = ab_rol64(t, 44); t = s1; \
    s0 = b0 ^ ((~b1) & b2); s1 = b1 ^ ((~b2) & b3); s2 = b2 ^ ((~b3) & b4); s3 = b3 ^ ((~b4) & b0); s4 = b4 ^ ((~b0) & b1); \
    s5 = b5 ^ ((~b6) & b7); s6 = b6 ^ ((~b7) & b8); s7 = b7 ^ ((~b8) & b9); s8 = b8 ^ ((~b9) & b5); s9 = b9 ^ ((~b5) & b6); \
    s10 = b10 ^ ((~b11) & b12); s11 = b11 ^ ((~b12) & b13); s12 = b12 ^ ((~b13) & b14); s13 = b13 ^ ((~b14) & b10); s14 = b14 ^ ((~b10) & b11); \
    s15 = b15 ^ ((~b16) & b17); s16 = b16 ^ ((~b17) & b18); s17 = b17 ^ ((~b18) & b19); s18 = b18 ^ ((~b19) & b15); s19 = b19 ^ ((~b15) & b16); \
    s20 = b20 ^ ((~b21) & b22); s21 = b21 ^ ((~b22) & b23); s22 = b22 ^ ((~b23) & b24); s23 = b23 ^ ((~b24) & b20); s24 = b24 ^ ((~b20) & b21); \
    s0 ^= rc; \
} while (0)

// ab_sha3_hash absorbs len bytes from data and writes the 32-byte SHA3-256
// digest. The 25 lanes live in scalar variables so the state stays in registers.
__device__ __forceinline__ void ab_sha3_hash(const u8 *data, u32 len, u8 *out) {
    u64 s0 = 0, s1 = 0, s2 = 0, s3 = 0, s4 = 0;
    u64 s5 = 0, s6 = 0, s7 = 0, s8 = 0, s9 = 0;
    u64 s10 = 0, s11 = 0, s12 = 0, s13 = 0, s14 = 0;
    u64 s15 = 0, s16 = 0, s17 = 0, s18 = 0, s19 = 0;
    u64 s20 = 0, s21 = 0, s22 = 0, s23 = 0, s24 = 0;
    u32 pos = 0;
    while (len - pos >= 136u) {
        const u64 *words = (const u64 *)(data + pos);
        s0 ^= words[0]; s1 ^= words[1]; s2 ^= words[2]; s3 ^= words[3]; s4 ^= words[4]; s5 ^= words[5]; s6 ^= words[6]; s7 ^= words[7]; s8 ^= words[8]; s9 ^= words[9]; s10 ^= words[10]; s11 ^= words[11]; s12 ^= words[12]; s13 ^= words[13]; s14 ^= words[14]; s15 ^= words[15]; s16 ^= words[16]; 
        for (int round = 0; round < 24; round++) {
            AB_KECCAK_ROUND(AB_KECCAK_RC[round]);
        }
        pos += 136u;
    }
    u32 rem = len - pos;
    {
        u64 word = 0;
        if (0 < rem) word |= (u64)data[pos + 0] << 0; else if (0 == rem) word |= 0x06ULL << 0;
        if (1 < rem) word |= (u64)data[pos + 1] << 8; else if (1 == rem) word |= 0x06ULL << 8;
        if (2 < rem) word |= (u64)data[pos + 2] << 16; else if (2 == rem) word |= 0x06ULL << 16;
        if (3 < rem) word |= (u64)data[pos + 3] << 24; else if (3 == rem) word |= 0x06ULL << 24;
        if (4 < rem) word |= (u64)data[pos + 4] << 32; else if (4 == rem) word |= 0x06ULL << 32;
        if (5 < rem) word |= (u64)data[pos + 5] << 40; else if (5 == rem) word |= 0x06ULL << 40;
        if (6 < rem) word |= (u64)data[pos + 6] << 48; else if (6 == rem) word |= 0x06ULL << 48;
        if (7 < rem) word |= (u64)data[pos + 7] << 56; else if (7 == rem) word |= 0x06ULL << 56;
        s0 ^= word;
    }
    {
        u64 word = 0;
        if (8 < rem) word |= (u64)data[pos + 8] << 0; else if (8 == rem) word |= 0x06ULL << 0;
        if (9 < rem) word |= (u64)data[pos + 9] << 8; else if (9 == rem) word |= 0x06ULL << 8;
        if (10 < rem) word |= (u64)data[pos + 10] << 16; else if (10 == rem) word |= 0x06ULL << 16;
        if (11 < rem) word |= (u64)data[pos + 11] << 24; else if (11 == rem) word |= 0x06ULL << 24;
        if (12 < rem) word |= (u64)data[pos + 12] << 32; else if (12 == rem) word |= 0x06ULL << 32;
        if (13 < rem) word |= (u64)data[pos + 13] << 40; else if (13 == rem) word |= 0x06ULL << 40;
        if (14 < rem) word |= (u64)data[pos + 14] << 48; else if (14 == rem) word |= 0x06ULL << 48;
        if (15 < rem) word |= (u64)data[pos + 15] << 56; else if (15 == rem) word |= 0x06ULL << 56;
        s1 ^= word;
    }
    {
        u64 word = 0;
        if (16 < rem) word |= (u64)data[pos + 16] << 0; else if (16 == rem) word |= 0x06ULL << 0;
        if (17 < rem) word |= (u64)data[pos + 17] << 8; else if (17 == rem) word |= 0x06ULL << 8;
        if (18 < rem) word |= (u64)data[pos + 18] << 16; else if (18 == rem) word |= 0x06ULL << 16;
        if (19 < rem) word |= (u64)data[pos + 19] << 24; else if (19 == rem) word |= 0x06ULL << 24;
        if (20 < rem) word |= (u64)data[pos + 20] << 32; else if (20 == rem) word |= 0x06ULL << 32;
        if (21 < rem) word |= (u64)data[pos + 21] << 40; else if (21 == rem) word |= 0x06ULL << 40;
        if (22 < rem) word |= (u64)data[pos + 22] << 48; else if (22 == rem) word |= 0x06ULL << 48;
        if (23 < rem) word |= (u64)data[pos + 23] << 56; else if (23 == rem) word |= 0x06ULL << 56;
        s2 ^= word;
    }
    {
        u64 word = 0;
        if (24 < rem) word |= (u64)data[pos + 24] << 0; else if (24 == rem) word |= 0x06ULL << 0;
        if (25 < rem) word |= (u64)data[pos + 25] << 8; else if (25 == rem) word |= 0x06ULL << 8;
        if (26 < rem) word |= (u64)data[pos + 26] << 16; else if (26 == rem) word |= 0x06ULL << 16;
        if (27 < rem) word |= (u64)data[pos + 27] << 24; else if (27 == rem) word |= 0x06ULL << 24;
        if (28 < rem) word |= (u64)data[pos + 28] << 32; else if (28 == rem) word |= 0x06ULL << 32;
        if (29 < rem) word |= (u64)data[pos + 29] << 40; else if (29 == rem) word |= 0x06ULL << 40;
        if (30 < rem) word |= (u64)data[pos + 30] << 48; else if (30 == rem) word |= 0x06ULL << 48;
        if (31 < rem) word |= (u64)data[pos + 31] << 56; else if (31 == rem) word |= 0x06ULL << 56;
        s3 ^= word;
    }
    {
        u64 word = 0;
        if (32 < rem) word |= (u64)data[pos + 32] << 0; else if (32 == rem) word |= 0x06ULL << 0;
        if (33 < rem) word |= (u64)data[pos + 33] << 8; else if (33 == rem) word |= 0x06ULL << 8;
        if (34 < rem) word |= (u64)data[pos + 34] << 16; else if (34 == rem) word |= 0x06ULL << 16;
        if (35 < rem) word |= (u64)data[pos + 35] << 24; else if (35 == rem) word |= 0x06ULL << 24;
        if (36 < rem) word |= (u64)data[pos + 36] << 32; else if (36 == rem) word |= 0x06ULL << 32;
        if (37 < rem) word |= (u64)data[pos + 37] << 40; else if (37 == rem) word |= 0x06ULL << 40;
        if (38 < rem) word |= (u64)data[pos + 38] << 48; else if (38 == rem) word |= 0x06ULL << 48;
        if (39 < rem) word |= (u64)data[pos + 39] << 56; else if (39 == rem) word |= 0x06ULL << 56;
        s4 ^= word;
    }
    {
        u64 word = 0;
        if (40 < rem) word |= (u64)data[pos + 40] << 0; else if (40 == rem) word |= 0x06ULL << 0;
        if (41 < rem) word |= (u64)data[pos + 41] << 8; else if (41 == rem) word |= 0x06ULL << 8;
        if (42 < rem) word |= (u64)data[pos + 42] << 16; else if (42 == rem) word |= 0x06ULL << 16;
        if (43 < rem) word |= (u64)data[pos + 43] << 24; else if (43 == rem) word |= 0x06ULL << 24;
        if (44 < rem) word |= (u64)data[pos + 44] << 32; else if (44 == rem) word |= 0x06ULL << 32;
        if (45 < rem) word |= (u64)data[pos + 45] << 40; else if (45 == rem) word |= 0x06ULL << 40;
        if (46 < rem) word |= (u64)data[pos + 46] << 48; else if (46 == rem) word |= 0x06ULL << 48;
        if (47 < rem) word |= (u64)data[pos + 47] << 56; else if (47 == rem) word |= 0x06ULL << 56;
        s5 ^= word;
    }
    {
        u64 word = 0;
        if (48 < rem) word |= (u64)data[pos + 48] << 0; else if (48 == rem) word |= 0x06ULL << 0;
        if (49 < rem) word |= (u64)data[pos + 49] << 8; else if (49 == rem) word |= 0x06ULL << 8;
        if (50 < rem) word |= (u64)data[pos + 50] << 16; else if (50 == rem) word |= 0x06ULL << 16;
        if (51 < rem) word |= (u64)data[pos + 51] << 24; else if (51 == rem) word |= 0x06ULL << 24;
        if (52 < rem) word |= (u64)data[pos + 52] << 32; else if (52 == rem) word |= 0x06ULL << 32;
        if (53 < rem) word |= (u64)data[pos + 53] << 40; else if (53 == rem) word |= 0x06ULL << 40;
        if (54 < rem) word |= (u64)data[pos + 54] << 48; else if (54 == rem) word |= 0x06ULL << 48;
        if (55 < rem) word |= (u64)data[pos + 55] << 56; else if (55 == rem) word |= 0x06ULL << 56;
        s6 ^= word;
    }
    {
        u64 word = 0;
        if (56 < rem) word |= (u64)data[pos + 56] << 0; else if (56 == rem) word |= 0x06ULL << 0;
        if (57 < rem) word |= (u64)data[pos + 57] << 8; else if (57 == rem) word |= 0x06ULL << 8;
        if (58 < rem) word |= (u64)data[pos + 58] << 16; else if (58 == rem) word |= 0x06ULL << 16;
        if (59 < rem) word |= (u64)data[pos + 59] << 24; else if (59 == rem) word |= 0x06ULL << 24;
        if (60 < rem) word |= (u64)data[pos + 60] << 32; else if (60 == rem) word |= 0x06ULL << 32;
        if (61 < rem) word |= (u64)data[pos + 61] << 40; else if (61 == rem) word |= 0x06ULL << 40;
        if (62 < rem) word |= (u64)data[pos + 62] << 48; else if (62 == rem) word |= 0x06ULL << 48;
        if (63 < rem) word |= (u64)data[pos + 63] << 56; else if (63 == rem) word |= 0x06ULL << 56;
        s7 ^= word;
    }
    {
        u64 word = 0;
        if (64 < rem) word |= (u64)data[pos + 64] << 0; else if (64 == rem) word |= 0x06ULL << 0;
        if (65 < rem) word |= (u64)data[pos + 65] << 8; else if (65 == rem) word |= 0x06ULL << 8;
        if (66 < rem) word |= (u64)data[pos + 66] << 16; else if (66 == rem) word |= 0x06ULL << 16;
        if (67 < rem) word |= (u64)data[pos + 67] << 24; else if (67 == rem) word |= 0x06ULL << 24;
        if (68 < rem) word |= (u64)data[pos + 68] << 32; else if (68 == rem) word |= 0x06ULL << 32;
        if (69 < rem) word |= (u64)data[pos + 69] << 40; else if (69 == rem) word |= 0x06ULL << 40;
        if (70 < rem) word |= (u64)data[pos + 70] << 48; else if (70 == rem) word |= 0x06ULL << 48;
        if (71 < rem) word |= (u64)data[pos + 71] << 56; else if (71 == rem) word |= 0x06ULL << 56;
        s8 ^= word;
    }
    {
        u64 word = 0;
        if (72 < rem) word |= (u64)data[pos + 72] << 0; else if (72 == rem) word |= 0x06ULL << 0;
        if (73 < rem) word |= (u64)data[pos + 73] << 8; else if (73 == rem) word |= 0x06ULL << 8;
        if (74 < rem) word |= (u64)data[pos + 74] << 16; else if (74 == rem) word |= 0x06ULL << 16;
        if (75 < rem) word |= (u64)data[pos + 75] << 24; else if (75 == rem) word |= 0x06ULL << 24;
        if (76 < rem) word |= (u64)data[pos + 76] << 32; else if (76 == rem) word |= 0x06ULL << 32;
        if (77 < rem) word |= (u64)data[pos + 77] << 40; else if (77 == rem) word |= 0x06ULL << 40;
        if (78 < rem) word |= (u64)data[pos + 78] << 48; else if (78 == rem) word |= 0x06ULL << 48;
        if (79 < rem) word |= (u64)data[pos + 79] << 56; else if (79 == rem) word |= 0x06ULL << 56;
        s9 ^= word;
    }
    {
        u64 word = 0;
        if (80 < rem) word |= (u64)data[pos + 80] << 0; else if (80 == rem) word |= 0x06ULL << 0;
        if (81 < rem) word |= (u64)data[pos + 81] << 8; else if (81 == rem) word |= 0x06ULL << 8;
        if (82 < rem) word |= (u64)data[pos + 82] << 16; else if (82 == rem) word |= 0x06ULL << 16;
        if (83 < rem) word |= (u64)data[pos + 83] << 24; else if (83 == rem) word |= 0x06ULL << 24;
        if (84 < rem) word |= (u64)data[pos + 84] << 32; else if (84 == rem) word |= 0x06ULL << 32;
        if (85 < rem) word |= (u64)data[pos + 85] << 40; else if (85 == rem) word |= 0x06ULL << 40;
        if (86 < rem) word |= (u64)data[pos + 86] << 48; else if (86 == rem) word |= 0x06ULL << 48;
        if (87 < rem) word |= (u64)data[pos + 87] << 56; else if (87 == rem) word |= 0x06ULL << 56;
        s10 ^= word;
    }
    {
        u64 word = 0;
        if (88 < rem) word |= (u64)data[pos + 88] << 0; else if (88 == rem) word |= 0x06ULL << 0;
        if (89 < rem) word |= (u64)data[pos + 89] << 8; else if (89 == rem) word |= 0x06ULL << 8;
        if (90 < rem) word |= (u64)data[pos + 90] << 16; else if (90 == rem) word |= 0x06ULL << 16;
        if (91 < rem) word |= (u64)data[pos + 91] << 24; else if (91 == rem) word |= 0x06ULL << 24;
        if (92 < rem) word |= (u64)data[pos + 92] << 32; else if (92 == rem) word |= 0x06ULL << 32;
        if (93 < rem) word |= (u64)data[pos + 93] << 40; else if (93 == rem) word |= 0x06ULL << 40;
        if (94 < rem) word |= (u64)data[pos + 94] << 48; else if (94 == rem) word |= 0x06ULL << 48;
        if (95 < rem) word |= (u64)data[pos + 95] << 56; else if (95 == rem) word |= 0x06ULL << 56;
        s11 ^= word;
    }
    {
        u64 word = 0;
        if (96 < rem) word |= (u64)data[pos + 96] << 0; else if (96 == rem) word |= 0x06ULL << 0;
        if (97 < rem) word |= (u64)data[pos + 97] << 8; else if (97 == rem) word |= 0x06ULL << 8;
        if (98 < rem) word |= (u64)data[pos + 98] << 16; else if (98 == rem) word |= 0x06ULL << 16;
        if (99 < rem) word |= (u64)data[pos + 99] << 24; else if (99 == rem) word |= 0x06ULL << 24;
        if (100 < rem) word |= (u64)data[pos + 100] << 32; else if (100 == rem) word |= 0x06ULL << 32;
        if (101 < rem) word |= (u64)data[pos + 101] << 40; else if (101 == rem) word |= 0x06ULL << 40;
        if (102 < rem) word |= (u64)data[pos + 102] << 48; else if (102 == rem) word |= 0x06ULL << 48;
        if (103 < rem) word |= (u64)data[pos + 103] << 56; else if (103 == rem) word |= 0x06ULL << 56;
        s12 ^= word;
    }
    {
        u64 word = 0;
        if (104 < rem) word |= (u64)data[pos + 104] << 0; else if (104 == rem) word |= 0x06ULL << 0;
        if (105 < rem) word |= (u64)data[pos + 105] << 8; else if (105 == rem) word |= 0x06ULL << 8;
        if (106 < rem) word |= (u64)data[pos + 106] << 16; else if (106 == rem) word |= 0x06ULL << 16;
        if (107 < rem) word |= (u64)data[pos + 107] << 24; else if (107 == rem) word |= 0x06ULL << 24;
        if (108 < rem) word |= (u64)data[pos + 108] << 32; else if (108 == rem) word |= 0x06ULL << 32;
        if (109 < rem) word |= (u64)data[pos + 109] << 40; else if (109 == rem) word |= 0x06ULL << 40;
        if (110 < rem) word |= (u64)data[pos + 110] << 48; else if (110 == rem) word |= 0x06ULL << 48;
        if (111 < rem) word |= (u64)data[pos + 111] << 56; else if (111 == rem) word |= 0x06ULL << 56;
        s13 ^= word;
    }
    {
        u64 word = 0;
        if (112 < rem) word |= (u64)data[pos + 112] << 0; else if (112 == rem) word |= 0x06ULL << 0;
        if (113 < rem) word |= (u64)data[pos + 113] << 8; else if (113 == rem) word |= 0x06ULL << 8;
        if (114 < rem) word |= (u64)data[pos + 114] << 16; else if (114 == rem) word |= 0x06ULL << 16;
        if (115 < rem) word |= (u64)data[pos + 115] << 24; else if (115 == rem) word |= 0x06ULL << 24;
        if (116 < rem) word |= (u64)data[pos + 116] << 32; else if (116 == rem) word |= 0x06ULL << 32;
        if (117 < rem) word |= (u64)data[pos + 117] << 40; else if (117 == rem) word |= 0x06ULL << 40;
        if (118 < rem) word |= (u64)data[pos + 118] << 48; else if (118 == rem) word |= 0x06ULL << 48;
        if (119 < rem) word |= (u64)data[pos + 119] << 56; else if (119 == rem) word |= 0x06ULL << 56;
        s14 ^= word;
    }
    {
        u64 word = 0;
        if (120 < rem) word |= (u64)data[pos + 120] << 0; else if (120 == rem) word |= 0x06ULL << 0;
        if (121 < rem) word |= (u64)data[pos + 121] << 8; else if (121 == rem) word |= 0x06ULL << 8;
        if (122 < rem) word |= (u64)data[pos + 122] << 16; else if (122 == rem) word |= 0x06ULL << 16;
        if (123 < rem) word |= (u64)data[pos + 123] << 24; else if (123 == rem) word |= 0x06ULL << 24;
        if (124 < rem) word |= (u64)data[pos + 124] << 32; else if (124 == rem) word |= 0x06ULL << 32;
        if (125 < rem) word |= (u64)data[pos + 125] << 40; else if (125 == rem) word |= 0x06ULL << 40;
        if (126 < rem) word |= (u64)data[pos + 126] << 48; else if (126 == rem) word |= 0x06ULL << 48;
        if (127 < rem) word |= (u64)data[pos + 127] << 56; else if (127 == rem) word |= 0x06ULL << 56;
        s15 ^= word;
    }
    {
        u64 word = 0;
        if (128 < rem) word |= (u64)data[pos + 128] << 0; else if (128 == rem) word |= 0x06ULL << 0;
        if (129 < rem) word |= (u64)data[pos + 129] << 8; else if (129 == rem) word |= 0x06ULL << 8;
        if (130 < rem) word |= (u64)data[pos + 130] << 16; else if (130 == rem) word |= 0x06ULL << 16;
        if (131 < rem) word |= (u64)data[pos + 131] << 24; else if (131 == rem) word |= 0x06ULL << 24;
        if (132 < rem) word |= (u64)data[pos + 132] << 32; else if (132 == rem) word |= 0x06ULL << 32;
        if (133 < rem) word |= (u64)data[pos + 133] << 40; else if (133 == rem) word |= 0x06ULL << 40;
        if (134 < rem) word |= (u64)data[pos + 134] << 48; else if (134 == rem) word |= 0x06ULL << 48;
        if (135 < rem) word |= (u64)data[pos + 135] << 56; else if (135 == rem) word |= 0x06ULL << 56;
        s16 ^= word;
    }
    s16 ^= 0x80ULL << 56;
    for (int round = 0; round < 24; round++) {
        AB_KECCAK_ROUND(AB_KECCAK_RC[round]);
    }
    u64 outw[4] = {s0, s1, s2, s3};
    for (int i = 0; i < 4; i++) {
        for (int k = 0; k < 8; k++) {
            out[i * 8 + k] = (u8)(outw[i] >> (8 * k));
        }
    }
}

__device__ __forceinline__ u8 ab_blob_byte(const u8 *blob, u32 blobLen, u32 pos,
                                           int nonceOffset, u32 nonceBase, u32 idx) {
    if (pos >= blobLen) {
        return 0;
    }
    if (nonceOffset >= 0 && pos >= (u32)nonceOffset && pos < (u32)nonceOffset + 4u) {
        return (u8)((nonceBase + idx) >> (8u * (pos - (u32)nonceOffset)));
    }
    return blob[pos];
}

__device__ __forceinline__ u32 ab_rotl32(u32 v, u32 n) {
    return (v << n) | (v >> (32u - n));
}

__device__ void ab_salsa20_block(u8 *out, const u32 key[8], u64 counter) {
    u32 x[16] = {
        0x61707865u, key[0], key[1], key[2],
        key[3], 0x3320646eu, 0u, 0u,
        (u32)counter, (u32)(counter >> 32), 0x79622d32u, key[4],
        key[5], key[6], key[7], 0x6b206574u
    };
    u32 s[16];
    for (int i = 0; i < 16; i++) {
        s[i] = x[i];
    }
    for (int i = 0; i < 10; i++) {
        s[4] ^= ab_rotl32(s[0] + s[12], 7);
        s[8] ^= ab_rotl32(s[4] + s[0], 9);
        s[12] ^= ab_rotl32(s[8] + s[4], 13);
        s[0] ^= ab_rotl32(s[12] + s[8], 18);

        s[9] ^= ab_rotl32(s[5] + s[1], 7);
        s[13] ^= ab_rotl32(s[9] + s[5], 9);
        s[1] ^= ab_rotl32(s[13] + s[9], 13);
        s[5] ^= ab_rotl32(s[1] + s[13], 18);

        s[14] ^= ab_rotl32(s[10] + s[6], 7);
        s[2] ^= ab_rotl32(s[14] + s[10], 9);
        s[6] ^= ab_rotl32(s[2] + s[14], 13);
        s[10] ^= ab_rotl32(s[6] + s[2], 18);

        s[3] ^= ab_rotl32(s[15] + s[11], 7);
        s[7] ^= ab_rotl32(s[3] + s[15], 9);
        s[11] ^= ab_rotl32(s[7] + s[3], 13);
        s[15] ^= ab_rotl32(s[11] + s[7], 18);

        s[1] ^= ab_rotl32(s[0] + s[3], 7);
        s[2] ^= ab_rotl32(s[1] + s[0], 9);
        s[3] ^= ab_rotl32(s[2] + s[1], 13);
        s[0] ^= ab_rotl32(s[3] + s[2], 18);

        s[6] ^= ab_rotl32(s[5] + s[4], 7);
        s[7] ^= ab_rotl32(s[6] + s[5], 9);
        s[4] ^= ab_rotl32(s[7] + s[6], 13);
        s[5] ^= ab_rotl32(s[4] + s[7], 18);

        s[11] ^= ab_rotl32(s[10] + s[9], 7);
        s[8] ^= ab_rotl32(s[11] + s[10], 9);
        s[9] ^= ab_rotl32(s[8] + s[11], 13);
        s[10] ^= ab_rotl32(s[9] + s[8], 18);

        s[12] ^= ab_rotl32(s[15] + s[14], 7);
        s[13] ^= ab_rotl32(s[12] + s[15], 9);
        s[14] ^= ab_rotl32(s[13] + s[12], 13);
        s[15] ^= ab_rotl32(s[14] + s[13], 18);
    }
    for (int i = 0; i < 16; i++) {
        u32 v = s[i] + x[i];
        out[i * 4 + 0] = (u8)v;
        out[i * 4 + 1] = (u8)(v >> 8);
        out[i * 4 + 2] = (u8)(v >> 16);
        out[i * 4 + 3] = (u8)(v >> 24);
    }
}

__device__ void ab_salsa_stream(u8 *v, const u8 *keyBytes, u32 size, u32 tid) {
    u32 kw[8];
    for (int i = 0; i < 8; i++) {
        const u8 *p = keyBytes + i * 4;
        kw[i] = (u32)p[0] | ((u32)p[1] << 8) | ((u32)p[2] << 16) | ((u32)p[3] << 24);
    }
    u32 blocks = (size + 63u) / 64u;
    u32 stride = blockDim.x;
    for (u32 blk = tid; blk < blocks; blk += stride) {
        u8 tmp[64];
        ab_salsa20_block(tmp, kw, (u64)blk);
        u32 off = blk * 64u;
        u32 n = size - off;
        if (n > 64u) {
            n = 64u;
        }
        for (u32 i = 0; i < n; i++) {
            v[off + i] = tmp[i];
        }
    }
}

__device__ __forceinline__ u64 ab_be64(const u8 *p) {
    return ((u64)p[0] << 56) | ((u64)p[1] << 48) | ((u64)p[2] << 40) | ((u64)p[3] << 32) |
           ((u64)p[4] << 24) | ((u64)p[5] << 16) | ((u64)p[6] << 8) | (u64)p[7];
}

__device__ __forceinline__ bool ab_less(const u8 *v, u32 a, u32 b, u64 ka, u64 kb) {
    u64 pa = ka >> 21;
    u64 pb = kb >> 21;
    if (pa != pb) {
        return pa < pb;
    }
    u64 sa = ab_be64(v + a + 5);
    u64 sb = ab_be64(v + b + 5);
    if (sa != sb) {
        return sa < sb;
    }
    return a < b;
}

__device__ void ab_sort(const u8 *v, u32 n, u32 *idx, u32 *tmp,
                        u32 *s_cnt, u32 *s_off, u32 *s_whist, u32 tid) {
    u32 nthreads = blockDim.x;

    // Pass 1: group positions by bits 44..53 of the big-endian window
    // (the lower 10 of the top 20 bits of P).
    for (u32 b = tid; b < 1024u; b += nthreads) {
        s_cnt[b] = 0;
    }
    __syncthreads();
    for (u32 i = tid; i < n; i += nthreads) {
        u32 b = (u32)((ab_be64(v + i) >> 44) & 1023u);
        atomicAdd(&s_cnt[b], 1u);
    }
    __syncthreads();
    if (tid == 0) {
        u32 run = 0;
        for (u32 b = 0; b < 1024u; b++) {
            u32 c = s_cnt[b];
            s_off[b] = run;
            run += c;
        }
    }
    __syncthreads();
    for (u32 i = tid; i < n; i += nthreads) {
        u32 b = (u32)((ab_be64(v + i) >> 44) & 1023u);
        u32 p = atomicAdd(&s_off[b], 1u);
        tmp[p] = i;
    }
    __syncthreads();

    // Pass 2: group by bits 54..63 (the upper 10 of the top 20 bits of P).
    for (u32 b = tid; b < 1024u; b += nthreads) {
        s_cnt[b] = 0;
    }
    __syncthreads();
    for (u32 i = tid; i < n; i += nthreads) {
        u32 pos = tmp[i];
        u32 b = (u32)(ab_be64(v + pos) >> 54);
        atomicAdd(&s_cnt[b], 1u);
    }
    __syncthreads();
    if (tid == 0) {
        u32 run = 0;
        for (u32 b = 0; b < 1024u; b++) {
            u32 c = s_cnt[b];
            s_off[b] = run;
            run += c;
        }
    }
    __syncthreads();
    for (u32 i = tid; i < n; i += nthreads) {
        u32 pos = tmp[i];
        u32 b = (u32)(ab_be64(v + pos) >> 54);
        u32 p = atomicAdd(&s_off[b], 1u);
        idx[p] = pos;
    }
    __syncthreads();

    // Rebuild the high-10 bucket starts from the untouched counts.
    if (tid == 0) {
        u32 run = 0;
        for (u32 b = 0; b < 1024u; b++) {
            u32 c = s_cnt[b];
            s_off[b] = run;
            run += c;
        }
    }
    __syncthreads();

    // Within each high-10 bucket, group by the low 10 bits of P with one warp
    // per bucket, writing the result from idx into tmp.
    u32 warp = tid >> 5;
    u32 lane = tid & 31u;
    u32 nwarps = nthreads >> 5;
    u32 *whist = s_whist + warp * 1024u;
    for (u32 b = warp; b < 1024u; b += nwarps) {
        u32 start = s_off[b];
        u32 count = s_cnt[b];
        if (count == 0u) {
            continue;
        }
        u32 end = start + count;
        for (u32 x = lane; x < 1024u; x += 32u) {
            whist[x] = 0;
        }
        __syncwarp();
        for (u32 i = start + lane; i < end; i += 32u) {
            u32 pos = idx[i];
            u32 low = (u32)((ab_be64(v + pos) >> 44) & 1023u);
            atomicAdd(&whist[low], 1u);
        }
        __syncwarp();
        u32 running = 0;
        for (int j = 0; j < 32; j++) {
            u32 bin = (u32)(j * 32) + lane;
            u32 c = whist[bin];
            u32 scan = c;
            for (int off = 1; off < 32; off <<= 1) {
                u32 up = __shfl_up_sync(0xffffffffu, scan, off);
                if (lane >= (u32)off) {
                    scan += up;
                }
            }
            u32 excl = scan - c;
            whist[bin] = running + excl;
            running += __shfl_sync(0xffffffffu, scan, 31);
        }
        __syncwarp();
        for (u32 i = start + lane; i < end; i += 32u) {
            u32 pos = idx[i];
            u32 low = (u32)((ab_be64(v + pos) >> 44) & 1023u);
            u32 p = atomicAdd(&whist[low], 1u);
            tmp[start + p] = pos;
        }
        __syncwarp();
    }
    __syncthreads();
    for (u32 i = tid; i < n; i += nthreads) {
        idx[i] = tmp[i];
    }
    __syncthreads();

    // Insertion sort each top-20-bit bucket by (P, S, pos). Bucket boundaries
    // are shared by aligning each thread's chunk to the next bucket start.
    u32 start = (u32)(((u64)n * (u64)tid) / nthreads);
    u32 end = (u32)(((u64)n * (u64)(tid + 1u)) / nthreads);
    while (start > 0u && start < n) {
        u32 p0 = idx[start - 1u];
        u32 p1 = idx[start];
        if ((ab_be64(v + p0) >> 44) == (ab_be64(v + p1) >> 44)) {
            start++;
        } else {
            break;
        }
    }
    while (end > 0u && end < n) {
        u32 p0 = idx[end - 1u];
        u32 p1 = idx[end];
        if ((ab_be64(v + p0) >> 44) == (ab_be64(v + p1) >> 44)) {
            end++;
        } else {
            break;
        }
    }
    u32 i = start;
    while (i < end) {
        u32 p = idx[i];
        u64 bucket = ab_be64(v + p) >> 44;
        u32 j = i + 1u;
        while (j < end) {
            u32 q = idx[j];
            if ((ab_be64(v + q) >> 44) != bucket) {
                break;
            }
            j++;
        }
        for (u32 a = i + 1u; a < j; a++) {
            u32 t = idx[a];
            u64 kt = ab_be64(v + t);
            u32 b = a;
            while (b > i) {
                u32 u = idx[b - 1u];
                u64 ku = ab_be64(v + u);
                if (!ab_less(v, t, u, kt, ku)) {
                    break;
                }
                idx[b] = u;
                b--;
            }
            idx[b] = t;
        }
        i = j;
    }
    __syncthreads();
}

__device__ void ab_collect_hash(const u8 *v, u32 n, const u32 *idx, u8 *buf,
                                u32 tid, u8 *digest) {
    u32 nthreads = blockDim.x;
    for (u32 i = tid; i < n; i += nthreads) {
        u32 pos = idx[i];
        buf[i] = (pos == 0u) ? 0u : v[pos - 1u];
    }
    __syncthreads();
    if (tid == 0) {
        ab_sha3_hash(buf, n, digest);
    }
    __syncthreads();
}

extern "C" __global__ __launch_bounds__(AB_THREADS, 2) void astrobwt_hash(
    const u8 *blob, u32 blobLen, int nonceOffset, u32 nonceBase, u32 count,
    u64 *scratch, u8 *out) {
    __shared__ u32 s_cnt[1024];
    __shared__ u32 s_off[1024];
    __shared__ u32 s_whist[(AB_THREADS / 32) * 1024];
    __shared__ u8 s_key[32];
    u32 idx = blockIdx.x;
    if (idx >= count) {
        return;
    }
    u32 tid = threadIdx.x;
    u8 *base = (u8 *)scratch + (u64)idx * (u64)AB_SCRATCH_BYTES;
    u8 *v = base;
    u32 *indices = (u32 *)(base + AB_VSIZE);
    u32 *tmp = (u32 *)(base + AB_VSIZE + AB_IDXSIZE);

    if (tid == 0) {
        ab_sha3 sha;
        ab_sha3_init(&sha);
        for (u32 i = 0; i < blobLen; i++) {
            ab_sha3_put(&sha, ab_blob_byte(blob, blobLen, i, nonceOffset, nonceBase, idx));
        }
        ab_sha3_final(&sha, s_key);
    }
    __syncthreads();

    ab_salsa_stream(v, s_key, AB_STAGE1, tid);
    for (u32 i = tid; i < 65u; i += AB_THREADS) {
        v[AB_STAGE1 + i] = 0;
    }
    __syncthreads();
    ab_sort(v, AB_STAGE1 + 1u, indices, tmp, s_cnt, s_off, s_whist, tid);
    ab_collect_hash(v, AB_STAGE1 + 1u, indices, (u8 *)tmp, tid, s_key);
    __syncthreads();

    u32 stage2 = AB_STAGE1 + ((((u32)s_key[0]) | ((u32)s_key[1] << 8) |
                               ((u32)s_key[2] << 16) | ((u32)s_key[3] << 24)) & 0xFFFFFu);
    ab_salsa_stream(v, s_key, stage2, tid);
    for (u32 i = tid; i < 65u; i += AB_THREADS) {
        v[stage2 + i] = 0;
    }
    __syncthreads();
    u32 n2 = stage2 + 1u;
    ab_sort(v, n2, indices, tmp, s_cnt, s_off, s_whist, tid);
    ab_collect_hash(v, n2, indices, (u8 *)tmp, tid, s_key);
    __syncthreads();

    if (tid == 0) {
        for (int i = 0; i < 32; i++) {
            out[(u64)idx * 32ULL + i] = s_key[i];
        }
    }
}
