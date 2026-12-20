package main

import "testing"

func TestParsePoolAddr(t *testing.T) {
	got, err := parsePoolAddr("pool.example:3333", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.hostPort != "pool.example:3333" || got.tls {
		t.Fatalf("plain = %+v", got)
	}

	got, err = parsePoolAddr("stratum+ssl://pool.example:443", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.hostPort != "pool.example:443" || !got.tls || got.host != "pool.example" {
		t.Fatalf("ssl url = %+v", got)
	}

	got, err = parsePoolAddr("stratum+tcp://pool.example:3333", true)
	if err != nil {
		t.Fatal(err)
	}
	if got.tls {
		t.Fatal("stratum+tcp should stay plain even if -tls is set")
	}

	got, err = parsePoolAddr("pool.example:443", true)
	if err != nil || !got.tls {
		t.Fatalf("tls flag = %+v err=%v", got, err)
	}

	if _, err := parsePoolAddr("http://pool.example:80", false); err == nil {
		t.Fatal("expected unsupported scheme error")
	}
	if _, err := parsePoolAddr("pool.example", false); err == nil {
		t.Fatal("expected missing port error")
	}
}
