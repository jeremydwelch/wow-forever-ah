package scraper

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestTargetLogValue(t *testing.T) {
	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("snapshot", "target", regular114)

	want := `"target":{"house":114,"kind":"regular"}`
	if !strings.Contains(buf.String(), want) {
		t.Errorf("log line %s does not contain %s", buf.String(), want)
	}
}
