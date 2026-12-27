// CryptoNight-GPU (cn/gpu) and CryptoNight-Conceal (cn/ccx) CUDA kernels for
// go-cpuminer.
//
// This file is compiled at runtime by NVRTC when the CUDA toolkit runtime is
// available, or precompiled to PTX (cn_cuda.ptx) for machines that only have
// the NVIDIA display driver. It is a direct port of hash/cn_gpu.go and
// hash/cn_ext.go so the GPU and CPU produce identical hashes.
//
// Each thread hashes one input with its own 2 MiB scratchpad in global memory
// and writes the final 25-word Keccak state; the host picks blake256, groestl,
// jh or skein from state[0]&3 and finishes the hash. AES uses T-tables in
// shared memory, so no hardware AES support is needed on compute 6.1.

typedef unsigned int u32;
typedef unsigned long long u64;
typedef unsigned char u8;

// Table layout uploaded from Go (cn_cuda_tables.go), all u32 words.
#define TAB_TE0 0
#define TAB_TE1 256
#define TAB_TE2 512
#define TAB_TE3 768
#define TAB_TER0 1024
#define TAB_TER1 1280
#define TAB_TER2 1536
#define TAB_TER3 1792
#define TAB_SBOX 2048
#define TAB_POWX 2304
#define TAB_WORDS 2320

#define CN_MEM_U64 262144ULL // 2 MiB scratchpad in 64-bit words

__device__ __constant__ u64 CN_KECCAK_RC[24] = {
    0x0000000000000001ULL, 0x0000000000008082ULL, 0x800000000000808aULL, 0x8000000080008000ULL,
    0x000000000000808bULL, 0x0000000080000001ULL, 0x8000000080008081ULL, 0x8000000000008009ULL,
    0x000000000000008aULL, 0x0000000000000088ULL, 0x0000000080008009ULL, 0x000000008000000aULL,
    0x000000008000808bULL, 0x800000000000008bULL, 0x8000000000008089ULL, 0x8000000000008003ULL,
    0x8000000000008002ULL, 0x8000000000000080ULL, 0x000000000000800aULL, 0x800000008000000aULL,
    0x8000000080008081ULL, 0x8000000000008080ULL, 0x0000000080000001ULL, 0x8000000080008008ULL
};

__device__ __constant__ int CN_KECCAK_PILN[24] = {
    10, 7, 11, 17, 18, 3, 5, 16, 8, 21, 24, 4,
    15, 23, 19, 13, 12, 2, 20, 14, 22, 9, 6, 1
};

__device__ __constant__ int CN_KECCAK_ROTC[24] = {
    1, 3, 6, 10, 15, 21, 28, 36, 45, 55, 2, 14,
    27, 41, 56, 8, 25, 43, 62, 18, 39, 61, 20, 44
};

__device__ __forceinline__ u32 bswap32(u32 x) {
    return __byte_perm(x, 0, 0x0123);
}

__device__ __forceinline__ u64 rol64(u64 x, int s) {
    return (x << s) | (x >> (64 - s));
}

