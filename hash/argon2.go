package hash

import (
	"encoding/hex"

	"golang.org/x/crypto/argon2"
)

// argon2Params follows xmrig's argon2id_hash_raw_ex calls: time, memory (KiB)
// and lanes. The pool blob is used as both password and salt (first 16 bytes).
type argon2Params struct {
	time    uint32
	memory  uint32
	threads uint8
}

var argon2Variants = map[string]argon2Params{
	"argon2/chukwa":   {time: 3, memory: 512, threads: 1},
	"argon2/chukwav2": {time: 4, memory: 1024, threads: 1},
	"argon2/wrkz":     {time: 4, memory: 256, threads: 1},
}

var argon2Vectors = map[string]string{
	"argon2/chukwa":   "c158a105ae75c7561cfd029083a47a87653d51f914128e21c1971d8b10c49034",
	"argon2/chukwav2": "77cf6958b3536e1f9f0d1ea165f22811ca7bc487ea9f52030b5050c17fcdd8f5",
	"argon2/wrkz":     "35e083d4b9c64c2a68820a431f61311998a8cd1864dba4077e25b7f121d54bd1",
}

func argon2Sum(algo string, blob []byte) []byte {
	p, ok := argon2Variants[algo]
	if !ok || len(blob) < 16 {
		return nil
	}
	return argon2.IDKey(blob, blob[:16], p.time, p.memory, p.threads, 32)
}

func testArgon2(algo string) bool {
	want, ok := argon2Vectors[algo]
	if !ok {
		return false
	}
	return hex.EncodeToString(argon2Sum(algo, cnTestInput)) == want
}
