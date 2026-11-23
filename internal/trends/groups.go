package trends

import (
	"bytes"
	"context"
	"fmt"
	"strconv"

	"azeroth-digest/internal/db"
)

// ExportedGroup is a starter group in the addon data file: a kind of trade good or consumable, with the items of
// that kind the export has.
type ExportedGroup struct {
	Name  string
	Items []int64 // by item ID
}

// starterGroups are the starter groups, in the order the addon lists them: the item class and subclass each is.
var starterGroups = []struct {
	name            string
	class, subclass int64
}{
	{"Cloth", 7, 5},
	{"Leather", 7, 6},
	{"Metal & Stone", 7, 7},
	{"Herbs", 7, 9},
	{"Meat", 7, 8},
	{"Elemental", 7, 10},
	{"Enchanting", 7, 12},
	{"Parts", 7, 1},
	{"Other trade goods", 7, 11},
	{"Potions", 0, 1},
	{"Elixirs", 0, 2},
	{"Flasks", 0, 3},
	{"Scrolls", 0, 4},
	{"Food & Drink", 0, 5},
	{"Bandages", 0, 7},
	{"Item enhancements", 0, 6},
	{"Explosives", 0, 0},
	{"Other consumables", 0, 8},
}

// StarterGroups are the addon's starter groups, made of the markets' items: those with history on any of them.
// A group with none of them is left out.
func (a *Analyzer) StarterGroups(ctx context.Context, markets []ExportedMarket) ([]ExportedGroup, error) {
	exported := map[int64]bool{}
	for _, m := range markets {
		for _, it := range m.Items {
			exported[it.ItemID] = true
		}
	}
	type kind struct{ class, subclass int64 }
	classes := map[int64]bool{}
	for _, g := range starterGroups {
		classes[g.class] = true
	}
	ids := make([]int64, 0, len(classes))
	for c := range classes {
		ids = append(ids, c)
	}
	rows, err := db.New(a.DB).ListItemClasses(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("item classes: %w", err)
	}
	byKind := map[kind][]int64{}
	for _, r := range rows { // by item ID
		if exported[r.ItemID] {
			k := kind{r.ItemClassID, r.ItemSubclassID}
			byKind[k] = append(byKind[k], r.ItemID)
		}
	}
	var out []ExportedGroup
	for _, g := range starterGroups {
		if items := byKind[kind{g.class, g.subclass}]; len(items) > 0 {
			out = append(out, ExportedGroup{Name: g.name, Items: items})
		}
	}
	return out, nil
}

// GroupsLua is the groups as the data file's groups field (docs/addon-data.md), for ExportLuaWith's extra;
// nothing for none.
func GroupsLua(groups []ExportedGroup) []byte {
	if len(groups) == 0 {
		return nil
	}
	var b bytes.Buffer
	b.WriteString("  groups = {\n")
	for _, g := range groups {
		fmt.Fprintf(&b, "    { name = %s, items = {", strconv.Quote(g.Name))
		for i, id := range g.Items {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(strconv.FormatInt(id, 10))
		}
		b.WriteString("} },\n")
	}
	b.WriteString("  },\n")
	return b.Bytes()
}
