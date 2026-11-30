package gamedata

import "testing"

func TestWrits(t *testing.T) {
	if len(Writs) != 150 {
		t.Errorf("%d writs, want 150", len(Writs))
	}
	writs, items := map[int64]bool{}, map[int64]bool{}
	tiers := map[string]map[WritTier]int{}
	for _, w := range Writs {
		if writs[w.ID] || items[w.ItemID] {
			t.Errorf("%s: writ or item listed twice", w.Name)
		}
		writs[w.ID], items[w.ItemID] = true, true
		if w.ID < 264011 || w.ID > 264160 || w.Name == "" || w.ItemName == "" || w.Count <= 0 {
			t.Errorf("%+v: want a writ ID, names and a count", w)
		}
		if w.Tier.Rep() <= 0 {
			t.Errorf("%s: tier %v pays no reputation", w.Name, w.Tier)
		}
		if tiers[w.Profession] == nil {
			tiers[w.Profession] = map[WritTier]int{}
		}
		tiers[w.Profession][w.Tier]++
	}
	// Each profession has 9 Journeyman, 12 Expert and 9 Artisan writs.
	for _, p := range []string{"Alchemy", "Blacksmithing", "Engineering", "Leatherworking", "Tailoring"} {
		if got := tiers[p]; got[Journeyman] != 9 || got[Expert] != 12 || got[Artisan] != 9 {
			t.Errorf("%s: %v writs by tier, want 9, 12 and 9", p, got)
		}
	}
	if len(tiers) != 5 {
		t.Errorf("professions = %v, want 5", tiers)
	}
}
