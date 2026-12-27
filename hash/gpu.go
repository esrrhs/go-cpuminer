package hash

// gpuBatchCount is the number of consecutive nonces hashed by one KawPow GPU
// batch and the upper bound for the other batch families. The worker caps
// every batch at the nonces left in its reserved block, so a batch never
// crosses a block boundary and the batch path stays equivalent to calling
// nextRound once per nonce.
const gpuBatchCount = 8192

// cnCCXAlgo is Conceal's original CryptoNight variant; it has a CUDA kernel
// alongside cn/gpu.
const cnCCXAlgo = "cn/ccx"

// GPUAlgo reports whether the CUDA backend accelerates algo. Every algorithm
// in this package has a CUDA kernel; RandomX only runs on the GPU in full
// memory mode and falls back to the CPU in light mode or when a kernel or
// allocation failed.
func GPUAlgo(algo string) bool {
	if !GPUAvailable() {
		return false
	}
	switch algo {
	case kawpowAlgo:
		return true
	case cnGPUAlgo, cnCCXAlgo:
		return gpuCNReady()
	}
	if _, ok := cnGenericParams(algo); ok {
		return gpuCNReady()
	}
	if _, ok := argon2Variants[algo]; ok {
		return gpuArgon2Ready()
	}
	if algo == astrobwtAlgo {
		return gpuAstroBWTReady()
	}
	if algo == verusHashAlgo {
		return gpuVerusReady()
	}
	if _, ok := yespowerVariants[algo]; ok {
		return gpuYespowerReady()
	}
	if algo == grAlgo {
		return gpuGhostRiderReady()
	}
	if _, ok := rxConfigs[algo]; ok {
		return gpuRandomXReady() && !rxLight.Load()
	}
	return false
}

// GPUBatchSize returns the nonce count per GPU batch for algo, or 0 when the
// GPU backend cannot hash it and callers should use the per-nonce path.
func GPUBatchSize(algo string) int {
	if !GPUAlgo(algo) {
		return 0
	}
	if algo == kawpowAlgo {
		return gpuBatchCount
	}
	if _, ok := argon2Variants[algo]; ok {
		return gpuArgon2Batch(algo)
	}
	if algo == astrobwtAlgo {
		return gpuAstroBWTBatch()
	}
	if algo == verusHashAlgo {
		return gpuVerusBatch()
	}
	if _, ok := yespowerVariants[algo]; ok {
		return gpuYespowerBatch(algo)
	}
	if algo == grAlgo {
		return gpuGhostRiderBatch()
	}
	if _, ok := rxConfigs[algo]; ok {
		return gpuRandomXBatch(algo)
	}
	return gpuCNBatchFor(algo)
}

// GPUNonceOffset returns the nonce offset used by a benchmark or test blob for
// algo: KawPow puts an 8-byte nonce at 32, CryptoNight algorithms put a 4-byte
// nonce at 39. Real jobs use Job.nonceOffset instead.
func GPUNonceOffset(algo string) int {
	if algo == kawpowAlgo {
		return 32
	}
	return 39
}

