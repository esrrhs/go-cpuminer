// KawPow CUDA kernels for go-cpuminer.
//
// This file is compiled at runtime by NVRTC when the CUDA toolkit runtime is
// available, or precompiled to PTX (kawpow_cuda.ptx) for machines that only
// have the NVIDIA display driver. It is a direct port of hash/kawpow.go so the
// GPU and CPU produce identical hashes and mix hashes.

typedef unsigned int u32;
typedef unsigned long long u64;

#define FNV_OFFSET 0x811c9dc5u
#define FNV_PRIME 0x01000193u

// KP_PROG holds the per-height control program built by kpBuildProgram in
// kawpow_cuda_program.go and uploaded with cuMemcpyHtoD. Keeping it in
// constant memory serves every lane with a broadcast load and leaves the tiny
// L1 cache for the l1 table and DAG reads.
__constant__ u32 KP_PROG[2112];

__device__ __constant__ u32 KP_KEYWORD[15] = {
    0x00000072u, 0x00000041u, 0x00000056u, 0x00000045u, 0x0000004eu,
    0x00000043u, 0x0000004fu, 0x00000049u, 0x0000004eu, 0x0000004bu,
    0x00000041u, 0x00000057u, 0x00000050u, 0x0000004fu, 0x00000057u
};

__device__ __constant__ u32 KP_KECCAK800_RC[22] = {
    0x00000001u, 0x00008082u, 0x0000808au, 0x80008000u, 0x0000808bu,
    0x80000001u, 0x80008081u, 0x00008009u, 0x0000008au, 0x00000088u,
    0x80008009u, 0x8000000au, 0x8000808bu, 0x0000008bu, 0x00008089u,
    0x00008003u, 0x00008002u, 0x00000080u, 0x0000800au, 0x8000000au,
    0x80008081u, 0x00008080u
};

__device__ __constant__ u64 KECCAK1600_RC[24] = {
    0x0000000000000001ULL, 0x0000000000008082ULL, 0x800000000000808aULL, 0x8000000080008000ULL,
    0x000000000000808bULL, 0x0000000080000001ULL, 0x8000000080008081ULL, 0x8000000000008009ULL,
    0x000000000000008aULL, 0x0000000000000088ULL, 0x0000000080008009ULL, 0x000000008000000aULL,
    0x000000008000808bULL, 0x800000000000008bULL, 0x8000000000008089ULL, 0x8000000000008003ULL,
    0x8000000000008002ULL, 0x8000000000000080ULL, 0x000000000000800aULL, 0x800000008000000aULL,
    0x8000000080008081ULL, 0x8000000000008080ULL, 0x0000000080000001ULL, 0x8000000080008008ULL
};

__device__ __constant__ int KECCAK1600_PILN[24] = {
    10, 7, 11, 17, 18, 3, 5, 16, 8, 21, 24, 4,
    15, 23, 19, 13, 12, 2, 20, 14, 22, 9, 6, 1
};

__device__ __constant__ int KECCAK1600_ROTC[24] = {
    1, 3, 6, 10, 15, 21, 28, 36, 45, 55, 2, 14,
    27, 41, 56, 8, 25, 43, 62, 18, 39, 61, 20, 44
};

__device__ __forceinline__ u32 fnv1a(u32 a, u32 b) {
    return (a ^ b) * FNV_PRIME;
}

// ethash's FNV-1 variant (multiply then xor), used by DAG generation.
__device__ __forceinline__ u32 fnvhash(u32 a, u32 b) {
    return a * FNV_PRIME ^ b;
}

__device__ __forceinline__ u32 rol32(u32 x, int s) {
    s &= 31;
    return s ? ((x << s) | (x >> (32 - s))) : x;
}

__device__ __forceinline__ u32 ror32(u32 x, int s) {
    s &= 31;
    return s ? ((x >> s) | (x << (32 - s))) : x;
}

