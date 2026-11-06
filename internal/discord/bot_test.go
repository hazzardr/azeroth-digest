package discord

import (
	"slices"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"

	"azeroth-digest/internal/link"
)

// Every command must be installable to a user account and usable only in the bot's DM. A command without these
// fields would default to server install and every context.
func TestCommandsAreDMOnly(t *testing.T) {
	for _, cmd := range commandList(nil) {
		slash, ok := cmd.Metadata.(discord.SlashCommandCreate)
		if !ok {
			t.Errorf("%s: unexpected command type %T; extend this test for it", cmd.Path, cmd.Metadata)
			continue
		}
		if !slices.Equal(slash.IntegrationTypes, userInstall) {
			t.Errorf("%s: integration types %v, want user install only", cmd.Path, slash.IntegrationTypes)
		}
		if !slices.Equal(slash.Contexts, botDMOnly) {
			t.Errorf("%s: contexts %v, want bot DM only", cmd.Path, slash.Contexts)
		}
	}
}

func TestFormatCharactersFitsInOneMessage(t *testing.T) {
	chars := make([]link.Character, 200)
	for i := range chars {
		chars[i] = link.Character{
			Name: "Shuggie", Surname: "Nite", Level: 15, Faction: "Horde", Race: "Orc", Class: "Mage",
			Professions: []link.Profession{{Name: "Tailoring", Skill: 40, MaxSkill: 75}},
		}
	}
	got := formatCharacters(chars)
	if len(got) > maxMessage || !strings.Contains(got, "more") {
		t.Errorf("200 characters: %d bytes, want at most %d ending in a count of the rest", len(got), maxMessage)
	}
	if one := formatCharacters(chars[:1]); one != "**Shuggie Nite**: level 15 Horde Orc Mage\n-# Tailoring 40/75" {
		t.Errorf("one character = %q", one)
	}
}
