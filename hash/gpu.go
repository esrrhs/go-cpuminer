package hash

// gpuBatchCount is the number of consecutive nonces hashed by one GPU batch.
// It must divide kReserveCount (32768) so a batch never crosses a worker's
// reserved nonce block, which keeps the batch path equivalent to calling
// nextRound once per nonce.
const gpuBatchCount = 8192

// GPUAlgo reports whether the CUDA backend accelerates algo. Only KawPow has a
// GPU kernel; every other algorithm always hashes on the CPU.
func GPUAlgo(algo string) bool {
	return GPUAvailable() && algo == kawpowAlgo
}

// GPUBatchSize returns the nonce count per GPU batch for algo, or 0 when the
// GPU backend cannot hash it and callers should use the per-nonce path.
func GPUBatchSize(algo string) int {
	if !GPUAlgo(algo) {
		return 0
	}
	return gpuBatchCount
}

// SumMixBatch hashes count consecutive nonces on the GPU when the CUDA backend
// is active and accelerates algo. blob is the job with its first nonce at the
// usual offset; each following nonce increments the low 32 bits of the nonce
// while the high 32 bits stay fixed, matching WorkerJob.nextRound. The
// returned slices hold count 32-byte hashes and count 32-byte mixes
// concatenated, or ok is false when the GPU cannot handle the job and the
// caller should hash on the CPU. The buffers belong to h and stay valid until
// its next call.
func (h *Hasher) SumMixBatch(blob []byte, algo string, height uint64, seed []byte, count int) ([]byte, []byte, bool) {
	if h == nil || !GPUAlgo(algo) || count <= 0 || count > gpuBatchCount || len(blob) < 40 {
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
