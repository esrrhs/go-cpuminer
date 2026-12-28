// VerusHash 2.2 CUDA kernel for go-cpuminer's verushash algorithm.
//
// This is a direct port of hash/verushash.go and hash/haraka.go: the blob is
// absorbed through Haraka-512, the last 64-byte buffer seeds an 8832-byte
// CLHash key through Haraka-256, the CLHash 2.2 loop returns a 64-bit value
// that fills the nonce lanes and selects 40 key blocks as keyed Haraka-512
// round constants, and the final Haraka-512 gives the 32-byte digest.
//
// AES uses the Rijndael T-tables in shared memory (no hardware AES on compute
// 6.1). Each thread hashes one input with a 9472-byte workspace in global
// memory: the 8832-byte CLHash key plus 640 bytes of keyed round constants.

typedef unsigned int u32;
typedef unsigned long long u64;
typedef unsigned short u16;
typedef short s16;
typedef unsigned char u8;

#define VH_KEY_BYTES 8832u
#define VH_RC_BYTES 640u
#define VH_SCRATCH_BYTES (VH_KEY_BYTES + VH_RC_BYTES)

struct vu128 {
    u64 lo;
    u64 hi;
};

__device__ __constant__ u8 VH_PRECOMP[16] = {
    0, 27, 54, 45, 108, 119, 90, 65, 216, 195, 238, 245, 180, 175, 130, 153
};

__device__ __forceinline__ vu128 vxor(vu128 a, vu128 b) {
    vu128 r = {a.lo ^ b.lo, a.hi ^ b.hi};
    return r;
}

__device__ __forceinline__ u64 vload64(const u8 *p) {
    return (u64)p[0] | ((u64)p[1] << 8) | ((u64)p[2] << 16) | ((u64)p[3] << 24) |
           ((u64)p[4] << 32) | ((u64)p[5] << 40) | ((u64)p[6] << 48) | ((u64)p[7] << 56);
}

__device__ __forceinline__ void vstore64(u8 *p, u64 v) {
    p[0] = (u8)v;
    p[1] = (u8)(v >> 8);
    p[2] = (u8)(v >> 16);
    p[3] = (u8)(v >> 24);
    p[4] = (u8)(v >> 32);
    p[5] = (u8)(v >> 40);
    p[6] = (u8)(v >> 48);
    p[7] = (u8)(v >> 56);
}

__device__ __forceinline__ vu128 vfrom_bytes(const u8 *p) {
    vu128 r;
    r.lo = vload64(p);
    r.hi = vload64(p + 8);
    return r;
}

__device__ __forceinline__ void vto_bytes(vu128 a, u8 *p) {
    vstore64(p, a.lo);
    vstore64(p + 8, a.hi);
}

__device__ __forceinline__ u8 vh_eff_byte(const u8 *blob, u32 blobLen, u32 pos,
                                          int nonceOffset, u32 nonceBase, u32 idx) {
    if (pos >= blobLen) {
        return 0;
    }
    if (nonceOffset >= 0 && pos >= (u32)nonceOffset && pos < (u32)nonceOffset + 4u) {
        return (u8)((nonceBase + idx) >> (8u * (pos - (u32)nonceOffset)));
    }
    return blob[pos];
}

// ---- AES round with Rijndael T-tables in shared memory ----

__device__ __forceinline__ u32 vh_be32(const u8 *p) {
    return ((u32)p[0] << 24) | ((u32)p[1] << 16) | ((u32)p[2] << 8) | (u32)p[3];
}

__device__ __forceinline__ void vh_put_be32(u8 *p, u32 v) {
    p[0] = (u8)(v >> 24);
    p[1] = (u8)(v >> 16);
    p[2] = (u8)(v >> 8);
    p[3] = (u8)v;
}

