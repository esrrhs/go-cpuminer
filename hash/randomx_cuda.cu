// RandomX CUDA kernel for go-cpuminer's rx/0, rx/wow, rx/arq, rx/sfx and
// rx/keva algorithms. Full-memory mode only; light mode stays on the CPU.
//
// This is a direct port of go-randomx v5: BLAKE2b, the soft AES round trips,
// VM bytecode compilation and the interpreter loop. Floating point operations
// use explicit CUDA directed-rounding intrinsics so results match the x86
// MXCSR rounding modes used by go-randomx's JIT. Each thread hashes one nonce
// with its own scratchpad in global memory and reads the shared 2 GiB dataset.

typedef unsigned int u32;
typedef unsigned long long u64;
typedef unsigned char u8;
typedef long long s64;
typedef int s32;
typedef short s16;

// ---- rotations ----

__device__ __forceinline__ u64 rx_rotl64(u64 x, int s) {
    s &= 63;
    return (x << s) | (x >> ((64 - s) & 63));
}

__device__ __forceinline__ u64 rx_rotr64(u64 x, int s) {
    s &= 63;
    return (x >> s) | (x << ((64 - s) & 63));
}

// ---- BLAKE2b ----

__device__ __constant__ u64 RX_IV[8] = {
    0x6a09e667f3bcc908ULL, 0xbb67ae8584caa73bULL, 0x3c6ef372fe94f82bULL, 0xa54ff53a5f1d36f1ULL,
    0x510e527fade682d1ULL, 0x9b05688c2b3e6c1fULL, 0x1f83d9abfb41bd6bULL, 0x5be0cd19137e2179ULL
};

