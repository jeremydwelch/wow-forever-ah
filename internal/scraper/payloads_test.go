package scraper

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

func TestPayloadPath(t *testing.T) {
	p := Payloads{Dir: "data/payloads"}
	at := time.Date(2026, 12, 17, 13, 34, 48, 0, time.FixedZone("PST", -8*3600))
	want := filepath.Join("data", "payloads", "us", "114", "commodities", "20261217T213448Z.json.gz")
	if got := p.Path("us", 114, blizzard.KindCommodity, at); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSaveWritesGzip(t *testing.T) {
	p := Payloads{Dir: t.TempDir()}
	path := p.Path("us", 114, blizzard.KindRegular, t0)
	body := []byte(`{"auctions":[]}`)
	if err := p.Save(path, body); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil || string(got) != string(body) {
		t.Errorf("read back %q, %v", got, err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error("temporary file left behind")
	}
}

func TestSaveFailsCleanly(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "us")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil { // a file where a directory must go
		t.Fatal(err)
	}
	p := Payloads{Dir: dir}
	if err := p.Save(p.Path("us", 1, blizzard.KindRegular, t0), []byte("x")); err == nil {
		t.Error("want error")
	}
}

func TestPrune(t *testing.T) {
	p := Payloads{Dir: t.TempDir(), Keep: 7 * 24 * time.Hour}
	now := time.Now()
	old := p.Path("us", 114, blizzard.KindRegular, now.Add(-8*24*time.Hour))
	fresh := p.Path("us", 114, blizzard.KindRegular, now.Add(-time.Hour))
	for path, age := range map[string]time.Duration{old: 8 * 24 * time.Hour, fresh: time.Hour} {
		if err := p.Save(path, []byte("{}")); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := p.Prune(now)
	if err != nil || n != 1 {
		t.Fatalf("deleted %d, %v; want 1", n, err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("old payload kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("fresh payload deleted")
	}
}

func TestPruneMissingDir(t *testing.T) {
	p := Payloads{Dir: filepath.Join(t.TempDir(), "nope"), Keep: time.Hour}
	if n, err := p.Prune(time.Now()); n != 0 || err != nil {
		t.Errorf("got %d, %v; want 0, nil", n, err)
	}
}
