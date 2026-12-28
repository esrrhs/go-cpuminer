//go:build !cuda || !cgo || (!windows && !linux)

package hash

import "errors"

// GPUAvailable reports whether the CUDA backend is enabled and ready. This
// build has no CUDA backend, so it is always false.
func GPUAvailable() bool { return false }

// GPUDefault reports whether -gpu defaults to on. Only the cuda build turns it
// on; the default pure-Go build keeps hashing on the CPU.
func GPUDefault() bool { return false }

// GPUInfo describes the active GPU, or reports that this build has no CUDA
// backend.
func GPUInfo() string { return "CUDA backend not built" }

// SetGPU enables or disables the CUDA backend. This build cannot enable it.
func SetGPU(enabled bool, device int) error {
	if !enabled {
		return nil
	}
	return errors.New("built without the cuda build tag (rebuild with: go build -tags cuda)")
}

func gpuKawPowBatch(blob []byte, height uint64, count int, out []byte) bool {
	return false
}

func gpuCNReady() bool {
	return false
}

func gpuCNBatchFor(algo string) int {
	return 0
}

func gpuCNBatchHash(blob []byte, algo string, height uint64, count int, nonceOffset int, out []byte) bool {
	return false
}

func gpuArgon2Ready() bool {
	return false
}

func gpuArgon2Batch(algo string) int {
	return 0
}

func gpuArgon2BatchHash(blob []byte, algo string, count int, nonceOffset int, out []byte) bool {
	return false
}

func gpuAstroBWTReady() bool {
	return false
}

func gpuAstroBWTBatch() int {
	return 0
}

func gpuAstroBWTBatchHash(blob []byte, count int, nonceOffset int, out []byte) bool {
	return false
}

func gpuVerusReady() bool {
	return false
}

func gpuVerusBatch() int {
	return 0
}

func gpuVerusBatchHash(blob []byte, count int, nonceOffset int, out []byte) bool {
	return false
}

func gpuYespowerReady() bool {
	return false
}

func gpuYespowerBatch(algo string) int {
	return 0
}

func gpuYespowerBatchHash(blob []byte, algo string, count int, nonceOffset int, out []byte) bool {
	return false
}

func gpuGhostRiderReady() bool {
	return false
}

func gpuGhostRiderBatch() int {
	return 0
}

func gpuGhostRiderBatchHash(blob []byte, count int, nonceOffset int, out []byte) bool {
	return false
}

func gpuRandomXReady() bool {
	return false
}

func gpuRandomXBatch(algo string) int {
	return 0
}

func gpuRandomXBatchHash(blob []byte, algo string, seed []byte, count int, nonceOffset int, out []byte) bool {
	return false
}
