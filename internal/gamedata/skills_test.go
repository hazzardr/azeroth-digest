package gamedata_test

import (
	"testing"

	"azeroth-digest/internal/gamedata"
)

func TestRecipeSkill(t *testing.T) {
	// Bolt of Linen Cloth and Barbaric Linen Vest, by their Battle.net recipe IDs. Forever's vest is yellow at 65,
	// not Classic Era's 95.
	for id, want := range map[int64]gamedata.Skill{2359: {Yellow: 25, Grey: 50}, 2368: {Yellow: 65, Grey: 100}} {
		if got, ok := gamedata.RecipeSkill(id); !ok || got != want {
			t.Errorf("RecipeSkill(%d) = %+v, %v; want %+v", id, got, ok, want)
		}
	}
	if _, ok := gamedata.RecipeSkill(1); ok {
		t.Error("RecipeSkill(1) should be unknown")
	}
}
