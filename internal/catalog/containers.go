package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed container_loot.json
var containerLootFile []byte

// Container is what players found in something that opens, such as a clam
// (docs/discovery.md). Most were opened only a few times.
type Container struct {
	Opened int       `json:"opened"` // how many were opened
	Coins  int64     `json:"coins"`  // copper in an average one
	Items  []Content `json:"items"`  // what was in the most first
}

// Content is one item found in a container.
type Content struct {
	ID    int32 `json:"id"`
	Seen  int   `json:"seen"`  // containers that had it
	Units int64 `json:"units"` // how many of it in all
}

// Containers returns what's in each container, by its item ID.
var Containers = sync.OnceValues(func() (map[int32]Container, error) {
	var file struct {
		Containers map[int32]Container `json:"containers"`
	}
	if err := json.Unmarshal(containerLootFile, &file); err != nil {
		return nil, fmt.Errorf("parsing container loot: %w", err)
	}
	return file.Containers, nil
})