__device__ __forceinline__ u64 rol64(u64 x, int s) {
    return (x << s) | (x >> (64 - s));
}

// keccakf1600 is the 24-round Keccak-f[1600] permutation used by legacy
// Keccak-512 (matching sha3.NewLegacyKeccak512 on the CPU side).
__device__ void keccakf1600(u64 st[25]) {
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
            int j = KECCAK1600_PILN[i];
            bc[0] = st[j];
            st[j] = rol64(t, KECCAK1600_ROTC[i]);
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
        st[0] ^= KECCAK1600_RC[round];
    }
}

// keccak512_words hashes 64 bytes (16 little-endian words) with legacy
// Keccak-512 (rate 72 bytes, padding 0x01 ... 0x80).
__device__ void keccak512_words(const u32 in[16], u32 out[16]) {
    u64 st[25];
    for (int i = 0; i < 25; i++) {
        st[i] = 0;
    }
    for (int i = 0; i < 8; i++) {
        st[i] = (u64)in[2 * i] | ((u64)in[2 * i + 1] << 32);
    }
    st[8] = 0x8000000000000001ULL;
    keccakf1600(st);
    for (int i = 0; i < 8; i++) {
        out[2 * i] = (u32)st[i];
        out[2 * i + 1] = (u32)(st[i] >> 32);
    }
}

