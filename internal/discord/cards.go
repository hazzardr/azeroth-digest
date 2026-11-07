package discord

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/disgoorg/disgo/discord"

	"azeroth-digest/internal/link"
)

// Discord's limits that the cards and the modal work within.
const (
	// maxChoosable is how many characters the preferences modal can hold: a modal takes at most 5 components.
	maxChoosable = 5
	// maxListed caps the names in the "also linked" line, keeping the card well under 4000 characters of text.
	maxListed = 20
)

// Custom IDs for the digest preference components.
const (
	chooseProfessionsID = "/digest/choose"
	relinkID            = "/link/relink"
	unlinkID            = "/link/unlink"
	confirmUnlinkID     = "/link/unlink/confirm"
	saveProfessionsID   = "/digest/save"
	// characterFieldPrefix + character ID names each character's checkbox group in the modal.
	characterFieldPrefix = "character:"
)

// choosable is the characters that can be picked for the digest: those with a profession, highest level first,
// at most maxChoosable.
func choosable(chars []link.Character) ([]link.Character, []link.Character) {
	var picked, rest []link.Character
	for _, c := range chars {
		if len(c.Professions) > 0 && len(picked) < maxChoosable {
			picked = append(picked, c)
		} else {
			rest = append(rest, c)
		}
	}
	return picked, rest
}

// characterCard is the message listing a user's characters with a button to choose digest professions. intro
// is markdown shown at the top, starting with a heading.
func characterCard(intro string, chars []link.Character) []discord.LayoutComponent {
	picked, rest := choosable(chars)
	parts := []discord.ContainerSubComponent{discord.NewTextDisplay(intro), discord.NewLargeSeparator()}
	for i, c := range picked {
		if i > 0 {
			parts = append(parts, discord.NewSmallSeparator())
		}
		parts = append(parts, characterSection(c))
	}

	if len(rest) > 0 {
		if len(picked) > 0 {
			parts = append(parts, discord.NewSmallSeparator())
		}
		parts = append(parts, discord.NewTextDisplay(alsoLinked(rest)))
	}

	parts = append(parts, discord.NewLargeSeparator())
	relink := discord.NewSecondaryButton("Relink", relinkID).WithEmoji(discord.ComponentEmoji{Name: "🔄"})
	unlink := discord.NewDangerButton("Unlink", unlinkID)
	if len(picked) == 0 {
		parts = append(parts,
			discord.NewTextDisplay("None of your characters has learned a profession yet. "+
				"Learn one in game, then relink."),
			discord.NewActionRow(relink, unlink))
	} else {
		parts = append(parts,
			discord.NewTextDisplay("-# ✅ marks the professions in your digest. "+
				"Relink to pick up a new character."),
			discord.NewActionRow(
				discord.NewPrimaryButton("Choose professions", chooseProfessionsID).
					WithEmoji(discord.ComponentEmoji{Name: "📜"}),
				relink, unlink))
	}
	return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
}

// characterSection is one character: name, level and class, and professions, with their portrait beside it.
func characterSection(c link.Character) discord.ContainerSubComponent {
	var profs []string
	for _, p := range c.Professions {
		mark := "▫️"
		if p.Selected {
			mark = "✅"
		}
		profs = append(profs, fmt.Sprintf("%s %s %d/%d", mark, p.Name, p.Skill, p.MaxSkill))
	}
	text := discord.NewTextDisplay(fmt.Sprintf("### %s\nLevel %d %s %s %s\n%s",
		fullName(c), c.Level, c.Faction, c.Race, c.Class, strings.Join(profs, "\n")))
	if c.ImageURL == "" {
		return text // a section needs an accessory; without a picture, plain text
	}
	return discord.NewSection(text).WithAccessory(discord.NewThumbnail(c.ImageURL))
}

// alsoLinked names the characters that can't be chosen, briefly.
func alsoLinked(rest []link.Character) string {
	var names []string
	for i, c := range rest {
		if i == maxListed {
			names = append(names, fmt.Sprintf("and %d more", len(rest)-maxListed))
			break
		}
		names = append(names, fmt.Sprintf("%s (%d %s)", fullName(c), c.Level, c.Class))
	}
	why := "no professions yet"
	for _, c := range rest {
		if len(c.Professions) > 0 {
			why = fmt.Sprintf("only your %d highest-level characters with professions can be chosen", maxChoosable)
			break
		}
	}
	return fmt.Sprintf("**Also linked** · %s\n-# %s", strings.Join(names, ", "), why)
}

// professionsModal has one checkbox group per choosable character, ticked where the profession is already in
// the digest.
func professionsModal(chars []link.Character) discord.ModalCreate {
	picked, _ := choosable(chars)
	zero := 0
	labels := make([]discord.LayoutComponent, 0, len(picked))
	for _, c := range picked {
		options := make([]discord.CheckboxGroupOption, 0, len(c.Professions))
		for _, p := range c.Professions {
			options = append(options, discord.CheckboxGroupOption{
				Value:       strconv.Itoa(p.ID),
				Label:       p.Name,
				Description: fmt.Sprintf("Skill %d/%d", p.Skill, p.MaxSkill),
				Default:     p.Selected,
			})
		}
		labels = append(labels, discord.LabelComponent{
			Label:       truncate(fullName(c), 45),
			Description: truncate(fmt.Sprintf("Level %d %s", c.Level, c.Class), 100),
			Component: discord.CheckboxGroupComponent{
				CustomID:  characterFieldPrefix + strconv.FormatInt(c.ID, 10),
				Options:   options,
				MinValues: &zero, // unticking everything takes the character out of the digest
				MaxValues: len(options),
			},
		})
	}
	return discord.NewModalCreate(saveProfessionsID, "Choose your digest professions", labels...)
}

// modalChoices reads the submitted modal back into character ID -> chosen profession IDs. Values that don't
// parse are skipped; the database only accepts the user's own characters and professions anyway.
func modalChoices(data discord.ModalSubmitInteractionData) map[int64][]int {
	choices := map[int64][]int{}
	for comp := range data.AllComponents() {
		group, ok := comp.(discord.CheckboxGroupComponent)
		if !ok || !strings.HasPrefix(group.CustomID, characterFieldPrefix) {
			continue
		}
		characterID, err := strconv.ParseInt(strings.TrimPrefix(group.CustomID, characterFieldPrefix), 10, 64)
		if err != nil {
			continue
		}
		ids := []int{}
		for _, v := range group.Values {
			if id, err := strconv.Atoi(v); err == nil {
				ids = append(ids, id)
			}
		}
		choices[characterID] = ids
	}
	return choices
}

func fullName(c link.Character) string { return strings.TrimSpace(c.Name + " " + c.Surname) }

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
