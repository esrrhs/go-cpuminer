package main

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestApplyConfigFile(t *testing.T) {
	path := writeConfig(t, `{
		"algo": "cn/0",
		"user": "wallet",
		"server": ["pool-a:1111", "pool-b:2222"],
		"thread": 4,
		"tls": true,
		"loglevel": "debug",
		"protocol": "solo",
		"gpu": true,
		"gpu-device": 1
	}`)

	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	opts := registerFlags(fs)
	if err := fs.Parse([]string{"-algo", "rx/0", "-thread", "2"}); err != nil {
		t.Fatal(err)
	}
	if err := applyConfigFile(fs, path); err != nil {
		t.Fatal(err)
	}

	// Command line values win over the file.
	if *opts.algo != "rx/0" {
		t.Fatalf("algo = %v, want the command line rx/0", *opts.algo)
	}
	if *opts.thread != 2 {
		t.Fatalf("thread = %v, want the command line 2", *opts.thread)
	}
	if *opts.username != "wallet" || *opts.loglevel != "debug" || *opts.protocol != "solo" {
		t.Fatalf("config values not applied: user=%v loglevel=%v protocol=%v",
			*opts.username, *opts.loglevel, *opts.protocol)
	}
	if !*opts.tlsOn {
		t.Fatal("tls from config not applied")
	}
	if !*opts.gpu || *opts.gpuDevice != 1 {
		t.Fatalf("gpu config not applied: gpu=%v device=%v", *opts.gpu, *opts.gpuDevice)
	}
	if want := []string{"pool-a:1111", "pool-b:2222"}; !reflect.DeepEqual(opts.servers.servers, want) {
		t.Fatalf("servers = %v, want %v", opts.servers.servers, want)
	}
}

func TestApplyConfigFileServerString(t *testing.T) {
	path := writeConfig(t, `{"server": "a:1,b:2"}`)

	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	opts := registerFlags(fs)
	if err := fs.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if err := applyConfigFile(fs, path); err != nil {
		t.Fatal(err)
	}
	if want := []string{"a:1", "b:2"}; !reflect.DeepEqual(opts.servers.servers, want) {
		t.Fatalf("servers = %v, want %v", opts.servers.servers, want)
	}
}

// TestApplyConfigFileKeepsCommandLineServers checks that a server list in the
// file does not append to a -server given on the command line.
func TestApplyConfigFileKeepsCommandLineServers(t *testing.T) {
	path := writeConfig(t, `{"server": ["cfg:1"]}`)

	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	opts := registerFlags(fs)
	if err := fs.Parse([]string{"-server", "cli:1"}); err != nil {
		t.Fatal(err)
	}
	if err := applyConfigFile(fs, path); err != nil {
		t.Fatal(err)
	}
	if want := []string{"cli:1"}; !reflect.DeepEqual(opts.servers.servers, want) {
		t.Fatalf("servers = %v, want %v", opts.servers.servers, want)
	}
}

func TestApplyConfigFileErrors(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	registerFlags(fs)

	if err := applyConfigFile(fs, ""); err != nil {
		t.Fatalf("empty path should be a no-op: %v", err)
	}

	bad := writeConfig(t, `{"algo":`)
	if err := applyConfigFile(fs, bad); err == nil {
		t.Fatal("broken JSON should fail")
	}

	unknown := writeConfig(t, `{"algoo": "rx/0"}`)
	if err := applyConfigFile(fs, unknown); err == nil {
		t.Fatal("unknown fields should fail instead of being ignored")
	}

	missing := filepath.Join(t.TempDir(), "nope.json")
	if err := applyConfigFile(fs, missing); err == nil {
		t.Fatal("missing config file should fail")
	}
}
