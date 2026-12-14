package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	in := `
# comment
A=1
export B = two
C="quoted value"
D='single'
E=
F=has=equals
`
	got, err := parseDotEnv(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"A": "1", "B": "two", "C": "quoted value", "D": "single", "E": "", "F": "has=equals"}
	if len(got) != len(want) {
		t.Fatalf("got %d vars, want %d: %v", len(got), len(want), got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestParseDotEnvErrorHidesValue(t *testing.T) {
	_, err := parseDotEnv(strings.NewReader("supersecretvalue\n"))
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "supersecret") {
		t.Errorf("error leaks line content: %v", err)
	}
}

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("PROBE_TEST_NEW=fromfile\nPROBE_TEST_SET=fromfile\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROBE_TEST_SET", "fromenv")
	t.Setenv("PROBE_TEST_NEW", "")
	os.Unsetenv("PROBE_TEST_NEW")

	warn, err := LoadDotEnv(path)
	if err != nil {
		t.Fatal(err)
	}
	if warn == "" {
		t.Error("expected a permissions warning for mode 0644")
	}
	if got := os.Getenv("PROBE_TEST_NEW"); got != "fromfile" {
		t.Errorf("PROBE_TEST_NEW = %q, want fromfile", got)
	}
	if got := os.Getenv("PROBE_TEST_SET"); got != "fromenv" {
		t.Errorf("PROBE_TEST_SET = %q, want existing env to win", got)
	}

	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if warn, _ := LoadDotEnv(path); warn != "" {
		t.Errorf("unexpected warning for 0600: %s", warn)
	}
}

func TestLoadDotEnvMissingFile(t *testing.T) {
	if _, err := LoadDotEnv(filepath.Join(t.TempDir(), "nope")); err != nil {
		t.Errorf("missing file should not error: %v", err)
	}
}

func TestBlizzardFromEnv(t *testing.T) {
	t.Setenv("BLIZZARD_CLIENT_ID", "id")
	t.Setenv("BLIZZARD_CLIENT_SECRET", "secret")
	t.Setenv("BLIZZARD_REGION", "")
	b, err := BlizzardFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if b.Region != "us" {
		t.Errorf("default region = %q, want us", b.Region)
	}

	t.Setenv("BLIZZARD_REGION", "kr")
	if _, err := BlizzardFromEnv(); err == nil {
		t.Error("expected error for unsupported region")
	}

	t.Setenv("BLIZZARD_REGION", "us")
	t.Setenv("BLIZZARD_CLIENT_SECRET", "")
	if _, err := BlizzardFromEnv(); err == nil || !strings.Contains(err.Error(), "BLIZZARD_CLIENT_SECRET") {
		t.Errorf("expected missing-secret error, got %v", err)
	}
}