__device__ void vh_aes_round(u8 *s, const u8 *rk, const u32 *te) {
    u32 w0 = vh_be32(s + 0);
    u32 w1 = vh_be32(s + 4);
    u32 w2 = vh_be32(s + 8);
    u32 w3 = vh_be32(s + 12);
    u32 t0 = te[0 + (w0 >> 24)] ^ te[256 + ((w1 >> 16) & 255u)] ^
             te[512 + ((w2 >> 8) & 255u)] ^ te[768 + (w3 & 255u)];
    u32 t1 = te[0 + (w1 >> 24)] ^ te[256 + ((w2 >> 16) & 255u)] ^
             te[512 + ((w3 >> 8) & 255u)] ^ te[768 + (w0 & 255u)];
    u32 t2 = te[0 + (w2 >> 24)] ^ te[256 + ((w3 >> 16) & 255u)] ^
             te[512 + ((w0 >> 8) & 255u)] ^ te[768 + (w1 & 255u)];
    u32 t3 = te[0 + (w3 >> 24)] ^ te[256 + ((w0 >> 16) & 255u)] ^
             te[512 + ((w1 >> 8) & 255u)] ^ te[768 + (w2 & 255u)];
    vh_put_be32(s + 0, t0 ^ vh_be32(rk + 0));
    vh_put_be32(s + 4, t1 ^ vh_be32(rk + 4));
    vh_put_be32(s + 8, t2 ^ vh_be32(rk + 8));
    vh_put_be32(s + 12, t3 ^ vh_be32(rk + 12));
}

__device__ vu128 vh_aes_enc(vu128 s, vu128 k, const u32 *te) {
    u8 sb[16], kb[16];
    vto_bytes(s, sb);
    vto_bytes(k, kb);
    vh_aes_round(sb, kb, te);
    return vfrom_bytes(sb);
}

__device__ __forceinline__ void vh_unpack_lo32(u8 *out, const u8 *a, const u8 *b) {
    for (int i = 0; i < 4; i++) {
        out[i] = a[i];
        out[4 + i] = b[i];
        out[8 + i] = a[4 + i];
        out[12 + i] = b[4 + i];
    }
}

__device__ __forceinline__ void vh_unpack_hi32(u8 *out, const u8 *a, const u8 *b) {
    for (int i = 0; i < 4; i++) {
        out[i] = a[8 + i];
        out[4 + i] = b[8 + i];
        out[8 + i] = a[12 + i];
        out[12 + i] = b[12 + i];
    }
}

__device__ void vh_mix2(vu128 *s0, vu128 *s1) {
    u8 ab[16], bb[16], tmp[16], hi[16];
    vto_bytes(*s0, ab);
    vto_bytes(*s1, bb);
    vh_unpack_lo32(tmp, ab, bb);
    vh_unpack_hi32(hi, ab, bb);
    *s0 = vfrom_bytes(tmp);
    *s1 = vfrom_bytes(hi);
}

// ---- Haraka ----

__device__ void vh_haraka512_perm(u8 *out, const u8 *in, const u8 *rc, const u32 *te) {
    u8 s[64];
    for (int i = 0; i < 64; i++) {
        s[i] = in[i];
    }
    #pragma unroll 1
    for (int t = 0; t < 10; t++) {
        const u8 *rk = rc + t * 64;
        vh_aes_round(s + 0, rk + 0, te);
        vh_aes_round(s + 16, rk + 16, te);
        vh_aes_round(s + 32, rk + 32, te);
        vh_aes_round(s + 48, rk + 48, te);
        if ((t & 1) == 0) {
            continue;
        }
        u8 a[16], b[16], c[16], d[16];
        for (int i = 0; i < 16; i++) {
            a[i] = s[i];
            b[i] = s[16 + i];
            c[i] = s[32 + i];
            d[i] = s[48 + i];
        }
        u8 lo01[16], hi01[16], lo23[16], hi23[16];
        vh_unpack_lo32(lo01, a, b);
        vh_unpack_hi32(hi01, a, b);
        vh_unpack_lo32(lo23, c, d);
        vh_unpack_hi32(hi23, c, d);
        u8 s48[16], s0[16], s32[16], s16[16];
        vh_unpack_lo32(s48, hi01, hi23);
        vh_unpack_hi32(s0, hi01, hi23);
        vh_unpack_hi32(s32, lo23, lo01);
        vh_unpack_lo32(s16, lo23, lo01);
        for (int i = 0; i < 16; i++) {
            s[i] = s0[i];
            s[16 + i] = s16[i];
            s[32 + i] = s32[i];
            s[48 + i] = s48[i];
        }
    }
    for (int i = 0; i < 64; i++) {
        out[i] = s[i];
    }
}

// vh_haraka512_trunc writes the 32-byte Haraka-512 output for in.
__device__ void vh_haraka512_trunc(u8 *out32, const u8 *in64, const u8 *rc, const u32 *te) {
    u8 buf[64];
    vh_haraka512_perm(buf, in64, rc, te);
    for (int i = 0; i < 64; i++) {
        buf[i] ^= in64[i];
    }
    for (int i = 0; i < 8; i++) {
        out32[i] = buf[8 + i];
        out32[8 + i] = buf[24 + i];
        out32[16 + i] = buf[32 + i];
        out32[24 + i] = buf[48 + i];
    }
}

