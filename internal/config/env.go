// Package config loads settings from the environment, optionally seeded from a
// .env file. Error messages never include values, so secrets can't leak into logs.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
)

// LoadDotEnv reads KEY=VALUE lines from path and sets every variable that is
// not already set in the environment (real env vars win). A missing file is
// not an error. The returned warning is non-empty if the file is readable by
// group or others.
func LoadDotEnv(path string) (warning string, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()

	if fi, err := f.Stat(); err == nil && fi.Mode().Perm()&0o077 != 0 {
		warning = fmt.Sprintf("%s is readable by other users (mode %v); run: chmod 600 %s", path, fi.Mode().Perm(), path)
	}

	vars, err := parseDotEnv(f)
	if err != nil {
		return warning, fmt.Errorf("%s: %w", path, err)
	}
	for k, v := range vars {
		if _, ok := os.LookupEnv(k); !ok {
			if err := os.Setenv(k, v); err != nil {
				return warning, fmt.Errorf("setting %s: %w", k, err)
			}
		}
	}
	return warning, nil
}

// parseDotEnv supports blank lines, # comments, an optional "export " prefix
// and values wrapped in matching single or double quotes.
func parseDotEnv(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for line := 1; sc.Scan(); line++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		s = strings.TrimPrefix(s, "export ")
		k, v, ok := strings.Cut(s, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, fmt.Errorf("line %d: expected KEY=VALUE", line)
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out[k] = v
	}
	return out, sc.Err()
}

// Blizzard holds Battle.net API client credentials.
type Blizzard struct {
	ClientID     string
	ClientSecret string
	Region       string // "us" or "eu"
}

// BlizzardFromEnv reads BLIZZARD_CLIENT_ID, BLIZZARD_CLIENT_SECRET and
// BLIZZARD_REGION (default "us").
func BlizzardFromEnv() (Blizzard, error) {
	b := Blizzard{
		ClientID:     os.Getenv("BLIZZARD_CLIENT_ID"),
		ClientSecret: os.Getenv("BLIZZARD_CLIENT_SECRET"),
	}
	var missing []string
	if b.ClientID == "" {
		missing = append(missing, "BLIZZARD_CLIENT_ID")
	}
	if b.ClientSecret == "" {
		missing = append(missing, "BLIZZARD_CLIENT_SECRET")
	}
	if len(missing) > 0 {
		return b, fmt.Errorf("missing %s (set them in .env; see .env.example)", strings.Join(missing, ", "))
	}
	var err error
	b.Region, err = RegionFromEnv()
	return b, err
}

// RegionFromEnv reads BLIZZARD_REGION: "us" (the default) or "eu".
func RegionFromEnv() (string, error) {
	switch r := strings.ToLower(os.Getenv("BLIZZARD_REGION")); r {
	case "":
		return "us", nil
	case "us", "eu":
		return r, nil
	}
	return "", errors.New("BLIZZARD_REGION must be us or eu")
}
