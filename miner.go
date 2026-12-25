package main

import (
	"sync/atomic"
	"time"

	"github.com/esrrhs/gohome/common"
	"github.com/esrrhs/gohome/loggo"
	"github.com/pkg/errors"

	"github.com/esrrhs/go-cpuminer/hash"
)

type poolClient interface {
	hb()
	submit(*JobResult)
	Close()
}

type Miner struct {
	validShares   uint64
	staleShares   uint64
	invalidShares uint64

	exit atomic.Bool

	pool    poolClient
	workers []*Worker
	jobs    chan *Job
	result  chan *JobResult

	stat *Stat
}

func NewMiner(servers []string, algo string, usrname string, password string, thread int, tlsOn bool, tlsSkipVerify bool, protocol string) (*Miner, error) {
	m := &Miner{}

	if usrname == "" {
		return nil, errors.New("miner requires -user wallet address")
	}

	var al *Algorithm
	if algo != "" {
		al = NewAlgorithm(algo)
		if al.id == INVALID {
			return nil, errors.New("Unable to create algo " + algo)
		}
		if al.supportAlgoName() == "" {
			return nil, errors.New("Unable to support algo " + algo)
		}
		if !hash.Test(al.supportAlgoName()) {
			return nil, errors.New("test algo fail " + algo)
		}
	}

	switch protocol {
	case "", "auto", "cryptonote", "bitcoin", "verus", "solo":
	default:
		return nil, errors.New("unknown protocol " + protocol)
	}
	if (protocol == "bitcoin" || protocol == "verus") && al == nil {
		return nil, errors.New("bitcoin stratum requires -algo")
	}
	if protocol == "solo" && len(servers) == 0 {
		return nil, errors.New("solo mode requires -server daemon address")
	}

	m.jobs = make(chan *Job, 16)
	m.result = make(chan *JobResult, 1024)
	m.stat = &Stat{}

	if protocol == "solo" {
		if len(servers) > 1 {
			loggo.Warn("Solo mode uses the first server only, ignoring %v", servers[1:])
		}
		p, err := NewSolo(servers[0], al, usrname, m.jobs, m.stat)
		if err != nil {
			return nil, err
		}
		m.pool = p
	} else {
		create := func(server string, hooks *poolHooks) (poolClient, error) {
			useBitcoin := protocol == "bitcoin" || protocol == "verus"
			if useBitcoin {
				return NewBStratum(server, al, usrname, password, m.jobs, m.stat, tlsOn, tlsSkipVerify, hooks)
			}
			return NewStratum(server, al, usrname, password, m.jobs, m.stat, tlsOn, tlsSkipVerify, hooks)
		}
		pool, err := NewFailover(servers, create)
		if err != nil {
			return nil, err
		}
		m.pool = pool
	}

	if thread <= 0 {
		thread = 1
	}
	m.workers = make([]*Worker, thread)
	for i, _ := range m.workers {
		w := NewWorker(m.result, m.stat)
		m.workers[i] = w
		go func() {
			defer common.CrashLog()
			w.start()
		}()
	}

	go func() {
		defer common.CrashLog()
		m.dispatch()
	}()

	go func() {
		defer common.CrashLog()
		m.commit()
	}()

	return m, nil
}

func (m *Miner) Stop() {
	m.exit.Store(true)
	if m.pool != nil {
		m.pool.Close()
	}
}

func (m *Miner) Run() {
	start := time.Now()
	for !m.exit.Load() {
		if time.Now().Sub(start) > time.Minute {
			elapse := time.Now().Sub(start)
			start = time.Now()
			speed := float32(m.stat.hash) / float32(elapse/time.Second)
			loggo.Info("HashSpeed=%v/s, Job=%v, JobSubmit=%v, JobAccept=%v, JobFail=%v", speed, m.stat.job,
				m.stat.submitJob, m.stat.submitJobOK, m.stat.submitJobFail)
			m.stat.clear()
		}
		m.pool.hb()
		time.Sleep(time.Second)
	}
}

func (m *Miner) commit() {
	for {
		select {
		case data := <-m.result:
			m.pool.submit(data)
		}
	}
}

func (m *Miner) dispatch() {
	for {
		select {
		case j := <-m.jobs:
			if j.algorithm != nil && j.algorithm.family() == RANDOM_X {
				if err := hash.Prepare(j.algorithm.hashName(), j.seed); err != nil {
					loggo.Error("Miner prepare algo=%v fail %v", j.algorithm.name(), err)
					continue
				}
			}
			seq := addNonceSequence()
			non := &Nonce{}
			for _, w := range m.workers {
				w.setJob(j, seq, non)
			}
			loggo.Info("Miner setJob ok id=%v algo=%v height=%v target=%v diff=%v", j.id, j.algorithm.name(), j.height, j.target, j.diff)
		}
	}
}
