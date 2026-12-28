package hash

import (
	"slices"
	"sync"

	randomx "git.gammaspectra.live/P2Pool/go-randomx/v5"
	"github.com/esrrhs/gohome/crypto"
)

// Hasher computes one mining hash. Each worker should own its own Hasher.
type Hasher struct {
	cn *crypto.Crypto

	cnExt map[int]*cnExtState

	rxEntry *rxEntry
	rxVM    *randomx.VM
	rxKey   string

	gpuOutBuf []byte
}

func New() *Hasher {
	return &Hasher{cn: crypto.NewCrypto("")}
}

var (
	algoOnce sync.Once
	algoList []string
	algoSet  map[string]struct{}
)

func loadAlgos() {
	cn := crypto.Algo()
	algoList = append(algoList, cn...)
	algoSet = make(map[string]struct{}, len(cn)+len(rxConfigs)+len(cnExtVariants))
	for _, name := range cn {
		algoSet[name] = struct{}{}
	}

	extra := make([]string, 0, len(cnExtVariants)+len(rxConfigs)+len(argon2Variants)+len(yespowerVariants)+3)
	for name := range cnExtVariants {
		extra = append(extra, name)
	}
	for name := range yespowerVariants {
		extra = append(extra, name)
	}
	extra = append(extra, cnGPUAlgo, astrobwtAlgo, grAlgo, kawpowAlgo, verusHashAlgo)
	for name := range argon2Variants {
		extra = append(extra, name)
	}
	for name := range rxConfigs {
		extra = append(extra, name)
	}
	slices.Sort(extra)
	for _, name := range extra {
		if _, ok := algoSet[name]; ok {
			continue
		}
		algoList = append(algoList, name)
		algoSet[name] = struct{}{}
	}
}

// Algo returns the algorithms this package can hash.
func Algo() []string {
	algoOnce.Do(loadAlgos)
	return algoList
}

func Supported(algo string) bool {
	algoOnce.Do(loadAlgos)
	_, ok := algoSet[algo]
	return ok
}

func Test(algo string) bool {
	if _, ok := rxConfigs[algo]; ok {
		return testRandomX(algo)
	}
	if algo == cnGPUAlgo {
		return testCNGPU()
	}
	if algo == astrobwtAlgo {
		return testAstroBWT()
	}
	if algo == grAlgo {
		return testGhostRider()
	}
	if algo == kawpowAlgo {
		return testKawPow()
	}
	if algo == verusHashAlgo {
		return testVerusHash()
	}
	if _, ok := yespowerVariants[algo]; ok {
		return testYespower(algo)
	}
	if _, ok := argon2Variants[algo]; ok {
		return testArgon2(algo)
	}
	if _, ok := cnExtVariants[algo]; ok {
		return testCNExt(algo)
	}
	if !Supported(algo) {
		return false
	}
	return crypto.TestSum(algo)
}

// Sum hashes blob with algo. seed selects the RandomX cache/dataset and is
// unused by CryptoNight. A nil return means the algorithm is unsupported or the
// input is unusable.
func (h *Hasher) Sum(blob []byte, algo string, height uint64, seed []byte) []byte {
	if h == nil {
		return nil
	}
	if _, ok := rxConfigs[algo]; ok {
		if GPUAvailable() && GPUAlgo(algo) {
			if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, -1); ok {
				return out
			}
		}
		return h.sumRandomX(blob, algo, seed)
	}
	if algo == cnGPUAlgo {
		if GPUAvailable() {
			if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, -1); ok {
				return out
			}
		}
		return h.cnExtState(cnGPUMem).sumGPU(blob)
	}
	if algo == astrobwtAlgo {
		if GPUAvailable() && GPUAlgo(algo) {
			if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, -1); ok {
				return out
			}
		}
		return astrobwtSum(blob)
	}
	if algo == grAlgo {
		if GPUAvailable() && GPUAlgo(algo) {
			if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, -1); ok {
				return out
			}
		}
		return h.ghostRiderSum(blob)
	}
	if algo == kawpowAlgo {
		if GPUAvailable() {
			if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, 32); ok {
				return out
			}
		}
		return kawpowSum(blob, height)
	}
	if algo == verusHashAlgo {
		if GPUAvailable() && GPUAlgo(algo) {
			if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, -1); ok {
				return out
			}
		}
		return verusHash(blob)
	}
	if v, ok := yespowerVariants[algo]; ok {
		if GPUAvailable() && GPUAlgo(algo) {
			if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, -1); ok {
				return out
			}
		}
		return yespowerSum(blob, v)
	}
	if _, ok := argon2Variants[algo]; ok {
		if GPUAvailable() && GPUAlgo(algo) {
			if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, -1); ok {
				return out
			}
		}
		return argon2Sum(algo, blob)
	}
	if v, ok := cnExtVariants[algo]; ok {
		if GPUAvailable() && GPUAlgo(algo) {
			if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, -1); ok {
				return out
			}
		}
		return h.cnExtState(v.memBytes).sum(v, blob)
	}
	if _, ok := cnClassicParams[algo]; ok && GPUAvailable() {
		if out, _, ok := h.SumMixBatch(blob, algo, height, seed, 1, -1); ok {
			return out
		}
	}
	if h.cn == nil || !Supported(algo) {
		return nil
	}
	return h.cn.Sum(blob, algo, height)
}

// SumMix is Sum plus the digest some pools need next to the hash. Only KawPow
// reports one (the mix hash); every other algorithm returns a nil mix.
func (h *Hasher) SumMix(blob []byte, algo string, height uint64, seed []byte) ([]byte, []byte) {
	if algo == kawpowAlgo {
		if GPUAvailable() {
			if out, mix, ok := h.SumMixBatch(blob, algo, height, seed, 1, 32); ok {
				return out, mix
			}
		}
		return kawpowSumMix(blob, height)
	}
	return h.Sum(blob, algo, height, seed), nil
}
