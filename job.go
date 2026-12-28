package main

import (
	"encoding/binary"
	"math"
)

const (
	// kMaxBlobSize leaves room for CryptoNote, RandomX, KawPow, and Verus-sized jobs.
	kMaxBlobSize = 4096
	kMaxSeedSize = 32
)

type Job struct {
	algorithm  *Algorithm
	nicehash   bool
	seed       []byte
	size       int
	clientId   string
	extraNonce string
	id         string
	poolWallet string
	backend    uint
	diff       uint64
	height     uint64
	target     uint64
	blob       [kMaxBlobSize]byte
	noncePos   int
	// verusExtra is the trailing payload a Verus pool appends to the header when
	// it hashes a share; it has to be sent back untouched with every submit.
	verusExtra string
	// verusSoln is the full CompactSize-prefixed 1344-byte solution template for
	// V2_3 PBaaS pools. submitVerus patches the 4-byte nonce into its tail.
	verusSoln string
}

func (j *Job) setBlob(blob string) bool {

	if blob == "" {
		return false
	}

	j.size = len(blob)
	if j.size%2 != 0 {
		return false
	}

	j.size /= 2

	minSize := j.nonceOffset() + j.nonceSize()
	if j.size < minSize || j.size >= kMaxBlobSize {
		return false
	}

	if !fromHexWithBuffer(j.blob[:], blob) {
		return false
	}

	if j.nonce() != 0 && !j.nicehash {
		j.nicehash = true
	}

	return true
}

func (j *Job) setTarget(target string) bool {

	if target == "" {
		return false
	}

	ok, raw := fromHex(target)
	if !ok {
		return false
	}
	size := len(raw)

	if size == 4 {
		j.target = 0xFFFFFFFFFFFFFFFF / (0xFFFFFFFF / uint64(binary.LittleEndian.Uint32(raw)))
	} else if size == 8 {
		j.target = binary.LittleEndian.Uint64(raw)
	} else if size == 32 {
		// KawPow pools send the target as a 32-byte big-endian number. Only the
		// top 64 bits are compared, the same truncation worker.go uses for the
		// hash, so shares above 2^64 difficulty are treated as unreachable.
		j.target = binary.BigEndian.Uint64(raw[:8])
	}

	j.diff = toDiff(j.target)

	return true
}

func (j *Job) setSeedHash(hash string) bool {

	if hash == "" || len(hash) != kMaxSeedSize*2 {
		return false
	}

	ok, seed := fromHex(hash)
	if !ok {
		return false
	}
	j.seed = seed

	return true
}

func (j *Job) nonceOffset() int {
	if j.noncePos > 0 {
		return j.noncePos
	}
	if j.algorithm != nil && j.algorithm.family() == KAWPOW {
		return 32
	}
	return 39
}

func (j *Job) nonceSize() int {
	if j.algorithm.family() == KAWPOW {
		return 8
	}
	return 4
}

func (j *Job) nonce() uint32 {
	return binary.LittleEndian.Uint32(j.blob[j.nonceOffset():])
}

func (j *Job) nonceMask() uint64 {
	if j.nicehash {
		return 0xFFFFFF
	}
	if j.nonceSize() == 8 {
		return math.MaxUint64 >> (len(j.extraNonce) * 4)
	}
	return 0xFFFFFFFF
}
