package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed recipe_skills.json
var recipeSkillsFile []byte

//go:embed trainer_skills.json
var trainerSkillsFile []byte

// yellowAfter is how much skill after learning a recipe it usually turns yellow:
// the median of the recipes with a known learning skill (docs/discovery.md).
const yellowAfter = 20

// Skill is what it takes to learn a recipe.
type Skill struct {
	Level     int32 `json:"level"`
	Estimated bool  `json:"estimated"` // worked out from when the recipe turns yellow
}

// RecipeSkills returns the skill it takes to learn each recipe that makes an
// item, by recipe ID: what the item or the trainer that teaches it asks, the
// lower one if both do. It's an estimate for recipes we know neither for, and
// recipes with no estimate either are left out.
func RecipeSkills() (map[int32]Skill, error) {
	var items struct {
		Learn  map[int32]int32 `json:"learn"`
		Yellow map[int32]int32 `json:"yellow"`
	}
	if err := json.Unmarshal(recipeSkillsFile, &items); err != nil {
		return nil, fmt.Errorf("parsing recipe skills: %w", err)
	}
	var trainers struct {
		Trainer map[int32]int32 `json:"trainer"`
	}
	if err := json.Unmarshal(trainerSkillsFile, &trainers); err != nil {
		return nil, fmt.Errorf("parsing trainer skills: %w", err)
	}
	out := make(map[int32]Skill, len(items.Learn)+len(items.Yellow))
	for id, yellow := range items.Yellow {
		out[id] = Skill{Level: max(1, yellow-yellowAfter), Estimated: true}
	}
	for id, level := range trainers.Trainer {
		out[id] = Skill{Level: level}
	}
	for id, level := range items.Learn {
		if known, ok := out[id]; ok && !known.Estimated {
			level = min(level, known.Level)
		}
		out[id] = Skill{Level: level}
	}
	return out, nil
}
