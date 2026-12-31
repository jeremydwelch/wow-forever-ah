package catalog

import (
	"reflect"
	"testing"
)

func TestContainers(t *testing.T) {
	all, err := Containers()
	if err != nil {
		t.Fatal(err)
	}
	for id, c := range all {
		if c.Opened < 1 || c.Coins < 0 || len(c.Items) == 0 && c.Coins == 0 {
			t.Errorf("container %d: %+v can't be right", id, c)
		}
		for _, item := range c.Items {
			if item.Seen < 1 || item.Seen > c.Opened || item.Units < int64(item.Seen) {
				t.Errorf("container %d: %+v can't be right, of %d opened", id, item, c.Opened)
			}
		}
	}
	// A Thick-shelled Clam always has meat, and sometimes a pearl.
	want := Container{Opened: 309, Items: []Content{{ID: 5504, Seen: 309, Units: 309}, {ID: 5498, Seen: 26, Units: 26}, {ID: 5500, Seen: 7, Units: 7}}}
	if got := all[5524]; !reflect.DeepEqual(got, want) {
		t.Errorf("a clam: got %+v, want %+v", got, want)
	}
}
