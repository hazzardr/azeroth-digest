package gamedata

import (
	_ "embed"
	"encoding/csv"
	"strconv"
	"strings"
	"sync"
)

// skillsCSV is every Forever profession recipe's skill levels, from the game client's data (see skillsgen).
//
//go:embed skills.csv
var skillsCSV string

// Skill is the skill levels of a recipe, from the game client: Yellow is where it stops always giving a skill
// point, and Grey where it stops giving any. The client doesn't record what skill a trainer or pattern needs to
// learn it; that's 25 to 35 points below Yellow.
type Skill struct {
	Yellow, Grey int
}

var skills = sync.OnceValue(func() map[int64]Skill {
	r := csv.NewReader(strings.NewReader(skillsCSV))
	r.Comment = '#'
	rows, err := r.ReadAll()
	if err != nil {
		panic("gamedata: skills.csv: " + err.Error()) // it's embedded, so a test would have caught it
	}
	out := make(map[int64]Skill, len(rows))
	for _, row := range rows[1:] {
		id, _ := strconv.ParseInt(row[0], 10, 64)
		yellow, _ := strconv.Atoi(row[2])
		grey, _ := strconv.Atoi(row[3])
		out[id] = Skill{Yellow: yellow, Grey: grey}
	}
	return out
})

// RecipeSkill is the skill levels of the recipe with the Battle.net recipe ID. ok is false for recipes the game
// client has none for, which aren't learnable.
func RecipeSkill(recipeID int64) (Skill, bool) {
	s, ok := skills()[recipeID]
	return s, ok
}