__device__ __forceinline__ void cn_keccakf(u64 st[25]) {
    for (int round = 0; round < 24; round++) {
        u64 bc[5];
        for (int i = 0; i < 5; i++) {
            bc[i] = st[i] ^ st[i + 5] ^ st[i + 10] ^ st[i + 15] ^ st[i + 20];
        }
        for (int i = 0; i < 5; i++) {
            u64 t = bc[(i + 4) % 5] ^ rol64(bc[(i + 1) % 5], 1);
            for (int j = 0; j < 25; j += 5) {
                st[j + i] ^= t;
            }
        }
        u64 t = st[1];
        for (int i = 0; i < 24; i++) {
            int j = CN_KECCAK_PILN[i];
            bc[0] = st[j];
            st[j] = rol64(t, CN_KECCAK_ROTC[i]);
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
        st[0] ^= CN_KECCAK_RC[round];
    }
}

// cn_keccak_state is sha3.Keccak1600State: rate 136 bytes, padding 0x01...0x80.
// If nonceOffset >= 0, the 4 bytes at nonceOffset are replaced with the
// little-endian value nonceBase + hashIdx so one batch covers consecutive
// nonces.
__device__ void cn_keccak_state(u64 st[25], const u8 *blob, u32 blobLen,
                                int nonceOffset, u32 nonceBase, u32 hashIdx) {
    for (int i = 0; i < 25; i++) {
        st[i] = 0;
    }
    u32 pos = 0;
    u32 nonce = nonceBase + hashIdx;
    for (u32 i = 0; i < blobLen; i++) {
        u8 b = blob[i];
        if (nonceOffset >= 0 && i >= (u32)nonceOffset && i < (u32)nonceOffset + 4u) {
            b = (u8)(nonce >> (8u * (i - (u32)nonceOffset)));
        }
        st[pos >> 3] ^= (u64)b << ((pos & 7u) * 8u);
        pos++;
        if (pos == 136) {
            cn_keccakf(st);
            pos = 0;
        }
    }
    st[pos >> 3] ^= 0x01ULL << ((pos & 7u) * 8u);
    st[16] ^= 0x80ULL << 56;
    cn_keccakf(st);
}

__device__ __forceinline__ u32 cn_subw(u32 w, const u32 *tab) {
    return (tab[TAB_SBOX + ((w >> 24) & 255u)] << 24) |
           (tab[TAB_SBOX + ((w >> 16) & 255u)] << 16) |
           (tab[TAB_SBOX + ((w >> 8) & 255u)] << 8) |
           tab[TAB_SBOX + (w & 255u)];
}

__device__ __forceinline__ u32 cn_rotw(u32 w) {
    return (w << 8) | (w >> 24);
}

__device__ void cn_expand_key(const u64 *key, u32 *rk, const u32 *tab) {
    for (int i = 0; i < 4; i++) {
        rk[2 * i] = bswap32((u32)key[i]);
        rk[2 * i + 1] = bswap32((u32)(key[i] >> 32));
    }
    for (int i = 8; i < 40; i++) {
        u32 t = rk[i - 1];
        if (i % 8 == 0) {
            t = cn_subw(cn_rotw(t), tab) ^ (tab[TAB_POWX + (i / 8 - 1)] << 24);
        } else if (i % 8 == 4) {
            t = cn_subw(t, tab);
        }
        rk[i] = rk[i - 8] ^ t;
    }
}

// cn_rounds is aes.CnRoundsGoSoft: 10 AES rounds over two little-endian words.
__device__ void cn_rounds(u64 *v, const u32 *rk, const u32 *tab) {
    u32 s0 = bswap32((u32)v[0]);
    u32 s1 = bswap32((u32)(v[0] >> 32));
    u32 s2 = bswap32((u32)v[1]);
    u32 s3 = bswap32((u32)(v[1] >> 32));
    for (int r = 0; r < 10; r++) {
        u32 t0 = rk[4 * r + 0] ^ tab[TAB_TE0 + ((s0 >> 24) & 255u)] ^
                 tab[TAB_TE1 + ((s1 >> 16) & 255u)] ^ tab[TAB_TE2 + ((s2 >> 8) & 255u)] ^
                 tab[TAB_TE3 + (s3 & 255u)];
        u32 t1 = rk[4 * r + 1] ^ tab[TAB_TE0 + ((s1 >> 24) & 255u)] ^
                 tab[TAB_TE1 + ((s2 >> 16) & 255u)] ^ tab[TAB_TE2 + ((s3 >> 8) & 255u)] ^
                 tab[TAB_TE3 + (s0 & 255u)];
        u32 t2 = rk[4 * r + 2] ^ tab[TAB_TE0 + ((s2 >> 24) & 255u)] ^
                 tab[TAB_TE1 + ((s3 >> 16) & 255u)] ^ tab[TAB_TE2 + ((s0 >> 8) & 255u)] ^
                 tab[TAB_TE3 + (s1 & 255u)];
        u32 t3 = rk[4 * r + 3] ^ tab[TAB_TE0 + ((s3 >> 24) & 255u)] ^
                 tab[TAB_TE1 + ((s0 >> 16) & 255u)] ^ tab[TAB_TE2 + ((s1 >> 8) & 255u)] ^
                 tab[TAB_TE3 + (s2 & 255u)];
        s0 = t0;
        s1 = t1;
        s2 = t2;
        s3 = t3;
    }
    v[0] = (u64)bswap32(s0) | ((u64)bswap32(s1) << 32);
    v[1] = (u64)bswap32(s2) | ((u64)bswap32(s3) << 32);
}

// cn_single_round is aes.CnSingleRoundGoSoft.
__device__ void cn_single_round(u64 *dst, u64 src0, u64 src1, u64 rkey0, u64 rkey1, const u32 *tab) {
    u32 b0 = (u32)(src0 & 255u), b1 = (u32)((src0 >> 8) & 255u);
    u32 b2 = (u32)((src0 >> 16) & 255u), b3 = (u32)((src0 >> 24) & 255u);
    u32 b4 = (u32)((src0 >> 32) & 255u), b5 = (u32)((src0 >> 40) & 255u);
    u32 b6 = (u32)((src0 >> 48) & 255u), b7 = (u32)((src0 >> 56) & 255u);
    u32 b8 = (u32)(src1 & 255u), b9 = (u32)((src1 >> 8) & 255u);
    u32 b10 = (u32)((src1 >> 16) & 255u), b11 = (u32)((src1 >> 24) & 255u);
    u32 b12 = (u32)((src1 >> 32) & 255u), b13 = (u32)((src1 >> 40) & 255u);
    u32 b14 = (u32)((src1 >> 48) & 255u), b15 = (u32)((src1 >> 56) & 255u);
    u32 rk0 = (u32)rkey0, rk1 = (u32)(rkey0 >> 32);
    u32 rk2 = (u32)rkey1, rk3 = (u32)(rkey1 >> 32);
    u32 t0 = rk0 ^ tab[TAB_TER0 + b0] ^ tab[TAB_TER1 + b5] ^
             tab[TAB_TER2 + b10] ^ tab[TAB_TER3 + b15];
    u32 t1 = rk1 ^ tab[TAB_TER0 + b4] ^ tab[TAB_TER1 + b9] ^
             tab[TAB_TER2 + b14] ^ tab[TAB_TER3 + b3];
    u32 t2 = rk2 ^ tab[TAB_TER0 + b8] ^ tab[TAB_TER1 + b13] ^
             tab[TAB_TER2 + b2] ^ tab[TAB_TER3 + b7];
    u32 t3 = rk3 ^ tab[TAB_TER0 + b12] ^ tab[TAB_TER1 + b1] ^
             tab[TAB_TER2 + b6] ^ tab[TAB_TER3 + b11];
    dst[0] = (u64)t0 | ((u64)t1 << 32);
    dst[1] = (u64)t2 | ((u64)t3 << 32);
}

// ---- cn/gpu float main loop (exact IEEE float32, no FMA contraction) ----

struct f4 {
    float x, y, z, w;
};

struct u4 {
    u32 x, y, z, w;
};

__device__ __forceinline__ f4 f4_splat(float v) {
    f4 r = {v, v, v, v};
    return r;
}

__device__ __forceinline__ f4 f4_zero() {
    return f4_splat(0.0f);
}

__device__ __forceinline__ f4 f4_add(f4 a, f4 b) {
    f4 r = {__fadd_rn(a.x, b.x), __fadd_rn(a.y, b.y), __fadd_rn(a.z, b.z), __fadd_rn(a.w, b.w)};
    return r;
}

__device__ __forceinline__ f4 f4_sub(f4 a, f4 b) {
    f4 r = {__fsub_rn(a.x, b.x), __fsub_rn(a.y, b.y), __fsub_rn(a.z, b.z), __fsub_rn(a.w, b.w)};
    return r;
}

__device__ __forceinline__ f4 f4_mul(f4 a, f4 b) {
    f4 r = {__fmul_rn(a.x, b.x), __fmul_rn(a.y, b.y), __fmul_rn(a.z, b.z), __fmul_rn(a.w, b.w)};
    return r;
}

__device__ __forceinline__ f4 f4_div(f4 a, f4 b) {
    f4 r = {__fdiv_rn(a.x, b.x), __fdiv_rn(a.y, b.y), __fdiv_rn(a.z, b.z), __fdiv_rn(a.w, b.w)};
    return r;
}

__device__ __forceinline__ f4 f4_fmask(f4 a, u32 andv, u32 orv) {
    f4 r;
    r.x = __uint_as_float((__float_as_uint(a.x) & andv) | orv);
    r.y = __uint_as_float((__float_as_uint(a.y) & andv) | orv);
    r.z = __uint_as_float((__float_as_uint(a.z) & andv) | orv);
    r.w = __uint_as_float((__float_as_uint(a.w) & andv) | orv);
    return r;
}

__device__ __forceinline__ f4 f4_from_u4(u4 a) {
    f4 r = {__int2float_rn((int)a.x), __int2float_rn((int)a.y),
            __int2float_rn((int)a.z), __int2float_rn((int)a.w)};
    return r;
}

__device__ __forceinline__ u4 u4_xor(u4 a, u4 b) {
    u4 r = {a.x ^ b.x, a.y ^ b.y, a.z ^ b.z, a.w ^ b.w};
    return r;
}

__device__ __forceinline__ f4 gpu_fma_break(f4 v) {
    return f4_fmask(v, 0xFEFFFFFFu, 0x00800000u);
}

__device__ __forceinline__ void gpu_sub_round(f4 n0, f4 n1, f4 n2, f4 n3, f4 rndC,
                                              f4 &n, f4 &d, f4 &c) {
    n1 = f4_add(n1, c);
    f4 nn = f4_mul(n0, c);
    nn = f4_mul(n1, f4_mul(nn, nn));
    nn = gpu_fma_break(nn);
    n = f4_add(n, nn);

    n3 = f4_sub(n3, c);
    f4 dd = f4_mul(n2, c);
    dd = f4_mul(n3, f4_mul(dd, dd));
    dd = gpu_fma_break(dd);
    d = f4_add(d, dd);

    c = f4_add(c, rndC);
    c = f4_add(c, f4_splat(0.734375f));
    f4 r = f4_fmask(f4_add(nn, dd), 0x807FFFFFu, 0x40000000u);
    c = f4_add(c, r);
}

__device__ __forceinline__ void gpu_round_compute(f4 n0, f4 n1, f4 n2, f4 n3, f4 rndC,
                                                  f4 &c, f4 &r) {
    f4 n = f4_zero();
    f4 d = f4_zero();
    gpu_sub_round(n0, n1, n2, n3, rndC, n, d, c);
    gpu_sub_round(n1, n2, n3, n0, rndC, n, d, c);
    gpu_sub_round(n2, n3, n0, n1, rndC, n, d, c);
    gpu_sub_round(n3, n0, n1, n2, rndC, n, d, c);
    gpu_sub_round(n3, n2, n1, n0, rndC, n, d, c);
    gpu_sub_round(n2, n1, n0, n3, rndC, n, d, c);
    gpu_sub_round(n1, n0, n3, n2, rndC, n, d, c);
    gpu_sub_round(n0, n3, n2, n1, rndC, n, d, c);

    d = f4_fmask(d, 0xFF7FFFFFu, 0x40000000u);
    r = f4_add(r, f4_div(n, d));
}

__device__ __forceinline__ u4 gpu_load(const u64 *sp, u32 idx, int lane) {
    u32 base = (idx & 0x1FFFC0u) >> 3;
    int i = (int)base + lane * 2;
    u64 a = sp[i], b = sp[i + 1];
    u4 r = {(u32)a, (u32)(a >> 32), (u32)b, (u32)(b >> 32)};
    return r;
}

__device__ __forceinline__ void gpu_store(u64 *sp, u32 idx, int lane, u4 v) {
    u32 base = (idx & 0x1FFFC0u) >> 3;
    int i = (int)base + lane * 2;
    sp[i] = (u64)v.x | ((u64)v.y << 32);
    sp[i + 1] = (u64)v.z | ((u64)v.w << 32);
}

// Looped form of the CryptoNight-GPU main loop: the 16 single_wrap calls
// differ only in their four f4 inputs, rotation and count constant, so they
// run from a small loop whose body fits the instruction cache instead of
// 45k unrolled SASS instructions.
__device__ __constant__ float CN_GPU_CNT[16] = {
    1.34375f, 1.28125f, 1.359375f, 1.3671875f,
    1.4296875f, 1.3984375f, 1.3828125f, 1.3046875f,
    1.4140625f, 1.2734375f, 1.2578125f, 1.2890625f,
    1.3203125f, 1.3515625f, 1.3359375f, 1.4609375f
};

__device__ __constant__ u8 CN_GPU_PERM[16][4] = {
    {0, 1, 2, 3}, {0, 2, 3, 1}, {0, 3, 1, 2}, {0, 3, 2, 1},
    {1, 0, 2, 3}, {1, 2, 3, 0}, {1, 3, 0, 2}, {1, 3, 2, 0},
    {2, 1, 0, 3}, {2, 0, 3, 1}, {2, 3, 1, 0}, {2, 3, 0, 1},
    {3, 1, 2, 0}, {3, 2, 0, 1}, {3, 0, 1, 2}, {3, 0, 2, 1}
};

__device__ __forceinline__ f4 gpu_f4_sel(bool c, f4 a, f4 b) {
    f4 r;
    r.x = c ? a.x : b.x;
    r.y = c ? a.y : b.y;
    r.z = c ? a.z : b.z;
    r.w = c ? a.w : b.w;
    return r;
}

__device__ __forceinline__ f4 gpu_pick4(f4 b0, f4 b1, f4 b2, f4 b3, int p) {
    f4 lo = gpu_f4_sel((p & 1) != 0, b1, b0);
    f4 hi = gpu_f4_sel((p & 1) != 0, b3, b2);
    return gpu_f4_sel((p & 2) != 0, hi, lo);
}

__device__ __forceinline__ u4 gpu_u4_sel(bool c, u4 a, u4 b) {
    u4 r;
    r.x = c ? a.x : b.x;
    r.y = c ? a.y : b.y;
    r.z = c ? a.z : b.z;
    r.w = c ? a.w : b.w;
    return r;
}

__device__ __forceinline__ u4 gpu_pick_u4(u4 b0, u4 b1, u4 b2, u4 b3, int p) {
    u4 lo = gpu_u4_sel((p & 1) != 0, b1, b0);
    u4 hi = gpu_u4_sel((p & 1) != 0, b3, b2);
    return gpu_u4_sel((p & 2) != 0, hi, lo);
}

__device__ __forceinline__ u4 gpu_rot_bytes(u4 a, int rot) {
    u64 lo = (u64)a.x | ((u64)a.y << 32);
    u64 hi = (u64)a.z | ((u64)a.w << 32);
    int sr = rot * 8;
    u64 rlo = (lo >> sr) | (hi << (64 - sr));
    u64 rhi = hi >> sr;
    u64 lhi = lo << ((8 - rot) * 8);
    u4 r;
    r.x = (u32)rlo;
    r.y = (u32)(rlo >> 32);
    r.z = (u32)rhi;
    r.w = (u32)(lhi >> 32) ^ (u32)(rhi >> 32);
    return r;
}

__device__ __forceinline__ f4 gpu_single_value(f4 n0, f4 n1, f4 n2, f4 n3,
                                               float cnt, f4 rndC, u4 &out) {
    f4 c = f4_splat(cnt);
    f4 r = f4_zero();
    gpu_round_compute(n0, n1, n2, n3, rndC, c, r);
    gpu_round_compute(n0, n1, n2, n3, rndC, c, r);
    gpu_round_compute(n0, n1, n2, n3, rndC, c, r);
    gpu_round_compute(n0, n1, n2, n3, rndC, c, r);
    r = f4_fmask(r, 0x807FFFFFu, 0x40000000u);
    f4 rr = f4_mul(r, f4_splat(536870880.0f));
    out.x = (u32)__float2int_rz(rr.x);
    out.y = (u32)__float2int_rz(rr.y);
    out.z = (u32)__float2int_rz(rr.z);
    out.w = (u32)__float2int_rz(rr.w);
    return r;
}

__device__ void cn_gpu_main_loop(u64 *sp, u32 idx) {
    f4 sum0 = f4_zero();
    for (int it = 0; it < 0xC000; it++) {
        u4 v0 = gpu_load(sp, idx, 0);
        u4 v1 = gpu_load(sp, idx, 1);
        u4 v2 = gpu_load(sp, idx, 2);
        u4 v3 = gpu_load(sp, idx, 3);
        f4 n0 = f4_from_u4(v0), n1 = f4_from_u4(v1);
        f4 n2 = f4_from_u4(v2), n3 = f4_from_u4(v3);
        f4 rc = sum0;
        f4 g0 = f4_zero(), g1 = f4_zero(), g2 = f4_zero(), g3 = f4_zero();
        u4 out2 = {0, 0, 0, 0};

        #pragma unroll 1
        for (int grp = 0; grp < 4; grp++) {
            f4 suma = f4_zero(), sumb = f4_zero();
            u4 outv = {0, 0, 0, 0};
            #pragma unroll 1
            for (int w = 0; w < 4; w++) {
                int k = grp * 4 + w;
                f4 a0 = gpu_pick4(n0, n1, n2, n3, (int)CN_GPU_PERM[k][0]);
                f4 a1 = gpu_pick4(n0, n1, n2, n3, (int)CN_GPU_PERM[k][1]);
                f4 a2 = gpu_pick4(n0, n1, n2, n3, (int)CN_GPU_PERM[k][2]);
                f4 a3 = gpu_pick4(n0, n1, n2, n3, (int)CN_GPU_PERM[k][3]);
                u4 o;
                f4 r = gpu_single_value(a0, a1, a2, a3, CN_GPU_CNT[k], rc, o);
                if (w == 0) {
                    suma = r;
                } else if (w == 1) {
                    suma = f4_add(suma, r);
                } else if (w == 2) {
                    sumb = r;
                } else {
                    sumb = f4_add(sumb, r);
                }
                if (w != 0) {
                    o = gpu_rot_bytes(o, w);
                }
                outv = u4_xor(outv, o);
            }
            f4 g = f4_add(suma, sumb);
            if (grp == 0) {
                g0 = g;
            } else if (grp == 1) {
                g1 = g;
            } else if (grp == 2) {
                g2 = g;
            } else {
                g3 = g;
            }
            u4 vg = gpu_pick_u4(v0, v1, v2, v3, grp);
            gpu_store(sp, idx, grp, u4_xor(vg, outv));
            out2 = u4_xor(out2, outv);
        }

        f4 tot = f4_add(f4_add(g0, g1), f4_add(g2, g3));
        tot = f4_fmask(tot, 0x7FFFFFFFu, 0u);
        f4 nf = f4_mul(tot, f4_splat(16777216.0f));
        u4 v0n;
        v0n.x = (u32)__float2int_rz(nf.x);
        v0n.y = (u32)__float2int_rz(nf.y);
        v0n.z = (u32)__float2int_rz(nf.z);
        v0n.w = (u32)__float2int_rz(nf.w);
        v0n = u4_xor(v0n, out2);
        u4 v1n = {v0n.w, v0n.z, v0n.y, v0n.x};
        v0n = u4_xor(v0n, v1n);
        u4 v2n = {v0n.y, v0n.x, v0n.y, v0n.x};
        v0n = u4_xor(v0n, v2n);

        sum0 = f4_div(tot, f4_splat(64.0f));
        idx = v0n.x;
    }
}

__device__ void cn_gpu_heavy_implode(u64 *sp, u64 st[25], const u32 *tab) {
    u32 rk[40];
    cn_expand_key(st + 4, rk, tab);
    u64 lanes[16];
    for (int i = 0; i < 16; i++) {
        lanes[i] = st[8 + i];
    }
    for (int pass = 0; pass < 2; pass++) {
        for (int i = 0; i < (int)CN_MEM_U64; i += 16) {
            for (int j = 0; j < 16; j++) {
                lanes[j] ^= sp[i + j];
            }
            for (int j = 0; j < 16; j += 2) {
                cn_rounds(&lanes[j], rk, tab);
            }
            u64 tmp0 = lanes[0], tmp1 = lanes[1];
            for (int j = 0; j < 14; j += 2) {
                lanes[j] ^= lanes[j + 2];
                lanes[j + 1] ^= lanes[j + 3];
            }
            lanes[14] ^= tmp0;
            lanes[15] ^= tmp1;
        }
    }
    for (int i = 0; i < 16; i++) {
        for (int j = 0; j < 16; j += 2) {
            cn_rounds(&lanes[j], rk, tab);
        }
        u64 tmp0 = lanes[0], tmp1 = lanes[1];
        for (int j = 0; j < 14; j += 2) {
            lanes[j] ^= lanes[j + 2];
            lanes[j + 1] ^= lanes[j + 3];
        }
        lanes[14] ^= tmp0;
        lanes[15] ^= tmp1;
    }
    for (int i = 0; i < 16; i++) {
        st[8 + i] = lanes[i];
    }
}

extern "C" __global__ void cn_gpu_hash(const u8 *blob, u32 blobLen, int nonceOffset,
                                       u32 nonceBase, u32 count, const u32 *tables,
                                       u64 *scratch, u64 *outStates) {
    __shared__ u32 s_tab[TAB_WORDS];
    for (int i = threadIdx.x; i < TAB_WORDS; i += blockDim.x) {
        s_tab[i] = tables[i];
    }
    __syncthreads();
    u32 idx = blockIdx.x * blockDim.x + threadIdx.x;
    if (idx >= count) {
        return;
    }

    u64 st[25];
    cn_keccak_state(st, blob, blobLen, nonceOffset, nonceBase, idx);
    u64 *sp = scratch + (u64)idx * CN_MEM_U64;

    // Scratchpad generation: 4096 rounds of three Keccak permutations.
    u64 start[25];
    for (int i = 0; i < 25; i++) {
        start[i] = st[i];
    }
    u64 off = 0;
    for (int i = 0; i < 4096; i++) {
        u64 h[25];
        for (int j = 0; j < 25; j++) {
            h[j] = start[j];
        }
        h[0] ^= (u64)(u32)i;
        cn_keccakf(h);
        for (int j = 0; j < 20; j++) {
            sp[off + j] = h[j];
        }
        off += 20;
        cn_keccakf(h);
        for (int j = 0; j < 22; j++) {
            sp[off + j] = h[j];
        }
        off += 22;
        cn_keccakf(h);
        for (int j = 0; j < 22; j++) {
            sp[off + j] = h[j];
        }
        off += 22;
    }

    cn_gpu_main_loop(sp, (u32)st[0] >> 8);
    cn_gpu_heavy_implode(sp, st, s_tab);
    cn_keccakf(st);

    u64 *out = outStates + (u64)idx * 25;
    for (int i = 0; i < 25; i++) {
        out[i] = st[i];
    }
}

__device__ __forceinline__ void conceal_tweak(u32 *cx, float *conc) {
    float r[4], old[4];
    for (int i = 0; i < 4; i++) {
        float f = __fadd_rn(__int2float_rn((int)cx[i]), conc[i]);
        f = __fmul_rn(f, __fmul_rn(f, f));
        u32 b = (__float_as_uint(f) & 0x807FFFFFu) | 0x40000000u;
        r[i] = __uint_as_float(b);
    }
    for (int i = 0; i < 4; i++) {
        old[i] = conc[i];
    }
    for (int i = 0; i < 4; i++) {
        conc[i] = __fadd_rn(old[i], r[i]);
        u32 b = (__float_as_uint(old[i]) & 0x807FFFFFu) | 0x40000000u;
        old[i] = __uint_as_float(b);
    }
    for (int i = 0; i < 4; i++) {
        float n = __fmul_rn(old[i], 536870880.0f);
        cx[i] ^= (u32)__float2int_rz(n);
    }
}

__device__ void cn_ccx_heavy_implode(u64 *sp, u64 st[25], const u32 *tab) {
    u32 rk[40];
    cn_expand_key(st + 4, rk, tab);
    u64 tmp[16];
    for (int i = 0; i < 16; i++) {
        tmp[i] = st[8 + i];
    }
    for (int i = 0; i < (int)CN_MEM_U64; i += 16) {
        for (int j = 0; j < 16; j += 2) {
            sp[i + j] ^= tmp[j];
            sp[i + j + 1] ^= tmp[j + 1];
            cn_rounds(&sp[i + j], rk, tab);
        }
        for (int j = 0; j < 16; j++) {
            tmp[j] = sp[i + j];
        }
    }
    for (int i = 0; i < 16; i++) {
        st[8 + i] = tmp[i];
    }
}

extern "C" __global__ void cn_ccx_hash(const u8 *blob, u32 blobLen, int nonceOffset,
                                       u32 nonceBase, u32 count, const u32 *tables,
                                       u64 *scratch, u64 *outStates) {
    __shared__ u32 s_tab[TAB_WORDS];
    for (int i = threadIdx.x; i < TAB_WORDS; i += blockDim.x) {
        s_tab[i] = tables[i];
    }
    __syncthreads();
    u32 idx = blockIdx.x * blockDim.x + threadIdx.x;
    if (idx >= count) {
        return;
    }

    u64 st[25];
    cn_keccak_state(st, blob, blobLen, nonceOffset, nonceBase, idx);
    u64 *sp = scratch + (u64)idx * CN_MEM_U64;

    u32 rk[40];
    cn_expand_key(st, rk, s_tab);
    u64 blocks[16];
    for (int i = 0; i < 16; i++) {
        blocks[i] = st[8 + i];
    }
    for (int i = 0; i < (int)CN_MEM_U64; i += 16) {
        for (int j = 0; j < 16; j += 2) {
            cn_rounds(&blocks[j], rk, s_tab);
        }
        for (int j = 0; j < 16; j++) {
            sp[i + j] = blocks[j];
        }
    }

    u64 a0 = st[0] ^ st[4], a1 = st[1] ^ st[5];
    u64 b0 = st[2] ^ st[6], b1 = st[3] ^ st[7];
    u64 c0 = 0, c1 = 0;
    float conc[4] = {0.0f, 0.0f, 0.0f, 0.0f};
    const u64 mask = 0x1FFFF0ULL;
    for (int it = 0; it < 0x40000; it++) {
        u64 addr = (a0 & mask) >> 3;
        u32 cx[4];
        cx[0] = (u32)sp[addr];
        cx[1] = (u32)(sp[addr] >> 32);
        cx[2] = (u32)sp[addr + 1];
        cx[3] = (u32)(sp[addr + 1] >> 32);
        conceal_tweak(cx, conc);
        u64 src0 = (u64)cx[0] | ((u64)cx[1] << 32);
        u64 src1 = (u64)cx[2] | ((u64)cx[3] << 32);
        u64 dst[2];
        cn_single_round(dst, src0, src1, a0, a1, s_tab);
        c0 = dst[0];
        c1 = dst[1];
        sp[addr] = b0 ^ c0;
        sp[addr + 1] = b1 ^ c1;

        addr = (c0 & mask) >> 3;
        u64 d0 = sp[addr], d1 = sp[addr + 1];
        u64 hi = __umul64hi(c0, d0);
        u64 lo = c0 * d0;
        a0 += hi;
        a1 += lo;
        sp[addr] = a0;
        sp[addr + 1] = a1;
        a0 ^= d0;
        a1 ^= d1;
        b0 = c0;
        b1 = c1;
    }

    cn_ccx_heavy_implode(sp, st, s_tab);
    cn_keccakf(st);

    u64 *out = outStates + (u64)idx * 25;
    for (int i = 0; i < 25; i++) {
        out[i] = st[i];
    }
}

// ---- generic CryptoNight kernel for the classic variants ----

#define CNF_V1 1u
#define CNF_V2 2u
#define CNF_REVERSE 4u
#define CNF_HEAVY 8u
#define CNF_XHV 16u
#define CNF_RTO 32u
#define CNF_RAND 64u
#define CNF_HEAVY_SR 128u

// cn_single_round_heavy mirrors gohome's CnSingleRoundHeavyGo: the key is
// mixed with the complemented scratchpad word and returned as the new block.
__device__ void cn_single_round_heavy(u64 *dst, u64 src0, u64 src1, u64 rkey0, u64 rkey1, const u32 *tab) {
    u32 xx0 = ~(u32)src0, xx1 = ~(u32)(src0 >> 32);
    u32 xx2 = ~(u32)src1, xx3 = ~(u32)(src1 >> 32);
    u32 kk0 = (u32)rkey0, kk1 = (u32)(rkey0 >> 32);
    u32 kk2 = (u32)rkey1, kk3 = (u32)(rkey1 >> 32);
    kk0 ^= tab[TAB_TER0 + (xx0 & 255u)] ^ tab[TAB_TER1 + ((xx1 >> 8) & 255u)] ^
           tab[TAB_TER2 + ((xx2 >> 16) & 255u)] ^ tab[TAB_TER3 + ((xx3 >> 24) & 255u)];
    xx0 ^= kk0;
    kk1 ^= tab[TAB_TER0 + (xx1 & 255u)] ^ tab[TAB_TER1 + ((xx2 >> 8) & 255u)] ^
           tab[TAB_TER2 + ((xx3 >> 16) & 255u)] ^ tab[TAB_TER3 + ((xx0 >> 24) & 255u)];
    xx1 ^= kk1;
    kk2 ^= tab[TAB_TER0 + (xx2 & 255u)] ^ tab[TAB_TER1 + ((xx3 >> 8) & 255u)] ^
           tab[TAB_TER2 + ((xx0 >> 16) & 255u)] ^ tab[TAB_TER3 + ((xx1 >> 24) & 255u)];
    xx2 ^= kk2;
    kk3 ^= tab[TAB_TER0 + (xx3 & 255u)] ^ tab[TAB_TER1 + ((xx0 >> 8) & 255u)] ^
           tab[TAB_TER2 + ((xx1 >> 16) & 255u)] ^ tab[TAB_TER3 + ((xx2 >> 24) & 255u)];
    dst[0] = (u64)kk0 | ((u64)kk1 << 32);
    dst[1] = (u64)kk2 | ((u64)kk3 << 32);
}

// cn_v2_sqrt mirrors v2Sqrt in cn_ext.go. The float64 square root must be
// rounded once, exactly like Go's math.Sqrt.
__device__ u64 cn_v2_sqrt(u64 in) {
    double d = __dsqrt_rn(__dadd_rn((double)in, 18446744073709551616.0));
    u64 out = (u64)__dsub_rn(__dmul_rn(d, 2.0), 8589934592.0);
    u64 s = out >> 1;
    u64 b = out & 1;
    u64 r = s * (s + b) + (out << 32);
    if (r + b > in) {
        out--;
    }
    return out;
}

// cn_v4_random_math executes the cn/r program built by cnV4RandomMathInit.
__device__ void cn_v4_random_math(const u32 *prog, u32 r[9]) {
    for (int i = 0; i < 70; i++) {
        u32 w0 = prog[2 * i];
        u32 op = w0 & 255u;
        u32 dst = (w0 >> 8) & 255u;
        u32 src = (w0 >> 16) & 255u;
        u32 c = prog[2 * i + 1];
        u32 sv = r[src];
        u32 dv = r[dst];
        switch (op) {
        case 0:
            dv *= sv;
            break;
        case 1:
            dv += sv + c;
            break;
        case 2:
            dv -= sv;
            break;
        case 3: {
            u32 sh = sv % 32u;
            dv = (dv >> sh) | (dv << ((32u - sh) % 32u));
            break;
        }
        case 4: {
            u32 sh = sv % 32u;
            dv = (dv << sh) | (dv >> ((32u - sh) % 32u));
            break;
        }
        case 5:
            dv ^= sv;
            break;
        default:
            return;
        }
        r[dst] = dv;
    }
}

__device__ __forceinline__ void cn_mix_and_propagate(u64 *x) {
    u64 tmp0 = x[0], tmp1 = x[1];
    for (int j = 0; j < 14; j += 2) {
        x[j] ^= x[j + 2];
        x[j + 1] ^= x[j + 3];
    }
    x[14] ^= tmp0;
    x[15] ^= tmp1;
}

__device__ void cn_variant_main(u64 *sp, u64 st[25], u32 iterations, u32 mask,
                                u32 flags, u64 tweak, const u32 *tab,
                                const u32 *prog) {
    u64 a0 = st[0] ^ st[4], a1 = st[1] ^ st[5];
    u64 b0 = st[2] ^ st[6], b1 = st[3] ^ st[7];
    u64 e0 = 0, e1 = 0;
    u64 divResult = 0, sqrtResult = 0;
    u32 r[9];
    if (flags & CNF_V2) {
        e0 = st[8] ^ st[10];
        e1 = st[9] ^ st[11];
        divResult = st[12];
        sqrtResult = st[13];
    }
    if (flags & CNF_RAND) {
        r[0] = (u32)st[12];
        r[1] = (u32)(st[12] >> 32);
        r[2] = (u32)st[13];
        r[3] = (u32)(st[13] >> 32);
        r[4] = 0;
        r[5] = 0;
        r[6] = 0;
        r[7] = 0;
        r[8] = 0;
    }
    u64 idx0 = a0;
    for (u32 it = 0; it < iterations; it++) {
        u64 _a0 = a0, _a1 = a1;
        u32 addr = (flags & CNF_HEAVY) ? (u32)((idx0 & (u64)mask) >> 3)
                                       : (u32)((a0 & (u64)mask) >> 3);
        u64 c0, c1;
        if (flags & CNF_HEAVY_SR) {
            u64 dst[2];
            cn_single_round_heavy(dst, sp[addr], sp[addr + 1], a0, a1, tab);
            c0 = dst[0];
            c1 = dst[1];
        } else {
            u64 dst[2];
            cn_single_round(dst, sp[addr], sp[addr + 1], a0, a1, tab);
            c0 = dst[0];
            c1 = dst[1];
        }
        u64 ch0_0 = 0, ch0_1 = 0, ch1_0 = 0, ch1_1 = 0, ch2_0 = 0, ch2_1 = 0;
        if (flags & CNF_V2) {
            u32 o0 = addr ^ 2u, o1 = addr ^ 4u, o2 = addr ^ 6u;
            if (flags & CNF_REVERSE) {
                ch0_0 = sp[o2]; ch0_1 = sp[o2 + 1];
                ch1_0 = sp[o1]; ch1_1 = sp[o1 + 1];
                ch2_0 = sp[o0]; ch2_1 = sp[o0 + 1];
            } else {
                ch0_0 = sp[o0]; ch0_1 = sp[o0 + 1];
                ch1_0 = sp[o1]; ch1_1 = sp[o1 + 1];
                ch2_0 = sp[o2]; ch2_1 = sp[o2 + 1];
            }
            sp[o0] = ch2_0 + e0; sp[o0 + 1] = ch2_1 + e1;
            sp[o2] = ch1_0 + _a0; sp[o2 + 1] = ch1_1 + _a1;
            sp[o1] = ch0_0 + b0; sp[o1 + 1] = ch0_1 + b1;
            if (flags & CNF_RAND) {
                c0 = (c0 ^ ch2_0) ^ (ch0_0 ^ ch1_0);
                c1 = (c1 ^ ch2_1) ^ (ch0_1 ^ ch1_1);
            }
        }
        sp[addr] = b0 ^ c0;
        sp[addr + 1] = b1 ^ c1;
        if (flags & CNF_V1) {
            u64 t = sp[addr + 1] >> 24;
            t = (((~t) & 1ULL) << 4) | (((((~t) & 1ULL) << 4) & t) << 1) | ((t & 32ULL) >> 1);
            sp[addr + 1] ^= t << 24;
        }
        u64 d0, d1;
        if (flags & CNF_RAND) {
            addr = (u32)((c0 & (u64)mask) >> 3);
            d0 = sp[addr];
            d1 = sp[addr + 1];
            d0 ^= (u64)(u32)(r[0] + r[1]) | ((u64)(u32)(r[2] + r[3]) << 32);
            r[4] = (u32)a0;
            r[5] = (u32)a1;
            r[6] = (u32)b0;
            r[7] = (u32)e0;
            r[8] = (u32)e1;
            cn_v4_random_math(prog, r);
            a0 ^= (u64)r[2] | ((u64)r[3] << 32);
            a1 ^= (u64)r[0] | ((u64)r[1] << 32);
            u64 hi = __umul64hi(c0, d0);
            u64 lo = c0 * d0;
            u32 o0 = addr ^ 2u, o1 = addr ^ 4u, o2 = addr ^ 6u;
            ch0_0 = sp[o0]; ch0_1 = sp[o0 + 1];
            ch1_0 = sp[o1]; ch1_1 = sp[o1 + 1];
            ch2_0 = sp[o2]; ch2_1 = sp[o2 + 1];
            sp[o0] = ch2_0 + e0; sp[o0 + 1] = ch2_1 + e1;
            sp[o2] = ch1_0 + _a0; sp[o2 + 1] = ch1_1 + _a1;
            sp[o1] = ch0_0 + b0; sp[o1 + 1] = ch0_1 + b1;
            c0 = (c0 ^ ch2_0) ^ (ch0_0 ^ ch1_0);
            c1 = (c1 ^ ch2_1) ^ (ch0_1 ^ ch1_1);
            a0 += hi;
            a1 += lo;
            sp[addr] = a0;
            sp[addr + 1] = a1;
            a0 ^= d0;
            a1 ^= d1;
            e0 = b0;
            e1 = b1;
            b0 = c0;
            b1 = c1;
            continue;
        }
        addr = (u32)((c0 & (u64)mask) >> 3);
        d0 = sp[addr];
        d1 = sp[addr + 1];
        if (flags & CNF_V2) {
            d0 ^= divResult ^ (sqrtResult << 32);
            u64 divisor = ((c0 + (sqrtResult << 1)) & 0xffffffffULL) | 0x80000001ULL;
            divResult = ((c1 / divisor) & 0xffffffffULL) | ((c1 % divisor) << 32);
            sqrtResult = cn_v2_sqrt(c0 + divResult);
        }
        u64 hi = __umul64hi(c0, d0);
        u64 lo = c0 * d0;
        if (flags & CNF_V2) {
            u32 o0 = addr ^ 2u, o1 = addr ^ 4u, o2 = addr ^ 6u;
            ch0_0 = sp[o0]; ch0_1 = sp[o0 + 1];
            ch1_0 = sp[o1]; ch1_1 = sp[o1 + 1];
            ch2_0 = sp[o2]; ch2_1 = sp[o2 + 1];
            ch0_0 ^= hi;
            ch0_1 ^= lo;
            hi ^= ch1_0;
            lo ^= ch1_1;
            if (flags & CNF_REVERSE) {
                sp[o0] = ch0_0 + e0; sp[o0 + 1] = ch0_1 + e1;
                sp[o2] = ch1_0 + _a0; sp[o2 + 1] = ch1_1 + _a1;
                sp[o1] = ch2_0 + b0; sp[o1 + 1] = ch2_1 + b1;
            } else {
                sp[o0] = ch2_0 + e0; sp[o0 + 1] = ch2_1 + e1;
                sp[o2] = ch1_0 + _a0; sp[o2 + 1] = ch1_1 + _a1;
                sp[o1] = ch0_0 + b0; sp[o1 + 1] = ch0_1 + b1;
            }
        }
        a0 += hi;
        a1 += lo;
        sp[addr] = a0;
        sp[addr + 1] = a1;
        if (flags & CNF_RTO) {
            sp[addr + 1] ^= a0;
        }
        if (flags & CNF_V1) {
            sp[addr + 1] ^= tweak;
        }
        a0 ^= d0;
        a1 ^= d1;
        if (flags & CNF_V2) {
            e0 = b0;
            e1 = b1;
        }
        if (flags & CNF_HEAVY) {
            idx0 = a0;
            u32 ia = (u32)((idx0 & (u64)mask) >> 3);
            u64 n = sp[ia];
            u32 dd = (u32)sp[ia + 1];
            long long q = (long long)n / (long long)(int)(dd | 5u);
            sp[ia] = n ^ (u64)q;
            if (flags & CNF_XHV) {
                dd = ~dd;
            }
            idx0 = (u64)(long long)(int)dd ^ (u64)q;
        }
        b0 = c0;
        b1 = c1;
    }
}

extern "C" __global__ void cn_variant_hash(const u8 *blob, u32 blobLen, int nonceOffset,
                                           u32 nonceBase, u32 count, u32 flags,
                                           u32 iterations, u32 mask, u32 memWords,
                                           const u32 *prog, const u32 *tables,
                                           u64 *scratch, u64 *outStates, int perSlot) {
    __shared__ u32 s_tab[TAB_WORDS];
    for (int i = threadIdx.x; i < TAB_WORDS; i += blockDim.x) {
        s_tab[i] = tables[i];
    }
    __syncthreads();
    u32 idx = blockIdx.x * blockDim.x + threadIdx.x;
    if (idx >= count) {
        return;
    }
    const u8 *in = perSlot ? blob + (u64)idx * (u64)blobLen : blob;

    u64 st[25];
    cn_keccak_state(st, in, blobLen, nonceOffset, nonceBase, idx);
    u64 *sp = scratch + (u64)idx * (u64)memWords;

    u64 tweak = 0;
    if (flags & CNF_V1) {
        u64 v = 0;
        for (int k = 0; k < 8; k++) {
            u32 pos = 35u + (u32)k;
            u8 b = 0;
            if (pos < blobLen) {
                b = in[pos];
                if (nonceOffset >= 0 && pos >= (u32)nonceOffset && pos < (u32)nonceOffset + 4u) {
                    b = (u8)((nonceBase + idx) >> (8u * (pos - (u32)nonceOffset)));
                }
            }
            v |= ((u64)b) << (8u * k);
        }
        tweak = v ^ st[24];
    }

    u32 rk[40];
    cn_expand_key(st, rk, s_tab);
    u64 blocks[16];
    for (int i = 0; i < 16; i++) {
        blocks[i] = st[8 + i];
    }
    if (flags & CNF_HEAVY) {
        for (int i = 0; i < 16; i++) {
            for (int j = 0; j < 16; j += 2) {
                cn_rounds(&blocks[j], rk, s_tab);
            }
            cn_mix_and_propagate(blocks);
        }
    }
    for (u32 i = 0; i < memWords; i += 16) {
        for (int j = 0; j < 16; j += 2) {
            cn_rounds(&blocks[j], rk, s_tab);
        }
        for (int j = 0; j < 16; j++) {
            sp[i + j] = blocks[j];
        }
    }

    cn_variant_main(sp, st, iterations, mask, flags, tweak, s_tab, prog);

    cn_expand_key(st + 4, rk, s_tab);
    u64 tmp[16];
    for (int i = 0; i < 16; i++) {
        tmp[i] = st[8 + i];
    }
    if (flags & CNF_HEAVY) {
        for (int pass = 0; pass < 2; pass++) {
            for (u32 i = 0; i < memWords; i += 16) {
                for (int j = 0; j < 16; j += 2) {
                    tmp[j] ^= sp[i + j];
                    tmp[j + 1] ^= sp[i + j + 1];
                    cn_rounds(&tmp[j], rk, s_tab);
                }
                cn_mix_and_propagate(tmp);
            }
        }
        for (int i = 0; i < 16; i++) {
            for (int j = 0; j < 16; j += 2) {
                cn_rounds(&tmp[j], rk, s_tab);
            }
            cn_mix_and_propagate(tmp);
        }
    } else {
        for (u32 i = 0; i < memWords; i += 16) {
            for (int j = 0; j < 16; j += 2) {
                tmp[j] ^= sp[i + j];
                tmp[j + 1] ^= sp[i + j + 1];
                cn_rounds(&tmp[j], rk, s_tab);
            }
        }
    }
    for (int i = 0; i < 16; i++) {
        st[8 + i] = tmp[i];
    }
    cn_keccakf(st);

    u64 *out = outStates + (u64)idx * 25;
    for (int i = 0; i < 25; i++) {
        out[i] = st[i];
    }
}
