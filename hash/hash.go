package hash

import (
	"github.com/esrrhs/gohome/crypto"
)

// Hasher computes one mining hash. Each worker should own its own Hasher.
type Hasher struct {
	cn *crypto.Crypto
}

func New() *Hasher {
	return &Hasher{cn: crypto.NewCrypto("")}
}

// Algo returns the algorithms this package can hash.
func Algo() []string {
	return crypto.Algo()
}

func Supported(algo string) bool {
	for _, name := range Algo() {
		if name == algo {
			return true
		}
	}
	return false
}

func Test(algo string) bool {
	if !Supported(algo) {
		return false
	}
	return crypto.TestSum(algo)
}

// Sum hashes blob with algo. seed is reserved for algorithms such as RandomX.
// A nil return means the algorithm is unsupported or the input is unusable.
func (h *Hasher) Sum(blob []byte, algo string, height uint64, seed []byte) []byte {
	if h == nil || h.cn == nil || !Supported(algo) {
		return nil
	}
	_ = seed
	return h.cn.Sum(blob, algo, height)
}
