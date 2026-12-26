// yespower 1.0 / yescrypt 0.5 CUDA kernel for go-cpuminer's yespower and
// yescrypt algorithms.
//
// Direct port of hash/yespower.go: SHA-256, PBKDF2-HMAC-SHA256 (one iteration),
// the S-box fill smix1(b, 1, len(S)/32, S, x), smix1/smix2 with pwxform and
// Salsa20/8 or Salsa20/2, and the two finalisation paths (yescrypt 0.5 PBKDF2
// plus optional personalization HMAC/SHA-256, yespower 1.0 HMAC over the tail
// key). Each thread hashes one input with a per-hash workspace in global memory
// holding the S-box slices, the b/x blocks and the N*r*128-byte V array.

typedef unsigned int u32;
typedef unsigned long long u64;
typedef unsigned char u8;

__device__ __constant__ u32 YP_K[64] = {
    0x428a2f98u, 0x71374491u, 0xb5c0fbcfu, 0xe9b5dba5u,
    0x3956c25bu, 0x59f111f1u, 0x923f82a4u, 0xab1c5ed5u,
    0xd807aa98u, 0x12835b01u, 0x243185beu, 0x550c7dc3u,
    0x72be5d74u, 0x80deb1feu, 0x9bdc06a7u, 0xc19bf174u,
    0xe49b69c1u, 0xefbe4786u, 0x0fc19dc6u, 0x240ca1ccu,
    0x2de92c6fu, 0x4a7484aau, 0x5cb0a9dcu, 0x76f988dau,
    0x983e5152u, 0xa831c66du, 0xb00327c8u, 0xbf597fc7u,
    0xc6e00bf3u, 0xd5a79147u, 0x06ca6351u, 0x14292967u,
    0x27b70a85u, 0x2e1b2138u, 0x4d2c6dfcu, 0x53380d13u,
    0x650a7354u, 0x766a0abbu, 0x81c2c92eu, 0x92722c85u,
    0xa2bfe8a1u, 0xa81a664bu, 0xc24b8b70u, 0xc76c51a3u,
    0xd192e819u, 0xd6990624u, 0xf40e3585u, 0x106aa070u,
    0x19a4c116u, 0x1e376c08u, 0x2748774cu, 0x34b0bcb5u,
    0x391c0cb3u, 0x4ed8aa4au, 0x5b9cca4fu, 0x682e6ff3u,
    0x748f82eeu, 0x78a5636fu, 0x84c87814u, 0x8cc70208u,
    0x90befffau, 0xa4506cebu, 0xbef9a3f7u, 0xc67178f2u
};

__device__ __forceinline__ u32 yp_rotr(u32 x, int n) {
    return (x >> n) | (x << (32 - n));
}

__device__ __forceinline__ u32 yp_rotl(u32 x, int n) {
    return (x << n) | (x >> (32 - n));
}

struct yp_sha256 {
    u32 h[8];
    u8 buf[64];
    u32 len;
    u64 total;
};

__device__ void yp_sha256_init(yp_sha256 *c) {
    c->h[0] = 0x6a09e667u;
    c->h[1] = 0xbb67ae85u;
    c->h[2] = 0x3c6ef372u;
    c->h[3] = 0xa54ff53au;
    c->h[4] = 0x510e527fu;
    c->h[5] = 0x9b05688cu;
    c->h[6] = 0x1f83d9abu;
    c->h[7] = 0x5be0cd19u;
    c->len = 0;
    c->total = 0;
}

