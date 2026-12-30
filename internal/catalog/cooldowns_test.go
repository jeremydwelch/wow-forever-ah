package catalog

import (
	"testing"
	"time"
)

func TestCooldowns(t *testing.T) {
	cooldowns, err := Cooldowns()
	if err != nil {
		t.Fatal(err)
	}
	for id, c := range cooldowns {
		if c.Minutes <= 0 {
			t.Errorf("recipe %d: cooldown of %d minutes", id, c.Minutes)
		}
	}
	const arcanite, truesilver = 9840, 6021
	if got := cooldowns[arcanite]; got.Duration() != 47*time.Hour || !got.Shared {
		t.Errorf("Arcanite: got %+v, want 47 hours, shared", got)
	}
	if got := cooldowns[truesilver]; got.Duration() != time.Hour || got.Shared {
		t.Errorf("Truesilver: got %+v, want its own hour", got)
	}
}
