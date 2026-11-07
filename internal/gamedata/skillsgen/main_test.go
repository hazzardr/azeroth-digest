package main

import (
	"slices"
	"strings"
	"testing"
)

func TestRecipeSkills(t *testing.T) {
	in := "ID,SkillLine,Spell,TrivialSkillLineRankHigh,TrivialSkillLineRankLow\n" +
		"2368,197,2395,100,65\n" + // a Tailoring recipe
		"2359,197,2963,50,25\n" +
		"69,6,116,0,0\n" + // a mage spell
		"9999,197,1,0,0\n" // Tailoring, with no skill levels
	got, err := recipeSkills(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"2359", "197", "25", "50"}, {"2368", "197", "65", "100"}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("recipeSkills = %v, want %v", got, want)
	}
}