__device__ void yp_sha256_transform(yp_sha256 *c, const u8 *p) {
    u32 w[64];
    for (int i = 0; i < 16; i++) {
        w[i] = ((u32)p[i * 4] << 24) | ((u32)p[i * 4 + 1] << 16) |
               ((u32)p[i * 4 + 2] << 8) | (u32)p[i * 4 + 3];
    }
    #pragma unroll 1
    for (int i = 16; i < 64; i++) {
        u32 s0 = yp_rotr(w[i - 15], 7) ^ yp_rotr(w[i - 15], 18) ^ (w[i - 15] >> 3);
        u32 s1 = yp_rotr(w[i - 2], 17) ^ yp_rotr(w[i - 2], 19) ^ (w[i - 2] >> 10);
        w[i] = w[i - 16] + s0 + w[i - 7] + s1;
    }
    u32 a = c->h[0], b = c->h[1], cc = c->h[2], d = c->h[3];
    u32 e = c->h[4], f = c->h[5], g = c->h[6], h = c->h[7];
    #pragma unroll 1
    for (int i = 0; i < 64; i++) {
        u32 S1 = yp_rotr(e, 6) ^ yp_rotr(e, 11) ^ yp_rotr(e, 25);
        u32 ch = (e & f) ^ ((~e) & g);
        u32 t1 = h + S1 + ch + YP_K[i] + w[i];
        u32 S0 = yp_rotr(a, 2) ^ yp_rotr(a, 13) ^ yp_rotr(a, 22);
        u32 maj = (a & b) ^ (a & cc) ^ (b & cc);
        u32 t2 = S0 + maj;
        h = g;
        g = f;
        f = e;
        e = d + t1;
        d = cc;
        cc = b;
        b = a;
        a = t1 + t2;
    }
    c->h[0] += a;
    c->h[1] += b;
    c->h[2] += cc;
    c->h[3] += d;
    c->h[4] += e;
    c->h[5] += f;
    c->h[6] += g;
    c->h[7] += h;
}

__device__ void yp_sha256_update(yp_sha256 *c, const u8 *data, u32 len) {
    c->total += len;
    while (len > 0) {
        u32 take = 64u - c->len;
        if (take > len) {
            take = len;
        }
        for (u32 i = 0; i < take; i++) {
            c->buf[c->len + i] = data[i];
        }
        c->len += take;
        data += take;
        len -= take;
        if (c->len == 64u) {
            yp_sha256_transform(c, c->buf);
            c->len = 0;
        }
    }
}

__device__ void yp_sha256_final(yp_sha256 *c, u8 out[32]) {
    u64 bits = c->total * 8ULL;
    u32 n = c->len;
    c->buf[n++] = 0x80;
    if (n > 56u) {
        while (n < 64u) {
            c->buf[n++] = 0;
        }
        yp_sha256_transform(c, c->buf);
        n = 0;
    }
    while (n < 56u) {
        c->buf[n++] = 0;
    }
    for (int i = 0; i < 8; i++) {
        c->buf[56 + i] = (u8)(bits >> (56 - 8 * i));
    }
    yp_sha256_transform(c, c->buf);
    for (int i = 0; i < 8; i++) {
        out[i * 4] = (u8)(c->h[i] >> 24);
        out[i * 4 + 1] = (u8)(c->h[i] >> 16);
        out[i * 4 + 2] = (u8)(c->h[i] >> 8);
        out[i * 4 + 3] = (u8)c->h[i];
    }
}

__device__ __forceinline__ u8 yp_eff_byte(const u8 *blob, u32 blobLen, u32 pos,
                                          int nonceOffset, u32 nonceBase, u32 idx) {
    if (pos >= blobLen) {
        return 0;
    }
    if (nonceOffset >= 0 && pos >= (u32)nonceOffset && pos < (u32)nonceOffset + 4u) {
        return (u8)((nonceBase + idx) >> (8u * (pos - (u32)nonceOffset)));
    }
    return blob[pos];
}

__device__ void yp_sha256_update_blob(yp_sha256 *c, const u8 *blob, u32 blobLen,
                                      int nonceOffset, u32 nonceBase, u32 idx) {
    u8 tmp[64];
    u32 pos = 0;
    while (pos < blobLen) {
        u32 n = blobLen - pos;
        if (n > 64u) {
            n = 64u;
        }
        for (u32 i = 0; i < n; i++) {
            tmp[i] = yp_eff_byte(blob, blobLen, pos + i, nonceOffset, nonceBase, idx);
        }
        yp_sha256_update(c, tmp, n);
        pos += n;
    }
}

__device__ void yp_hmac_pads(const u8 *key, u32 keyLen, u8 ipad[64], u8 opad[64]) {
    u8 k0[64];
    for (int i = 0; i < 64; i++) {
        k0[i] = 0;
    }
    if (keyLen > 64u) {
        yp_sha256 c;
        yp_sha256_init(&c);
        yp_sha256_update(&c, key, keyLen);
        u8 kh[32];
        yp_sha256_final(&c, kh);
        for (int i = 0; i < 32; i++) {
            k0[i] = kh[i];
        }
    } else {
        for (u32 i = 0; i < keyLen; i++) {
            k0[i] = key[i];
        }
    }
    for (int i = 0; i < 64; i++) {
        ipad[i] = k0[i] ^ 0x36;
        opad[i] = k0[i] ^ 0x5c;
    }
}