// keccakf800 is the 22-round Keccak-f[800] permutation used by ProgPoW. The
// rotation schedule is part of the algorithm, so this is a literal port of
// kpKeccakf800 in kawpow.go rather than a generic Keccak-f[800].
__device__ void keccakf800(u32 state[25]) {
    u32 aba = state[0], abe = state[1], abi = state[2], abo = state[3], abu = state[4];
    u32 aga = state[5], age = state[6], agi = state[7], ago = state[8], agu = state[9];
    u32 aka = state[10], ake = state[11], aki = state[12], ako = state[13], aku = state[14];
    u32 ama = state[15], ame = state[16], ami = state[17], amo = state[18], amu = state[19];
    u32 asa = state[20], ase = state[21], asi = state[22], aso = state[23], asu = state[24];

    u32 eba, ebe, ebi, ebo, ebu;
    u32 ega, ege, egi, ego, egu;
    u32 eka, eke, eki, eko, eku;
    u32 ema, eme, emi, emo, emu;
    u32 esa, ese, esi, eso, esu;

    u32 ba, be, bi, bo, bu;
    u32 da, de, di, doo, du;

    for (int round = 0; round < 22; round += 2) {
        ba = aba ^ aga ^ aka ^ ama ^ asa;
        be = abe ^ age ^ ake ^ ame ^ ase;
        bi = abi ^ agi ^ aki ^ ami ^ asi;
        bo = abo ^ ago ^ ako ^ amo ^ aso;
        bu = abu ^ agu ^ aku ^ amu ^ asu;

        da = bu ^ rol32(be, 1);
        de = ba ^ rol32(bi, 1);
        di = be ^ rol32(bo, 1);
        doo = bi ^ rol32(bu, 1);
        du = bo ^ rol32(ba, 1);

        ba = aba ^ da;
        be = rol32(age ^ de, 12);
        bi = rol32(aki ^ di, 11);
        bo = rol32(amo ^ doo, 21);
        bu = rol32(asu ^ du, 14);
        eba = ba ^ (~be & bi) ^ KP_KECCAK800_RC[round];
        ebe = be ^ (~bi & bo);
        ebi = bi ^ (~bo & bu);
        ebo = bo ^ (~bu & ba);
        ebu = bu ^ (~ba & be);

        ba = rol32(abo ^ doo, 28);
        be = rol32(agu ^ du, 20);
        bi = rol32(aka ^ da, 3);
        bo = rol32(ame ^ de, 13);
        bu = rol32(asi ^ di, 29);
        ega = ba ^ (~be & bi);
        ege = be ^ (~bi & bo);
        egi = bi ^ (~bo & bu);
        ego = bo ^ (~bu & ba);
        egu = bu ^ (~ba & be);

        ba = rol32(abe ^ de, 1);
        be = rol32(agi ^ di, 6);
        bi = rol32(ako ^ doo, 25);
        bo = rol32(amu ^ du, 8);
        bu = rol32(asa ^ da, 18);
        eka = ba ^ (~be & bi);
        eke = be ^ (~bi & bo);
        eki = bi ^ (~bo & bu);
        eko = bo ^ (~bu & ba);
        eku = bu ^ (~ba & be);

        ba = rol32(abu ^ du, 27);
        be = rol32(aga ^ da, 4);
        bi = rol32(ake ^ de, 10);
        bo = rol32(ami ^ di, 15);
        bu = rol32(aso ^ doo, 24);
        ema = ba ^ (~be & bi);
        eme = be ^ (~bi & bo);
        emi = bi ^ (~bo & bu);
        emo = bo ^ (~bu & ba);
        emu = bu ^ (~ba & be);

        ba = rol32(abi ^ di, 30);
        be = rol32(ago ^ doo, 23);
        bi = rol32(aku ^ du, 7);
        bo = rol32(ama ^ da, 9);
        bu = rol32(ase ^ de, 2);
        esa = ba ^ (~be & bi);
        ese = be ^ (~bi & bo);
        esi = bi ^ (~bo & bu);
        eso = bo ^ (~bu & ba);
        esu = bu ^ (~ba & be);

        ba = eba ^ ega ^ eka ^ ema ^ esa;
        be = ebe ^ ege ^ eke ^ eme ^ ese;
        bi = ebi ^ egi ^ eki ^ emi ^ esi;
        bo = ebo ^ ego ^ eko ^ emo ^ eso;
        bu = ebu ^ egu ^ eku ^ emu ^ esu;

        da = bu ^ rol32(be, 1);
        de = ba ^ rol32(bi, 1);
        di = be ^ rol32(bo, 1);
        doo = bi ^ rol32(bu, 1);
        du = bo ^ rol32(ba, 1);

        ba = eba ^ da;
        be = rol32(ege ^ de, 12);
        bi = rol32(eki ^ di, 11);
        bo = rol32(emo ^ doo, 21);
        bu = rol32(esu ^ du, 14);
        aba = ba ^ (~be & bi) ^ KP_KECCAK800_RC[round + 1];
        abe = be ^ (~bi & bo);
        abi = bi ^ (~bo & bu);
        abo = bo ^ (~bu & ba);
        abu = bu ^ (~ba & be);

        ba = rol32(ebo ^ doo, 28);
        be = rol32(egu ^ du, 20);
        bi = rol32(eka ^ da, 3);
        bo = rol32(eme ^ de, 13);
        bu = rol32(esi ^ di, 29);
        aga = ba ^ (~be & bi);
        age = be ^ (~bi & bo);
        agi = bi ^ (~bo & bu);
        ago = bo ^ (~bu & ba);
        agu = bu ^ (~ba & be);

        ba = rol32(ebe ^ de, 1);
        be = rol32(egi ^ di, 6);
        bi = rol32(eko ^ doo, 25);
        bo = rol32(emu ^ du, 8);
        bu = rol32(esa ^ da, 18);
        aka = ba ^ (~be & bi);
        ake = be ^ (~bi & bo);
        aki = bi ^ (~bo & bu);
        ako = bo ^ (~bu & ba);
        aku = bu ^ (~ba & be);

        ba = rol32(ebu ^ du, 27);
        be = rol32(ega ^ da, 4);
        bi = rol32(eke ^ de, 10);
        bo = rol32(emi ^ di, 15);
        bu = rol32(eso ^ doo, 24);
        ama = ba ^ (~be & bi);
        ame = be ^ (~bi & bo);
        ami = bi ^ (~bo & bu);
        amo = bo ^ (~bu & ba);
        amu = bu ^ (~ba & be);

        ba = rol32(ebi ^ di, 30);
        be = rol32(ego ^ doo, 23);
        bi = rol32(eku ^ du, 7);
        bo = rol32(ema ^ da, 9);
        bu = rol32(ese ^ de, 2);
        asa = ba ^ (~be & bi);
        ase = be ^ (~bi & bo);
        asi = bi ^ (~bo & bu);
        aso = bo ^ (~bu & ba);
        asu = bu ^ (~ba & be);
    }

    state[0] = aba; state[1] = abe; state[2] = abi; state[3] = abo; state[4] = abu;
    state[5] = aga; state[6] = age; state[7] = agi; state[8] = ago; state[9] = agu;
    state[10] = aka; state[11] = ake; state[12] = aki; state[13] = ako; state[14] = aku;
    state[15] = ama; state[16] = ame; state[17] = ami; state[18] = amo; state[19] = amu;
    state[20] = asa; state[21] = ase; state[22] = asi; state[23] = aso; state[24] = asu;
}

