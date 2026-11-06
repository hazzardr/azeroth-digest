package discord

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"

	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/link"
)

// The schedule modal shows the current schedule, and what Discord sends back on submit reads into the same
// schedule.
func TestScheduleModalRoundTrip(t *testing.T) {
	weekdays := digest.Schedule{Evening: true, Days: 0b0111110}
	modal := scheduleModal(weekdays)
	if len(modal.Components) != 2 {
		t.Fatalf("modal has %d fields, want 2 (how often, days)", len(modal.Components))
	}
	freq := modal.Components[0].(discord.LabelComponent).Component.(discord.RadioGroupComponent)
	if !freq.Options[1].Default || freq.Options[0].Default || freq.Options[2].Default {
		t.Error("the current choice (once at 6 PM) should be the only one selected")
	}
	days := modal.Components[1].(discord.LabelComponent).Component.(discord.CheckboxGroupComponent)
	if days.Options[0].Label != "Monday" || !days.Options[0].Default || days.Options[6].Default {
		t.Error("days should run Monday to Sunday, ticked Monday to Friday only")
	}

	raw := fmt.Sprintf(`{"custom_id":%q,"components":[
		{"type":%d,"id":1,"component":{"type":%d,"id":2,"custom_id":%q,"value":%q}},
		{"type":%d,"id":3,"component":{"type":%d,"id":4,"custom_id":%q,"values":["1","3","5","9","x"]}}]}`,
		saveScheduleID,
		discord.ComponentTypeLabel, discord.ComponentTypeRadioGroup, frequencyField, freqTwice,
		discord.ComponentTypeLabel, discord.ComponentTypeCheckboxGroup, daysField)
	var data discord.ModalSubmitInteractionData
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	got, ok := scheduleFromModal(data)
	want := digest.Schedule{Morning: true, Evening: true, Days: 1<<time.Monday | 1<<time.Wednesday | 1<<time.Friday}
	if !ok || got != want {
		t.Errorf("scheduleFromModal = %+v, %v; want %+v (bad day values skipped)", got, ok, want)
	}

	if _, ok := scheduleFromModal(discord.ModalSubmitInteractionData{}); ok {
		t.Error("an empty submission isn't a schedule")
	}
}

func TestDigestCard(t *testing.T) {
	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	chars := testCharacters(8, 7) // each has Tailoring selected, Skinning, First Aid and Cooking not
	chars = append(chars, link.Character{Name: "Bare", Professions: []link.Profession{{Name: "Mining"}}})

	card := digestCard(slot, chars)
	if card == nil {
		t.Fatal("no card for characters with chosen professions")
	}
	n, text := countComponents(t, card)
	if n > 40 || len([]rune(text)) > 4000 {
		t.Errorf("%d components, %d characters: over Discord's limits", n, len([]rune(text)))
	}
	if !strings.Contains(text, "Friday morning") || !strings.Contains(text, "✅ Tailoring") {
		t.Errorf("card text missing the slot or the chosen profession:\n%s", text)
	}
	if strings.Contains(text, "Skinning") || strings.Contains(text, "Bare") {
		t.Error("the digest lists only chosen professions, and only characters that have one")
	}
	if strings.Count(text, "### ") != maxChoosable {
		t.Errorf("want at most %d characters in the digest", maxChoosable)
	}

	evening := digestCard(slot.Add(9*time.Hour), chars[:1])
	if _, text := countComponents(t, evening); !strings.Contains(text, "Friday evening") {
		t.Errorf("6 PM digest should say evening:\n%s", text)
	}

	if digestCard(slot, []link.Character{{Name: "Bare", Professions: []link.Profession{{Name: "Mining"}}}}) != nil {
		t.Error("no chosen professions should mean no digest")
	}
}