__device__ void yp_hmac_sha256(const u8 *key, u32 keyLen, const u8 *msg, u32 msgLen, u8 out[32]) {
    u8 ipad[64], opad[64];
    yp_hmac_pads(key, keyLen, ipad, opad);
    yp_sha256 c;
    yp_sha256_init(&c);
    yp_sha256_update(&c, ipad, 64);
    yp_sha256_update(&c, msg, msgLen);
    u8 inner[32];
    yp_sha256_final(&c, inner);
    yp_sha256_init(&c);
    yp_sha256_update(&c, opad, 64);
    yp_sha256_update(&c, inner, 32);
    yp_sha256_final(&c, out);
}

// yp_pbkdf2_1 computes one PBKDF2-HMAC-SHA256 block chain (c = 1) for dkLen
// bytes. When saltIsBlob is set the salt is the nonce-adjusted input blob,
// matching yespower 0.5; otherwise salt is the fixed personalization buffer.
__device__ void yp_pbkdf2_1(const u8 *key, u32 keyLen, const u8 *salt, u32 saltLen,
                            int saltIsBlob, const u8 *blob, u32 blobLen,
                            int nonceOffset, u32 nonceBase, u32 idx,
                            u8 *dk, u32 dkLen) {
    u8 ipad[64], opad[64];
    yp_hmac_pads(key, keyLen, ipad, opad);
    yp_sha256 base;
    yp_sha256_init(&base);
    yp_sha256_update(&base, ipad, 64);
    if (saltIsBlob) {
        yp_sha256_update_blob(&base, blob, blobLen, nonceOffset, nonceBase, idx);
    } else if (saltLen > 0) {
        yp_sha256_update(&base, salt, saltLen);
    }
    u32 nblocks = (dkLen + 31u) / 32u;
    #pragma unroll 1
    for (u32 i = 1; i <= nblocks; i++) {
        u8 ctr[4] = {(u8)(i >> 24), (u8)(i >> 16), (u8)(i >> 8), (u8)i};
        yp_sha256 ic = base;
        yp_sha256_update(&ic, ctr, 4);
        u8 inner[32];
        yp_sha256_final(&ic, inner);
        yp_sha256 oc;
        yp_sha256_init(&oc);
        yp_sha256_update(&oc, opad, 64);
        yp_sha256_update(&oc, inner, 32);
        u8 blk[32];
        yp_sha256_final(&oc, blk);
        u32 off = (i - 1) * 32u;
        u32 take = dkLen - off;
        if (take > 32u) {
            take = 32u;
        }
        for (u32 k = 0; k < take; k++) {
            dk[off + k] = blk[k];
        }
    }
}

// ---- Salsa20 and pwxform ----

