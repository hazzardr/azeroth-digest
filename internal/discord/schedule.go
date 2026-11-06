package discord

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"

	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/link"
)

// Custom IDs for the schedule modal.
const (
	saveScheduleID = "/schedule/save"
	frequencyField = "frequency"
	daysField      = "days"
)

// Frequency choices in the schedule modal.
const (
	freqMorning = "morning"
	freqEvening = "evening"
	freqTwice   = "twice"
)

// weekOrder lists the days Monday first, as the modal shows them.
var weekOrder = []time.Weekday{
	time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday,
}

func scheduleCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "schedule",
			Description:      "Choose when your digest arrives: 9 AM, 6 PM or both (Eastern), and which days",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/schedule",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			userID := callerID(e.User())
			chars, err := d.Linker.Characters(e.Ctx, userID)
			if err != nil {
				slog.ErrorContext(e.Ctx, "list characters for schedule", slog.Any("err", err))
				return reply(e, "Something went wrong reading your account. Try again in a minute.")
			}
			if len(chars) == 0 {
				return reply(e, "Link your Battle.net account with /link first; your digest follows your characters.")
			}
			current, ok, err := digest.Get(e.Ctx, d.Linker.DB, userID)
			if err != nil {
				slog.ErrorContext(e.Ctx, "get digest schedule", slog.Any("err", err))
				return reply(e, "Something went wrong reading your schedule. Try again in a minute.")
			}
			if !ok {
				current = digest.Schedule{Morning: true, Days: digest.AllDays} // a starting point to adjust
			}
			return e.Modal(scheduleModal(current), rest.WithCtx(e.Ctx))
		},
	}
}

// scheduleModal asks how often and on which days, filled in with the current schedule.
func scheduleModal(s digest.Schedule) discord.ModalCreate {
	current := freqMorning
	switch {
	case s.Morning && s.Evening:
		current = freqTwice
	case s.Evening:
		current = freqEvening
	}
	freq := discord.RadioGroupComponent{
		CustomID: frequencyField,
		Required: true,
		Options: []discord.RadioGroupOption{
			{Value: freqMorning, Label: "Once a day at 9 AM", Default: current == freqMorning},
			{Value: freqEvening, Label: "Once a day at 6 PM", Default: current == freqEvening},
			{Value: freqTwice, Label: "Twice a day, 9 AM and 6 PM", Default: current == freqTwice},
		},
	}
	one := 1
	days := discord.CheckboxGroupComponent{CustomID: daysField, MinValues: &one, MaxValues: len(weekOrder)}
	for _, d := range weekOrder {
		days.Options = append(days.Options, discord.CheckboxGroupOption{
			Value: strconv.Itoa(int(d)), Label: d.String(), Default: s.On(d),
		})
	}
	return discord.NewModalCreate(saveScheduleID, "Digest schedule",
		discord.LabelComponent{Label: "How often", Description: "Eastern time (New York)", Component: freq},
		discord.LabelComponent{Label: "Days", Component: days},
	)
}

// scheduleFromModal reads the submitted modal. ok is false if a field is missing or empty.
func scheduleFromModal(data discord.ModalSubmitInteractionData) (digest.Schedule, bool) {
	var s digest.Schedule
	for comp := range data.AllComponents() {
		switch c := comp.(type) {
		case discord.RadioGroupComponent:
			if c.CustomID == frequencyField && c.Value != nil {
				s.Morning = *c.Value == freqMorning || *c.Value == freqTwice
				s.Evening = *c.Value == freqEvening || *c.Value == freqTwice
			}
		case discord.CheckboxGroupComponent:
			if c.CustomID == daysField {
				s.Days = parseDays(c.Values)
			}
		}
	}
	return s, (s.Morning || s.Evening) && s.Days != 0
}

// parseDays turns the checked weekday numbers into the schedule's bitmask, skipping anything else.
func parseDays(values []string) uint8 {
	var days uint8
	for _, v := range values {
		if d, err := strconv.Atoi(v); err == nil && d >= 0 && d <= 6 {
			days |= 1 << d
		}
	}
	return days
}

func muteCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "mute",
			Description:      "Pause your digest, or turn it back on; your schedule is kept",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/mute",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			userID := callerID(e.User())
			current, ok, err := digest.Get(e.Ctx, d.Linker.DB, userID)
			if err != nil {
				slog.ErrorContext(e.Ctx, "get digest schedule", slog.Any("err", err))
				return reply(e, "Something went wrong reading your schedule. Try again in a minute.")
			}
			if !ok {
				return reply(e, "You don't get a digest yet, so there's nothing to mute. Run /schedule to set one up.")
			}
			muted := !current.Muted
			if _, err := digest.SetMuted(e.Ctx, d.Linker.DB, userID, muted, time.Now()); err != nil {
				slog.ErrorContext(e.Ctx, "set digest muted", slog.Any("err", err))
				return reply(e, "Something went wrong. Try again in a minute.")
			}
			if muted {
				return reply(e, "🔕 Digest muted. Your schedule is kept: run /mute again to turn it back on.")
			}
			return reply(e, "🔔 Digest back on: "+current.Describe()+". "+nextLine(current))
		},
	}
}

// registerScheduleHandlers adds the schedule modal's submit handler.
func registerScheduleHandlers(r *handler.Mux, d *Deps) {
	r.Modal(saveScheduleID, func(e *handler.ModalEvent) error {
		respond := func(content string) error {
			return e.CreateMessage(discord.NewMessageCreate().WithContent(content), rest.WithCtx(e.Ctx))
		}
		s, ok := scheduleFromModal(e.Data)
		if !ok {
			return respond("Pick how often and at least one day, then save again with /schedule.")
		}
		userID := callerID(e.User())
		if err := digest.Save(e.Ctx, d.Linker.DB, userID, s, time.Now()); err != nil {
			slog.ErrorContext(e.Ctx, "save digest schedule", slog.Any("err", err))
			return respond("Something went wrong saving your schedule. Try again in a minute.")
		}
		msg := "✅ Your digest arrives " + s.Describe() + ". " + nextLine(s) + "\n-# Pause it any time with /mute."
		if chars, err := d.Linker.Characters(e.Ctx, userID); err == nil && !anySelected(chars) {
			msg += "\nYou haven't chosen any professions yet, so there's nothing to send: pick them with /characters."
		}
		return respond(msg)
	})
}

// nextLine names the next delivery as a Discord timestamp, which each reader sees in their own time zone.
func nextLine(s digest.Schedule) string {
	next := s.Next(time.Now())
	if next.IsZero() {
		return ""
	}
	return fmt.Sprintf("Next one: <t:%d:F> (<t:%d:R>).", next.Unix(), next.Unix())
}

func anySelected(chars []link.Character) bool {
	return slices.ContainsFunc(chars, func(c link.Character) bool { return len(selectedProfessions(c)) > 0 })
}

func selectedProfessions(c link.Character) []link.Profession {
	var out []link.Profession
	for _, p := range c.Professions {
		if p.Selected {
			out = append(out, p)
		}
	}
	return out
}

// SendDigest renders one digest and DMs it. Characters with no profession in the digest are left out; with
// none left, nothing is sent. Until trend analysis exists, the digest lists the chosen professions and skills.
func (b *Bot) SendDigest(ctx context.Context, discordUserID int64, slot time.Time, chars []link.Character) error {
	card := digestCard(slot, chars)
	if card == nil {
		return nil
	}
	return b.SendDM(ctx, discordUserID, discord.NewMessageCreateV2(card...))
}

// digestCard is the digest message, or nil if no character has a chosen profession.
func digestCard(slot time.Time, chars []link.Character) []discord.LayoutComponent {
	local := slot.In(digest.Location)
	part := "morning"
	if local.Hour() >= 12 {
		part = "evening"
	}
	parts := []discord.ContainerSubComponent{
		discord.NewTextDisplay(fmt.Sprintf("## Your Azeroth Digest\n-# %s %s · <t:%d:D>",
			local.Weekday(), part, slot.Unix())),
		discord.NewLargeSeparator(),
	}
	shown := 0
	for _, c := range chars {
		profs := selectedProfessions(c)
		if len(profs) == 0 || shown == maxChoosable {
			continue
		}
		if shown > 0 {
			parts = append(parts, discord.NewSmallSeparator())
		}
		shown++
		c.Professions = profs
		parts = append(parts, characterSection(c))
	}
	if shown == 0 {
		return nil
	}
	parts = append(parts,
		discord.NewLargeSeparator(),
		discord.NewTextDisplay("📈 **Auction house trends are on the way.** Soon this digest will show how prices "+
			"move for the materials and crafts behind your recipes."),
		discord.NewTextDisplay("-# Change when it arrives with /schedule, pause it with /mute, "+
			"or pick professions with /characters."),
	)
	return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
}