__device__ void vh_haraka256(u8 *out32, const u8 *in32, const u8 *rc, const u32 *te) {
    u8 s[32];
    for (int i = 0; i < 32; i++) {
        s[i] = in32[i];
    }
    #pragma unroll 1
    for (int t = 0; t < 10; t++) {
        const u8 *rk = rc + t * 32;
        vh_aes_round(s + 0, rk + 0, te);
        vh_aes_round(s + 16, rk + 16, te);
        if ((t & 1) == 0) {
            continue;
        }
        u8 a[16], b[16], lo[16], hi[16];
        for (int i = 0; i < 16; i++) {
            a[i] = s[i];
            b[i] = s[16 + i];
        }
        vh_unpack_lo32(lo, a, b);
        vh_unpack_hi32(hi, a, b);
        for (int i = 0; i < 16; i++) {
            s[i] = lo[i];
            s[16 + i] = hi[i];
        }
    }
    for (int i = 0; i < 32; i++) {
        out32[i] = in32[i] ^ s[i];
    }
}

// ---- CLHash 2.2 helpers ----

__device__ vu128 vh_clmul64(u64 a, u64 b) {
    u64 u[16];
    u[0] = 0;
    u[1] = b;
    for (int i = 2; i < 16; i += 2) {
        u[i] = u[i >> 1] << 1;
        u[i + 1] = u[i] ^ b;
    }
    u64 lo = u[a & 15ULL];
    u64 hi = 0;
    for (int i = 4; i < 64; i += 4) {
        u64 tmp = u[(a >> i) & 15ULL];
        lo ^= tmp << i;
        hi ^= tmp >> (64 - i);
    }
    u64 m = 0xEEEEEEEEEEEEEEEEULL;
    for (int i = 1; i < 4; i++) {
        u64 tmp = (a & m) >> i;
        m &= m << 1;
        u64 ifmask = -(u64)((b >> (64 - i)) & 1ULL);
        hi ^= tmp & ifmask;
    }
    vu128 r = {lo, hi};
    return r;
}

__device__ vu128 vh_clmul_epi(vu128 a, vu128 b, int imm) {
    u64 x = (imm & 1) ? a.hi : a.lo;
    u64 y = (imm & 0x10) ? b.hi : b.lo;
    return vh_clmul64(x, y);
}

__device__ u64 vh_mulhrs_half(u64 av, u64 bv) {
    u64 r = 0;
    for (int i = 0; i < 4; i++) {
        int x = (int)(s16)((av >> (16 * i)) & 0xffffULL);
        int y = (int)(s16)((bv >> (16 * i)) & 0xffffULL);
        int v = (x * y + 0x4000) >> 15;
        r |= ((u64)(u16)(s16)v) << (16 * i);
    }
    return r;
}

__device__ vu128 vh_mulhrs(vu128 a, vu128 b) {
    vu128 r = {vh_mulhrs_half(a.lo, b.lo), vh_mulhrs_half(a.hi, b.hi)};
    return r;
}

__device__ vu128 vh_shuffle_epi8(vu128 a, vu128 b) {
    u8 ab[16], bb[16], out[16];
    vto_bytes(a, ab);
    vto_bytes(b, bb);
    for (int i = 0; i < 16; i++) {
        if (bb[i] & 0x80) {
            out[i] = 0;
        } else {
            out[i] = ab[bb[i] & 15];
        }
    }
    return vfrom_bytes(out);
}

__device__ vu128 vh_srli_bytes(vu128 a, int shift) {
    if (shift >= 16) {
        vu128 z = {0, 0};
        return z;
    }
    u8 b[16], out[16];
    vto_bytes(a, b);
    for (int i = 0; i < 16; i++) {
        out[i] = (i + shift < 16) ? b[i + shift] : 0;
    }
    return vfrom_bytes(out);
}

__device__ u64 vh_precomp_reduction64(vu128 a) {
    vu128 poly = {(1ULL << 4) + (1ULL << 3) + (1ULL << 1) + 1ULL, 0};
    vu128 q2 = vh_clmul_epi(a, poly, 0x01);
    vu128 table = vfrom_bytes(VH_PRECOMP);
    vu128 q3 = vh_shuffle_epi8(table, vh_srli_bytes(q2, 8));
    return q3.lo ^ q2.lo ^ a.lo;
}

