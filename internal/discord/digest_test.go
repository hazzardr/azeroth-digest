package discord

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"

	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/trends"
)

// fullReport has the most a digest shows: five crafts and five materials, each with every comparison.
func fullReport() trends.Report {
	r := trends.Report{Market: trends.Markets[0], Followed: true, History: true, Crafting: true, Gathering: true}
	var s trends.Series
	for w := trends.Now; w <= trends.Month; w++ {
		s[w] = trends.Stat{Price: 1200 + int64(w)*100, Supply: 1234.4, OK: true}
	}
	for i := range trends.TopN {
		c := trends.Craft{
			Recipe: "Heavy Woolen Gloves", Profession: "Tailoring", Item: "Heavy Woolen Gloves of the Longest Name",
			ItemID: int64(100000 + i),
			Makes:  1, Sell: 12345, Cost: 6789, Made: []string{"Bolt of Woolen Cloth", "Bolt of Linen Cloth"},
		}
		if i == 0 {
			c.Makes = 2
		}
		for w := trends.Now; w <= trends.Month; w++ {
			c.Profit[w], c.ProfitOK[w] = 5556-int64(w)*40, true
		}
		r.Crafts = append(r.Crafts, c)
		if i < trends.LearnTopN {
			r.Learnable = append(r.Learnable, c)
		}
		r.Materials = append(r.Materials, trends.Material{
			ItemID: int64(200000 + i), Item: "Perfect Deviate Scale", Profession: "Skinning", Series: s,
		})
	}
	return r
}

func TestDigestCard(t *testing.T) {
	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	chars := testCharacters(8, 7) // each has Tailoring selected
	chars = append(chars, link.Character{Name: "Bare", Professions: []link.Profession{{Name: "Mining"}}})

	// Every item with an icon, at the longest an emoji's markup gets.
	icons := map[int64]string{}
	for _, id := range reportItems(fullReport()) {
		icons[id] = fmt.Sprintf("<:item_%d:1234567890123456789>", id)
	}
	card := digestCard(slot, chars, fullReport(), icons)
	if card == nil {
		t.Fatal("no card for characters with chosen professions")
	}
	n, text := countComponents(t, card)
	if n > 40 || len([]rune(text)) > 4000 {
		t.Errorf("%d components, %d characters: over Discord's limits", n, len([]rune(text)))
	}
	for _, want := range []string{
		"Friday morning", "PvP Horde auction house", "Char0 Longsurname · Tailoring", "### 🧵 Your crafts",
		"### 📜 Recipes worth learning",
		"Profit **55s 56c** per craft (makes 2) · 📈 40c vs yesterday · 📈 80c vs 7 days · 📈 1s 20c vs 30 days",
		"making your own Bolt of Woolen Cloth and Bolt of Linen Cloth", "### ⛏️ Worth farming",
		"**1. <:item_100000:1234567890123456789> Heavy Woolen Gloves of the Longest Name** · Tailoring",
		"**5. <:item_200004:1234567890123456789> Perfect Deviate Scale** · Skinning",
		"**12s** each · 📉 8% vs yesterday · 📉 14% vs 7 days · 📉 20% vs 30 days", "1,234 listed · → 0% vs 30 days",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("card text missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Bare") || strings.Count(text, "-# Char") != maxChoosable {
		t.Errorf("the digest names up to %d characters with chosen professions:\n%s", maxChoosable, text)
	}

	evening := DigestText(slot.Add(9*time.Hour), chars[:1], fullReport())
	if !strings.Contains(evening, "Friday evening") ||
		!strings.Contains(evening, "**1. [Heavy Woolen Gloves of the Longest Name](<"+wowheadItem+"100000>)**") {
		t.Errorf("6 PM digest should say evening, and link items without icons when there are none:\n%s", evening)
	}
	bare := []link.Character{{Name: "Bare", Professions: []link.Profession{{Name: "Mining"}}}}
	if digestCard(slot, bare, fullReport(), nil) != nil {
		t.Error("no chosen professions should mean no digest")
	}
}

// TestDigestCardFitsDiscordsLimit: items link to Wowhead, and drop the links, then the icons, rather than go past
// Discord's text limit.
func TestDigestCardFitsDiscordsLimit(t *testing.T) {
	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	icons := func(r trends.Report, mention string) map[int64]string {
		m := map[int64]string{}
		for _, id := range reportItems(r) {
			m[id] = fmt.Sprintf(mention, id)
		}
		return m
	}
	short := trends.Report{Market: trends.Markets[0], Followed: true, History: true, Crafting: true,
		Crafts: fullReport().Crafts[:1]}
	short.Crafts[0].Item = "Linen Bag"
	huge := "<:item_%d:1234567890123456789>" + strings.Repeat("x", 200) // no real emoji is this long
	tests := []struct {
		name        string
		chars       int
		report      trends.Report
		mention     string
		want, avoid string
	}{
		{"short digest: icon and link", 1, short, "<:item_%d:1>",
			"**1. <:item_100000:1> [Linen Bag](<https://www.wowhead.com/forever/item=100000>)**", "⚠️"},
		{"longest digest with icons: icons only", 8, fullReport(), "<:item_%d:1234567890123456789>",
			"**1. <:item_100000:1234567890123456789> Heavy Woolen Gloves of the Longest Name**", "wowhead.com"},
		{"too long even then: neither", 8, fullReport(), huge,
			"**1. Heavy Woolen Gloves of the Longest Name**", "<:item_"},
	}
	notes := []string{"", "with item links, so they're left out", "with item links and icons, so they're left out"}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			card := digestCard(slot, testCharacters(tt.chars, 7), tt.report, icons(tt.report, tt.mention))
			text := strings.Join(cardTexts(card), "")
			if n := cardTextLen(card); n > maxCardText {
				t.Errorf("%d characters, over Discord's %d", n, maxCardText)
			}
			if !strings.Contains(text, tt.want) || (tt.avoid != "" && strings.Contains(text, tt.avoid)) {
				t.Errorf("want %q and no %q in:\n%s", tt.want, tt.avoid, text)
			}
			// The note is under the header, before the first list.
			note := strings.Index(text, "⚠️ This is too long for Discord")
			if (notes[i] == "") != (note < 0) || !strings.Contains(text, notes[i]) ||
				note > strings.Index(text, "###") {
				t.Errorf("want the note %q under the header:\n%s", notes[i], text)
			}
		})
	}
}