__device__ void yp_salsa20(u32 *b, int rounds) {
    u32 x[16];
    for (int i = 0; i < 16; i++) {
        x[(i * 5) & 15] = b[i];
    }
    #pragma unroll 1
    for (int r = 0; r < rounds; r += 2) {
        x[4] ^= yp_rotl(x[0] + x[12], 7);
        x[8] ^= yp_rotl(x[4] + x[0], 9);
        x[12] ^= yp_rotl(x[8] + x[4], 13);
        x[0] ^= yp_rotl(x[12] + x[8], 18);

        x[9] ^= yp_rotl(x[5] + x[1], 7);
        x[13] ^= yp_rotl(x[9] + x[5], 9);
        x[1] ^= yp_rotl(x[13] + x[9], 13);
        x[5] ^= yp_rotl(x[1] + x[13], 18);

        x[14] ^= yp_rotl(x[10] + x[6], 7);
        x[2] ^= yp_rotl(x[14] + x[10], 9);
        x[6] ^= yp_rotl(x[2] + x[14], 13);
        x[10] ^= yp_rotl(x[6] + x[2], 18);

        x[3] ^= yp_rotl(x[15] + x[11], 7);
        x[7] ^= yp_rotl(x[3] + x[15], 9);
        x[11] ^= yp_rotl(x[7] + x[3], 13);
        x[15] ^= yp_rotl(x[11] + x[7], 18);

        x[1] ^= yp_rotl(x[0] + x[3], 7);
        x[2] ^= yp_rotl(x[1] + x[0], 9);
        x[3] ^= yp_rotl(x[2] + x[1], 13);
        x[0] ^= yp_rotl(x[3] + x[2], 18);

        x[6] ^= yp_rotl(x[5] + x[4], 7);
        x[7] ^= yp_rotl(x[6] + x[5], 9);
        x[4] ^= yp_rotl(x[7] + x[6], 13);
        x[5] ^= yp_rotl(x[4] + x[7], 18);

        x[11] ^= yp_rotl(x[10] + x[9], 7);
        x[8] ^= yp_rotl(x[11] + x[10], 9);
        x[9] ^= yp_rotl(x[8] + x[11], 13);
        x[10] ^= yp_rotl(x[9] + x[8], 18);

        x[12] ^= yp_rotl(x[15] + x[14], 7);
        x[13] ^= yp_rotl(x[12] + x[15], 9);
        x[14] ^= yp_rotl(x[13] + x[12], 13);
        x[15] ^= yp_rotl(x[14] + x[13], 18);
    }
    for (int i = 0; i < 16; i++) {
        b[i] += x[(i * 5) & 15];
    }
}

__device__ void yp_blockmix_salsa(u32 *b, int rounds) {
    u32 x[16];
    for (int i = 0; i < 16; i++) {
        x[i] = b[16 + i];
    }
    for (int i = 0; i < 2; i++) {
        for (int k = 0; k < 16; k++) {
            x[k] ^= b[i * 16 + k];
        }
        yp_salsa20(x, rounds);
        for (int k = 0; k < 16; k++) {
            b[i * 16 + k] = x[k];
        }
    }
}

struct yp_state {
    u32 *s0;
    u32 *s1;
    u32 *s2;
    u32 w;
    u32 smask;
    int version;
    int salsaRounds;
    int pwxRounds;
    u32 swidth;
};

__device__ void yp_pwxform(yp_state *st, u32 *x) {
    u32 w = st->w;
    u32 *s0 = st->s0;
    u32 *s1 = st->s1;
    u32 smask = st->smask;
    int version = st->version;
    #pragma unroll 1
    for (int i = 0; i < st->pwxRounds; i++) {
        #pragma unroll 1
        for (int j = 0; j < 4; j++) {
            u32 *xj = x + j * 4;
            u32 *q0 = s0 + ((xj[0] & smask) >> 2);
            u32 *q1 = s1 + ((xj[1] & smask) >> 2);

            u64 v = (u64)xj[1] * (u64)xj[0] + (((u64)q0[1] << 32) | (u64)q0[0]);
            v ^= (((u64)q1[1] << 32) | (u64)q1[0]);
            xj[0] = (u32)v;
            xj[1] = (u32)(v >> 32);

            v = (u64)xj[3] * (u64)xj[2] + (((u64)q0[3] << 32) | (u64)q0[2]);
            v ^= (((u64)q1[3] << 32) | (u64)q1[2]);
            xj[2] = (u32)v;
            xj[3] = (u32)(v >> 32);

            if (version != 5 && (i == 0 || j < 2)) {
                if (j & 1) {
                    for (int k = 0; k < 2; k++) {
                        s1[w * 2] = xj[2 * k];
                        s1[w * 2 + 1] = xj[2 * k + 1];
                        w++;
                    }
                } else {
                    for (int k = 0; k < 2; k++) {
                        s0[(w + k) * 2] = xj[2 * k];
                        s0[(w + k) * 2 + 1] = xj[2 * k + 1];
                    }
                }
            }
        }
    }
    if (version != 5) {
        u32 *t = st->s2;
        st->s2 = st->s1;
        st->s1 = st->s0;
        st->s0 = t;
        w &= ((1u << st->swidth) * 2u) - 1u;
    }
    st->w = w;
}

