package main

import (
	"fmt"
	"net"
	"strings"
)

type poolAddr struct {
	hostPort string
	host     string
	tls      bool
}

func parsePoolAddr(server string, tlsFlag bool) (poolAddr, error) {
	raw := strings.TrimSpace(server)
	if raw == "" {
		return poolAddr{}, fmt.Errorf("empty pool address")
	}

	useTLS := tlsFlag
	switch {
	case strings.HasPrefix(strings.ToLower(raw), "stratum+ssl://"):
		useTLS = true
		raw = raw[len("stratum+ssl://"):]
	case strings.HasPrefix(strings.ToLower(raw), "stratum+tcp://"):
		useTLS = false
		raw = raw[len("stratum+tcp://"):]
	case strings.Contains(raw, "://"):
		return poolAddr{}, fmt.Errorf("unsupported pool URL %q", server)
	}

	raw = strings.TrimSuffix(raw, "/")
	host, port, err := net.SplitHostPort(raw)
	if err != nil {
		return poolAddr{}, fmt.Errorf("pool address %q: %w", server, err)
	}
	if host == "" || port == "" {
		return poolAddr{}, fmt.Errorf("pool address %q is missing host or port", server)
	}
	return poolAddr{hostPort: net.JoinHostPort(host, port), host: host, tls: useTLS}, nil
}
