// Argon2id CUDA kernel for go-cpuminer's argon2/chukwa, argon2/chukwav2 and
// argon2/wrkz algorithms.
//
// This is a direct port of golang.org/x/crypto/argon2's IDKey path (p = 1):
// the password is the whole blob, the salt is the first 16 blob bytes, the
// version is 0x13, the mode is Argon2id and the derived key is 32 bytes. It
// includes a small BLAKE2b implementation for H0, the two initial blocks and
// the final key extraction. Each thread hashes one input with its own
// memory KiB region in global memory and a 128-word block workspace in shared
// memory.

typedef unsigned int u32;
typedef unsigned long long u64;
typedef unsigned char u8;

__device__ __constant__ u64 A2_IV[8] = {
    0x6a09e667f3bcc908ULL, 0xbb67ae8584caa73bULL, 0x3c6ef372fe94f82bULL, 0xa54ff53a5f1d36f1ULL,
    0x510e527fade682d1ULL, 0x9b05688c2b3e6c1fULL, 0x1f83d9abfb41bd6bULL, 0x5be0cd19137e2179ULL
};

__device__ __constant__ u8 A2_SIGMA[12][16] = {
    {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
    {14, 10, 4, 8, 9, 15, 13, 6, 1, 12, 0, 2, 11, 7, 5, 3},
    {11, 8, 12, 0, 5, 2, 15, 13, 10, 14, 3, 6, 7, 1, 9, 4},
    {7, 9, 3, 1, 13, 12, 11, 14, 2, 6, 5, 10, 4, 0, 15, 8},
    {9, 0, 5, 7, 2, 4, 10, 15, 14, 1, 11, 12, 6, 8, 3, 13},
    {2, 12, 6, 10, 0, 11, 8, 3, 4, 13, 7, 5, 15, 14, 1, 9},
    {12, 5, 1, 15, 14, 13, 4, 10, 0, 7, 6, 3, 9, 2, 8, 11},
    {13, 11, 7, 14, 12, 1, 3, 9, 5, 0, 15, 4, 8, 6, 2, 10},
    {6, 15, 14, 9, 11, 3, 0, 8, 12, 2, 13, 7, 1, 4, 10, 5},
    {10, 2, 8, 4, 7, 6, 1, 5, 15, 11, 9, 14, 3, 12, 13, 0},
    {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
    {14, 10, 4, 8, 9, 15, 13, 6, 1, 12, 0, 2, 11, 7, 5, 3}
};

__device__ __forceinline__ u64 a2_ror(u64 x, int s) {
    return (x >> s) | (x << (64 - s));
}

__device__ __forceinline__ void a2_store32(u8 *p, u32 v) {
    p[0] = (u8)v;
    p[1] = (u8)(v >> 8);
    p[2] = (u8)(v >> 16);
    p[3] = (u8)(v >> 24);
}

__device__ __forceinline__ u64 a2_load64(const u8 *p) {
    return (u64)p[0] | ((u64)p[1] << 8) | ((u64)p[2] << 16) | ((u64)p[3] << 24) |
           ((u64)p[4] << 32) | ((u64)p[5] << 40) | ((u64)p[6] << 48) | ((u64)p[7] << 56);
}

// ---- BLAKE2b ----

struct a2_b2b {
    u64 h[8];
    u64 t0;
    u64 t1;
    u8 buf[128];
    u32 buflen;
    u32 outlen;
};

__device__ __forceinline__ void a2_b2b_g(u64 &a, u64 &b, u64 &c, u64 &d, u64 x, u64 y) {
    a = a + b + x;
    d = a2_ror(d ^ a, 32);
    c = c + d;
    b = a2_ror(b ^ c, 24);
    a = a + b + y;
    d = a2_ror(d ^ a, 16);
    c = c + d;
    b = a2_ror(b ^ c, 63);
}

__device__ void a2_b2b_compress(a2_b2b *ctx, const u8 *block, u64 last) {
    u64 m[16];
    for (int i = 0; i < 16; i++) {
        m[i] = a2_load64(block + i * 8);
    }
    u64 v[16];
    for (int i = 0; i < 8; i++) {
        v[i] = ctx->h[i];
        v[i + 8] = A2_IV[i];
    }
    v[12] ^= ctx->t0;
    v[13] ^= ctx->t1;
    v[14] ^= last;
    #pragma unroll 1
    for (int r = 0; r < 12; r++) {
        const u8 *s = A2_SIGMA[r];
        a2_b2b_g(v[0], v[4], v[8], v[12], m[s[0]], m[s[1]]);
        a2_b2b_g(v[1], v[5], v[9], v[13], m[s[2]], m[s[3]]);
        a2_b2b_g(v[2], v[6], v[10], v[14], m[s[4]], m[s[5]]);
        a2_b2b_g(v[3], v[7], v[11], v[15], m[s[6]], m[s[7]]);
        a2_b2b_g(v[0], v[5], v[10], v[15], m[s[8]], m[s[9]]);
        a2_b2b_g(v[1], v[6], v[11], v[12], m[s[10]], m[s[11]]);
        a2_b2b_g(v[2], v[7], v[8], v[13], m[s[12]], m[s[13]]);
        a2_b2b_g(v[3], v[4], v[9], v[14], m[s[14]], m[s[15]]);
    }
    for (int i = 0; i < 8; i++) {
        ctx->h[i] ^= v[i] ^ v[i + 8];
    }
}

__device__ void a2_b2b_init(a2_b2b *ctx, u32 outlen) {
    for (int i = 0; i < 8; i++) {
        ctx->h[i] = A2_IV[i];
    }
    ctx->h[0] ^= 0x01010000ULL ^ (u64)outlen;
    ctx->t0 = 0;
    ctx->t1 = 0;
    ctx->buflen = 0;
    ctx->outlen = outlen;
}

// a2_b2b_update compresses a full buffer only when another byte arrives, so a
// message whose length is a multiple of 128 bytes is still finalized as the
// last block, matching the reference BLAKE2b implementation.
__device__ void a2_b2b_update(a2_b2b *ctx, const u8 *in, u32 inlen) {
    for (u32 i = 0; i < inlen; i++) {
        if (ctx->buflen == 128u) {
            ctx->t0 += 128ULL;
            if (ctx->t0 < 128ULL) {
                ctx->t1++;
            }
            a2_b2b_compress(ctx, ctx->buf, 0);
            ctx->buflen = 0;
        }
        ctx->buf[ctx->buflen++] = in[i];
    }
}

__device__ void a2_b2b_final(a2_b2b *ctx, u8 *out) {
    ctx->t0 += (u64)ctx->buflen;
    if (ctx->t0 < (u64)ctx->buflen) {
        ctx->t1++;
    }
    for (u32 i = ctx->buflen; i < 128u; i++) {
        ctx->buf[i] = 0;
    }
    a2_b2b_compress(ctx, ctx->buf, ~0ULL);
    for (u32 i = 0; i < ctx->outlen; i++) {
        out[i] = (u8)(ctx->h[i >> 3] >> (8u * (i & 7u)));
    }
}

// a2_b2b_oneshot mirrors argon2's blake2bHash for outputs of at most 64 bytes.
__device__ void a2_b2b_oneshot(u8 *out, u32 outlen, const u8 *in, u32 inlen) {
    a2_b2b ctx;
    a2_b2b_init(&ctx, outlen);
    u8 prefix[4];
    a2_store32(prefix, outlen);
    a2_b2b_update(&ctx, prefix, 4);
    a2_b2b_update(&ctx, in, inlen);
    a2_b2b_final(&ctx, out);
}

// a2_b2b_sum512 is a plain BLAKE2b-512 without the argon2 length prefix, used
// for H0 (argon2's initHash writes its fields straight into blake2b.New512).
__device__ void a2_b2b_sum512(u8 *out, const u8 *in, u32 inlen) {
    a2_b2b ctx;
    a2_b2b_init(&ctx, 64);
    a2_b2b_update(&ctx, in, inlen);
    a2_b2b_final(&ctx, out);
}

// a2_b2b_hash1024 mirrors blake2bHash(out[1024], in) from x/crypto/argon2.
__device__ void a2_b2b_hash1024(u8 *out, const u8 *in, u32 inlen) {
    u8 buf[64];
    a2_b2b ctx;
    a2_b2b_init(&ctx, 64);
    u8 prefix[4];
    a2_store32(prefix, 1024);
    a2_b2b_update(&ctx, prefix, 4);
    a2_b2b_update(&ctx, in, inlen);
    a2_b2b_final(&ctx, buf);
    for (int i = 0; i < 32; i++) {
        out[i] = buf[i];
    }
    #pragma unroll 1
    for (int k = 0; k < 29; k++) {
        a2_b2b_init(&ctx, 64);
        a2_b2b_update(&ctx, buf, 64);
        a2_b2b_final(&ctx, buf);
        for (int i = 0; i < 32; i++) {
            out[32 + k * 32 + i] = buf[i];
        }
    }
    a2_b2b_init(&ctx, 64);
    a2_b2b_update(&ctx, buf, 64);
    a2_b2b_final(&ctx, buf);
    for (int i = 0; i < 64; i++) {
        out[960 + i] = buf[i];
    }
}

// ---- Argon2 block compression ----

__device__ __forceinline__ u64 a2_blamka_add(u64 a, u64 b) {
    return a + b + 2ULL * (u64)(u32)a * (u64)(u32)b;
}

__device__ __forceinline__ void a2_blamka_g(u64 &a, u64 &b, u64 &c, u64 &d) {
    a = a2_blamka_add(a, b);
    d = a2_ror(d ^ a, 32);
    c = a2_blamka_add(c, d);
    b = a2_ror(b ^ c, 24);
    a = a2_blamka_add(a, b);
    d = a2_ror(d ^ a, 16);
    c = a2_blamka_add(c, d);
    b = a2_ror(b ^ c, 63);
}

__device__ __forceinline__ void a2_blamka_round(u64 *t, int i0, int i1, int i2, int i3,
                                                int i4, int i5, int i6, int i7,
                                                int i8, int i9, int i10, int i11,
                                                int i12, int i13, int i14, int i15) {
    u64 v0 = t[i0], v1 = t[i1], v2 = t[i2], v3 = t[i3];
    u64 v4 = t[i4], v5 = t[i5], v6 = t[i6], v7 = t[i7];
    u64 v8 = t[i8], v9 = t[i9], v10 = t[i10], v11 = t[i11];
    u64 v12 = t[i12], v13 = t[i13], v14 = t[i14], v15 = t[i15];
    a2_blamka_g(v0, v4, v8, v12);
    a2_blamka_g(v1, v5, v9, v13);
    a2_blamka_g(v2, v6, v10, v14);
    a2_blamka_g(v3, v7, v11, v15);
    a2_blamka_g(v0, v5, v10, v15);
    a2_blamka_g(v1, v6, v11, v12);
    a2_blamka_g(v2, v7, v8, v13);
    a2_blamka_g(v3, v4, v9, v14);
    t[i0] = v0; t[i1] = v1; t[i2] = v2; t[i3] = v3;
    t[i4] = v4; t[i5] = v5; t[i6] = v6; t[i7] = v7;
    t[i8] = v8; t[i9] = v9; t[i10] = v10; t[i11] = v11;
    t[i12] = v12; t[i13] = v13; t[i14] = v14; t[i15] = v15;
}

__device__ void a2_permute(u64 *t) {
    #pragma unroll 1
    for (int i = 0; i < 128; i += 16) {
        a2_blamka_round(t, i, i + 1, i + 2, i + 3, i + 4, i + 5, i + 6, i + 7,
                        i + 8, i + 9, i + 10, i + 11, i + 12, i + 13, i + 14, i + 15);
    }
    #pragma unroll 1
    for (int i = 0; i < 16; i += 2) {
        a2_blamka_round(t, i, i + 1, 16 + i, 16 + i + 1, 32 + i, 32 + i + 1,
                        48 + i, 48 + i + 1, 64 + i, 64 + i + 1, 80 + i, 80 + i + 1,
                        96 + i, 96 + i + 1, 112 + i, 112 + i + 1);
    }
}

// a2_block is processBlockGeneric: out = (xor ? out : 0) ^ in1 ^ in2 ^ P(in1 ^ in2).
__device__ void a2_block(u64 *t, u64 *out, const u64 *in1, const u64 *in2, bool xor_out) {
    for (int i = 0; i < 128; i++) {
        t[i] = in1[i] ^ in2[i];
    }
    a2_permute(t);
    if (xor_out) {
        for (int i = 0; i < 128; i++) {
            out[i] ^= in1[i] ^ in2[i] ^ t[i];
        }
    } else {
        for (int i = 0; i < 128; i++) {
            out[i] = in1[i] ^ in2[i] ^ t[i];
        }
    }
}

// a2_block_zero is processBlock(out, in1, zero, false).
__device__ void a2_block_zero(u64 *t, u64 *out, const u64 *in1) {
    for (int i = 0; i < 128; i++) {
        t[i] = in1[i];
    }
    a2_permute(t);
    for (int i = 0; i < 128; i++) {
        out[i] = in1[i] ^ t[i];
    }
}

__device__ __forceinline__ u8 a2_blob_byte(const u8 *blob, u32 blobLen, u32 pos,
                                           int nonceOffset, u32 nonceBase, u32 idx) {
    if (pos >= blobLen) {
        return 0;
    }
    if (nonceOffset >= 0 && pos >= (u32)nonceOffset && pos < (u32)nonceOffset + 4u) {
        return (u8)((nonceBase + idx) >> (8u * (pos - (u32)nonceOffset)));
    }
    return blob[pos];
}

extern "C" __global__ void argon2_hash(const u8 *blob, u32 blobLen, int nonceOffset,
                                       u32 nonceBase, u32 count, u32 time, u32 memory,
                                       u64 *scratch, u8 *out) {
    __shared__ u64 smem[32 * 129];
    u32 idx = blockIdx.x * 32u + threadIdx.x;
    if (idx >= count) {
        return;
    }
    u64 *t = smem + threadIdx.x * 129;
    u64 *B = scratch + (u64)idx * (u64)memory * 128ULL;

    // H0 = BLAKE2b-512(le32(threads) || le32(keyLen) || le32(memory) ||
    //                  le32(time) || le32(version) || le32(mode) ||
    //                  le32(len(pw)) || pw || le32(16) || salt || le32(0) || le32(0))
    u8 *h0in = (u8 *)B;
    u32 pos = 0;
    a2_store32(h0in + 0, 1);
    a2_store32(h0in + 4, 32);
    a2_store32(h0in + 8, memory);
    a2_store32(h0in + 12, time);
    a2_store32(h0in + 16, 0x13);
    a2_store32(h0in + 20, 2);
    pos = 24;
    a2_store32(h0in + pos, blobLen);
    pos += 4;
    for (u32 i = 0; i < blobLen; i++) {
        h0in[pos + i] = a2_blob_byte(blob, blobLen, i, nonceOffset, nonceBase, idx);
    }
    pos += blobLen;
    a2_store32(h0in + pos, 16);
    pos += 4;
    for (u32 i = 0; i < 16; i++) {
        h0in[pos + i] = a2_blob_byte(blob, blobLen, i, nonceOffset, nonceBase, idx);
    }
    pos += 16;
    a2_store32(h0in + pos, 0);
    pos += 4;
    a2_store32(h0in + pos, 0);
    pos += 4;

    u8 h0[72];
    a2_b2b_sum512(h0, h0in, pos);

    // Initial blocks: B[0] = H'(H0 || le32(0)), B[1] = H'(H0 || le32(1)).
    a2_store32(h0 + 68, 0);
    a2_store32(h0 + 64, 0);
    a2_b2b_hash1024((u8 *)B, h0, 72);
    a2_store32(h0 + 64, 1);
    a2_b2b_hash1024((u8 *)(B + 128), h0, 72);

    u32 lanes = memory;
    u32 segments = memory / 4u;
    u64 *tmpAddr = B + (u64)(memory - 2u) * 128ULL;
    u64 *tmpIn = B + (u64)(memory - 1u) * 128ULL;

    for (u32 n = 0; n < time; n++) {
        for (u32 slice = 0; slice < 4u; slice++) {
            bool di = (n == 0u && slice < 2u);
            if (di) {
                for (int i = 0; i < 128; i++) {
                    tmpIn[i] = 0;
                }
                tmpIn[0] = (u64)n;
                tmpIn[1] = 0;
                tmpIn[2] = (u64)slice;
                tmpIn[3] = (u64)memory;
                tmpIn[4] = (u64)time;
                tmpIn[5] = 2;
            }
            u32 index = (n == 0u && slice == 0u) ? 2u : 0u;
            if (n == 0u && slice == 0u) {
                tmpIn[6]++;
                a2_block_zero(t, tmpAddr, tmpIn);
                a2_block_zero(t, tmpAddr, tmpAddr);
            }
            u32 offset = slice * segments + index;
            for (; index < segments; index++, offset++) {
                u32 prev = offset - 1u;
                if (index == 0u && slice == 0u) {
                    prev += lanes;
                }
                u64 random;
                if (di) {
                    if ((index % 128u) == 0u) {
                        tmpIn[6]++;
                        a2_block_zero(t, tmpAddr, tmpIn);
                        a2_block_zero(t, tmpAddr, tmpAddr);
                    }
                    random = tmpAddr[index % 128u];
                } else {
                    random = B[(u64)prev * 128ULL];
                }
                u64 m = 3ULL * (u64)segments + (u64)index;
                u64 s = (u64)(((slice + 1u) % 4u) * segments);
                if (n == 0u) {
                    m = (u64)slice * (u64)segments + (u64)index;
                    s = 0;
                }
                m--;
                u64 p = random & 0xffffffffULL;
                p = (p * p) >> 32;
                p = (p * m) >> 32;
                u32 newOffset = (u32)((s + m - (p + 1ULL)) % (u64)lanes);
                a2_block(t, B + (u64)offset * 128ULL, B + (u64)prev * 128ULL,
                         B + (u64)newOffset * 128ULL, n != 0u);
            }
        }
    }

    // Extract the 32-byte key: BLAKE2b-256(le32(32) || B[memory-1]).
    u64 *last = B + (u64)(memory - 1u) * 128ULL;
    u8 *bytes = (u8 *)t;
    for (int i = 0; i < 128; i++) {
        u64 v = last[i];
        for (int k = 0; k < 8; k++) {
            bytes[i * 8 + k] = (u8)(v >> (8 * k));
        }
    }
    a2_b2b ctx;
    a2_b2b_init(&ctx, 32);
    u8 prefix[4];
    a2_store32(prefix, 32);
    a2_b2b_update(&ctx, prefix, 4);
    a2_b2b_update(&ctx, bytes, 1024);
    u8 digest[32];
    a2_b2b_final(&ctx, digest);
    for (int i = 0; i < 32; i++) {
        out[(u64)idx * 32ULL + i] = digest[i];
    }
}