__device__ vu128 vh_lazy_length_hash(u64 keyLength, u64 length) {
    vu128 v = {length, keyLength};
    return vh_clmul_epi(v, v, 0x10);
}

__device__ u64 vh_clhash(vu128 *key, const u8 *buf64, const u32 *te, int v23) {
    vu128 b[4];
    for (int i = 0; i < 4; i++) {
        b[i] = vfrom_bytes(buf64 + i * 16);
    }
    vu128 pbuf[4];
    pbuf[0] = vxor(b[0], b[2]);
    pbuf[1] = vxor(b[1], b[3]);
    pbuf[2] = b[2];
    pbuf[3] = b[3];
    const u64 keyMask = 511ULL;
    vu128 acc = key[keyMask + 2];

    #pragma unroll 1
    for (int it = 0; it < 32; it++) {
        u64 selector = acc.lo;
        int prand = (int)((selector >> 5) & keyMask);
        int prandex = (int)((selector >> 32) & keyMask);
        vu128 p = pbuf[selector & 3ULL];
        vu128 q = pbuf[(selector & 3ULL) ^ 1ULL];
        switch (selector & 0x1cULL) {
        case 0: {
            vu128 temp1 = key[prandex];
            vu128 temp2 = q;
            vu128 add1 = vxor(temp1, temp2);
            acc = vxor(vh_clmul_epi(add1, add1, 0x10), acc);
            vu128 tempa2 = vxor(vh_mulhrs(acc, temp1), temp1);
            vu128 temp12 = key[prand];
            key[prand] = tempa2;
            vu128 add12 = vxor(temp12, p);
            acc = vxor(vh_clmul_epi(add12, add12, 0x10), acc);
            key[prandex] = vxor(vh_mulhrs(acc, temp12), temp12);
            break;
        }
        case 4: {
            vu128 temp1 = key[prand];
            vu128 temp2 = p;
            vu128 add1 = vxor(temp1, temp2);
            acc = vxor(vh_clmul_epi(add1, add1, 0x10), acc);
            acc = vxor(vh_clmul_epi(temp2, temp2, 0x10), acc);
            vu128 tempa2 = vxor(vh_mulhrs(acc, temp1), temp1);
            vu128 temp12 = key[prandex];
            key[prandex] = tempa2;
            acc = vxor(vxor(temp12, q), acc);
            key[prand] = vxor(vh_mulhrs(acc, temp12), temp12);
            break;
        }
        case 8: {
            vu128 temp1 = key[prandex];
            vu128 temp2 = p;
            acc = vxor(vxor(temp1, temp2), acc);
            vu128 tempa2 = vxor(vh_mulhrs(acc, temp1), temp1);
            vu128 temp12 = key[prand];
            key[prand] = tempa2;
            vu128 add12 = vxor(temp12, q);
            acc = vxor(vh_clmul_epi(add12, add12, 0x10), acc);
            acc = vxor(vh_clmul_epi(q, q, 0x10), acc);
            key[prandex] = vxor(vh_mulhrs(acc, temp12), temp12);
            break;
        }
        case 0xc: {
            vu128 temp1 = key[prand];
            vu128 temp2 = q;
            vu128 add1 = vxor(temp1, temp2);
            int divisor = (int)(u32)selector;
            acc = vxor(add1, acc);
            long long dividend = (long long)acc.lo;
            long long rem = dividend % (long long)divisor;
            u64 modulo = (u64)(u32)(int)rem;
            vu128 mm = {modulo, 0};
            acc = vxor(mm, acc);
            vu128 tempa2 = vxor(vh_mulhrs(acc, temp1), temp1);
            if (dividend & 1LL) {
                vu128 temp12 = key[prandex];
                key[prandex] = tempa2;
                vu128 add12 = vxor(temp12, p);
                acc = vxor(vh_clmul_epi(add12, add12, 0x10), acc);
                acc = vxor(vh_clmul_epi(p, p, 0x10), acc);
                key[prand] = vxor(vh_mulhrs(acc, temp12), temp12);
            } else {
                vu128 tempb3 = key[prandex];
                key[prandex] = tempa2;
                key[prand] = tempb3;
                acc = vxor(p, acc);
            }
            break;
        }
        case 0x10: {
            vu128 temp1 = q;
            vu128 temp2 = p;
            #pragma unroll 1
            for (int r = 0; r < 3; r++) {
                int base = prand + 4 * r;
                temp1 = vh_aes_enc(temp1, key[base], te);
                temp2 = vh_aes_enc(temp2, key[base + 1], te);
                temp1 = vh_aes_enc(temp1, key[base + 2], te);
                temp2 = vh_aes_enc(temp2, key[base + 3], te);
                vh_mix2(&temp1, &temp2);
            }
            acc = vxor(temp1, acc);
            acc = vxor(temp2, acc);
            vu128 tempa1 = key[prand];
            vu128 tempa3 = vxor(tempa1, vh_mulhrs(acc, tempa1));
            vu128 tempa4 = key[prandex];
            key[prandex] = tempa3;
            key[prand] = tempa4;
            break;
        }
        case 0x14: {
            vu128 buftmp = q;
            u64 rounds = selector >> 61;
            int rcIdx = prand;
            u64 aesround = 0;
            vu128 onekey = {0, 0};
            for (;;) {
                if (selector & (0x10000000ULL << rounds)) {
                    onekey = key[rcIdx];
                    rcIdx++;
                    vu128 temp2 = (rounds & 1) ? p : buftmp;
                    vu128 add1 = vxor(onekey, temp2);
                    acc = vxor(vh_clmul_epi(add1, add1, 0x10), acc);
                } else {
                    onekey = key[rcIdx];
                    rcIdx++;
                    vu128 temp2 = (rounds & 1) ? buftmp : p;
                    int roundidx = (int)(aesround << 2);
                    aesround++;
                    onekey = vh_aes_enc(onekey, key[rcIdx + roundidx], te);
                    temp2 = vh_aes_enc(temp2, key[rcIdx + roundidx + 1], te);
                    onekey = vh_aes_enc(onekey, key[rcIdx + roundidx + 2], te);
                    temp2 = vh_aes_enc(temp2, key[rcIdx + roundidx + 3], te);
                    vh_mix2(&onekey, &temp2);
                    acc = vxor(onekey, acc);
                    acc = vxor(temp2, acc);
                }
                if (rounds == 0) {
                    break;
                }
                rounds--;
            }
            vu128 tempa1 = key[prand];
            vu128 tempa3 = vxor(tempa1, vh_mulhrs(acc, tempa1));
            vu128 tempa4 = key[prandex];
            key[prandex] = tempa3;
            key[prand] = tempa4;
            break;
        }
        case 0x18: {
            vu128 buftmp = q;
            u64 rounds = selector >> 61;
            int rcIdx = prand;
            vu128 onekey = {0, 0};
            for (;;) {
                if (selector & (0x10000000ULL << rounds)) {
                    onekey = key[rcIdx];
                    rcIdx++;
                    vu128 temp2 = (rounds & 1) ? p : buftmp;
                    onekey = vxor(onekey, temp2);
                    int divisor = (int)(u32)selector;
                    long long dividend = (long long)onekey.lo;
                    long long rem = dividend % (long long)divisor;
                    u64 modulo = (u64)(u32)(int)rem;
                    vu128 mm = {modulo, 0};
                    acc = vxor(mm, acc);
                } else {
                    onekey = key[rcIdx];
                    rcIdx++;
                    vu128 temp2 = (rounds & 1) ? buftmp : p;
                    vu128 add1 = vxor(onekey, temp2);
                    onekey = vh_clmul_epi(add1, add1, 0x10);
                    acc = vxor(vh_mulhrs(acc, onekey), acc);
                }
                if (rounds == 0) {
                    break;
                }
                rounds--;
            }
            vu128 tempa3 = key[prandex];
            vu128 tempa4 = vxor(tempa3, acc);
            key[prandex] = onekey;
            key[prand] = tempa4;
            break;
        }
        case 0x1c: {
            vu128 temp1 = p;
            vu128 temp2 = key[prandex];
            vu128 add1 = vxor(temp1, temp2);
            acc = vxor(vh_clmul_epi(add1, add1, 0x10), acc);
            vu128 tempa2 = vxor(vh_mulhrs(acc, temp2), temp2);
            vu128 tempa3 = key[prand];
            key[prand] = tempa2;
            acc = vxor(tempa3, acc);
            acc = vxor(q, acc);
            key[prandex] = vxor(vh_mulhrs(acc, tempa3), tempa3);
            break;
        }
        }
        if (v23) {
            const u64 pi = selector & 3ULL;
            vu128 p = pbuf[pi];
            vu128 q = pbuf[pi ^ 1ULL];
            vu128 px = pbuf[pi ^ 2ULL];
            vu128 qx = pbuf[pi ^ 3ULL];
            vu128 rcst = {(u64)(it + 1), ~0ULL};

            vu128 addp = vxor(vxor(p, qx), vxor(key[prand], key[prandex]));
            vu128 clp = vh_clmul_epi(addp, addp, 0x10);
            vu128 p2 = vxor(vxor(p, clp), rcst);

            vu128 addq = vxor(vxor(q, px), p2);
            vu128 clq = vh_clmul_epi(addq, addq, 0x10);

            acc = vxor(acc, vxor(vxor(clp, clq), rcst));
        }
    }
    acc = vxor(acc, vh_lazy_length_hash(1024, 64));
    return vh_precomp_reduction64(acc);
}