__device__ void yp_blockmix_pwx(yp_state *st, u32 *b, int r) {
    int r1 = 2 * r;
    u32 x[16];
    for (int k = 0; k < 16; k++) {
        x[k] = b[(r1 - 1) * 16 + k];
    }
    #pragma unroll 1
    for (int i = 0; i < r1; i++) {
        if (r1 > 1) {
            for (int k = 0; k < 16; k++) {
                x[k] ^= b[i * 16 + k];
            }
        }
        yp_pwxform(st, x);
        for (int k = 0; k < 16; k++) {
            b[i * 16 + k] = x[k];
        }
    }
    yp_salsa20(b + (r1 - 1) * 16, st->salsaRounds);
}

__device__ u32 yp_p2floor(u32 x) {
    for (u32 y = x & (x - 1u); y != 0; y = x & (x - 1u)) {
        x = y;
    }
    return x;
}

__device__ u32 yp_wrap(u32 x, u32 i) {
    u32 n = yp_p2floor(i);
    return (x & (n - 1u)) + (i - n);
}

__device__ void yp_smix1(yp_state *st, u32 *b, u32 r, u32 n, u32 *v, u32 *x, int isS) {
    u32 s = 32u * r;
    for (u32 k = 0; k < 2u * r; k++) {
        for (int i = 0; i < 16; i++) {
            x[k * 16 + i] = b[k * 16 + ((i * 5) & 15)];
        }
    }
    if (st->version != 5) {
        #pragma unroll 1
        for (u32 k = 1; k < r; k++) {
            for (int i = 0; i < 32; i++) {
                x[k * 32 + i] = x[(k - 1) * 32 + i];
            }
            yp_blockmix_pwx(st, x + k * 32, 1);
        }
    }
    #pragma unroll 1
    for (u32 i = 0; i < n; i++) {
        u64 voff = (u64)i * (u64)s;
        for (u32 k = 0; k < s; k++) {
            v[voff + k] = x[k];
        }
        if (i > 1u) {
            u32 j = yp_wrap(x[(2u * r - 1u) * 16u], i);
            u64 joff = (u64)j * (u64)s;
            for (u32 k = 0; k < s; k++) {
                x[k] ^= v[joff + k];
            }
        }
        if (isS) {
            yp_blockmix_salsa(x, st->salsaRounds);
        } else {
            yp_blockmix_pwx(st, x, (int)r);
        }
    }
    for (u32 k = 0; k < 2u * r; k++) {
        for (int i = 0; i < 16; i++) {
            b[k * 16 + ((i * 5) & 15)] = x[k * 16 + i];
        }
    }
}

__device__ void yp_smix2(yp_state *st, u32 *b, u32 r, u32 n, u32 nloop, u32 *v, u32 *x) {
    u32 s = 32u * r;
    for (u32 k = 0; k < 2u * r; k++) {
        for (int i = 0; i < 16; i++) {
            x[k * 16 + i] = b[k * 16 + ((i * 5) & 15)];
        }
    }
    #pragma unroll 1
    for (u32 i = 0; i < nloop; i++) {
        u32 j = x[(2u * r - 1u) * 16u] & (n - 1u);
        u64 joff = (u64)j * (u64)s;
        for (u32 k = 0; k < s; k++) {
            x[k] ^= v[joff + k];
        }
        if (nloop != 2u) {
            for (u32 k = 0; k < s; k++) {
                v[joff + k] = x[k];
            }
        }
        yp_blockmix_pwx(st, x, (int)r);
    }
    for (u32 k = 0; k < 2u * r; k++) {
        for (int i = 0; i < 16; i++) {
            b[k * 16 + ((i * 5) & 15)] = x[k * 16 + i];
        }
    }
}

