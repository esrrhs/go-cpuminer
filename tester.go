package main

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"github.com/esrrhs/gohome/loggo"

	"github.com/esrrhs/go-cpuminer/hash"
	"sync/atomic"
	"time"
)

const (
	TEST_BLOB   = "1010f1c2eb830614c310e956721ef3e47e882d077c2d2f161a9a2ae5567419b4d7b54e40d5800a0000000070b340380900000020123822000000000000000000000000000000000000000000000000000000000000000000000000308f1744ee050000c06891b8c30000000000000000000000000000000000000000000000000000000000000000000000202708d10516000000c78abc7b1600000025b190ff16000000fda372b1170000931ecff705873a888568c0fb25a4a979ca5ca798f2f9994a6266ec197d175eee4398a8d498c4b875f8cbc9147cda00d98bbe60103a293aad30157bd2a51a4fd5b99d52ce015b5ee297c58f79d409ff2b793e08e05a1f94bf76b6013e120db18001"
	TEST_TARGET = "711b0d00"
	TEST_HEIGHT = 835301
)

type Tester struct {
	exit atomic.Bool
	algo *Algorithm
}

func NewTester(alname string) (*Tester, error) {

	t := &Tester{}

	al := NewAlgorithm(alname)
	if al.id == INVALID {
		return nil, errors.New("Tester create algo fail " + alname)
	}
	if al.supportAlgoName() == "" {
		return nil, errors.New("Tester support algo fail " + alname)
	}
	if !hash.Test(al.supportAlgoName()) {
		return nil, errors.New("Tester test algo fail " + al.supportAlgoName())
	}
	t.algo = al

	return t, nil
}

func (t *Tester) Stop() {
	t.exit.Store(true)
}

func (t *Tester) Run() {

	job := &Job{}
	job.algorithm = t.algo
	job.setBlob(TEST_BLOB)
	job.setTarget(TEST_TARGET)
	job.height = TEST_HEIGHT

	non := &Nonce{}

	wj := WorkerJob{}
	wj.non = non
	wj.add(job, 1, kReserveCount)

	done := 0
	n := uint32(0)

	cy := hash.New()

	start := time.Now()

	for !t.exit.Load() {
		job := wj.currentJob()
		algo := job.algorithm.supportAlgoName()

		if batch := hash.GPUBatchSize(algo); batch > 0 && job.size >= 40 {
			n0 := wj.nonce0()
			n1 := wj.nonce1()
			hashes, mixes, ok := cy.SumMixBatch(wj.blob()[:job.size], algo, job.height, hash.TestKey, batch, job.nonceOffset())
			if ok {
				for i := 0; i < batch; i++ {
					if !wj.nextRound(kReserveCount, 1) {
						return
					}
					if t.exit.Load() {
						return
					}
					sum := hashes[i*32 : (i+1)*32]
					if binary.LittleEndian.Uint64(sum[24:]) < job.target {
						nonce := uint64(n0+uint32(i)) | uint64(n1)<<32
						found := append([]byte(nil), wj.blob()[:job.size]...)
						binary.LittleEndian.PutUint64(found[job.nonceOffset():], nonce)
						var mix []byte
						if mixes != nil {
							mix = mixes[i*32 : (i+1)*32]
						}
						loggo.Warn("Tester find hash Algo=%v Nonce=%v Blob=%v Hash=%v Mix=%v Value=%v Target=%v",
							algo, nonce, hex.EncodeToString(found),
							hex.EncodeToString(sum), hex.EncodeToString(mix),
							binary.LittleEndian.Uint64(sum[24:]), job.target)
						done++
					}
					atomic.AddUint32(&n, 1)
				}
				elapse := time.Now().Sub(start)
				if elapse > time.Minute {
					start = time.Now()
					speed := float32(n) / float32(elapse/time.Second)
					n = 0
					loggo.Info("Tester Algo=%v Nonces=%v HashSpeed=%v/s Done=%v", algo, wj.nonce0(), speed, done)
				}
				continue
			}
		}

		currentJobNonces := wj.nonce0()
		sum := cy.Sum(wj.blob()[0:job.size], algo, job.height, hash.TestKey)

		if !wj.nextRound(kReserveCount, 1) {
			break
		}

		if len(sum) < 32 {
			continue
		}
		value := binary.LittleEndian.Uint64(sum[24:])
		if value < job.target {
			loggo.Warn("Tester find hash Algo=%v Nonce=%v Blob=%v Hash=%v Value=%v Target=%v",
				t.algo.supportAlgoName(), currentJobNonces, hex.EncodeToString(wj.blob()[0:job.size]),
				hex.EncodeToString(sum), value, job.target)
			done++
		}

		atomic.AddUint32(&n, 1)

		elapse := time.Now().Sub(start)
		if elapse > time.Minute {
			start = time.Now()
			speed := float32(n) / float32(elapse/time.Second)
			n = 0
			loggo.Info("Tester Algo=%v Nonces=%v HashSpeed=%v/s Done=%v", t.algo.supportAlgoName(), currentJobNonces,
				speed, done)
		}
	}
}
