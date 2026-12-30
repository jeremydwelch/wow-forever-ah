package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"time"
)

//go:embed cooldowns.json
var cooldownsFile []byte

// Cooldown is how long a crafter waits before making a recipe again. The API
// doesn't have cooldowns, so the list is kept by hand.
type Cooldown struct {
	Minutes int64 `json:"minutes"`
	Shared  bool  `json:"shared"` // the other shared recipes have to wait too
}

// Duration returns the wait. It's 0 for a recipe without a cooldown.
func (c Cooldown) Duration() time.Duration { return time.Duration(c.Minutes) * time.Minute }

// Cooldowns returns the recipes that have a cooldown, by recipe ID.
func Cooldowns() (map[int32]Cooldown, error) {
	var file struct {
		Recipes []struct {
			ID int32 `json:"id"`
			Cooldown
		} `json:"recipes"`
	}
	if err := json.Unmarshal(cooldownsFile, &file); err != nil {
		return nil, fmt.Errorf("parsing cooldowns: %w", err)
	}
	out := make(map[int32]Cooldown, len(file.Recipes))
	for _, r := range file.Recipes {
		out[r.ID] = r.Cooldown
	}
	return out, nil
}
