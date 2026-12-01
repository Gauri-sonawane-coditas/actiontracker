// Package config loads the optional JSON configuration file (core
// SP-CORE-18, SP-CORE-19; format and path per CL-03).
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"actiontrack/internal/core/errs"
)

// DefaultMaxFileBytes is the default ingest file-size limit (5 MB).
const DefaultMaxFileBytes int64 = 5 * 1024 * 1024

// DefaultAddressTemplate is the default recipient pattern (D-2).
const DefaultAddressTemplate = "{first}.{last}@{domain}"

// Config holds every supported key; no others exist in v1.
type Config struct {
	EmailDomain          string
	EmailAddressTemplate string
	EmailOverrides       map[string]string
	EmailBodyTemplate    string // reserved; behaviour pending CL-08
	IngestMaxFileBytes   int64
}

// Defaults returns the configuration used when no file is present.
func Defaults() *Config {
	return &Config{
		EmailAddressTemplate: DefaultAddressTemplate,
		EmailOverrides:       map[string]string{},
		IngestMaxFileBytes:   DefaultMaxFileBytes,
	}
}

// DefaultPath returns the default config file path for the current OS.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "actiontrack", "config.json")
}

// ResolvePath applies --config, ACTIONTRACK_CONFIG, then the default.
// explicit is true when the path came from the flag or environment.
func ResolvePath(flagVal string, getenv func(string) string) (path string, explicit bool) {
	if flagVal != "" {
		return flagVal, true
	}
	if v := getenv("ACTIONTRACK_CONFIG"); v != "" {
		return v, true
	}
	return DefaultPath(), false
}

// Load reads the configuration. A missing default file gives defaults; a
// missing explicit file, bad JSON, an unknown key or a wrong type is a usage
// error naming the problem (exit 2).
func Load(path string, explicit bool) (*Config, error) {
	cfg := Defaults()
	if path == "" {
		return cfg, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !explicit {
			return cfg, nil
		}
		return nil, errs.Invalidf("cannot read config file '%s': %v", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var raw map[string]any
	if err := dec.Decode(&raw); err != nil {
		return nil, errs.Invalidf("config file '%s' is not valid JSON: %v", path, err)
	}
	if err := apply(cfg, raw); err != nil {
		return nil, errs.Invalidf("config file '%s': %v", path, err)
	}
	return cfg, nil
}

func apply(cfg *Config, raw map[string]any) error {
	for _, k := range sortedKeys(raw) {
		switch k {
		case "email":
			m, ok := raw[k].(map[string]any)
			if !ok {
				return typeErr("email", "an object")
			}
			for _, ek := range sortedKeys(m) {
				v := m[ek]
				switch ek {
				case "domain":
					s, ok := v.(string)
					if !ok {
						return typeErr("email.domain", "a string")
					}
					cfg.EmailDomain = s
				case "address_template":
					s, ok := v.(string)
					if !ok {
						return typeErr("email.address_template", "a string")
					}
					cfg.EmailAddressTemplate = s
				case "body_template":
					s, ok := v.(string)
					if !ok {
						return typeErr("email.body_template", "a string")
					}
					cfg.EmailBodyTemplate = s
				case "overrides":
					om, ok := v.(map[string]any)
					if !ok {
						return typeErr("email.overrides", "an object of name: address")
					}
					for _, name := range sortedKeys(om) {
						s, ok := om[name].(string)
						if !ok {
							return typeErr("email.overrides."+name, "a string")
						}
						cfg.EmailOverrides[name] = s
					}
				default:
					return fmt.Errorf("unknown key 'email.%s'", ek)
				}
			}
		case "ingest":
			m, ok := raw[k].(map[string]any)
			if !ok {
				return typeErr("ingest", "an object")
			}
			for _, ik := range sortedKeys(m) {
				switch ik {
				case "max_file_bytes":
					n, ok := m[ik].(json.Number)
					if !ok {
						return typeErr("ingest.max_file_bytes", "an integer")
					}
					i, err := n.Int64()
					if err != nil || i < 1 {
						return typeErr("ingest.max_file_bytes", "a positive integer")
					}
					cfg.IngestMaxFileBytes = i
				default:
					return fmt.Errorf("unknown key 'ingest.%s'", ik)
				}
			}
		default:
			return fmt.Errorf("unknown key '%s'", k)
		}
	}
	return nil
}

func typeErr(key, want string) error { return fmt.Errorf("key '%s' must be %s", key, want) }

func sortedKeys(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
