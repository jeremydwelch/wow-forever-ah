package blizzard

import (
	"bytes"
	"encoding/json"
	"net/url"
	"path"
	"sort"
	"strconv"
)

// Entry is an indexed resource: an object with a key.href link, as found in
// Blizzard index documents (ruleset index, auctions index, profession index...).
type Entry struct {
	ID   int64  `json:"id"`
	Name string `json:"name,omitempty"`
	Href string `json:"href"`
}

// Entries returns every object in doc that has a key.href link, sorted by ID.
// The shapes of Forever's index documents aren't documented, so this walks
// the whole document instead of assuming field names. ID comes from "id", or
// failing that from the last numeric path segment of the href. Matched
// objects are not searched further (their nested links are details, not entries).
func Entries(doc []byte) ([]Entry, error) {
	v, err := decode(doc)
	if err != nil {
		return nil, err
	}
	return collect(v), nil
}

// EntriesUnder is like Entries but only searches inside the first value found
// under a field named field (at any depth).
func EntriesUnder(doc []byte, field string) ([]Entry, error) {
	v, err := decode(doc)
	if err != nil {
		return nil, err
	}
	child, ok := find(v, field)
	if !ok {
		return nil, nil
	}
	return collect(child), nil
}

func decode(doc []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var v any
	err := dec.Decode(&v)
	return v, err
}

func collect(v any) []Entry {
	var out []Entry
	walk(v, &out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func walk(v any, out *[]Entry) {
	switch t := v.(type) {
	case []any:
		for _, e := range t {
			walk(e, out)
		}
	case map[string]any:
		if e, ok := entryOf(t); ok {
			*out = append(*out, e)
			return
		}
		for _, child := range t {
			walk(child, out)
		}
	}
}

func entryOf(m map[string]any) (Entry, bool) {
	key, ok := m["key"].(map[string]any)
	if !ok {
		return Entry{}, false
	}
	href, ok := key["href"].(string)
	if !ok {
		return Entry{}, false
	}
	e := Entry{Href: href, Name: Localized(m["name"])}
	if n, ok := m["id"].(json.Number); ok {
		e.ID, _ = n.Int64()
	}
	if e.ID == 0 {
		e.ID = idFromHref(href)
	}
	return e, true
}

func find(v any, field string) (any, bool) {
	switch t := v.(type) {
	case []any:
		for _, e := range t {
			if r, ok := find(e, field); ok {
				return r, true
			}
		}
	case map[string]any:
		if r, ok := t[field]; ok {
			return r, true
		}
		for _, child := range t {
			if r, ok := find(child, field); ok {
				return r, true
			}
		}
	}
	return nil, false
}

// Localized returns a name that may be a plain string (when a locale is
// requested) or a map of locale -> string, preferring en_US.
func Localized(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		if s, ok := t["en_US"].(string); ok {
			return s
		}
	}
	return ""
}

func idFromHref(href string) int64 {
	u, err := url.Parse(href)
	if err != nil {
		return 0
	}
	id, err := strconv.ParseInt(path.Base(u.Path), 10, 64)
	if err != nil {
		return 0
	}
	return id
}
