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
	"strings"
	"time"

	"github.com/esrrhs/gohome/common"
	"github.com/esrrhs/gohome/loggo"

	"github.com/esrrhs/go-cpuminer/hash"
)

type Runner interface {
	Stop()
	Run()
}

// serverFlags collects -server values. The flag accepts a comma separated list
// and may also be repeated; both forms append to the same pool list, which the
// miner uses in order for failover. The default is applied in main so that the
// first explicit -server replaces it instead of adding to it.
type serverFlags struct {
	servers []string
}

func (s *serverFlags) String() string {
	return strings.Join(s.servers, ",")
}

func (s *serverFlags) Set(v string) error {
	s.servers = append(s.servers, splitServers(v)...)
	return nil
}

// flagValues holds every command line flag. main registers them through
// registerFlags so tests can build an identical flag set.
type flagValues struct {
	ty, algo, username, password, protocol *string
	servers                                *serverFlags
	thread                                 *int
	tlsOn, tlsSkipVerify, rxLight          *bool
	gpu                                    *bool
	gpuDevice                              *int
	config                                 *string
	nolog, noprint                         *int
	loglevel                               *string
	profile                                *int
	cpuprofile, memprofile                 *string
	showVersion, showVersionLong           *bool
}

func registerFlags(fs *flag.FlagSet) *flagValues {
	v := &flagValues{servers: &serverFlags{}}
	v.ty = fs.String("type", "miner", "miner/benchmark/test")
	v.algo = fs.String("algo", "rx/0", "algo name")
	v.username = fs.String("user", "", "username")
	v.password = fs.String("pass", "x", "password")
	fs.Var(v.servers, "server", "pool server addr, comma separated or repeated for failover")
	v.protocol = fs.String("protocol", "auto", "pool protocol: auto/cryptonote/bitcoin/verus/solo")
	v.thread = fs.Int("thread", 1, "thread num")
	v.tlsOn = fs.Bool("tls", false, "connect to the pool with TLS")
	v.tlsSkipVerify = fs.Bool("tls-skip-verify", false, "skip TLS certificate verification")
	v.rxLight = fs.Bool("rx-light", false, "use RandomX light mode instead of the full dataset")
	v.gpu = fs.Bool("gpu", hash.GPUDefault(), "enable CUDA GPU hashing for supported algorithms (cuda build defaults to on)")
	v.gpuDevice = fs.Int("gpu-device", 0, "CUDA device index")
	v.config = fs.String("config", "", "JSON config file; command line flags take precedence")

	v.nolog = fs.Int("nolog", 0, "write log file")
	v.noprint = fs.Int("noprint", 0, "print stdout")
	v.loglevel = fs.String("loglevel", "info", "log level")
	v.profile = fs.Int("profile", 0, "open profile")
	v.cpuprofile = fs.String("cpuprofile", "", "open cpuprofile")
	v.memprofile = fs.String("memprofile", "", "open memprofile")
	v.showVersion = fs.Bool("v", false, "show version and build info")
	v.showVersionLong = fs.Bool("version", false, "show version and build info")
	return v
}

func main() {

	defer common.CrashLog()

	opts := registerFlags(flag.CommandLine)
	flag.Parse()

	if *opts.showVersion || *opts.showVersionLong {
		fmt.Println("go-cpuminer " + GetVersionInfo())
		return
	}

	if err := applyConfigFile(flag.CommandLine, *opts.config); err != nil {
		fmt.Println("config error:", err)
		return
	}

	level := loggo.LEVEL_INFO
	if loggo.NameToLevel(*opts.loglevel) >= 0 {
		level = loggo.NameToLevel(*opts.loglevel)
	}
	loggo.Ini(loggo.Config{
		Level:     level,
		Prefix:    "gocpuminer",
		MaxDay:    3,
		NoLogFile: *opts.nolog > 0,
		NoPrint:   *opts.noprint > 0,
	})
	loggo.Info("start... (%s)", GetVersionInfo())

	hash.SetRandomXLight(*opts.rxLight)

	if *opts.gpu {
		if err := hash.SetGPU(true, *opts.gpuDevice); err != nil {
			loggo.Warn("CUDA GPU unavailable, hashing on CPU: %v", err)
		} else if hash.GPUAvailable() && *opts.thread > 1 {
			loggo.Info("CUDA GPU is enabled; workers share one GPU and -thread 1 is usually fastest")
		}
	}

	if *opts.profile > 0 {
		go http.ListenAndServe("0.0.0.0:"+strconv.Itoa(*opts.profile), nil)
	}

	if *opts.cpuprofile != "" {
		f, err := os.Create(*opts.cpuprofile)
		if err != nil {
			loggo.Error("Unable to create cpu profile: %v", err)
			return
		}
		pprof.StartCPUProfile(f)
		defer f.Close()
		defer pprof.StopCPUProfile()
	}

	if *opts.memprofile != "" {
		f, err := os.Create(*opts.memprofile)
		if err != nil {
			loggo.Error("Unable to create heap profile: %v", err)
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
	if *opts.ty == "benchmark" {
		b, err := NewBenchmark(*opts.algo)
		if err != nil {
			loggo.Error("Error initializing Benchmark: %v", err)
			return
		}
		r = b
	} else if *opts.ty == "test" {
		t, err := NewTester(*opts.algo)
		if err != nil {
			loggo.Error("Error initializing Benchmark: %v", err)
			return
		}
		r = t
	} else if *opts.ty == "miner" {
		if len(opts.servers.servers) == 0 {
			opts.servers.servers = []string{"pool.supportxmr.com:3333"}
		}
		loggo.Info("pools %v", opts.servers.servers)
		m, err := NewMiner(opts.servers.servers, *opts.algo, *opts.username, *opts.password, *opts.thread, *opts.tlsOn, *opts.tlsSkipVerify, *opts.protocol)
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
