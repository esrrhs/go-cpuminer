package hash

import (
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	randomx "git.gammaspectra.live/P2Pool/go-randomx/v5"
	"github.com/esrrhs/gohome/loggo"
)

// rxConfigs maps a supported RandomX algorithm name to its VM parameters.
// All names in this map are hashed by the RandomX implementation in this file.
var rxConfigs = map[string]randomx.VMConfig{
	"rx/0":   randomx.VMConfigV1,
	"rx/wow": randomx.VMConfigWOW,
}

// TestKey is the fixed key used by benchmark and test modes. RandomX needs a
// seed, and the miner itself never calls Sum without one because jobs without a
// valid seed_hash are dropped by parseJob.
var TestKey = []byte("test key 000")

var rxLight atomic.Bool

// SetRandomXLight forces RandomX light mode. Light mode hashes the same values
// as full mode but skips the 2 GiB dataset, which is much slower.
func SetRandomXLight(light bool) {
	rxLight.Store(light)
}

type rxVector struct {
	key   []byte
	input []byte
	want  string
}

// rxVectors holds official RandomX vectors, see tests.cpp in tevador/RandomX.
var rxVectors = map[string][]rxVector{
	"rx/0": {
		{key: []byte("test key 000"), input: []byte("This is a test"), want: "639183aae1bf4c9a35884cb46b09cad9175f04efd7684e7262a0ac1c2f0b4e3f"},
		{key: []byte("test key 000"), input: []byte("Lorem ipsum dolor sit amet"), want: "300a0adb47603dedb42228ccb2b211104f4da45af709cd7547cd049e9489c969"},
		{key: []byte("test key 000"), input: []byte("sed do eiusmod tempor incididunt ut labore et dolore magna aliqua"), want: "c36d4ed4191e617309867ed66a443be4075014e2b061bcdaf9ce7b721d2b77a8"},
		{key: []byte("test key 001"), input: []byte("sed do eiusmod tempor incididunt ut labore et dolore magna aliqua"), want: "e9ff4503201c0c2cca26d285c93ae883f9b1d30c9eb240b820756f2d5a7905fc"},
		{key: []byte("test key 001"), input: rxHex("0b0b98bea7e805e0010a2126d287a2a0cc833d312cb786385a7c2f9de69d25537f584a9bc9977b00000000666fd8753bf61a8631f12984e3fd44f4014eca629276817b56f32e9b68bd82f416"), want: "c56414121acda1713c2f2a819d8ae38aed7c80c35c2a769298d34f03833cd5f1"},
	},
	// Vectors from go-randomx, derived from Wownero's RandomWOW configuration.
	"rx/wow": {
		{key: []byte("test key 000"), input: []byte("This is a test"), want: "aad997cb7bca0aa57d9fa6b3175381ece70766f882c5c925912793a9a6c569d9"},
		{key: []byte("test key 000"), input: []byte("Lorem ipsum dolor sit amet"), want: "84f5ba1556e3a81993233dda57352e3a06c8838e8a3a1b4a186c580f818cd3e7"},
		{key: []byte("test key 000"), input: []byte("sed do eiusmod tempor incididunt ut labore et dolore magna aliqua"), want: "228255acd473d5cd1ae6490eed87a383c53a171cfa04e7e1158fbd45cc30719f"},
	},
}

func rxHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// rxEntry is one initialized cache/dataset pair shared by all workers.
type rxEntry struct {
	key     string
	algo    string
	config  randomx.VMConfig
	flags   randomx.Flags
	cache   *randomx.Cache
	dataset *randomx.Dataset
	full    bool
	refs    int
}

func (e *rxEntry) close() {
	if e.dataset != nil {
		_ = e.dataset.Close()
		e.dataset = nil
	}
	if e.cache != nil {
		_ = e.cache.Close()
		e.cache = nil
	}
}

type rxPoolType struct {
	sync.Mutex
	entries map[string]*rxEntry
	current string
}

var rxPool = rxPoolType{entries: make(map[string]*rxEntry)}

func rxKey(algo string, seed []byte, light bool) string {
	return fmt.Sprintf("%s/%v@%x", algo, light, seed)
}