func TestDigestCardEmptyStates(t *testing.T) {
	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	chars := testCharacters(1, 1)
	tests := []struct {
		name   string
		report trends.Report
		want   string
	}{
		{"no followed market", trends.Report{Unfollowed: []string{"Normal Alliance"}},
			"Trends cover the PvP Horde auction house for now, and your digest characters are on Normal Alliance."},
		{"ruleset not read yet", trends.Report{}, "realm type hasn't been read"},
		{"no history yet", trends.Report{Market: trends.Markets[0], Followed: true}, "Not enough auction house history"},
		{"nothing profitable", trends.Report{Market: trends.Markets[0], Followed: true, History: true, Crafting: true},
			"Nothing you craft sells for more than its materials"},
		{"recipes not fetched yet", trends.Report{Market: trends.Markets[0], Followed: true, History: true,
			Pending: true}, "Your recipes are still being looked up from Battle.net"},
		{"some recipes not fetched yet", trends.Report{Market: trends.Markets[0], Followed: true, History: true,
			Crafting: true, Pending: true}, "Some of your recipes are still being looked up"},
		{"nothing crafted or gathered", trends.Report{Market: trends.Markets[0], Followed: true, History: true},
			"None of your chosen professions crafts or gathers"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := DigestText(slot, chars, tt.report)
			if !strings.Contains(text, tt.want) {
				t.Errorf("digest missing %q:\n%s", tt.want, text)
			}
			if tt.report.Pending && strings.Contains(text, "None of your chosen professions") {
				t.Errorf("digest with recipes pending says nothing is crafted:\n%s", text)
			}
		})
	}
}

// The Details dropdown has each item once: fullReport lists its first crafts again as learnable, and Discord
// rejects a dropdown with the same value twice (COMPONENT_OPTION_VALUE_DUPLICATED).
func TestDetailsRowListsEachItemOnce(t *testing.T) {
	r := fullReport()
	row, ok := detailsRow(r, nil)
	if !ok {
		t.Fatal("no Details dropdown for a full report")
	}
	menu, ok := row.Components[0].(discord.StringSelectMenuComponent)
	if !ok {
		t.Fatalf("Details row holds %T, want a string select menu", row.Components[0])
	}
	seen := map[string]bool{}
	for _, o := range menu.Options {
		if seen[o.Value] {
			t.Errorf("Details dropdown has %q twice", o.Value)
		}
		seen[o.Value] = true
	}
	if want := len(r.Crafts) + len(r.Materials); len(menu.Options) != want {
		t.Errorf("Details dropdown has %d options, want %d (each craft and material once)", len(menu.Options), want)
	}
	if menu.Options[0].Description != "Your craft · Tailoring" {
		t.Errorf("first option = %+v, want the craft the user knows, not the learnable recipe", menu.Options[0])
	}
}
