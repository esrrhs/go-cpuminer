// AstroBWT CUDA kernel for go-cpuminer's astrobwt algorithm (Dero).
//
// This is a port of hash/astrobwt.go / xmrig's AstroBWT: two Salsa20/20
// keystream stages, each sorted by the suffix comparator (top 43 bits of the
// 8-byte big-endian window, then the 8 bytes starting at pos+5), then
// collected and hashed with SHA3-256. The CPU insertion sort is equivalent to
// a stable sort by (P, S, pos), so the kernel uses a stable 8-bit LSD radix
// sort (8 passes over S, 6 passes over P) shared by 32 threads per hash.
//
// Each hash owns a ~10.3 MiB workspace in global memory: the stage buffer v
// and two u32 index arrays (the second one doubles as the collected byte
// buffer). One block of 32 threads handles one hash.

typedef unsigned int u32;
typedef unsigned long long u64;
typedef unsigned char u8;

#define AB_THREADS 32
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

__device__ void ab_keccakf(u64 st[25]) {
    for (int round = 0; round < 24; round++) {
        u64 bc[5];
        for (int i = 0; i < 5; i++) {
            bc[i] = st[i] ^ st[i + 5] ^ st[i + 10] ^ st[i + 15] ^ st[i + 20];
        }
        for (int i = 0; i < 5; i++) {
            u64 t = bc[(i + 4) % 5] ^ ab_rol64(bc[(i + 1) % 5], 1);
            for (int j = 0; j < 25; j += 5) {
                st[j + i] ^= t;
            }
        }
        u64 t = st[1];
        for (int i = 0; i < 24; i++) {
            int j = AB_KECCAK_PILN[i];
            bc[0] = st[j];
            st[j] = ab_rol64(t, AB_KECCAK_ROTC[i]);
            t = bc[0];
        }
        for (int j = 0; j < 25; j += 5) {
            for (int i = 0; i < 5; i++) {
                bc[i] = st[j + i];
            }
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
    for (u32 blk = tid; blk < blocks; blk += AB_THREADS) {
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

// ab_digit extracts one radix byte for pass 0..13: passes 0..7 sort S (the
// 8-byte big-endian window at pos+5), passes 8..13 sort P (top 43 bits of the
// 8-byte big-endian window at pos), both from least significant byte up.
__device__ __forceinline__ u32 ab_digit(const u8 *v, u32 pos, int pass) {
    if (pass < 8) {
        u64 s = ab_be64(v + pos + 5);
        return (u32)((s >> (pass * 8)) & 255u);
    }
    u64 p = ab_be64(v + pos) >> 21;
    return (u32)((p >> ((pass - 8) * 8)) & 255u);
}

__device__ void ab_sort(const u8 *v, u32 n, u32 *idx, u32 *tmp,
                        u32 s_cnt[AB_THREADS][256], u32 s_tot[256], u32 tid) {
    for (u32 i = tid; i < n; i += AB_THREADS) {
        idx[i] = i;
    }
    __syncthreads();
    u32 *src = idx;
    u32 *dst = tmp;
    u32 start = (u32)(((u64)n * (u64)tid) / AB_THREADS);
    u32 end = (u32)(((u64)n * (u64)(tid + 1u)) / AB_THREADS);
    for (int pass = 0; pass < 14; pass++) {
        for (int b = 0; b < 256; b++) {
            s_cnt[tid][b] = 0;
        }
        for (u32 i = start; i < end; i++) {
            u32 pos = src[i];
            s_cnt[tid][ab_digit(v, pos, pass)]++;
        }
        __syncthreads();
        for (int b = (int)tid; b < 256; b += AB_THREADS) {
            u32 sum = 0;
            for (int t = 0; t < AB_THREADS; t++) {
                sum += s_cnt[t][b];
            }
            s_tot[b] = sum;
        }
        __syncthreads();
        if (tid == 0) {
            u32 run = 0;
            for (int b = 0; b < 256; b++) {
                u32 c = s_tot[b];
                s_tot[b] = run;
                run += c;
            }
        }
        __syncthreads();
        for (int b = (int)tid; b < 256; b += AB_THREADS) {
            u32 run = s_tot[b];
            for (int t = 0; t < AB_THREADS; t++) {
                u32 c = s_cnt[t][b];
                s_cnt[t][b] = run;
                run += c;
            }
        }
        __syncthreads();
        for (u32 i = start; i < end; i++) {
            u32 pos = src[i];
            u32 d = ab_digit(v, pos, pass);
            dst[s_cnt[tid][d]++] = pos;
        }
        __syncthreads();
        u32 *t = src;
        src = dst;
        dst = t;
    }
    // 14 passes (even) leave the sorted indices in idx.
}

__device__ void ab_collect_hash(const u8 *v, u32 n, const u32 *idx, u8 *buf,
                                u32 tid, u8 *digest) {
    for (u32 i = tid; i < n; i += AB_THREADS) {
        u32 pos = idx[i];
        buf[i] = (pos == 0u) ? 0u : v[pos - 1u];
    }
    __syncthreads();
    if (tid == 0) {
        ab_sha3 sha;
        ab_sha3_init(&sha);
        ab_sha3_absorb(&sha, buf, n);
        ab_sha3_final(&sha, digest);
    }
    __syncthreads();
}

extern "C" __global__ void astrobwt_hash(const u8 *blob, u32 blobLen, int nonceOffset,
                                         u32 nonceBase, u32 count, u64 *scratch, u8 *out) {
    __shared__ u32 s_cnt[AB_THREADS][256];
    __shared__ u32 s_tot[256];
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
    ab_sort(v, AB_STAGE1 + 1u, indices, tmp, s_cnt, s_tot, tid);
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
    ab_sort(v, n2, indices, tmp, s_cnt, s_tot, tid);
    ab_collect_hash(v, n2, indices, (u8 *)tmp, tid, s_key);
    __syncthreads();

    if (tid == 0) {
        for (int i = 0; i < 32; i++) {
            out[(u64)idx * 32ULL + i] = s_key[i];
        }
    }
}