__device__ __forceinline__ u32 kiss99(u32 *z, u32 *w, u32 *jsr, u32 *jcong) {
    *z = 36969u * (*z & 0xffffu) + (*z >> 16);
    *w = 18000u * (*w & 0xffffu) + (*w >> 16);
    *jcong = 69069u * (*jcong) + 1234567u;
    *jsr ^= *jsr << 17;
    *jsr ^= *jsr >> 13;
    *jsr ^= *jsr << 5;
    return (((*z << 16) + *w) ^ *jcong) + *jsr;
}

__device__ __forceinline__ u32 mergeOp(u32 a, u32 b, u32 mcase, u32 x) {
    switch (mcase) {
    case 0:
        return a * 33u + b;
    case 1:
        return (a ^ b) * 33u;
    case 2:
        return rol32(a, (int)x) ^ b;
    default:
        return ror32(a, (int)x) ^ b;
    }
}

__device__ __forceinline__ u32 mathOp(u32 a, u32 b, u32 mcase) {
    switch (mcase) {
    case 0:
        return a + b;
    case 1:
        return a * b;
    case 2:
        return (u32)(((u64)a * (u64)b) >> 32);
    case 3:
        return a < b ? a : b;
    case 4:
        return rol32(a, (int)b);
    case 5:
        return ror32(a, (int)b);
    case 6:
        return a & b;
    case 7:
        return a | b;
    case 8:
        return a ^ b;
    case 9:
        return (u32)__clz(a) + (u32)__clz(b);
    default:
        return (u32)__popc(a) + (u32)__popc(b);
    }
}

__device__ __forceinline__ u32 fastmod(u64 a, u32 d, u32 reciprocal, u32 increment, u32 shift) {
    u64 q = ((a + (u64)increment) * (u64)reciprocal) >> shift;
    return (u32)(a - q * (u64)d);
}

// dag_item4 fills 4 consecutive DAG nodes starting at nodeIndex, matching
// kpDagItem4 in kawpow.go.
__device__ void dag_item4(const u32 *cache, u32 nodeIndex, u32 numParents,
                          u32 reciprocal, u32 increment, u32 shift, u32 ret[64]) {
    for (u32 i = 0; i < 4; i++) {
        u32 parent = fastmod((u64)(nodeIndex + i), numParents, reciprocal, increment, shift);
        const u32 *cp = cache + (u64)parent * 16;
        u32 *rp = ret + i * 16;
        for (u32 w = 0; w < 16; w++) {
            rp[w] = cp[w];
        }
        rp[0] ^= nodeIndex + i;
        u32 digest[16];
        keccak512_words(rp, digest);
        for (u32 w = 0; w < 16; w++) {
            rp[w] = digest[w];
        }
    }

    for (u32 i = 0; i < 512; i++) {
        u32 im = i & 15u;
        for (u32 j = 0; j < 4; j++) {
            u32 *rp = ret + j * 16;
            u32 parent = fastmod((u64)fnvhash((nodeIndex + j) ^ i, rp[im]),
                                 numParents, reciprocal, increment, shift);
            const u32 *cp = cache + (u64)parent * 16;
            for (u32 w = 0; w < 16; w++) {
                rp[w] = fnvhash(rp[w], cp[w]);
            }
        }
    }

    for (u32 j = 0; j < 4; j++) {
        u32 *rp = ret + j * 16;
        u32 digest[16];
        keccak512_words(rp, digest);
        for (u32 w = 0; w < 16; w++) {
            rp[w] = digest[w];
        }
    }
}

