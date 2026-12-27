package main

import (
	"encoding/binary"
	"github.com/esrrhs/gohome/loggo"

	"github.com/esrrhs/go-cpuminer/hash"
	"sync"
	"sync/atomic"
	"time"
)

const (
	kReserveCount = 32768
)

type Worker struct {
	wj     *WorkerJob
	lock   sync.Mutex
	result chan *JobResult
	stat   *Stat
}

func NewWorker(result chan *JobResult, stat *Stat) *Worker {
	w := &Worker{}
	w.result = result
	w.stat = stat
	return w
}

func (w *Worker) start() {

	cy := hash.New()

	for {
		w.lock.Lock()
		wj := w.wj
		w.lock.Unlock()

		// A stale job must not spin: dispatch replaces the pointer with a new
		// sequence, and after Stop there is no new job at all, so the old code
		// burned a core until the process exited.
		if wj == nil || wj.seq != atomic.LoadUint64(&gSequence) {
			time.Sleep(time.Millisecond * 5)
			continue
		}

		for atomic.LoadUint64(&gSequence) == wj.seq {
			job := wj.currentJob()
			algo := job.algorithm.supportAlgoName()

			if batch := hash.GPUBatchSize(algo); batch > 0 && job.size >= 40 {
				n0 := wj.nonce0()
				n1 := wj.nonce1()
				count := batch
				if rem := wj.remainingReserve(); rem < count {
					count = rem
				}
				hashes, mixes, ok := cy.SumMixBatch(wj.blob()[:job.size], algo, job.height, job.seed, count, job.nonceOffset())
				if ok {
					for i := 0; i < count; i++ {
						if !w.nextRound(wj) {
							break
						}
						if atomic.LoadUint64(&gSequence) != wj.seq {
							break
						}
						sum := hashes[i*32 : (i+1)*32]
						if binary.LittleEndian.Uint64(sum[24:]) < job.target {
							var mix []byte
							if mixes != nil {
								mix = mixes[i*32 : (i+1)*32]
							}
							nonce := uint64(n0+uint32(i)) | uint64(n1)<<32
							w.submit(job, nonce, mix, sum)
						}
						atomic.AddUint32(&w.stat.hash, 1)
					}
					continue
				}
			}

			currentJobNonces := wj.nonce0()
			currentJobNonces1 := wj.nonce1()

			sum, mix := cy.SumMix(wj.blob()[0:job.size], algo, job.height, job.seed)

			if !w.nextRound(wj) {
				break
			}
			if len(sum) < 32 {
				continue
			}

			value := binary.LittleEndian.Uint64(sum[24:])
			if value < job.target {
				nonce := uint64(currentJobNonces) | uint64(currentJobNonces1)<<32
				w.submit(job, nonce, mix, sum)
			}

			atomic.AddUint32(&w.stat.hash, 1)
		}

		if atomic.LoadUint64(&gSequence) == wj.seq {
			w.lock.Lock()
			if w.wj == wj {
				w.wj = nil
				loggo.Debug("worker remove job %v", wj.seq)
			}
			w.lock.Unlock()
		}
	}
}

func (w *Worker) nextRound(wj *WorkerJob) bool {
	if !wj.nextRound(kReserveCount, 1) {
		w.done(wj.currentJob())
		return false
	}
	return true
}

func (w *Worker) done(job *Job) {
	loggo.Debug("worker job done %v", job.id)
}

func (w *Worker) submit(job *Job, nonces uint64, mix []byte, hash []byte) {
	loggo.Debug("worker job submit %v %v", job.id, nonces)
	jr := &JobResult{}
	jr.job = job
	jr.nonce = nonces
	// mix may point into a reusable hasher buffer (the GPU batch output), so
	// keep a private copy until the share is submitted.
	if mix != nil {
		jr.mix = append([]byte(nil), mix...)
	}
	copy(jr.hash[:], hash)
	w.result <- jr
}

func (w *Worker) setJob(j *Job, sequence uint64, non *Nonce) {
	wj := &WorkerJob{}
	wj.non = non
	wj.add(j, sequence, kReserveCount)
	w.lock.Lock()
	w.wj = wj
	w.lock.Unlock()
	loggo.Debug("worker add done %v", sequence)
}
