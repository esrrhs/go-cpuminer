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

	rxEntry *rxEntry
	rxVM    *randomx.VM
	rxKey   string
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
	algoSet = make(map[string]struct{}, len(cn)+len(rxConfigs))
	for _, name := range cn {
		algoSet[name] = struct{}{}
	}

	rx := make([]string, 0, len(rxConfigs))
	for name := range rxConfigs {
		if _, ok := algoSet[name]; ok {
			continue
		}
		rx = append(rx, name)
	}
	slices.Sort(rx)
	for _, name := range rx {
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
		return h.sumRandomX(blob, algo, seed)
	}
	if h.cn == nil || !Supported(algo) {
		return nil
	}
	return h.cn.Sum(blob, algo, height)
}