// SumMixBatch hashes count consecutive nonces on the GPU when the CUDA backend
// is active and accelerates algo. blob is the job with its first nonce at
// nonceOffset; each following nonce increments the low 32 bits of the nonce
// while the rest stays fixed, matching WorkerJob.nextRound. Pass nonceOffset
// -1 to hash blob as-is for a single hash. The returned slices hold count
// 32-byte hashes and count 32-byte mixes concatenated (mixes is nil for
// algorithms without a mix hash), or ok is false when the GPU cannot handle
// the job and the caller should hash on the CPU. The buffers belong to h and
// stay valid until its next call.
func (h *Hasher) SumMixBatch(blob []byte, algo string, height uint64, seed []byte, count int, nonceOffset int) ([]byte, []byte, bool) {
	if h == nil || !GPUAlgo(algo) || count <= 0 {
		return nil, nil, false
	}
	if algo == kawpowAlgo {
		if count > gpuBatchCount || len(blob) < 40 {
			return nil, nil, false
		}
		padded := (count + 15) &^ 15
		total := padded * 64
		if cap(h.gpuOutBuf) < total {
			h.gpuOutBuf = make([]byte, total)
		} else {
			h.gpuOutBuf = h.gpuOutBuf[:total]
		}
		if !gpuKawPowBatch(blob, height, count, h.gpuOutBuf) {
			return nil, nil, false
		}
		hashes := h.gpuOutBuf[:count*32]
		mixes := h.gpuOutBuf[padded*32 : padded*32+count*32]
		return hashes, mixes, true
	}

	if algo == astrobwtAlgo {
		if count > gpuAstroBWTBatch() || len(blob) == 0 || len(blob) > 4096 {
			return nil, nil, false
		}
		if nonceOffset >= 0 && nonceOffset+4 > len(blob) {
			return nil, nil, false
		}
		total := count * 32
		if cap(h.gpuOutBuf) < total {
			h.gpuOutBuf = make([]byte, total)
		} else {
			h.gpuOutBuf = h.gpuOutBuf[:total]
		}
		if !gpuAstroBWTBatchHash(blob, count, nonceOffset, h.gpuOutBuf) {
			return nil, nil, false
		}
		return h.gpuOutBuf[:total], nil, true
	}

	if _, ok := argon2Variants[algo]; ok {
		if count > gpuArgon2Batch(algo) || len(blob) == 0 || len(blob) > 4096 {
			return nil, nil, false
		}
		if nonceOffset >= 0 && nonceOffset+4 > len(blob) {
			return nil, nil, false
		}
		total := count * 32
		if cap(h.gpuOutBuf) < total {
			h.gpuOutBuf = make([]byte, total)
		} else {
			h.gpuOutBuf = h.gpuOutBuf[:total]
		}
		if !gpuArgon2BatchHash(blob, algo, count, nonceOffset, h.gpuOutBuf) {
			return nil, nil, false
		}
		return h.gpuOutBuf[:total], nil, true
	}

	if algo == verusHashAlgo {
		if count > gpuVerusBatch() || len(blob) == 0 || len(blob) > 4096 {
			return nil, nil, false
		}
		if nonceOffset >= 0 && nonceOffset+4 > len(blob) {
			return nil, nil, false
		}
		total := count * 32
		if cap(h.gpuOutBuf) < total {
			h.gpuOutBuf = make([]byte, total)
		} else {
			h.gpuOutBuf = h.gpuOutBuf[:total]
		}
		if !gpuVerusBatchHash(blob, count, nonceOffset, h.gpuOutBuf) {
			return nil, nil, false
		}
		return h.gpuOutBuf[:total], nil, true
	}

	if _, ok := yespowerVariants[algo]; ok {
		if count > gpuYespowerBatch(algo) || len(blob) == 0 || len(blob) > 4096 {
			return nil, nil, false
		}
		if nonceOffset >= 0 && nonceOffset+4 > len(blob) {
			return nil, nil, false
		}
		total := count * 32
		if cap(h.gpuOutBuf) < total {
			h.gpuOutBuf = make([]byte, total)
		} else {
			h.gpuOutBuf = h.gpuOutBuf[:total]
		}
		if !gpuYespowerBatchHash(blob, algo, count, nonceOffset, h.gpuOutBuf) {
			return nil, nil, false
		}
		return h.gpuOutBuf[:total], nil, true
	}

	if algo == grAlgo {
		if count > gpuGhostRiderBatch() || len(blob) != 80 {
			return nil, nil, false
		}
		if nonceOffset >= 0 && nonceOffset+4 > len(blob) {
			return nil, nil, false
		}
		total := count * 32
		if cap(h.gpuOutBuf) < total {
			h.gpuOutBuf = make([]byte, total)
		} else {
			h.gpuOutBuf = h.gpuOutBuf[:total]
		}
		if !gpuGhostRiderBatchHash(blob, count, nonceOffset, h.gpuOutBuf) {
			return nil, nil, false
		}
		return h.gpuOutBuf[:total], nil, true
	}

	if _, ok := rxConfigs[algo]; ok {
		if count > gpuRandomXBatch(algo) || len(blob) == 0 || len(blob) > 4096 || len(seed) == 0 {
			return nil, nil, false
		}
		if nonceOffset >= 0 && nonceOffset+4 > len(blob) {
			return nil, nil, false
		}
		total := count * 32
		if cap(h.gpuOutBuf) < total {
			h.gpuOutBuf = make([]byte, total)
		} else {
			h.gpuOutBuf = h.gpuOutBuf[:total]
		}
		if !gpuRandomXBatchHash(blob, algo, seed, count, nonceOffset, h.gpuOutBuf) {
			return nil, nil, false
		}
		return h.gpuOutBuf[:total], nil, true
	}

	if count > gpuCNBatchFor(algo) || len(blob) == 0 || len(blob) > 4096 {
		return nil, nil, false
	}
	if nonceOffset >= 0 && nonceOffset+4 > len(blob) {
		return nil, nil, false
	}
	total := count * 32
	if cap(h.gpuOutBuf) < total {
		h.gpuOutBuf = make([]byte, total)
	} else {
		h.gpuOutBuf = h.gpuOutBuf[:total]
	}
	if !gpuCNBatchHash(blob, algo, height, count, nonceOffset, h.gpuOutBuf) {
		return nil, nil, false
	}
	return h.gpuOutBuf[:total], nil, true
}
