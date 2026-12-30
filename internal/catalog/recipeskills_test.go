package catalog

import "testing"

func TestEstimatedSkills(t *testing.T) {
	skills, err := EstimatedSkills()
	if err != nil {
		t.Fatal(err)
	}
	for id, skill := range skills {
		if skill < 1 {
			t.Errorf("recipe %d: skill %d", id, skill)
		}
	}
	const truesilver, unknown = 6021, 1 // Truesilver turns yellow at 240
	if got := skills[truesilver]; got != 220 {
		t.Errorf("Truesilver: got %d, want 220", got)
	}
	if got, ok := skills[unknown]; ok {
		t.Errorf("a recipe not in the list: got %d", got)
	}
}