extern "C" __global__ void yespower_hash(const u8 *blob, u32 blobLen, int nonceOffset,
                                         u32 nonceBase, u32 count, const u8 *pers,
                                         u32 persLen, int persFromInput, int version,
                                         u32 n, u32 r, u64 *scratch, u8 *out) {
    u32 idx = blockIdx.x * blockDim.x + threadIdx.x;
    if (idx >= count) {
        return;
    }
    u32 salsaRounds, pwxRounds, swidth, slices;
    if (version == 5) {
        salsaRounds = 8;
        pwxRounds = 6;
        swidth = 8;
        slices = 2;
    } else {
        salsaRounds = 2;
        pwxRounds = 3;
        swidth = 11;
        slices = 3;
    }
    u32 sliceWords = (1u << swidth) * 4u;
    u32 sTotalWords = slices * sliceWords;
    u32 sBytes = sTotalWords * 4u;
    u32 bBytes = 128u * r;
    u64 vBytes = (u64)n * (u64)bBytes;
    u64 stride = (u64)sBytes + 2ULL * (u64)bBytes + vBytes;
    u8 *base = (u8 *)scratch + (u64)idx * stride;
    u32 *sBase = (u32 *)base;
    u32 *b = (u32 *)(base + sBytes);
    u32 *x = (u32 *)(base + sBytes + bBytes);
    u32 *v = (u32 *)(base + sBytes + 2u * bBytes);

    u8 digest[32];
    yp_sha256 sc;
    yp_sha256_init(&sc);
    yp_sha256_update_blob(&sc, blob, blobLen, nonceOffset, nonceBase, idx);
    yp_sha256_final(&sc, digest);

    u8 *dk = (u8 *)b;
    if (version == 5) {
        yp_pbkdf2_1(digest, 32, (const u8 *)0, 0, 1, blob, blobLen,
                    nonceOffset, nonceBase, idx, dk, bBytes);
    } else {
        yp_pbkdf2_1(digest, 32, pers, persLen, 0, (const u8 *)0, 0,
                    -1, 0, idx, dk, bBytes);
    }
    u8 pwd[32];
    for (int i = 0; i < 32; i++) {
        pwd[i] = dk[i];
    }

    yp_state st;
    st.version = version;
    st.salsaRounds = (int)salsaRounds;
    st.pwxRounds = (int)pwxRounds;
    st.swidth = swidth;
    st.s0 = sBase;
    st.s1 = sBase + sliceWords;
    st.s2 = (slices == 3) ? sBase + 2u * sliceWords : sBase;
    st.w = 0;
    st.smask = ((1u << swidth) - 1u) * 16u;

    yp_smix1(&st, b, 1u, sTotalWords / 32u, sBase, x, 1);
    yp_smix1(&st, b, r, n, v, x, 0);

    u32 nloopAll = (n + 2u) / 3u;
    u32 nloopRw = nloopAll;
    nloopAll++;
    nloopAll &= ~1u;
    if (version == 5) {
        nloopRw &= ~1u;
    } else {
        nloopRw++;
        nloopRw &= ~1u;
    }
    yp_smix2(&st, b, r, n, nloopRw, v, x);
    yp_smix2(&st, b, r, n, nloopAll - nloopRw, v, x);

    u8 res[32];
    if (version == 5) {
        yp_pbkdf2_1(pwd, 32, (const u8 *)b, bBytes, 0, (const u8 *)0, 0,
                    -1, 0, 0, res, 32);
        if (persFromInput) {
            u8 ipad[64], opad[64];
            yp_hmac_pads(res, 32, ipad, opad);
            yp_sha256 hc;
            yp_sha256_init(&hc);
            yp_sha256_update(&hc, ipad, 64);
            yp_sha256_update_blob(&hc, blob, blobLen, nonceOffset, nonceBase, idx);
            u8 inner[32];
            yp_sha256_final(&hc, inner);
            yp_sha256 oc;
            yp_sha256_init(&oc);
            yp_sha256_update(&oc, opad, 64);
            yp_sha256_update(&oc, inner, 32);
            u8 mac[32];
            yp_sha256_final(&oc, mac);
            yp_sha256 fc;
            yp_sha256_init(&fc);
            yp_sha256_update(&fc, mac, 32);
            yp_sha256_final(&fc, res);
        } else if (persLen > 0) {
            u8 mac[32];
            yp_hmac_sha256(res, 32, pers, persLen, mac);
            yp_sha256 fc;
            yp_sha256_init(&fc);
            yp_sha256_update(&fc, mac, 32);
            yp_sha256_final(&fc, res);
        }
    } else {
        yp_hmac_sha256(((const u8 *)b) + bBytes - 64u, 64, pwd, 32, res);
    }
    u8 *o = out + (u64)idx * 32ULL;
    for (int i = 0; i < 32; i++) {
        o[i] = res[i];
    }
}
