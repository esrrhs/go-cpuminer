package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
)

// fileConfig mirrors the command line flags. Pointer fields distinguish "not
// in the file" from an explicit zero value, so a config file only overrides
// what it actually sets.
type fileConfig struct {
	Type          *string         `json:"type"`
	Algo          *string         `json:"algo"`
	User          *string         `json:"user"`
	Pass          *string         `json:"pass"`
	Server        json.RawMessage `json:"server"`
	Protocol      *string         `json:"protocol"`
	Thread        *int            `json:"thread"`
	TLS           *bool           `json:"tls"`
	TLSSkipVerify *bool           `json:"tls-skip-verify"`
	RXLight       *bool           `json:"rx-light"`
	GPU           *bool           `json:"gpu"`
	GPUDevice     *int            `json:"gpu-device"`
	NoLog         *int            `json:"nolog"`
	NoPrint       *int            `json:"noprint"`
	LogLevel      *string         `json:"loglevel"`
	Profile       *int            `json:"profile"`
	CPUProfile    *string         `json:"cpuprofile"`
	MemProfile    *string         `json:"memprofile"`
}

// applyConfigFile reads a JSON config file and sets every flag it mentions that
// was not given on the command line, so command line values always win.
//
// Example:
//
//	{"algo": "rx/0", "user": "wallet", "server": ["pool-a:3333", "pool-b:3333"], "thread": 4}
//
// A server list may also be a single string, and YAML is not supported: adding
// a parser for it would be a new dependency for a handful of keys.
func applyConfigFile(fs *flag.FlagSet, path string) error {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var cfg fileConfig
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return fmt.Errorf("config %v: %v", path, err)
	}

	explicit := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		explicit[f.Name] = true
	})

	set := func(name string, value string) error {
		if explicit[name] {
			return nil
		}
		return fs.Set(name, value)
	}
	setStr := func(name string, v *string) error {
		if v == nil {
			return nil
		}
		return set(name, *v)
	}
	setInt := func(name string, v *int) error {
		if v == nil {
			return nil
		}
		return set(name, strconv.Itoa(*v))
	}
	setBool := func(name string, v *bool) error {
		if v == nil {
			return nil
		}
		return set(name, strconv.FormatBool(*v))
	}

	for _, err := range []error{
		setStr("type", cfg.Type),
		setStr("algo", cfg.Algo),
		setStr("user", cfg.User),
		setStr("pass", cfg.Pass),
		setStr("protocol", cfg.Protocol),
		setInt("thread", cfg.Thread),
		setBool("tls", cfg.TLS),
		setBool("tls-skip-verify", cfg.TLSSkipVerify),
		setBool("rx-light", cfg.RXLight),
		setBool("gpu", cfg.GPU),
		setInt("gpu-device", cfg.GPUDevice),
		setInt("nolog", cfg.NoLog),
		setInt("noprint", cfg.NoPrint),
		setStr("loglevel", cfg.LogLevel),
		setInt("profile", cfg.Profile),
		setStr("cpuprofile", cfg.CPUProfile),
		setStr("memprofile", cfg.MemProfile),
	} {
		if err != nil {
			return err
		}
	}

	if len(cfg.Server) > 0 && !explicit["server"] {
		servers, err := parseConfigServers(cfg.Server)
		if err != nil {
			return err
		}
		if len(servers) > 0 {
			// Clear whatever default or earlier value the flag holds so a config
			// server list replaces it instead of appending to it.
			if sf, ok := fs.Lookup("server").Value.(*serverFlags); ok {
				sf.servers = nil
			}
			for _, s := range servers {
				if err := fs.Set("server", s); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

// parseConfigServers accepts "host:port" or ["host:port", ...].
func parseConfigServers(raw json.RawMessage) ([]string, error) {
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return splitServers(one), nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		var out []string
		for _, s := range many {
			out = append(out, splitServers(s)...)
		}
		return out, nil
	}
	return nil, errors.New("config server must be a string or an array of strings")
}