// build creates and initializes an entry, reusing one that already exists.
func (p *rxPoolType) build(algo string, seed []byte, light bool) (*rxEntry, error) {
	config, ok := rxConfigs[algo]
	if !ok {
		return nil, fmt.Errorf("randomx config unknown for %q", algo)
	}
	if len(seed) == 0 {
		return nil, errors.New("randomx requires a seed")
	}

	key := rxKey(algo, seed, light)
	p.Lock()
	if exist, ok := p.entries[key]; ok {
		p.current = exist.key
		p.cleanupLocked()
		p.Unlock()
		return exist, nil
	}
	p.Unlock()

	flags := randomx.GetFlags()
	cache, err := randomx.NewCacheWithConfig(flags, config)
	if err != nil {
		return nil, fmt.Errorf("randomx cache for %s: %w", algo, err)
	}

	start := time.Now()
	cache.Init(seed)
	loggo.Debug("RandomX cache ready algo=%v seed=%x in %v", algo, seed, time.Since(start))

	e := &rxEntry{
		key:    key,
		algo:   algo,
		config: config,
		flags:  flags,
		cache:  cache,
	}

	if !light {
		fullFlags := flags | randomx.RANDOMX_FLAG_FULL_MEM
		dataset, derr := randomx.NewDatasetWithConfig(fullFlags, config)
		if derr != nil {
			loggo.Warn("RandomX full dataset unavailable (%v), falling back to light mode for %v; hashing will be much slower", derr, algo)
		} else {
			start := time.Now()
			dataset.InitDataset(cache, 0, uint64(len(dataset.Memory())))
			loggo.Info("RandomX dataset ready algo=%v in %v", algo, time.Since(start))
			e.dataset = dataset
			e.flags = fullFlags
			e.full = true
		}
	}

	p.Lock()
	if exist, ok := p.entries[e.key]; ok {
		p.Unlock()
		e.close()
		return exist, nil
	}
	p.entries[e.key] = e
	p.current = e.key
	p.cleanupLocked()
	p.Unlock()

	return e, nil
}

// acquire returns an entry with one reference taken and a private VM for the
// caller. The VM shares the read-only cache and dataset.
func (p *rxPoolType) acquire(algo string, seed []byte) (*rxEntry, *randomx.VM, error) {
	light := rxLight.Load()
	key := rxKey(algo, seed, light)

	for {
		p.Lock()
		e, ok := p.entries[key]
		if ok {
			e.refs++
			p.current = key
			p.cleanupLocked()
			p.Unlock()

			vm, err := randomx.NewVMWithConfig(e.flags, e.cache, e.dataset, e.config, true)
			if err != nil {
				p.release(e)
				return nil, nil, fmt.Errorf("randomx vm for %s: %w", algo, err)
			}
			return e, vm, nil
		}
		p.Unlock()

		if _, err := p.build(algo, seed, light); err != nil {
			return nil, nil, err
		}
	}
}

func (p *rxPoolType) release(e *rxEntry) {
	if e == nil {
		return
	}
	p.Lock()
	e.refs--
	if e.refs <= 0 && p.current != e.key {
		delete(p.entries, e.key)
		e.close()
	}
	p.Unlock()
}

// cleanupLocked frees entries that no worker holds and that are not the seed
// the miner just switched to.
func (p *rxPoolType) cleanupLocked() {
	for key, e := range p.entries {
		if key == p.current || e.refs > 0 {
			continue
		}
		delete(p.entries, key)
		e.close()
	}
}

// Prepare builds the cache and dataset for a job before workers receive it.
// For non-RandomX algorithms it does nothing.
func Prepare(algo string, seed []byte) error {
	if _, ok := rxConfigs[algo]; !ok {
		return nil
	}

	light := rxLight.Load()
	key := rxKey(algo, seed, light)

	rxPool.Lock()
	if e, ok := rxPool.entries[key]; ok {
		rxPool.current = e.key
		rxPool.cleanupLocked()
		rxPool.Unlock()
		return nil
	}
	rxPool.Unlock()

	_, err := rxPool.build(algo, seed, light)
	return err
}

func (h *Hasher) sumRandomX(blob []byte, algo string, seed []byte) []byte {
	if len(seed) == 0 {
		loggo.Error("RandomX requires a seed for %v", algo)
		return nil
	}

	key := rxKey(algo, seed, rxLight.Load())
	if h.rxVM == nil || h.rxKey != key {
		entry, vm, err := rxPool.acquire(algo, seed)
		if err != nil {
			loggo.Error("RandomX init fail algo=%v: %v", algo, err)
			return nil
		}
		if h.rxVM != nil {
			_ = h.rxVM.Close()
		}
		if h.rxEntry != nil {
			rxPool.release(h.rxEntry)
		}
		h.rxEntry, h.rxVM, h.rxKey = entry, vm, key
	}

	var out [randomx.RANDOMX_HASH_SIZE]byte
	h.rxVM.CalculateHash(blob, &out)
	return out[:]
}

// randomXVectorHash hashes one vector input in light mode, regardless of the
// miner's current mode, so runtime checks stay cheap.
func randomXVectorHash(algo string, seed, input []byte) []byte {
	e, err := rxPool.build(algo, seed, true)
	if err != nil {
		loggo.Error("RandomX vector init fail algo=%v: %v", algo, err)
		return nil
	}
	vm, err := randomx.NewVMWithConfig(e.flags, e.cache, e.dataset, e.config, true)
	if err != nil {
		loggo.Error("RandomX vector vm fail algo=%v: %v", algo, err)
		return nil
	}
	defer vm.Close()

	var out [randomx.RANDOMX_HASH_SIZE]byte
	vm.CalculateHash(input, &out)
	return out[:]
}

func testRandomX(algo string) bool {
	vectors, ok := rxVectors[algo]
	if !ok {
		return false
	}
	for _, v := range vectors {
		got := randomXVectorHash(algo, v.key, v.input)
		if hex.EncodeToString(got) != v.want {
			return false
		}
	}
	return true
}
