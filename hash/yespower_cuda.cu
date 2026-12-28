// yespower 1.0 / yescrypt 0.5 CUDA kernel for go-cpuminer's yespower and
// yescrypt algorithms.
//
// Direct port of hash/yespower.go: SHA-256, PBKDF2-HMAC-SHA256 (one iteration),
// the S-box fill smix1(b, 1, len(S)/32, S, x), smix1/smix2 with pwxform and
// Salsa20/8 or Salsa20/2, and the two finalisation paths (yescrypt 0.5 PBKDF2
// plus optional personalization HMAC/SHA-256, yespower 1.0 HMAC over the tail
// key). Each thread hashes one input with a per-hash workspace in global memory
// holding the S-box slices, the b/x blocks and the N*r*128-byte V array.
//
// The kernel is templated on the yespower version so the Salsa/pwxform round
// counts, S-box width and S-box write path are compile-time constants. Small
// state arrays use constant indices only, which keeps them in registers and
// avoids the local-memory traffic of the previous version. PBKDF2 has a fast
// path that builds the SHA-256 blocks in registers and falls back to the
// generic streaming code when the salt tail does not fit in one block.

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

__device__ __constant__ u32 YP_IV[8] = {
    0x6a09e667u, 0xbb67ae85u, 0x3c6ef372u, 0xa54ff53au,
    0x510e527fu, 0x9b05688cu, 0x1f83d9abu, 0x5be0cd19u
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
    u32 w[16];
    #pragma unroll
    for (int i = 0; i < 16; i++) {
        w[i] = ((u32)p[i * 4] << 24) | ((u32)p[i * 4 + 1] << 16) |
               ((u32)p[i * 4 + 2] << 8) | (u32)p[i * 4 + 3];
    }
    u32 a = c->h[0], b = c->h[1], cc = c->h[2], d = c->h[3];
    u32 e = c->h[4], f = c->h[5], g = c->h[6], h = c->h[7];
    #pragma unroll 1
    for (int i = 0; i < 64; i++) {
        u32 wi;
        if (i < 16) {
            wi = w[i];
        } else {
            u32 w15 = w[(i - 15) & 15];
            u32 w2 = w[(i - 2) & 15];
            u32 s0 = yp_rotr(w15, 7) ^ yp_rotr(w15, 18) ^ (w15 >> 3);
            u32 s1 = yp_rotr(w2, 17) ^ yp_rotr(w2, 19) ^ (w2 >> 10);
            wi = w[(i - 16) & 15] + s0 + w[(i - 7) & 15] + s1;
        }
        w[i & 15] = wi;
        u32 S1 = yp_rotr(e, 6) ^ yp_rotr(e, 11) ^ yp_rotr(e, 25);
        u32 ch = (e & f) ^ ((~e) & g);
        u32 t1 = h + S1 + ch + YP_K[i] + wi;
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

// yp_sha256_compress is the register-resident compression used by the fast
// PBKDF2 path. w is modified in place as the rolling message schedule.
__device__ __forceinline__ void yp_sha256_compress(u32 h[8], u32 w[16]) {
    u32 a = h[0], b = h[1], cc = h[2], d = h[3];
    u32 e = h[4], f = h[5], g = h[6], hh = h[7];
    #pragma unroll 1
    for (int i = 0; i < 64; i++) {
        u32 wi;
        if (i < 16) {
            wi = w[i];
        } else {
            u32 w15 = w[(i - 15) & 15];
            u32 w2 = w[(i - 2) & 15];
            u32 s0 = yp_rotr(w15, 7) ^ yp_rotr(w15, 18) ^ (w15 >> 3);
            u32 s1 = yp_rotr(w2, 17) ^ yp_rotr(w2, 19) ^ (w2 >> 10);
            wi = w[(i - 16) & 15] + s0 + w[(i - 7) & 15] + s1;
        }
        w[i & 15] = wi;
        u32 S1 = yp_rotr(e, 6) ^ yp_rotr(e, 11) ^ yp_rotr(e, 25);
        u32 ch = (e & f) ^ ((~e) & g);
        u32 t1 = hh + S1 + ch + YP_K[i] + wi;
        u32 S0 = yp_rotr(a, 2) ^ yp_rotr(a, 13) ^ yp_rotr(a, 22);
        u32 maj = (a & b) ^ (a & cc) ^ (b & cc);
        u32 t2 = S0 + maj;
        hh = g;
        g = f;
        f = e;
        e = d + t1;
        d = cc;
        cc = b;
        b = a;
        a = t1 + t2;
    }
    h[0] += a;
    h[1] += b;
    h[2] += cc;
    h[3] += d;
    h[4] += e;
    h[5] += f;
    h[6] += g;
    h[7] += hh;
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

// yp_hmac_base_states prepares the SHA-256 states after the ipad and opad
// blocks for a 32-byte HMAC key.
__device__ __forceinline__ void yp_hmac_base_states(const u8 *key, u32 hi[8], u32 ho[8]) {
    u32 ip[16], op[16];
    #pragma unroll
    for (int i = 0; i < 8; i++) {
        u32 kw = ((u32)key[i * 4] << 24) | ((u32)key[i * 4 + 1] << 16) |
                 ((u32)key[i * 4 + 2] << 8) | (u32)key[i * 4 + 3];
        ip[i] = kw ^ 0x36363636u;
        op[i] = kw ^ 0x5c5c5c5cu;
    }
    #pragma unroll
    for (int i = 8; i < 16; i++) {
        ip[i] = 0x36363636u;
        op[i] = 0x5c5c5c5cu;
    }
    #pragma unroll
    for (int i = 0; i < 8; i++) {
        hi[i] = YP_IV[i];
        ho[i] = YP_IV[i];
    }
    yp_sha256_compress(hi, ip);
    yp_sha256_compress(ho, op);
}

// yp_pbkdf2_fixed is the fast path for a 32-byte key and a fixed salt buffer.
__device__ __noinline__ void yp_pbkdf2_fixed(const u8 *key, const u8 *salt,
                                u32 saltLen, u8 *dk, u32 dkLen) {
    u32 tailLen = saltLen & 63u;
    if (tailLen > 51u) {
        yp_pbkdf2_1(key, 32, salt, saltLen, 0, (const u8 *)0, 0, -1, 0, 0, dk, dkLen);
        return;
    }
    u32 hi[8], ho[8];
    yp_hmac_base_states(key, hi, ho);
    u32 fullLen = saltLen - tailLen;
    for (u32 off = 0; off < fullLen; off += 64u) {
        u32 w[16];
        #pragma unroll
        for (int wi = 0; wi < 16; wi++) {
            const u8 *p = salt + off + (u32)wi * 4u;
            w[wi] = ((u32)p[0] << 24) | ((u32)p[1] << 16) |
                    ((u32)p[2] << 8) | (u32)p[3];
        }
        yp_sha256_compress(hi, w);
    }
    u32 nblocks = (dkLen + 31u) >> 5;
    u64 totalBits = ((u64)(64u + saltLen + 4u)) * 8ULL;
    for (u32 bi = 1; bi <= nblocks; bi++) {
        u32 h[8];
        #pragma unroll
        for (int i = 0; i < 8; i++) {
            h[i] = hi[i];
        }
        u32 w[16];
        #pragma unroll
        for (int wi = 0; wi < 16; wi++) {
            u32 word = 0;
            #pragma unroll
            for (int k = 0; k < 4; k++) {
                u32 off = (u32)(wi * 4 + k);
                u8 byte = 0;
                if (off < tailLen) {
                    byte = salt[fullLen + off];
                } else if (off < tailLen + 4u) {
                    byte = (u8)(bi >> (24u - 8u * (off - tailLen)));
                } else if (off == tailLen + 4u) {
                    byte = 0x80;
                }
                if (off >= 56u) {
                    byte = (u8)(totalBits >> (8u * (63u - off)));
                }
                word = (word << 8) | byte;
            }
            w[wi] = word;
        }
        yp_sha256_compress(h, w);
        u32 h2[8];
        #pragma unroll
        for (int i = 0; i < 8; i++) {
            h2[i] = ho[i];
        }
        u32 wo[16];
        #pragma unroll
        for (int wi = 0; wi < 16; wi++) {
            if (wi < 8) {
                wo[wi] = h[wi];
            } else if (wi == 8) {
                wo[wi] = 0x80000000u;
            } else if (wi == 15) {
                wo[wi] = 768u;
            } else {
                wo[wi] = 0;
            }
        }
        yp_sha256_compress(h2, wo);
        u32 outOff = (bi - 1u) * 32u;
        u32 take = dkLen - outOff;
        if (take > 32u) {
            take = 32u;
        }
        #pragma unroll
        for (int k = 0; k < 32; k++) {
            if ((u32)k < take) {
                u32 word = h2[k >> 2];
                dk[outOff + (u32)k] = (u8)(word >> (24u - 8u * (k & 3)));
            }
        }
    }
}

// yp_pbkdf2_blob is the fast path for a 32-byte key and the nonce-adjusted
// input blob as salt.
__device__ __noinline__ void yp_pbkdf2_blob(const u8 *key, const u8 *blob, u32 blobLen,
                               int nonceOffset, u32 nonceBase, u32 idx,
                               u8 *dk, u32 dkLen) {
    u32 tailLen = blobLen & 63u;
    if (tailLen > 51u) {
        yp_pbkdf2_1(key, 32, (const u8 *)0, 0, 1, blob, blobLen,
                    nonceOffset, nonceBase, idx, dk, dkLen);
        return;
    }
    u32 hi[8], ho[8];
    yp_hmac_base_states(key, hi, ho);
    u32 fullLen = blobLen - tailLen;
    for (u32 off = 0; off < fullLen; off += 64u) {
        u32 w[16];
        #pragma unroll
        for (int wi = 0; wi < 16; wi++) {
            u32 word = 0;
            #pragma unroll
            for (int k = 0; k < 4; k++) {
                u32 pos = off + (u32)wi * 4u + (u32)k;
                word = (word << 8) | yp_eff_byte(blob, blobLen, pos, nonceOffset, nonceBase, idx);
            }
            w[wi] = word;
        }
        yp_sha256_compress(hi, w);
    }
    u32 nblocks = (dkLen + 31u) >> 5;
    u64 totalBits = ((u64)(64u + blobLen + 4u)) * 8ULL;
    for (u32 bi = 1; bi <= nblocks; bi++) {
        u32 h[8];
        #pragma unroll
        for (int i = 0; i < 8; i++) {
            h[i] = hi[i];
        }
        u32 w[16];
        #pragma unroll
        for (int wi = 0; wi < 16; wi++) {
            u32 word = 0;
            #pragma unroll
            for (int k = 0; k < 4; k++) {
                u32 off = (u32)(wi * 4 + k);
                u8 byte = 0;
                if (off < tailLen) {
                    byte = yp_eff_byte(blob, blobLen, fullLen + off, nonceOffset, nonceBase, idx);
                } else if (off < tailLen + 4u) {
                    byte = (u8)(bi >> (24u - 8u * (off - tailLen)));
                } else if (off == tailLen + 4u) {
                    byte = 0x80;
                }
                if (off >= 56u) {
                    byte = (u8)(totalBits >> (8u * (63u - off)));
                }
                word = (word << 8) | byte;
            }
            w[wi] = word;
        }
        yp_sha256_compress(h, w);
        u32 h2[8];
        #pragma unroll
        for (int i = 0; i < 8; i++) {
            h2[i] = ho[i];
        }
        u32 wo[16];
        #pragma unroll
        for (int wi = 0; wi < 16; wi++) {
            if (wi < 8) {
                wo[wi] = h[wi];
            } else if (wi == 8) {
                wo[wi] = 0x80000000u;
            } else if (wi == 15) {
                wo[wi] = 768u;
            } else {
                wo[wi] = 0;
            }
        }
        yp_sha256_compress(h2, wo);
        u32 outOff = (bi - 1u) * 32u;
        u32 take = dkLen - outOff;
        if (take > 32u) {
            take = 32u;
        }
        #pragma unroll
        for (int k = 0; k < 32; k++) {
            if ((u32)k < take) {
                u32 word = h2[k >> 2];
                dk[outOff + (u32)k] = (u8)(word >> (24u - 8u * (k & 3)));
            }
        }
    }
}

// ---- Salsa20 and pwxform ----

template <int VERSION>
struct yp_traits;
template <>
struct yp_traits<5> {
    enum { PWXROUNDS = 6, SWIDTH = 8, SLICES = 2, SALSA = 8 };
};
template <>
struct yp_traits<10> {
    enum { PWXROUNDS = 3, SWIDTH = 11, SLICES = 3, SALSA = 2 };
};

template <int ROUNDS>
__device__ __forceinline__ void yp_salsa20_core(u32 x[16]) {
    #pragma unroll
    for (int r = 0; r < ROUNDS / 2; r++) {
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
}

template <int VERSION>
__device__ __forceinline__ void yp_salsa20(u32 *b) {
    u32 x[16];
    #pragma unroll
    for (int i = 0; i < 16; i++) {
        x[(i * 5) & 15] = b[i];
    }
    yp_salsa20_core<yp_traits<VERSION>::SALSA>(x);
    #pragma unroll
    for (int i = 0; i < 16; i++) {
        b[i] += x[(i * 5) & 15];
    }
}

template <int VERSION>
__device__ __forceinline__ void yp_blockmix_salsa(u32 *b) {
    u32 x[16];
    #pragma unroll
    for (int k = 0; k < 16; k++) {
        x[k] = b[16 + k];
    }
    #pragma unroll
    for (int i = 0; i < 2; i++) {
        #pragma unroll
        for (int k = 0; k < 16; k++) {
            x[k] ^= b[i * 16 + k];
        }
        yp_salsa20<VERSION>(x);
        #pragma unroll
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
};

#define YP_PWX_GROUP(J, A, B, C, D) do { \
    const u32 *q0 = s0 + ((A & smask) >> 2); \
    const u32 *q1 = s1 + ((B & smask) >> 2); \
    uint4 qa = *(const uint4 *)q0; \
    uint4 qb = *(const uint4 *)q1; \
    u64 v = (u64)(B) * (u64)(A) + ((((u64)qa.y) << 32) | (u64)qa.x); \
    v ^= ((((u64)qb.y) << 32) | (u64)qb.x); \
    A = (u32)v; \
    B = (u32)(v >> 32); \
    v = (u64)(D) * (u64)(C) + ((((u64)qa.w) << 32) | (u64)qa.z); \
    v ^= ((((u64)qb.w) << 32) | (u64)qb.z); \
    C = (u32)v; \
    D = (u32)(v >> 32); \
    if (VERSION != 5 && (i == 0 || (J) < 2)) { \
        uint4 sv; \
        sv.x = A; \
        sv.y = B; \
        sv.z = C; \
        sv.w = D; \
        if ((J) & 1) { \
            *(uint4 *)(s1 + w * 2) = sv; \
            w += 2; \
        } else { \
            *(uint4 *)(s0 + w * 2) = sv; \
        } \
    } \
} while (0)

template <int VERSION>
__device__ __forceinline__ void yp_pwxform_scalars(yp_state *st,
    u32 &x0, u32 &x1, u32 &x2, u32 &x3, u32 &x4, u32 &x5, u32 &x6, u32 &x7,
    u32 &x8, u32 &x9, u32 &x10, u32 &x11, u32 &x12, u32 &x13, u32 &x14, u32 &x15) {
    const u32 smask = ((1u << yp_traits<VERSION>::SWIDTH) - 1u) * 16u;
    u32 w = st->w;
    u32 *s0 = st->s0;
    u32 *s1 = st->s1;
    if (VERSION == 10) {
        #pragma unroll
        for (int i = 0; i < yp_traits<VERSION>::PWXROUNDS; i++) {
            YP_PWX_GROUP(0, x0, x1, x2, x3);
            YP_PWX_GROUP(1, x4, x5, x6, x7);
            YP_PWX_GROUP(2, x8, x9, x10, x11);
            YP_PWX_GROUP(3, x12, x13, x14, x15);
        }
    } else {
        #pragma unroll 1
        for (int i = 0; i < yp_traits<VERSION>::PWXROUNDS; i++) {
            YP_PWX_GROUP(0, x0, x1, x2, x3);
            YP_PWX_GROUP(1, x4, x5, x6, x7);
            YP_PWX_GROUP(2, x8, x9, x10, x11);
            YP_PWX_GROUP(3, x12, x13, x14, x15);
        }
    }
    if (VERSION != 5) {
        u32 *t = st->s2;
        st->s2 = st->s1;
        st->s1 = st->s0;
        st->s0 = t;
        w &= ((1u << yp_traits<VERSION>::SWIDTH) * 2u) - 1u;
    }
    st->w = w;
}

template <int VERSION>
__device__ __noinline__ void yp_blockmix_pwx(yp_state *st, u32 *b, u32 r) {
    u32 r1 = 2u * r;
    const uint4 *last = (const uint4 *)(b + (r1 - 1u) * 16u);
    uint4 l0 = last[0], l1 = last[1], l2 = last[2], l3 = last[3];
    u32 x0 = l0.x, x1 = l0.y, x2 = l0.z, x3 = l0.w;
    u32 x4 = l1.x, x5 = l1.y, x6 = l1.z, x7 = l1.w;
    u32 x8 = l2.x, x9 = l2.y, x10 = l2.z, x11 = l2.w;
    u32 x12 = l3.x, x13 = l3.y, x14 = l3.z, x15 = l3.w;
    #pragma unroll 1
    for (u32 i = 0; i < r1; i++) {
        const uint4 *bi = (const uint4 *)(b + i * 16u);
        if (r1 > 1u) {
            uint4 v0 = bi[0], v1 = bi[1], v2 = bi[2], v3 = bi[3];
            x0 ^= v0.x; x1 ^= v0.y; x2 ^= v0.z; x3 ^= v0.w;
            x4 ^= v1.x; x5 ^= v1.y; x6 ^= v1.z; x7 ^= v1.w;
            x8 ^= v2.x; x9 ^= v2.y; x10 ^= v2.z; x11 ^= v2.w;
            x12 ^= v3.x; x13 ^= v3.y; x14 ^= v3.z; x15 ^= v3.w;
        }
        yp_pwxform_scalars<VERSION>(st, x0, x1, x2, x3, x4, x5, x6, x7,
                                    x8, x9, x10, x11, x12, x13, x14, x15);
        uint4 *bo = (uint4 *)(b + i * 16u);
        uint4 o0, o1, o2, o3;
        o0.x = x0; o0.y = x1; o0.z = x2; o0.w = x3;
        o1.x = x4; o1.y = x5; o1.z = x6; o1.w = x7;
        o2.x = x8; o2.y = x9; o2.z = x10; o2.w = x11;
        o3.x = x12; o3.y = x13; o3.z = x14; o3.w = x15;
        bo[0] = o0;
        bo[1] = o1;
        bo[2] = o2;
        bo[3] = o3;
    }
    yp_salsa20<VERSION>(b + (r1 - 1u) * 16u);
}

__device__ __forceinline__ u32 yp_p2floor(u32 x) {
    for (u32 y = x & (x - 1u); y != 0; y = x & (x - 1u)) {
        x = y;
    }
    return x;
}

__device__ __forceinline__ u32 yp_wrap(u32 x, u32 i) {
    u32 n = yp_p2floor(i);
    return (x & (n - 1u)) + (i - n);
}

template <int VERSION>
__device__ __noinline__ void yp_smix1(yp_state *st, u32 *b, u32 r, u32 n,
                         u32 *v, u32 *x, bool isS) {
    u32 s = 32u * r;
    for (u32 k = 0; k < 2u * r; k++) {
        #pragma unroll
        for (int i = 0; i < 16; i++) {
            x[k * 16u + (u32)i] = b[k * 16u + (u32)((i * 5) & 15)];
        }
    }
    if (VERSION != 5) {
        #pragma unroll 1
        for (u32 k = 1; k < r; k++) {
            const uint4 *src = (const uint4 *)(x + (k - 1u) * 32u);
            uint4 *dst = (uint4 *)(x + k * 32u);
            #pragma unroll
            for (int q = 0; q < 8; q++) {
                dst[q] = src[q];
            }
            yp_blockmix_pwx<VERSION>(st, x + k * 32u, 1u);
        }
    }
    u32 nv = s >> 2;
    #pragma unroll 1
    for (u32 i = 0; i < n; i++) {
        u64 voff = (u64)i * (u64)s;
        const uint4 *src = (const uint4 *)x;
        uint4 *dst = (uint4 *)(v + voff);
        #pragma unroll 4
        for (u32 k = 0; k < nv; k++) {
            dst[k] = src[k];
        }
        if (i > 1u) {
            u32 j = yp_wrap(x[(2u * r - 1u) * 16u], i);
            u64 joff = (u64)j * (u64)s;
            uint4 *xq = (uint4 *)x;
            const uint4 *vq = (const uint4 *)(v + joff);
            #pragma unroll 4
            for (u32 k = 0; k < nv; k++) {
                uint4 a = xq[k];
                uint4 bq = vq[k];
                a.x ^= bq.x;
                a.y ^= bq.y;
                a.z ^= bq.z;
                a.w ^= bq.w;
                xq[k] = a;
            }
        }
        if (isS) {
            yp_blockmix_salsa<VERSION>(x);
        } else {
            yp_blockmix_pwx<VERSION>(st, x, r);
        }
    }
    for (u32 k = 0; k < 2u * r; k++) {
        #pragma unroll
        for (int i = 0; i < 16; i++) {
            b[k * 16u + (u32)((i * 5) & 15)] = x[k * 16u + (u32)i];
        }
    }
}

template <int VERSION>
__device__ __noinline__ void yp_smix2(yp_state *st, u32 *b, u32 r, u32 n,
                         u32 nloop, u32 *v, u32 *x) {
    u32 s = 32u * r;
    for (u32 k = 0; k < 2u * r; k++) {
        #pragma unroll
        for (int i = 0; i < 16; i++) {
            x[k * 16u + (u32)i] = b[k * 16u + (u32)((i * 5) & 15)];
        }
    }
    u32 nv = s >> 2;
    #pragma unroll 1
    for (u32 i = 0; i < nloop; i++) {
        u32 j = x[(2u * r - 1u) * 16u] & (n - 1u);
        u64 joff = (u64)j * (u64)s;
        uint4 *xq = (uint4 *)x;
        const uint4 *vq = (const uint4 *)(v + joff);
        #pragma unroll 4
        for (u32 k = 0; k < nv; k++) {
            uint4 a = xq[k];
            uint4 bq = vq[k];
            a.x ^= bq.x;
            a.y ^= bq.y;
            a.z ^= bq.z;
            a.w ^= bq.w;
            xq[k] = a;
        }
        if (nloop != 2u) {
            uint4 *dst = (uint4 *)(v + joff);
            #pragma unroll 4
            for (u32 k = 0; k < nv; k++) {
                dst[k] = xq[k];
            }
        }
        yp_blockmix_pwx<VERSION>(st, x, r);
    }
    for (u32 k = 0; k < 2u * r; k++) {
        #pragma unroll
        for (int i = 0; i < 16; i++) {
            b[k * 16u + (u32)((i * 5) & 15)] = x[k * 16u + (u32)i];
        }
    }
}

template <int VERSION>
__device__ __forceinline__ void yp_hash_body(const u8 *blob, u32 blobLen,
                                             int nonceOffset, u32 nonceBase,
                                             u32 idx, const u8 *pers, u32 persLen,
                                             int persFromInput, u32 n, u32 r,
                                             u64 *scratch, u8 *out) {
    const u32 slices = yp_traits<VERSION>::SLICES;
    const u32 swidth = yp_traits<VERSION>::SWIDTH;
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
    if (VERSION == 5) {
        yp_pbkdf2_blob(digest, blob, blobLen, nonceOffset, nonceBase, idx, dk, bBytes);
    } else {
        yp_pbkdf2_fixed(digest, pers, persLen, dk, bBytes);
    }
    u8 pwd[32];
    #pragma unroll
    for (int i = 0; i < 32; i++) {
        pwd[i] = dk[i];
    }

    yp_state st;
    st.s0 = sBase;
    st.s1 = sBase + sliceWords;
    st.s2 = (slices == 3u) ? (sBase + 2u * sliceWords) : sBase;
    st.w = 0;

    yp_smix1<VERSION>(&st, b, 1u, sTotalWords / 32u, sBase, x, true);
    yp_smix1<VERSION>(&st, b, r, n, v, x, false);

    u32 nloopAll = (n + 2u) / 3u;
    u32 nloopRw = nloopAll;
    nloopAll++;
    nloopAll &= ~1u;
    if (VERSION == 5) {
        nloopRw &= ~1u;
    } else {
        nloopRw++;
        nloopRw &= ~1u;
    }
    yp_smix2<VERSION>(&st, b, r, n, nloopRw, v, x);
    yp_smix2<VERSION>(&st, b, r, n, nloopAll - nloopRw, v, x);

    u8 res[32];
    if (VERSION == 5) {
        yp_pbkdf2_fixed(pwd, (const u8 *)b, bBytes, res, 32);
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
    #pragma unroll
    for (int i = 0; i < 32; i++) {
        o[i] = res[i];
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
    if (version == 5) {
        yp_hash_body<5>(blob, blobLen, nonceOffset, nonceBase, idx, pers, persLen,
                        persFromInput, n, r, scratch, out);
    } else {
        yp_hash_body<10>(blob, blobLen, nonceOffset, nonceBase, idx, pers, persLen,
                         persFromInput, n, r, scratch, out);
    }
}