__device__ __constant__ u8 RX_SIGMA[12][16] = {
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

struct rx_b2b {
    u64 h[8];
    u64 t0;
    u64 t1;
    u8 buf[128];
    u32 buflen;
    u32 outlen;
};

__device__ __forceinline__ void rx_b2b_g(u64 &a, u64 &b, u64 &c, u64 &d, u64 x, u64 y) {
    a = a + b + x;
    d = rx_rotr64(d ^ a, 32);
    c = c + d;
    b = rx_rotr64(b ^ c, 24);
    a = a + b + y;
    d = rx_rotr64(d ^ a, 16);
    c = c + d;
    b = rx_rotr64(b ^ c, 63);
}

__device__ void rx_b2b_compress(rx_b2b *ctx, const u8 *block, u64 last) {
    u64 m[16];
    for (int i = 0; i < 16; i++) {
        const u8 *p = block + i * 8;
        m[i] = (u64)p[0] | ((u64)p[1] << 8) | ((u64)p[2] << 16) | ((u64)p[3] << 24) |
               ((u64)p[4] << 32) | ((u64)p[5] << 40) | ((u64)p[6] << 48) | ((u64)p[7] << 56);
    }
    u64 v[16];
    for (int i = 0; i < 8; i++) {
        v[i] = ctx->h[i];
        v[i + 8] = RX_IV[i];
    }
    v[12] ^= ctx->t0;
    v[13] ^= ctx->t1;
    v[14] ^= last;
    #pragma unroll 1
    for (int r = 0; r < 12; r++) {
        const u8 *s = RX_SIGMA[r];
        rx_b2b_g(v[0], v[4], v[8], v[12], m[s[0]], m[s[1]]);
        rx_b2b_g(v[1], v[5], v[9], v[13], m[s[2]], m[s[3]]);
        rx_b2b_g(v[2], v[6], v[10], v[14], m[s[4]], m[s[5]]);
        rx_b2b_g(v[3], v[7], v[11], v[15], m[s[6]], m[s[7]]);
        rx_b2b_g(v[0], v[5], v[10], v[15], m[s[8]], m[s[9]]);
        rx_b2b_g(v[1], v[6], v[11], v[12], m[s[10]], m[s[11]]);
        rx_b2b_g(v[2], v[7], v[8], v[13], m[s[12]], m[s[13]]);
        rx_b2b_g(v[3], v[4], v[9], v[14], m[s[14]], m[s[15]]);
    }
    for (int i = 0; i < 8; i++) {
        ctx->h[i] ^= v[i] ^ v[i + 8];
    }
}

__device__ void rx_b2b_init(rx_b2b *ctx, u32 outlen) {
    for (int i = 0; i < 8; i++) {
        ctx->h[i] = RX_IV[i];
    }
    ctx->h[0] ^= 0x01010000ULL ^ (u64)outlen;
    ctx->t0 = 0;
    ctx->t1 = 0;
    ctx->buflen = 0;
    ctx->outlen = outlen;
}

__device__ void rx_b2b_update(rx_b2b *ctx, const u8 *in, u32 inlen) {
    for (u32 i = 0; i < inlen; i++) {
        if (ctx->buflen == 128u) {
            ctx->t0 += 128ULL;
            if (ctx->t0 < 128ULL) {
                ctx->t1++;
            }
            rx_b2b_compress(ctx, ctx->buf, 0);
            ctx->buflen = 0;
        }
        ctx->buf[ctx->buflen++] = in[i];
    }
}

__device__ void rx_b2b_final(rx_b2b *ctx, u8 *out) {
    ctx->t0 += (u64)ctx->buflen;
    if (ctx->t0 < (u64)ctx->buflen) {
        ctx->t1++;
    }
    for (u32 i = ctx->buflen; i < 128u; i++) {
        ctx->buf[i] = 0;
    }
    rx_b2b_compress(ctx, ctx->buf, ~0ULL);
    for (u32 i = 0; i < ctx->outlen; i++) {
        out[i] = (u8)(ctx->h[i >> 3] >> (8u * (i & 7u)));
    }
}

__device__ void rx_b2b_sum512(u8 *out, const u8 *in, u32 inlen) {
    rx_b2b ctx;
    rx_b2b_init(&ctx, 64);
    rx_b2b_update(&ctx, in, inlen);
    rx_b2b_final(&ctx, out);
}

__device__ void rx_b2b_sum256(u8 *out, const u8 *in, u32 inlen) {
    rx_b2b ctx;
    rx_b2b_init(&ctx, 32);
    rx_b2b_update(&ctx, in, inlen);
    rx_b2b_final(&ctx, out);
}

// rx_hash_blob hashes the job blob with the low 32 bits of the nonce replaced
// at nonceOffset, matching WorkerJob.nextRound.
__device__ void rx_hash_blob(u8 *out, const u8 *blob, u32 blobLen, int nonceOffset, u32 nonce) {
    rx_b2b ctx;
    rx_b2b_init(&ctx, 64);
    if (nonceOffset >= 0 && (u32)nonceOffset + 4u <= blobLen) {
        rx_b2b_update(&ctx, blob, (u32)nonceOffset);
        u8 nb[4];
        nb[0] = (u8)nonce;
        nb[1] = (u8)(nonce >> 8);
        nb[2] = (u8)(nonce >> 16);
        nb[3] = (u8)(nonce >> 24);
        rx_b2b_update(&ctx, nb, 4);
        rx_b2b_update(&ctx, blob + nonceOffset + 4, blobLen - (u32)nonceOffset - 4u);
    } else {
        rx_b2b_update(&ctx, blob, blobLen);
    }
    rx_b2b_final(&ctx, out);
}

// ---- soft AES ----

__device__ __forceinline__ void rx_aesenc(u32 st[4], const u32 key[4], const u32 *enc) {
    u32 s0 = st[0];
    u32 s1 = st[1];
    u32 s2 = st[2];
    u32 s3 = st[3];
    st[0] = key[0] ^ enc[0 * 256 + (s0 & 0xffu)] ^ enc[1 * 256 + ((s1 >> 8) & 0xffu)] ^
            enc[2 * 256 + ((s2 >> 16) & 0xffu)] ^ enc[3 * 256 + (s3 >> 24)];
    st[1] = key[1] ^ enc[0 * 256 + (s1 & 0xffu)] ^ enc[1 * 256 + ((s2 >> 8) & 0xffu)] ^
            enc[2 * 256 + ((s3 >> 16) & 0xffu)] ^ enc[3 * 256 + (s0 >> 24)];
    st[2] = key[2] ^ enc[0 * 256 + (s2 & 0xffu)] ^ enc[1 * 256 + ((s3 >> 8) & 0xffu)] ^
            enc[2 * 256 + ((s0 >> 16) & 0xffu)] ^ enc[3 * 256 + (s1 >> 24)];
    st[3] = key[3] ^ enc[0 * 256 + (s3 & 0xffu)] ^ enc[1 * 256 + ((s0 >> 8) & 0xffu)] ^
            enc[2 * 256 + ((s1 >> 16) & 0xffu)] ^ enc[3 * 256 + (s2 >> 24)];
}

__device__ __forceinline__ void rx_aesdec(u32 st[4], const u32 key[4], const u32 *dec) {
    u32 s0 = st[0];
    u32 s1 = st[1];
    u32 s2 = st[2];
    u32 s3 = st[3];
    st[0] = key[0] ^ dec[0 * 256 + (s0 & 0xffu)] ^ dec[1 * 256 + ((s3 >> 8) & 0xffu)] ^
            dec[2 * 256 + ((s2 >> 16) & 0xffu)] ^ dec[3 * 256 + (s1 >> 24)];
    st[1] = key[1] ^ dec[0 * 256 + (s1 & 0xffu)] ^ dec[1 * 256 + ((s0 >> 8) & 0xffu)] ^
            dec[2 * 256 + ((s3 >> 16) & 0xffu)] ^ dec[3 * 256 + (s2 >> 24)];
    st[2] = key[2] ^ dec[0 * 256 + (s2 & 0xffu)] ^ dec[1 * 256 + ((s1 >> 8) & 0xffu)] ^
            dec[2 * 256 + ((s0 >> 16) & 0xffu)] ^ dec[3 * 256 + (s3 >> 24)];
    st[3] = key[3] ^ dec[0 * 256 + (s3 & 0xffu)] ^ dec[1 * 256 + ((s2 >> 8) & 0xffu)] ^
            dec[2 * 256 + ((s1 >> 16) & 0xffu)] ^ dec[3 * 256 + (s0 >> 24)];
}

__device__ __forceinline__ void rx_rt_decenc(u32 st[16], const u32 keys[16], const u32 *enc, const u32 *dec) {
    rx_aesdec(st + 0, keys + 0, dec);
    rx_aesenc(st + 4, keys + 4, enc);
    rx_aesdec(st + 8, keys + 8, dec);
    rx_aesenc(st + 12, keys + 12, enc);
}

__device__ __forceinline__ void rx_rt_encdec(u32 st[16], const u32 keys[16], const u32 *enc, const u32 *dec) {
    rx_aesenc(st + 0, keys + 0, enc);
    rx_aesdec(st + 4, keys + 4, dec);
    rx_aesenc(st + 8, keys + 8, enc);
    rx_aesdec(st + 12, keys + 12, dec);
}

__device__ __forceinline__ void rx_rt_decenc2(u32 st[16], const u32 keys[8], const u32 *enc, const u32 *dec) {
    rx_aesdec(st + 0, keys + 0, dec);
    rx_aesenc(st + 4, keys + 0, enc);
    rx_aesdec(st + 8, keys + 4, dec);
    rx_aesenc(st + 12, keys + 4, enc);
}

__device__ __forceinline__ void rx_rt_encdec1(u32 st[16], const u32 key[4], const u32 *enc, const u32 *dec) {
    rx_aesenc(st + 0, key, enc);
    rx_aesdec(st + 4, key, dec);
    rx_aesenc(st + 8, key, enc);
    rx_aesdec(st + 12, key, dec);
}

// rx_fill_aes1rx4 fills the scratchpad and updates the 64-byte state in place.
__device__ void rx_fill_aes1rx4(u32 st[16], u8 *output, u32 len, const u32 *keys, const u32 *enc, const u32 *dec) {
    for (u32 p = 0; p < len; p += 64u) {
        rx_rt_decenc(st, keys, enc, dec);
        u32 *o = (u32 *)(output + p);
        for (int i = 0; i < 16; i++) {
            o[i] = st[i];
        }
    }
}

// rx_fill_aes4rx4 generates the entropy/program buffer and updates the state.
__device__ void rx_fill_aes4rx4(u32 st[16], u8 *output, u32 len, const u32 *fillKeys, const u32 *enc, const u32 *dec) {
    for (u32 p = 0; p < len; p += 64u) {
        for (int k = 0; k < 4; k++) {
            rx_rt_decenc2(st, fillKeys + k * 8, enc, dec);
        }
        u32 *o = (u32 *)(output + p);
        for (int i = 0; i < 16; i++) {
            o[i] = st[i];
        }
    }
}

// rx_hash_aes1rx4 hashes the scratchpad into a 64-byte state.
__device__ void rx_hash_aes1rx4(u32 st[16], const u8 *input, u32 len, const u32 *stateInit, const u32 *xkeys, const u32 *enc, const u32 *dec) {
    for (int i = 0; i < 16; i++) {
        st[i] = stateInit[i];
    }
    for (u32 p = 0; p < len; p += 64u) {
        const u32 *in = (const u32 *)(input + p);
        u32 keys[16];
        for (int i = 0; i < 16; i++) {
            keys[i] = in[i];
        }
        rx_rt_encdec(st, keys, enc, dec);
    }
    rx_rt_encdec1(st, xkeys + 0, enc, dec);
    rx_rt_encdec1(st, xkeys + 4, enc, dec);
}

// ---- RandomX math helpers ----

__device__ __forceinline__ double rx_mask_exp_mantissa(double f, u64 mode) {
    u64 bits = (u64)__double_as_longlong(f);
    return __longlong_as_double((s64)((bits & 0x00FFFFFFFFFFFFFFULL) | mode));
}

__device__ __forceinline__ double rx_scale_negate(double f) {
    u64 bits = (u64)__double_as_longlong(f);
    return __longlong_as_double((s64)(bits ^ 0x80F0000000000000ULL));
}

__device__ __forceinline__ double rx_small_positive_float_bits(u64 entropy) {
    u64 exponent = entropy >> 59;
    u64 mantissa = entropy & ((1ULL << 52) - 1ULL);
    exponent += 1023ULL;
    exponent &= 0x7ffULL;
    exponent <<= 52;
    return __longlong_as_double((s64)(exponent | mantissa));
}

__device__ __forceinline__ u64 rx_exponent_mask(u64 entropy) {
    u64 exponent = 0x300ULL;
    exponent |= (entropy >> 60) << 4;
    exponent <<= 52;
    return (entropy & ((1ULL << 22) - 1ULL)) | exponent;
}

__device__ __forceinline__ u64 rx_smulh(s64 a, s64 b) {
    u64 hi = __umul64hi((u64)a, (u64)b);
    s64 t1 = (a >> 63) & b;
    s64 t2 = (b >> 63) & a;
    return (u64)((s64)hi - t1 - t2);
}

__device__ __forceinline__ u64 rx_reciprocal(u32 divisor) {
    u64 p2exp63 = 1ULL << 63;
    u64 q = p2exp63 / (u64)divisor;
    u64 r = p2exp63 % (u64)divisor;
    int shift = 32 - __clz(divisor);
    return (q << shift) + ((r << shift) / (u64)divisor);
}

// ---- VM compile ----

// rx_compile is a port of go-randomx's VMConfig.Compile with the same fixed
// options: optimizeSelfBranches on, every other optimization off, JumpBits 8,
// JumpOffset 8, StoreL3Condition 14 and ProgramRoundMask 0.
__device__ void rx_compile(const u8 *prog, u32 programSize, const u8 *freqIndex, u8 *out,
                           u64 outStride, u32 l1, u32 l2, u32 l3) {
    u32 ScratchpadL1Mask = (l1 / 8u - 1u) * 8u;
    u32 ScratchpadL2Mask = (l2 / 8u - 1u) * 8u;
    u32 ScratchpadL3Mask = (l3 / 8u - 1u) * 8u;

    int integerRegisterUsage[8];
    for (int i = 0; i < 8; i++) {
        integerRegisterUsage[i] = -1;
    }

    int codeLen = (int)programSize - 1;
    for (int i = 0; i <= codeLen; i++) {
        const u8 *in = prog + (u64)i * 8u;
        u8 inOp = in[0];
        u8 inDst = in[1];
        u8 inSrc = in[2];
        u8 mod = in[3];
        s32 inImm = (s32)((u32)in[4] | ((u32)in[5] << 8) | ((u32)in[6] << 16) | ((u32)in[7] << 24));
        u32 op = freqIndex[inOp];
        u8 dst = inDst & 7u;
        u8 src = inSrc & 7u;
        u64 imm = (u64)(s64)inImm;
        u8 immB = 0;
        u32 memMask = 0;

        switch (op) {
        case 1: // VMI_IADD_RS
            immB = (u8)((mod >> 2) & 3u);
            if (dst != 5) {
                imm = 0;
            }
            integerRegisterUsage[dst] = i;
            break;
        case 2: case 6: case 10: case 13: case 16: case 21: { // *_M
            u32 l3cond = (src == dst) ? 1u : 0u;
            op += l3cond;
            int l1cond = (mod & 3u) != 0;
            memMask = l3cond ? ScratchpadL3Mask : (l1cond ? ScratchpadL1Mask : ScratchpadL2Mask);
            if (l3cond) {
                imm &= (u64)memMask;
            }
            integerRegisterUsage[dst] = i;
            break;
        }
        case 4: case 8: case 19: { // ISUB_R, IMUL_R, IXOR_R
            u32 eq = (src == dst) ? 1u : 0u;
            op += eq;
            if (!eq) {
                imm = 0;
            }
            integerRegisterUsage[dst] = i;
            break;
        }
        case 12: case 15: case 18: // IMULH_R, ISMULH_R, INEG_R
            integerRegisterUsage[dst] = i;
            break;
        case 43: { // IMUL_RCP
            u32 d = (u32)imm;
            if ((d & (d - 1u)) != 0) {
                op = 9; // VM_IMUL_I
                imm = rx_reciprocal(d);
                integerRegisterUsage[dst] = i;
            } else {
                op = 0; // VM_NOP
            }
            break;
        }
        case 23: case 25: // IROR_R, IROL_R
            if (src == dst) {
                immB = (u8)(imm & 63ULL);
                op++;
                if (immB == 0) {
                    op = 0;
                }
            }
            integerRegisterUsage[dst] = i;
            break;
        case 27: // ISWAP_R
            if (src == dst) {
                op = 0;
            } else {
                integerRegisterUsage[dst] = i;
                integerRegisterUsage[src] = i;
            }
            break;
        case 28: // FSWAP_R
            op += (dst >= 4) ? 1u : 0u;
            dst &= 3u;
            break;
        case 30: case 32: case 35: case 37: // FADD_R, FSUB_R, FMUL_R, FSQRT_R
            dst &= 3u;
            src &= 3u;
            break;
        case 31: case 33: case 36: // FADD_M, FSUB_M, FDIV_M
            dst &= 3u;
            memMask = ((mod & 3u) != 0) ? ScratchpadL1Mask : ScratchpadL2Mask;
            break;
        case 34: // FSCAL_R
            dst &= 3u;
            break;
        case 38: { // CBRANCH
            int target = integerRegisterUsage[dst];
            u32 u16Target = (u32)(target & 0xffff);
            src = (u8)(u16Target & 0xffu);
            immB = (u8)(u16Target >> 8);
            int shift = (int)(mod >> 4) + 8;
            imm |= 1ULL << shift;
            imm &= ~(1ULL << (shift - 1));
            memMask = 255u << shift;
            if (target == i - 1) {
                op = 39; // VM_CADD
            }
            for (int j = 0; j < 8; j++) {
                integerRegisterUsage[j] = i;
            }
            break;
        }
        case 40: // CFROUND
            immB = (u8)(imm & 63ULL);
            imm = 0; // ProgramRoundMask
            break;
        case 41: // ISTORE
            if ((mod >> 4) < 14) {
                memMask = ((mod & 3u) != 0) ? ScratchpadL1Mask : ScratchpadL2Mask;
            } else {
                memMask = ScratchpadL3Mask;
            }
            break;
        default:
            op = 0;
            break;
        }

        u32 *w = (u32 *)(out + (u64)i * outStride);
        w[0] = op | ((u32)immB << 8) | ((u32)src << 16) | ((u32)dst << 24);
        w[1] = memMask;
        ((u64 *)(w + 2))[0] = imm;
    }
}

// ---- VM execute ----

struct RxRegs {
    u64 R[8];
    double F[4][2];
    double E[4][2];
    double A[4][2];
};

static_assert(sizeof(RxRegs) == 256, "RxRegs must be 256 bytes");

// rx_smem holds one 256-byte register file per thread, padded to 264 bytes so
// that 64-bit accesses by consecutive threads spread across shared memory
// banks. The host launches blockDim.x = 32 with blockDim.x * 264 bytes of
// dynamic shared memory.
extern __shared__ u8 rx_smem[];

__device__ __forceinline__ double rx_sel4(double rn, double rd, double ru, double rz, u32 mode) {
    double a = (mode & 1u) ? rd : rn;
    double b = (mode & 1u) ? rz : ru;
    return (mode & 2u) ? b : a;
}

__device__ __forceinline__ u64 rx_pad_load64(const u8 *pad, u32 addr) {
    return *(const u64 *)(pad + addr);
}

__device__ __forceinline__ void rx_pad_store64(u8 *pad, u32 addr, u64 val) {
    *(u64 *)(pad + addr) = val;
}

__device__ __forceinline__ void rx_pad_load32f(const u8 *pad, u32 addr, double *lo, double *hi) {
    s32 a = *(const s32 *)(pad + addr);
    s32 b = *(const s32 *)(pad + addr + 4u);
    *lo = (double)a;
    *hi = (double)b;
}

// rx_execute interprets one compiled RandomX program against the register file
// and scratchpad, matching go-randomx's VMByteCode.Execute. The register operands
// and the single possible scratchpad load are hoisted out of the opcode switch so
// that a divergent warp issues one global load per VM instruction instead of one
// serialized load per distinct memory opcode.
__device__ void rx_execute(RxRegs *regs, u8 *pad, const u8 *prog, u64 progStride, u32 programSize,
                           const u64 expMask[2], u32 *fprcPtr) {
    u32 fprc = *fprcPtr;
    int pc = 0;
    u32 w0 = 0, memMask = 0;
    u64 imm = 0;
    if (pc < (int)programSize) {
        const u32 *pw = (const u32 *)(prog + (u64)pc * progStride);
        w0 = pw[0];
        memMask = pw[1];
        imm = ((const u64 *)(pw + 2))[0];
    }
    while (pc < (int)programSize) {
        const int basePc = pc;
        u32 nextW0 = 0, nextMemMask = 0;
        u64 nextImm = 0;
        if (pc + 1 < (int)programSize) {
            const u32 *nw = (const u32 *)(prog + (u64)(pc + 1) * progStride);
            nextW0 = nw[0];
            nextMemMask = nw[1];
            nextImm = ((const u64 *)(nw + 2))[0];
        }
        u8 op = (u8)(w0 & 0xffu);
        u8 immB = (u8)((w0 >> 8) & 0xffu);
        u8 src = (u8)((w0 >> 16) & 0xffu);
        u8 dst = (u8)((w0 >> 24) & 0xffu);

        u64 rDst = regs->R[dst];
        u64 rSrc = (op == 38u || op == 39u) ? 0ULL : regs->R[src];

        bool isLoad = (op == 2u || op == 3u || op == 6u || op == 7u || op == 10u ||
                       op == 11u || op == 13u || op == 14u || op == 16u || op == 17u ||
                       op == 21u || op == 22u || op == 31u || op == 33u || op == 36u);
        u64 memVal = 0;
        if (isLoad) {
            u32 addr;
            if (op == 3u || op == 7u || op == 11u || op == 14u || op == 17u || op == 22u) {
                addr = (u32)imm;
            } else {
                addr = (u32)(rSrc + imm) & memMask;
            }
            memVal = *(const u64 *)(pad + addr);
        }

        switch (op) {
        case 0: // VM_NOP
            break;
        case 1: // VM_IADD_RS
            rDst += (rSrc << immB) + imm;
            break;
        case 2: // VM_IADD_M
            rDst += memVal;
            break;
        case 3: // VM_IADD_MZ
            rDst += memVal;
            break;
        case 4: // VM_ISUB_R
            rDst -= rSrc;
            break;
        case 5: // VM_ISUB_I
            rDst -= imm;
            break;
        case 6: // VM_ISUB_M
            rDst -= memVal;
            break;
        case 7: // VM_ISUB_MZ
            rDst -= memVal;
            break;
        case 8: // VM_IMUL_R
            rDst *= rSrc;
            break;
        case 9: // VM_IMUL_I
            rDst *= imm;
            break;
        case 10: // VM_IMUL_M
            rDst *= memVal;
            break;
        case 11: // VM_IMUL_MZ
            rDst *= memVal;
            break;
        case 12: // VM_IMULH_R
            rDst = __umul64hi(rDst, rSrc);
            break;
        case 13: // VM_IMULH_M
            rDst = __umul64hi(rDst, memVal);
            break;
        case 14: // VM_IMULH_MZ
            rDst = __umul64hi(rDst, memVal);
            break;
        case 15: // VM_ISMULH_R
            rDst = rx_smulh((s64)rDst, (s64)rSrc);
            break;
        case 16: // VM_ISMULH_M
            rDst = rx_smulh((s64)rDst, (s64)memVal);
            break;
        case 17: // VM_ISMULH_MZ
            rDst = rx_smulh((s64)rDst, (s64)memVal);
            break;
        case 18: // VM_INEG_R
            rDst = 0ULL - rDst;
            break;
        case 19: // VM_IXOR_R
            rDst ^= rSrc;
            break;
        case 20: // VM_IXOR_I
            rDst ^= imm;
            break;
        case 21: // VM_IXOR_M
            rDst ^= memVal;
            break;
        case 22: // VM_IXOR_MZ
            rDst ^= memVal;
            break;
        case 23: // VM_IROR_R
            rDst = rx_rotr64(rDst, (int)(rSrc & 63ULL));
            break;
        case 24: // VM_IROR_I
            rDst = rx_rotr64(rDst, (int)immB);
            break;
        case 25: // VM_IROL_R
            rDst = rx_rotl64(rDst, (int)(rSrc & 63ULL));
            break;
        case 26: // VM_IROL_I
            rDst = rx_rotl64(rDst, (int)immB);
            break;
        case 27: { // VM_ISWAP_R
            regs->R[src] = rDst;
            rDst = rSrc;
            break;
        }
        case 28: { // VM_FSWAP_RF
            double tmp = regs->F[dst][0];
            regs->F[dst][0] = regs->F[dst][1];
            regs->F[dst][1] = tmp;
            break;
        }
        case 29: { // VM_FSWAP_RE
            double tmp = regs->E[dst][0];
            regs->E[dst][0] = regs->E[dst][1];
            regs->E[dst][1] = tmp;
            break;
        }
        case 30: { // VM_FADD_R
            double a0 = regs->F[dst][0], a1 = regs->F[dst][1];
            double b0 = regs->A[src][0], b1 = regs->A[src][1];
            u32 m = fprc & 3u;
            regs->F[dst][0] = rx_sel4(__dadd_rn(a0, b0), __dadd_rd(a0, b0),
                                      __dadd_ru(a0, b0), __dadd_rz(a0, b0), m);
            regs->F[dst][1] = rx_sel4(__dadd_rn(a1, b1), __dadd_rd(a1, b1),
                                      __dadd_ru(a1, b1), __dadd_rz(a1, b1), m);
            break;
        }
        case 31: { // VM_FADD_M
            s32 a = (s32)(u32)memVal;
            s32 b = (s32)(u32)(memVal >> 32);
            double lo = (double)a, hi = (double)b;
            double a0 = regs->F[dst][0], a1 = regs->F[dst][1];
            u32 m = fprc & 3u;
            regs->F[dst][0] = rx_sel4(__dadd_rn(a0, lo), __dadd_rd(a0, lo),
                                      __dadd_ru(a0, lo), __dadd_rz(a0, lo), m);
            regs->F[dst][1] = rx_sel4(__dadd_rn(a1, hi), __dadd_rd(a1, hi),
                                      __dadd_ru(a1, hi), __dadd_rz(a1, hi), m);
            break;
        }
        case 32: { // VM_FSUB_R
            double a0 = regs->F[dst][0], a1 = regs->F[dst][1];
            double b0 = regs->A[src][0], b1 = regs->A[src][1];
            u32 m = fprc & 3u;
            regs->F[dst][0] = rx_sel4(__dsub_rn(a0, b0), __dsub_rd(a0, b0),
                                      __dsub_ru(a0, b0), __dsub_rz(a0, b0), m);
            regs->F[dst][1] = rx_sel4(__dsub_rn(a1, b1), __dsub_rd(a1, b1),
                                      __dsub_ru(a1, b1), __dsub_rz(a1, b1), m);
            break;
        }
        case 33: { // VM_FSUB_M
            s32 a = (s32)(u32)memVal;
            s32 b = (s32)(u32)(memVal >> 32);
            double lo = (double)a, hi = (double)b;
            double a0 = regs->F[dst][0], a1 = regs->F[dst][1];
            u32 m = fprc & 3u;
            regs->F[dst][0] = rx_sel4(__dsub_rn(a0, lo), __dsub_rd(a0, lo),
                                      __dsub_ru(a0, lo), __dsub_rz(a0, lo), m);
            regs->F[dst][1] = rx_sel4(__dsub_rn(a1, hi), __dsub_rd(a1, hi),
                                      __dsub_ru(a1, hi), __dsub_rz(a1, hi), m);
            break;
        }
        case 34: // VM_FSCAL_R
            regs->F[dst][0] = rx_scale_negate(regs->F[dst][0]);
            regs->F[dst][1] = rx_scale_negate(regs->F[dst][1]);
            break;
        case 35: { // VM_FMUL_R
            double a0 = regs->E[dst][0], a1 = regs->E[dst][1];
            double b0 = regs->A[src][0], b1 = regs->A[src][1];
            u32 m = fprc & 3u;
            regs->E[dst][0] = rx_sel4(__dmul_rn(a0, b0), __dmul_rd(a0, b0),
                                      __dmul_ru(a0, b0), __dmul_rz(a0, b0), m);
            regs->E[dst][1] = rx_sel4(__dmul_rn(a1, b1), __dmul_rd(a1, b1),
                                      __dmul_ru(a1, b1), __dmul_rz(a1, b1), m);
            break;
        }
        case 36: { // VM_FDIV_M
            s32 a = (s32)(u32)memVal;
            s32 b = (s32)(u32)(memVal >> 32);
            double lo = rx_mask_exp_mantissa((double)a, expMask[0]);
            double hi = rx_mask_exp_mantissa((double)b, expMask[1]);
            double e0 = regs->E[dst][0], e1 = regs->E[dst][1];
            double r0, r1;
            switch (fprc & 3u) {
            case 0: r0 = __ddiv_rn(e0, lo); r1 = __ddiv_rn(e1, hi); break;
            case 1: r0 = __ddiv_rd(e0, lo); r1 = __ddiv_rd(e1, hi); break;
            case 2: r0 = __ddiv_ru(e0, lo); r1 = __ddiv_ru(e1, hi); break;
            default: r0 = __ddiv_rz(e0, lo); r1 = __ddiv_rz(e1, hi); break;
            }
            regs->E[dst][0] = r0;
            regs->E[dst][1] = r1;
            break;
        }
        case 37: { // VM_FSQRT_R
            double e0 = regs->E[dst][0], e1 = regs->E[dst][1];
            double r0, r1;
            switch (fprc & 3u) {
            case 0: r0 = __dsqrt_rn(e0); r1 = __dsqrt_rn(e1); break;
            case 1: r0 = __dsqrt_rd(e0); r1 = __dsqrt_rd(e1); break;
            case 2: r0 = __dsqrt_ru(e0); r1 = __dsqrt_ru(e1); break;
            default: r0 = __dsqrt_rz(e0); r1 = __dsqrt_rz(e1); break;
            }
            regs->E[dst][0] = r0;
            regs->E[dst][1] = r1;
            break;
        }
        case 38: // VM_CBRANCH
            rDst += imm;
            if ((rDst & (u64)memMask) == 0ULL) {
                pc = (int)(s16)(((u32)immB << 8) | (u32)src);
            }
            break;
        case 39: // VM_CADD
            rDst += imm;
            if ((rDst & (u64)memMask) == 0ULL) {
                rDst += imm;
                if ((rDst & (u64)memMask) == 0ULL) {
                    rDst += imm;
                }
            }
            break;
        case 40: { // VM_CFROUND
            u64 isrc = rx_rotr64(rSrc, (int)immB);
            if ((isrc & imm) == 0ULL) {
                fprc = (u32)(isrc & 3ULL);
            }
            break;
        }
        case 41: // VM_ISTORE
            rx_pad_store64(pad, (u32)(rDst + imm) & memMask, rSrc);
            break;
        default:
            break;
        }
        if ((op >= 1u && op <= 27u) || op == 38u || op == 39u) {
            regs->R[dst] = rDst;
        }
        int nextPc = pc + 1;
        if (pc == basePc) {
            w0 = nextW0;
            memMask = nextMemMask;
            imm = nextImm;
        } else if (nextPc < (int)programSize) {
            const u32 *nw = (const u32 *)(prog + (u64)nextPc * progStride);
            w0 = nw[0];
            memMask = nw[1];
            imm = ((const u64 *)(nw + 2))[0];
        }
        pc = nextPc;
    }
    *fprcPtr = fprc;
}

// ---- VM run ----

__device__ void rx_run(RxRegs *regs, u8 *pad, u8 *buf, u8 *prog, u64 progStride, u32 progSize,
                       u32 l1, u32 l2, u32 l3,
                       u32 dsBase, u32 dsExtra,
                       u32 progIter,
                       const u8 *freq,
                       const u32 *fill4Keys,
                       const u32 *enc, const u32 *dec,
                       const u8 *dataset,
                       u32 *fprcPtr, u32 hs[16]) {
    rx_fill_aes4rx4(hs, buf, 2176u, fill4Keys, enc, dec);

    const u64 *entropy = (const u64 *)buf;
    u64 addressRegisters = entropy[12];
    u64 readReg[4];
    for (int i = 0; i < 4; i++) {
        readReg[i] = (u64)(i * 2) + (addressRegisters & 1ULL);
        addressRegisters >>= 1;
    }

    rx_compile(buf + 128, progSize, freq, prog, progStride, l1, l2, l3);

    for (int i = 0; i < 8; i++) {
        regs->R[i] = 0;
    }
    for (int i = 0; i < 8; i++) {
        regs->A[i / 2][i % 2] = rx_small_positive_float_bits(entropy[i]);
    }

    u32 cacheLineAlignMask = (dsBase - 1u) & ~(64u - 1u);
    u32 mem0 = (u32)entropy[8] & cacheLineAlignMask;
    u32 mem1 = (u32)entropy[10] & cacheLineAlignMask;
    u64 datasetOffset = (entropy[13] % ((u64)(dsExtra / 64u) + 1ULL)) * 64ULL;
    u64 expMask[2];
    expMask[0] = rx_exponent_mask(entropy[14]);
    expMask[1] = rx_exponent_mask(entropy[15]);

    u64 spAddr0 = (u64)mem1;
    u64 spAddr1 = (u64)mem0;
    u64 scratchpadL3Mask64 = (u64)((l3 / 64u - 1u) * 64u);

    for (u32 ic = 0; ic < progIter; ic++) {
        u64 spMix = regs->R[readReg[0]] ^ regs->R[readReg[1]];
        spAddr0 ^= spMix;
        spAddr0 &= scratchpadL3Mask64;
        spAddr1 ^= spMix >> 32;
        spAddr1 &= scratchpadL3Mask64;

        const u64 *p0 = (const u64 *)(pad + spAddr0);
        for (int i = 0; i < 8; i++) {
            regs->R[i] ^= p0[i];
        }

        for (int i = 0; i < 4; i++) {
            double lo, hi;
            rx_pad_load32f(pad, (u32)(spAddr1 + 8u * (u32)i), &lo, &hi);
            regs->F[i][0] = lo;
            regs->F[i][1] = hi;
        }
        for (int i = 0; i < 4; i++) {
            double lo, hi;
            rx_pad_load32f(pad, (u32)(spAddr1 + 8u * (u32)(i + 4)), &lo, &hi);
            regs->E[i][0] = rx_mask_exp_mantissa(lo, expMask[0]);
            regs->E[i][1] = rx_mask_exp_mantissa(hi, expMask[1]);
        }

        rx_execute(regs, pad, prog, progStride, progSize, expMask, fprcPtr);

        u32 readPtr = mem0;
        mem1 ^= (u32)(regs->R[readReg[2]] ^ regs->R[readReg[3]]);
        mem1 &= cacheLineAlignMask;
        u32 tmp = mem0;
        mem0 = mem1;
        mem1 = tmp;

        u64 item = (datasetOffset + (u64)readPtr) >> 6;
        const u64 *ds = (const u64 *)(dataset + (item << 6));
        for (int i = 0; i < 8; i++) {
            regs->R[i] ^= ds[i];
        }

        u64 *p1 = (u64 *)(pad + spAddr1);
        for (int i = 0; i < 8; i++) {
            p1[i] = regs->R[i];
        }

        for (int i = 0; i < 4; i++) {
            regs->F[i][0] = __longlong_as_double((s64)((u64)__double_as_longlong(regs->F[i][0]) ^
                                                        (u64)__double_as_longlong(regs->E[i][0])));
            regs->F[i][1] = __longlong_as_double((s64)((u64)__double_as_longlong(regs->F[i][1]) ^
                                                        (u64)__double_as_longlong(regs->E[i][1])));
        }
        u64 *p0w = (u64 *)(pad + spAddr0);
        for (int i = 0; i < 4; i++) {
            p0w[i * 2 + 0] = (u64)__double_as_longlong(regs->F[i][0]);
            p0w[i * 2 + 1] = (u64)__double_as_longlong(regs->F[i][1]);
        }

        spAddr0 = 0;
        spAddr1 = 0;
    }
}

// rx_hash_one performs one complete RandomX hash of a single nonce.
__device__ void rx_hash_one(const u8 *blob, u32 blobLen, int nonceOffset, u32 nonce,
                            const u8 *dataset,
                            u32 l1, u32 l2, u32 l3,
                            u32 dsBase, u32 dsExtra,
                            u32 progCount, u32 progIter, u32 progSize,
                            int wow,
                            const u32 *keys, const u8 *freq,
                            const u32 *enc, const u32 *dec,
                            u8 *base, u8 *prog, u64 progStride, u8 *out) {
    u8 *pad = base;
    u8 *buf = base + l3;

    const u32 *gen1Keys = keys;
    const u32 *hash1State = keys + 16;
    const u32 *hash1XKeys = keys + 32;
    const u32 *fill4Keys = keys + 40 + (wow ? 32 : 0);

    u32 hs[16];
    rx_hash_blob((u8 *)hs, blob, blobLen, nonceOffset, nonce);

    rx_fill_aes1rx4(hs, pad, l3, gen1Keys, enc, dec);

    RxRegs *regsp = (RxRegs *)(rx_smem + (u64)threadIdx.x * 264ULL);
    u32 fprc = 0;
    for (u32 chain = 0; chain + 1u < progCount; chain++) {
        rx_run(regsp, pad, buf, prog, progStride, progSize, l1, l2, l3, dsBase, dsExtra, progIter,
               freq, fill4Keys, enc, dec, dataset, &fprc, hs);
        rx_b2b_sum512((u8 *)hs, (const u8 *)regsp, 256u);
    }
    rx_run(regsp, pad, buf, prog, progStride, progSize, l1, l2, l3, dsBase, dsExtra, progIter,
           freq, fill4Keys, enc, dec, dataset, &fprc, hs);

    u32 st[16];
    rx_hash_aes1rx4(st, pad, l3, hash1State, hash1XKeys, enc, dec);
    for (int i = 0; i < 8; i++) {
        regsp->A[i / 2][i % 2] = __longlong_as_double((s64)((const u64 *)st)[i]);
    }

    rx_b2b_sum256(out, (const u8 *)regsp, 256u);
}

// ---- kernel ----

extern "C" __global__ void randomx_hash(
    const u8 *blob, u32 blobLen, int nonceOffset, u32 nonceBase, u32 count,
    const u8 *dataset,
    u32 l1, u32 l2, u32 l3,
    u32 dsBase, u32 dsExtra,
    u32 progCount, u32 progIter, u32 progSize,
    int wow,
    const u8 *consts,
    u8 *scratch, u8 *out) {
    u32 slot = blockIdx.x * blockDim.x + threadIdx.x;
    if (slot >= count) {
        return;
    }

    // The AES tables, keys and frequency table stay in the read-only global
    // constants buffer so that shared memory is available to the register
    // files; the tables are small enough to live in L1.
    const u32 *c32 = (const u32 *)consts;
    const u32 *enc = c32;
    const u32 *dec = c32 + 1024;
    const u32 *keys = c32 + 2048;
    const u8 *freq = consts + 8608 + (wow ? 256 : 0);

    u64 perSlot = (u64)l3 + 2176ULL;
    u8 *base = scratch + (u64)slot * perSlot;
    u64 progStride = (u64)count * 16ULL;
    u8 *prog = scratch + (u64)count * perSlot + (u64)slot * 16ULL;
    rx_hash_one(blob, blobLen, nonceOffset, nonceBase + slot, dataset,
                l1, l2, l3, dsBase, dsExtra, progCount, progIter, progSize,
                wow, keys, freq, enc, dec, base, prog, progStride, out + (u64)slot * 32ULL);
}
