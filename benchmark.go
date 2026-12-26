package main

import (
	"sync/atomic"
	"time"

	"github.com/esrrhs/gohome/loggo"
	"github.com/pkg/errors"

	"github.com/esrrhs/go-cpuminer/hash"
)

type Benchmark struct {
	exit  atomic.Bool
	once  bool
	algos []*Algorithm
}

func NewBenchmark(algo string) (*Benchmark, error) {
	var algos []string
	if algo == "all" {
		algos = hash.Algo()
	} else {
		algos = append(algos, algo)
	}

	b := &Benchmark{once: algo == "all"}

	for _, alname := range algos {
		al := NewAlgorithm(alname)
		if al.id == INVALID {
			return nil, errors.New("Benchmark create algo fail " + alname)
		}
		if al.supportAlgoName() == "" {
			return nil, errors.New("Benchmark support algo fail " + alname)
		}
		if !hash.Test(al.supportAlgoName()) {
			return nil, errors.New("Benchmark test algo fail " + al.supportAlgoName())
		}
		b.algos = append(b.algos, al)
	}

	return b, nil
}

func (b *Benchmark) Stop() {
	b.exit.Store(true)
}

func (b *Benchmark) Run() {
	// 80 bytes: a Bitcoin style block header. CryptoNote blobs are shorter, but
	// GhostRider rejects anything below 80, and every other algorithm only reads
	// the prefix it needs.
	input := make([]byte, 80)
	for i := range input {
		input[i] = byte(i)
	}

	for !b.exit.Load() {
		for _, al := range b.algos {
			name := al.supportAlgoName()
			// A fresh Hasher per algorithm drops the previous one's caches, so
			// running every algorithm in one process does not accumulate five
			// RandomX datasets in memory.
			cy := hash.New()
			// Warm up once outside the timer: RandomX allocates its dataset on
			// the first call, which would otherwise dominate the measurement.
			cy.Sum(input, name, 0, hash.TestKey)
			start := time.Now()
			n := 0
			batch := hash.GPUBatchSize(name)
			for !b.exit.Load() {
				if batch > 0 {
					if _, _, ok := cy.SumMixBatch(input, name, 0, hash.TestKey, batch, hash.GPUNonceOffset(name)); ok {
						n += batch
					} else {
						cy.Sum(input, name, 0, hash.TestKey)
						n++
					}
				} else {
					cy.Sum(input, name, 0, hash.TestKey)
					n++
				}
				if time.Since(start) >= 8*time.Second {
					break
				}
			}
			elapse := time.Since(start).Seconds()
			if elapse <= 0 {
				elapse = 1
			}
			speed := float64(n) / elapse
			loggo.Info("Benchmark Algo=%v HashSpeed=%.2f/s", name, speed)
			if b.exit.Load() {
				break
			}
		}
		if b.once || b.exit.Load() {
			break
		}
	}
}
