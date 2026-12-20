package main

import (
	"flag"
	"fmt"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"runtime/pprof"
	"strconv"
	"time"

	"github.com/esrrhs/gohome/common"
	"github.com/esrrhs/gohome/loggo"

	"github.com/esrrhs/go-cpuminer/hash"
)

type Runner interface {
	Stop()
	Run()
}

func main() {

	defer common.CrashLog()

	ty := flag.String("type", "miner", "miner/benchmark/test")
	algo := flag.String("algo", "rx/0", "algo name")
	username := flag.String("user", "", "username")
	password := flag.String("pass", "x", "password")
	server := flag.String("server", "pool.supportxmr.com:3333", "pool server addr")
	protocol := flag.String("protocol", "auto", "pool protocol: auto/cryptonote/bitcoin/verus")
	thread := flag.Int("thread", 1, "thread num")
	tlsOn := flag.Bool("tls", false, "connect to the pool with TLS")
	tlsSkipVerify := flag.Bool("tls-skip-verify", false, "skip TLS certificate verification")
	rxLight := flag.Bool("rx-light", false, "use RandomX light mode instead of the full dataset")

	nolog := flag.Int("nolog", 0, "write log file")
	noprint := flag.Int("noprint", 0, "print stdout")
	loglevel := flag.String("loglevel", "info", "log level")
	profile := flag.Int("profile", 0, "open profile")
	cpuprofile := flag.String("cpuprofile", "", "open cpuprofile")
	memprofile := flag.String("memprofile", "", "open memprofile")
	showVersion := flag.Bool("v", false, "show version and build info")
	showVersionLong := flag.Bool("version", false, "show version and build info")

	flag.Parse()

	if *showVersion || *showVersionLong {
		fmt.Println("go-cpuminer " + GetVersionInfo())
		return
	}

	level := loggo.LEVEL_INFO
	if loggo.NameToLevel(*loglevel) >= 0 {
		level = loggo.NameToLevel(*loglevel)
	}
	loggo.Ini(loggo.Config{
		Level:     level,
		Prefix:    "gocpuminer",
		MaxDay:    3,
		NoLogFile: *nolog > 0,
		NoPrint:   *noprint > 0,
	})
	loggo.Info("start... (%s)", GetVersionInfo())

	hash.SetRandomXLight(*rxLight)

	if *profile > 0 {
		go http.ListenAndServe("0.0.0.0:"+strconv.Itoa(*profile), nil)
	}

	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			loggo.Error("Unable to create cpu profile: %v", err)
			return
		}
		pprof.StartCPUProfile(f)
		defer f.Close()
		defer pprof.StopCPUProfile()
	}

	if *memprofile != "" {
		f, err := os.Create(*memprofile)
		if err != nil {
			loggo.Error("Unable to create cpu profile: %v", err)
			return
		}
		timer := time.NewTimer(time.Minute * 20) // 20 minutes
		go func() {
			defer common.CrashLog()
			<-timer.C
			pprof.WriteHeapProfile(f)
			f.Close()
		}()
	}

	var r Runner
	if *ty == "benchmark" {
		b, err := NewBenchmark(*algo)
		if err != nil {
			loggo.Error("Error initializing Benchmark: %v", err)
			return
		}
		r = b
	} else if *ty == "test" {
		t, err := NewTester(*algo)
		if err != nil {
			loggo.Error("Error initializing Benchmark: %v", err)
			return
		}
		r = t
	} else if *ty == "miner" {
		m, err := NewMiner(*server, *algo, *username, *password, *thread, *tlsOn, *tlsSkipVerify, *protocol)
		if err != nil {
			loggo.Error("Error initializing miner: %v", err)
			return
		}
		r = m
	}

	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	go func() {
		defer common.CrashLog()
		<-c
		loggo.Warn("Got Control+C, exiting...")
		r.Stop()
	}()

	r.Run()

	loggo.Info("exit...")
}