extern "C" __global__ void verushash_hash(const u8 *blob, u32 blobLen, int nonceOffset,
                                          u32 nonceBase, u32 count, int v23,
                                          const u32 *tables, const u8 *rcTable, u64 *scratch,
                                          u8 *out) {
    __shared__ u32 s_te[1024];
    __shared__ u8 s_rc[VH_RC_BYTES];
    for (int i = threadIdx.x; i < 1024; i += blockDim.x) {
        s_te[i] = tables[i];
    }
    for (int i = threadIdx.x; i < (int)VH_RC_BYTES; i += blockDim.x) {
        s_rc[i] = rcTable[i];
    }
    __syncthreads();
    u32 idx = blockIdx.x * blockDim.x + threadIdx.x;
    if (idx >= count) {
        return;
    }
    u8 *base = (u8 *)scratch + (u64)idx * (u64)VH_SCRATCH_BYTES;
    vu128 *key = (vu128 *)base;
    u8 *rc = base + VH_KEY_BYTES;

    u8 cur[64];
    for (int i = 0; i < 64; i++) {
        cur[i] = 0;
    }
    u32 off = 0;
    u32 pos = 0;
    while (off < blobLen) {
        u32 room = 32u - pos;
        if (blobLen - off >= room) {
            for (u32 k = 0; k < room; k++) {
                cur[32 + pos + k] = vh_eff_byte(blob, blobLen, off + k, nonceOffset, nonceBase, idx);
            }
            u8 nxt[32];
            vh_haraka512_trunc(nxt, cur, s_rc, s_te);
            for (int i = 0; i < 32; i++) {
                cur[i] = nxt[i];
            }
            off += room;
            pos = 0;
        } else {
            for (u32 k = 0; k < blobLen - off; k++) {
                cur[32 + pos + k] = vh_eff_byte(blob, blobLen, off + k, nonceOffset, nonceBase, idx);
            }
            pos += blobLen - off;
            off = blobLen;
        }
    }

    // FillExtra<u128>: repeat the first 16 bytes over the unused nonce lanes.
    for (u32 p = pos; p < 32u;) {
        u32 n = 32u - p;
        if (n > 16u) {
            n = 16u;
        }
        for (u32 k = 0; k < n; k++) {
            cur[32 + p + k] = cur[k];
        }
        p += n;
    }

    // verusKey: 276 Haraka-256 calls chained over the 8832-byte key.
    u8 prev[32];
    for (int i = 0; i < 32; i++) {
        prev[i] = cur[i];
    }
    #pragma unroll 1
    for (int offk = 0; offk < (int)VH_KEY_BYTES; offk += 32) {
        vh_haraka256(base + offk, prev, s_rc, s_te);
        for (int i = 0; i < 32; i++) {
            prev[i] = base[offk + i];
        }
    }

    u64 intermediate = vh_clhash(key, cur, s_te, v23);

    // FillExtra<uint64_t>: repeat the 64-bit intermediate over the lanes.
    u8 ib[8];
    for (int i = 0; i < 8; i++) {
        ib[i] = (u8)(intermediate >> (8 * i));
    }
    for (u32 p = pos; p < 32u;) {
        u32 n = 32u - p;
        if (n > 8u) {
            n = 8u;
        }
        for (u32 k = 0; k < n; k++) {
            cur[32 + p + k] = ib[k];
        }
        p += n;
    }

    // Keyed round constants: 40 blocks starting at intermediate & 511.
    int keyIdx = (int)(intermediate & 511ULL);
    for (int i = 0; i < 40; i++) {
        vu128 k = key[keyIdx + i];
        vto_bytes(k, rc + i * 16);
    }

    u8 digest[32];
    vh_haraka512_trunc(digest, cur, rc, s_te);
    u8 *o = out + (u64)idx * 32ULL;
    for (int i = 0; i < 32; i++) {
        o[i] = digest[i];
    }
}
