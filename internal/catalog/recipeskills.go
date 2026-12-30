package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed recipe_skills.json
var recipeSkillsFile []byte

// yellowAfter is how much skill after learning a recipe it usually turns yellow:
// the median of the 680 recipes whose learning skill the API gives (docs/discovery.md).
const yellowAfter = 20

// EstimatedSkills returns about what skill each recipe takes to learn, by recipe
// ID. Neither the API nor the game client has it for recipes trainers teach. To
// use real numbers, replace recipe_skills.json and drop the subtraction.
func EstimatedSkills() (map[int32]int32, error) {
	var file struct {
		Yellow map[int32]int32 `json:"yellow"`
	}
	if err := json.Unmarshal(recipeSkillsFile, &file); err != nil {
		return nil, fmt.Errorf("parsing recipe skills: %w", err)
	}
	out := make(map[int32]int32, len(file.Yellow))
	for id, yellow := range file.Yellow {
		out[id] = max(1, yellow-yellowAfter)
	}
	return out, nil
}
