// Package catalog holds static game data types (items, professions,
// recipes) and the vendor item list, shared by the catalog service, the
// analyzer and the API.
package catalog

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
)

//go:embed vendor_items.json
var defaultVendorItems []byte

// VendorItem is a recipe reagent that vendors sell in unlimited stock. The API
// gives every item a purchase_price but doesn't say which items vendors
// actually stock, so the list is made from what EG Link's players saw
// (docs/discovery.md). Prices still come from the API.
type VendorItem struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Faction string `json:"faction,omitempty"` // Alliance or Horde, if every vendor seen selling it is on that side
}

// VendorItems is a validated vendor item list.
type VendorItems struct {
	Source string       `json:"source"`
	Items  []VendorItem `json:"items"`
	byID   map[int64]VendorItem
}

// LoadVendorItems reads the list from path, or the built-in default
// (vendor_items.json, compiled in) when path is empty.
func LoadVendorItems(path string) (*VendorItems, error) {
	if path == "" {
		return ParseVendorItems(defaultVendorItems)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, err := ParseVendorItems(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

// VendorItemIDs returns the items in the built-in list that the players of a
// house with this faction can buy. Both sides trade at Blackwater, so only
// Alliance and Horde leave out the other side's.
func VendorItemIDs(faction string) ([]int32, error) {
	list, err := LoadVendorItems("")
	if err != nil {
		return nil, err
	}
	ids := make([]int32, 0, len(list.Items))
	for _, it := range list.Items {
		if !otherSide(it.Faction, faction) {
			ids = append(ids, int32(it.ID)) //nolint:gosec // the list is compiled in, and its IDs are small
		}
	}
	return ids, nil
}

func otherSide(vendor, house string) bool {
	return vendor == "Alliance" && house == "Horde" || vendor == "Horde" && house == "Alliance"
}

// ParseVendorItems decodes and validates a vendor item list: the list must be
// non-empty (a replacement file that's empty would silently turn off vendor
// pricing), IDs positive and unique, names non-empty, and unknown fields or
// trailing data are rejected so typos don't silently drop data.
func ParseVendorItems(b []byte) (*VendorItems, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var v VendorItems
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("parsing vendor items: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("parsing vendor items: unexpected data after the JSON object")
	}
	if len(v.Items) == 0 {
		return nil, fmt.Errorf("vendor item list has no items")
	}
	v.byID = make(map[int64]VendorItem, len(v.Items))
	for i, it := range v.Items {
		switch {
		case it.ID <= 0:
			return nil, fmt.Errorf("vendor item %d: id must be positive", i)
		case it.Name == "":
			return nil, fmt.Errorf("vendor item %d (id %d): name is required", i, it.ID)
		case it.Faction != "" && it.Faction != "Alliance" && it.Faction != "Horde":
			return nil, fmt.Errorf("vendor item %d (id %d): unknown faction %q", i, it.ID, it.Faction)
		}
		if _, dup := v.byID[it.ID]; dup {
			return nil, fmt.Errorf("vendor item %d: duplicate id %d", i, it.ID)
		}
		v.byID[it.ID] = it
	}
	sort.Slice(v.Items, func(i, j int) bool { return v.Items[i].ID < v.Items[j].ID })
	return &v, nil
}

// Get returns the entry for id, if vendors sell it.
func (v *VendorItems) Get(id int64) (VendorItem, bool) {
	it, ok := v.byID[id]
	return it, ok
}
