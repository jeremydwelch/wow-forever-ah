package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDefaultVendorItems(t *testing.T) {
	v, err := LoadVendorItems("")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) == 0 {
		t.Fatal("built-in list is empty")
	}
	if it, ok := v.Get(2320); !ok || it.Name != "Coarse Thread" {
		t.Errorf("Get(2320) = %+v, %v; want Coarse Thread", it, ok)
	}
	if _, ok := v.Get(2589); ok {
		t.Error("Linen Cloth (2589) is a drop, not a vendor item")
	}
	if _, ok := v.Get(10940); ok {
		t.Error("Strange Dust (10940) is only sold in limited stock, which a craft can't count on")
	}
}

func TestVendorItemIDs(t *testing.T) {
	const thread, thunderAle, snowball = 2320, 2686, 17202
	for faction, sellsAle := range map[string]bool{"Alliance": true, "Horde": false, "Blackwater": true, "": true} {
		ids, err := VendorItemIDs(faction)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(ids, thread) || slices.Contains(ids, thunderAle) != sellsAle {
			t.Errorf("%q: got %v, want the thread, and Thunder Ale: %v", faction, ids, sellsAle)
		}
		if slices.Contains(ids, snowball) {
			t.Errorf("%q: vendors only sell Snowball during Winter Veil", faction)
		}
	}
}

func TestLoadVendorItemsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vendor.json")
	if err := os.WriteFile(path, []byte(`{"source":"test","items":[{"id":7,"name":"B"},{"id":3,"name":"A"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	v, err := LoadVendorItems(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) != 2 || v.Items[0].ID != 3 {
		t.Errorf("items = %+v, want sorted by id", v.Items)
	}
	if _, ok := v.Get(2320); ok {
		t.Error("a file replaces the built-in list rather than adding to it")
	}
}

func TestParseVendorItemsRejects(t *testing.T) {
	cases := map[string]string{
		"duplicate":     `{"items":[{"id":1,"name":"A"},{"id":1,"name":"B"}]}`,
		"zero id":       `{"items":[{"id":0,"name":"A"}]}`,
		"no name":       `{"items":[{"id":1}]}`,
		"bad faction":   `{"items":[{"id":1,"name":"A","faction":"horde"}]}`,
		"unknown field": `{"items":[{"id":1,"name":"A","price":5}]}`,
		"not json":      `items: []`,
		"no items":      `{"source":"x"}`,
		"null items":    `{"items":null}`,
		"empty items":   `{"items":[]}`,
		"trailing data": `{"items":[{"id":1,"name":"A"}]} {"items":[]}`,
		"stray bracket": `{"items":[{"id":1,"name":"A"}]}]`,
	}
	for name, in := range cases {
		if _, err := ParseVendorItems([]byte(in)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := LoadVendorItems(filepath.Join(t.TempDir(), "missing.json")); err == nil || !strings.Contains(err.Error(), "missing.json") {
		t.Errorf("missing file: got %v", err)
	}
}
