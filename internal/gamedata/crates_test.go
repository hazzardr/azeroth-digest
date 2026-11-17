package gamedata

import (
	"strings"
	"testing"
)

func TestCrates(t *testing.T) {
	seen := map[int64]bool{}
	for _, c := range Crates {
		if seen[c.ID] {
			t.Errorf("%s: listed twice", c.Name)
		}
		seen[c.ID] = true
		if !strings.HasPrefix(c.Name, "Waylaid Crate: ") || c.Level < 10 || c.Favor <= 0 || c.Reward <= 0 {
			t.Errorf("%+v: want a Waylaid Crate with a level, Favor and a reward", c)
		}
		if len(c.Options) < 2 {
			t.Errorf("%s: %d options, want at least 2", c.Name, len(c.Options))
		}
		items := map[int64]bool{}
		for _, o := range c.Options {
			if items[o.ItemID] || o.Count <= 0 || o.Name == "" {
				t.Errorf("%s: option %+v repeated or empty", c.Name, o)
			}
			items[o.ItemID] = true
		}
	}
}
