package main

import "time"

type JobResult struct {
	job    *Job
	nonce  uint64
	hash   [32]byte
	mix    []byte // KawPow mix hash, nil for other algorithms
	submit time.Time
}