// kawpow_build_dag builds the full DAG from the light cache. Each thread
// produces one 256-byte item (4 nodes).
extern "C" __global__ void kawpow_build_dag(const u32 *cache, u32 *dag,
                                            u32 numParents, u32 reciprocal,
                                            u32 increment, u32 shift, u32 dagItems) {
    u32 idx = blockIdx.x * blockDim.x + threadIdx.x;
    if (idx >= dagItems) {
        return;
    }
    u32 nodeIndex = idx * 4u;
    u32 ret[64];
    dag_item4(cache, nodeIndex, numParents, reciprocal, increment, shift, ret);
    u32 *out = dag + (u64)nodeIndex * 16;
    for (int i = 0; i < 64; i++) {
        out[i] = ret[i];
    }
}

// kawpow_hash hashes one nonce per 16 consecutive threads (one thread per
// lane) with blockDim.x = 256, i.e. 16 hashes per block. gridDim.x * 16 must
// cover the padded nonce count. out receives 8 little-endian hash words per
// nonce starting at word 0 and 8 mix words per nonce starting at mixOffset*8.
//
// The control program (selectors and register indices) is precomputed on the
// CPU for height/3 in constant memory KP_PROG; see kawpow_cuda_program.go for
// its layout. The per-lane mix registers and the 16 KiB l1 table live in
// shared memory: dynamic indexing of local arrays pushes them to local memory,
// and the 48 KiB of shared memory per block leaves no L1 for a global l1
// table, so keeping l1 in shared memory avoids L2 latency on every lookup.
extern "C" __global__ void kawpow_hash(u32 h0, u32 h1, u32 h2, u32 h3,
                                       u32 h4, u32 h5, u32 h6, u32 h7,
                                       u32 baseNonce0, u32 baseNonce1,
                                       const u32 *dag, const u32 *l1,
                                       u32 dagItems, u32 dagReciprocal, u32 dagIncrement,
                                       u32 dagShift, u32 *out, u32 mixOffset) {
    // s_regs layout is [warp][reg][warp lane]: every access by a warp is 32
    // consecutive words, so it is free of shared memory bank conflicts.
    __shared__ u32 s_regs[8][32][32];
    __shared__ u32 s_l1[4096];

    u32 warp = threadIdx.x >> 5;
    u32 wlane = threadIdx.x & 31u;
    u32 hb = threadIdx.x >> 4;
    u32 lane = threadIdx.x & 15u;
    u32 tid = blockIdx.x * 16u + hb;
    u32 *regs = &s_regs[warp][0][wlane];

    for (u32 i = threadIdx.x; i < 4096u; i += blockDim.x) {
        s_l1[i] = l1[i];
    }
    __syncthreads();

    u32 st[25];
    st[0] = h0;
    st[1] = h1;
    st[2] = h2;
    st[3] = h3;
    st[4] = h4;
    st[5] = h5;
    st[6] = h6;
    st[7] = h7;
    st[8] = baseNonce0 + tid;
    st[9] = baseNonce1;
    for (int i = 0; i < 15; i++) {
        st[10 + i] = KP_KEYWORD[i];
    }
    keccakf800(st);

    u32 z = fnv1a(FNV_OFFSET, st[0]);
    u32 w = fnv1a(z, st[1]);
    u32 jsr = fnv1a(w, lane);
    u32 jcong = fnv1a(jsr, lane);
    #pragma unroll
    for (int reg = 0; reg < 32; reg++) {
        regs[reg * 32] = kiss99(&z, &w, &jsr, &jcong);
    }

    const u32 *cacheOps = KP_PROG;
    const u32 *mathOps = KP_PROG + 704;
    const u32 *finalOps = KP_PROG + 1856;

    for (u32 r = 0; r < 64; r++) {
        u32 lane0 = __shfl_sync(0xffffffffu, regs[0], (int)(r & 15u), 16);
        u32 itemIndex = fastmod((u64)lane0, dagItems, dagReciprocal, dagIncrement, dagShift) * 4u;
        u32 offset = ((lane ^ r) & 15u) * 4u;
        uint4 v = *((const uint4 *)(dag + (u64)itemIndex * 16 + offset));
        u32 item0 = v.x;
        u32 item1 = v.y;
        u32 item2 = v.z;
        u32 item3 = v.w;

        u32 cacheBase = r * 11u;
        u32 mathBase = r * 18u;
        for (u32 i = 0; i < 18; i++) {
            if (i < 11) {
                u32 d = cacheOps[cacheBase + i];
                u32 src = d & 31u;
                u32 dst = (d >> 5) & 31u;
                u32 l1v = s_l1[regs[src * 32] & 4095u];
                u32 *pd = &regs[dst * 32];
                *pd = mergeOp(*pd, l1v, (d >> 10) & 3u, (d >> 12) & 31u);
            }
            u32 d = mathOps[mathBase + i];
            u32 src1 = d & 31u;
            u32 src2 = (d >> 5) & 31u;
            u32 dst = (d >> 10) & 31u;
            u32 data = mathOp(regs[src1 * 32], regs[src2 * 32], (d >> 15) & 15u);
            u32 *pd = &regs[dst * 32];
            *pd = mergeOp(*pd, data, (d >> 19) & 3u, (d >> 21) & 31u);
        }

        u32 finalBase = r * 4u;
        u32 d = finalOps[finalBase];
        u32 *pd = &regs[(d & 31u) * 32];
        *pd = mergeOp(*pd, item0, (d >> 5) & 3u, (d >> 7) & 31u);
        d = finalOps[finalBase + 1];
        pd = &regs[(d & 31u) * 32];
        *pd = mergeOp(*pd, item1, (d >> 5) & 3u, (d >> 7) & 31u);
        d = finalOps[finalBase + 2];
        pd = &regs[(d & 31u) * 32];
        *pd = mergeOp(*pd, item2, (d >> 5) & 3u, (d >> 7) & 31u);
        d = finalOps[finalBase + 3];
        pd = &regs[(d & 31u) * 32];
        *pd = mergeOp(*pd, item3, (d >> 5) & 3u, (d >> 7) & 31u);
    }

    u32 laneHash = FNV_OFFSET;
    for (int i = 0; i < 32; i++) {
        laneHash = fnv1a(laneHash, regs[i * 32]);
    }

    u32 mixHash[8];
    for (int k = 0; k < 8; k++) {
        u32 a = __shfl_sync(0xffffffffu, laneHash, k, 16);
        u32 b = __shfl_sync(0xffffffffu, laneHash, k + 8, 16);
        mixHash[k] = fnv1a(fnv1a(FNV_OFFSET, a), b);
    }

    if (lane == 0) {
        for (int i = 0; i < 8; i++) {
            st[8 + i] = mixHash[i];
        }
        for (int i = 0; i < 9; i++) {
            st[16 + i] = KP_KEYWORD[i];
        }
        keccakf800(st);
        u32 *oh = out + (u64)tid * 8;
        u32 *om = out + (u64)(mixOffset + tid) * 8;
        for (int i = 0; i < 8; i++) {
            oh[i] = st[i];
            om[i] = mixHash[i];
        }
    }
}
