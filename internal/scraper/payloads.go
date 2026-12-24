package scraper

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// Payloads keeps each fetched API document as a gzip file for a few days,
// so ingest can be replayed after a parsing bug is fixed ("Raw
// payload files" in docs/design/data-model.md). In production Dir is a mounted Cloud Storage bucket.
type Payloads struct {
	Dir     string        // e.g. data/payloads
	Keep    time.Duration // files older than this are deleted by Prune
	NoPrune bool          // something else deletes old files (a bucket's lifecycle rule)
}

// Path is where the document for one fetch is stored:
// Dir/{region}/{house}/{kind}/{fetchedAt}.json.gz.
func (p Payloads) Path(region string, houseID int64, kind auction.Kind, fetchedAt time.Time) string {
	name := fetchedAt.UTC().Format("20060102T150405Z") + ".json.gz"
	return filepath.Join(p.Dir, region, strconv.FormatInt(houseID, 10), kind.String(), name)
}

// Save writes body gzipped to path. It writes a temporary file and renames
// it, so a crash never leaves a half-written payload.
func (p Payloads) Save(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := writeGzip(tmp, body); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// writeGzip writes body to a new gzip file at path.
func writeGzip(path string, body []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	zw := gzip.NewWriter(f)
	_, werr := zw.Write(body)
	return errors.Join(werr, zw.Close(), f.Close())
}

// Prune deletes payload files last modified before now - Keep, and returns
// how many it deleted. A missing Dir is not an error.
func (p Payloads) Prune(now time.Time) (int, error) {
	cutoff := now.Add(-p.Keep)
	deleted := 0
	err := filepath.WalkDir(p.Dir, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == p.Dir {
			return fs.SkipAll
		}
		if err != nil || d.IsDir() {
			return err
		}
		old, err := modifiedBefore(d, cutoff)
		if err != nil || !old {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		deleted++
		return nil
	})
	if err != nil {
		return deleted, fmt.Errorf("pruning payloads: %w", err)
	}
	return deleted, nil
}

// modifiedBefore reports whether the file was last modified before cutoff.
func modifiedBefore(d fs.DirEntry, cutoff time.Time) (bool, error) {
	info, err := d.Info()
	if err != nil {
		return false, err
	}
	return info.ModTime().Before(cutoff), nil
}
