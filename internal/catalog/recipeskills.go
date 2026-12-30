package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed recipe_skills.json
var recipeSkillsFile []byte

// yellowAfter is how much skill after learning a recipe it usually turns yellow:
// the median of the recipes with a known learning skill (docs/discovery.md).
const yellowAfter = 20

// Skill is what it takes to learn a recipe.
type Skill struct {
	Level     int32 `json:"level"`
	Estimated bool  `json:"estimated"` // worked out from when the recipe turns yellow
}

// RecipeSkills returns the skill it takes to learn each recipe that makes an
// item, by recipe ID. It's an estimate for recipes that no item teaches: only
// trainers know theirs. Recipes with neither are left out.
func RecipeSkills() (map[int32]Skill, error) {
	var file struct {
		Learn  map[int32]int32 `json:"learn"`
		Yellow map[int32]int32 `json:"yellow"`
	}
	if err := json.Unmarshal(recipeSkillsFile, &file); err != nil {
		return nil, fmt.Errorf("parsing recipe skills: %w", err)
	}
	out := make(map[int32]Skill, len(file.Learn)+len(file.Yellow))
	for id, yellow := range file.Yellow {
		out[id] = Skill{Level: max(1, yellow-yellowAfter), Estimated: true}
	}
	for id, level := range file.Learn {
		out[id] = Skill{Level: level}
	}
	return out, nil
}
