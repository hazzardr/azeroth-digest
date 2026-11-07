package discord

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"

	"azeroth-digest/internal/link"
)

func testCharacters(n, withProfessions int) []link.Character {
	chars := make([]link.Character, n)
	for i := range chars {
		chars[i] = link.Character{
			ID: int64(1000 + i), Name: fmt.Sprintf("Char%d", i), Surname: "Longsurname", Level: 60 - i,
			Class: "Mage", Race: "Orc", Faction: "Horde", ImageURL: "https://render.example/a.jpg",
		}
		if i < withProfessions {
			chars[i].Professions = []link.Profession{
				{ID: 197, Name: "Tailoring", Skill: 300, MaxSkill: 300, Selected: true},
				{ID: 393, Name: "Skinning", Skill: 300, MaxSkill: 300},
				{ID: 129, Name: "First Aid", Skill: 300, MaxSkill: 300, Secondary: true},
				{ID: 185, Name: "Cooking", Skill: 300, MaxSkill: 300, Secondary: true},
			}
		}
	}
	return chars
}

// countComponents counts every component in the marshalled message, nested ones included: Discord allows 40.
func countComponents(t *testing.T, v any) (int, string) {
	t.Helper()
	var (
		components int
		text       string
	)
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var walk func(any)
	walk = func(n any) {
		switch n := n.(type) {
		case map[string]any:
			if _, ok := n["type"]; ok {
				components++
			}
			if c, ok := n["content"].(string); ok {
				text += c
			}
			for _, child := range n {
				walk(child)
			}
		case []any:
			for _, child := range n {
				walk(child)
			}
		}
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	walk(decoded)
	return components, text
}

func TestCharacterCardFitsDiscordLimits(t *testing.T) {
	for _, tt := range []struct{ chars, withProfessions int }{{1, 1}, {8, 1}, {8, 0}, {30, 30}, {50, 2}} {
		t.Run(fmt.Sprintf("%d characters, %d with professions", tt.chars, tt.withProfessions), func(t *testing.T) {
			card := characterCard(welcomeIntro, testCharacters(tt.chars, tt.withProfessions))
			n, text := countComponents(t, card)
			if n > 40 {
				t.Errorf("%d components, Discord allows 40", n)
			}
			if len([]rune(text)) > 4000 {
				t.Errorf("%d characters of text, Discord allows 4000", len([]rune(text)))
			}
			hasButton := strings.Contains(fmt.Sprint(card), chooseProfessionsID)
			if hasButton != (tt.withProfessions > 0) {
				t.Errorf("Choose professions button shown = %v, want %v", hasButton, tt.withProfessions > 0)
			}
			// /link is also where you relink and unlink, so every card offers both.
			if s := fmt.Sprint(card); !strings.Contains(s, relinkID) || !strings.Contains(s, unlinkID) {
				t.Error("the card should have Relink and Unlink buttons")
			}
		})
	}
}

func TestCharacterSectionMarksSelected(t *testing.T) {
	c := testCharacters(1, 1)[0]
	section, ok := characterSection(c).(discord.SectionComponent)
	if !ok {
		t.Fatalf("character with a picture should be a section with a thumbnail, got %T", characterSection(c))
	}
	text := section.Components[0].(discord.TextDisplayComponent).Content
	if !strings.Contains(text, "✅ Tailoring 300/300") || !strings.Contains(text, "▫️ Skinning 300/300") {
		t.Errorf("section text %q should tick Tailoring and not Skinning", text)
	}

	c.ImageURL = ""
	if _, ok := characterSection(c).(discord.TextDisplayComponent); !ok {
		t.Error("character without a picture should be plain text (a section needs an accessory)")
	}
}

func TestProfessionsModalRoundTrip(t *testing.T) {
	chars := testCharacters(8, 7)
	modal := professionsModal(chars)
	if len(modal.Components) != maxChoosable {
		t.Fatalf("modal has %d fields, Discord allows %d", len(modal.Components), maxChoosable)
	}
	label := modal.Components[0].(discord.LabelComponent)
	group := label.Component.(discord.CheckboxGroupComponent)
	if label.Label != "Char0 Longsurname" || group.CustomID != "character:1000" || len(group.Options) != 4 {
		t.Errorf("first field = %q %q with %d options", label.Label, group.CustomID, len(group.Options))
	}
	if !group.Options[0].Default || group.Options[1].Default {
		t.Error("the saved choice (Tailoring) should be ticked, the rest not")
	}
	if group.MinValues == nil || *group.MinValues != 0 {
		t.Error("unticking everything must be allowed")
	}

	// What Discord sends back on submit: the same components with Values filled in.
	submitted := discord.ModalSubmitInteractionData{Components: []discord.LayoutComponent{
		discord.LabelComponent{Component: discord.CheckboxGroupComponent{
			CustomID: "character:1000", Values: []string{"197", "185"},
		}},
		discord.LabelComponent{Component: discord.CheckboxGroupComponent{CustomID: "character:1001"}},
		discord.LabelComponent{Component: discord.CheckboxGroupComponent{CustomID: "character:junk", Values: []string{"1"}}},
	}}
	got := modalChoices(submitted)
	if len(got) != 2 || len(got[1000]) != 2 || got[1000][0] != 197 || len(got[1001]) != 0 {
		t.Errorf("modalChoices = %v, want 1000: [197 185], 1001: [] (cleared), junk skipped", got)
	}
}

// Discord's JSON for a submitted modal decodes into checkbox groups that modalChoices finds.
func TestModalChoicesFromJSON(t *testing.T) {
	raw := fmt.Sprintf(`{"custom_id":%q,"components":[
		{"type":%d,"id":1,"component":{"type":%d,"id":2,"custom_id":"character:5341202","values":["197","393"]}},
		{"type":%d,"id":3,"component":{"type":%d,"id":4,"custom_id":"character:716333","values":[]}}]}`,
		saveProfessionsID,
		discord.ComponentTypeLabel, discord.ComponentTypeCheckboxGroup,
		discord.ComponentTypeLabel, discord.ComponentTypeCheckboxGroup)
	var data discord.ModalSubmitInteractionData
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	got := modalChoices(data)
	if len(got[5341202]) != 2 || got[5341202][1] != 393 {
		t.Errorf("modalChoices = %v, want 5341202: [197 393]", got)
	}
	if ids, ok := got[716333]; !ok || len(ids) != 0 {
		t.Errorf("modalChoices = %v, want 716333 present and cleared", got)
	}
}
