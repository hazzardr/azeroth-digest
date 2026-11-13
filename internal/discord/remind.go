package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/trends"
)

const (
	remindOption = "when"
	remindDay    = "day"
	remindAll    = "all"
	remindOff    = "off"
)

// remindCommand is /remind: turn reminders on (daytime, or day and night) or off, or see whether they're on.
func remindCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "remind",
			Description:      "A DM when it's time to buy or sell one of your crafts, by its plan or prices right now",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        remindOption,
					Description: "When to remind you; leave it out to see your setting",
					Choices: []discord.ApplicationCommandOptionChoiceString{
						{Name: "Daytime: 6 AM, noon and 6 PM Eastern", Value: remindDay},
						{Name: "Day and night: midnight too", Value: remindAll},
						{Name: "Off", Value: remindOff},
					},
				},
			},
		},
		Path: "/remind",
		HandleFunc: func(data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handleRemind(d, data, e)
		},
	}
}

func handleRemind(d *Deps, data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
	userID := callerID(e.User())
	choice, set := data.OptString(remindOption)
	if !set {
		r, err := digest.GetReminders(e.Ctx, d.Linker.DB, userID)
		if err != nil {
			slog.ErrorContext(e.Ctx, "get reminders", slog.Any("err", err))
			return reply(e, "Something went wrong reading your reminders. Try again in a minute.")
		}
		return replyRemindStatus(d, e, userID, r)
	}
	r := digest.Reminders{On: choice != remindOff, Night: choice == remindAll}
	err := digest.SaveReminders(e.Ctx, d.Linker.DB, userID, r, time.Now())
	switch {
	case errors.Is(err, digest.ErrNotLinked):
		return reply(e, "Link your Battle.net account with /link first; reminders follow your characters' recipes.")
	case err != nil:
		slog.ErrorContext(e.Ctx, "save reminders", slog.Any("err", err))
		return reply(e, "Something went wrong saving your reminders. Try again in a minute.")
	}
	return replyRemindStatus(d, e, userID, r)
}

// replyRemindStatus replies with the user's reminder setting, and whether they have professions to remind about.
func replyRemindStatus(d *Deps, e *handler.CommandEvent, userID int64, r digest.Reminders) error {
	followed := true
	if r.On {
		chars, err := d.Linker.Characters(e.Ctx, userID)
		if err != nil {
			slog.ErrorContext(e.Ctx, "list characters", slog.String("command", "remind"), slog.Any("err", err))
			return reply(e, "Something went wrong reading your account. Try again in a minute.")
		}
		followed = anySelected(chars)
	}
	return reply(e, remindStatus(r, followed))
}

// remindStatus says whether reminders are on and when they come. followed is false when the user has no digest
// professions, so there's nothing to remind about until they choose some.
func remindStatus(r digest.Reminders, followed bool) string {
	var text string
	switch {
	case !r.On:
		return "🔕 Reminders are off. `/remind when:` turns them on."
	case r.Night:
		text = "🔔 Reminders are on, day and night: at midnight, 6 AM, noon and 6 PM Eastern, when it's time to " +
			"buy or sell one of your crafts."
	default:
		text = "🔔 Reminders are on, in the daytime: at 6 AM, noon and 6 PM Eastern, when it's time to buy or " +
			"sell one of your crafts."
	}
	if !followed {
		text += " They start once you choose your digest's professions with /link: reminders follow their recipes."
	}
	return text
}

// SendReminder DMs the user's reminder for the part of the day starting at partAt; false when there was nothing
// to remind about, and nothing was sent.
func (b *Bot) SendReminder(ctx context.Context, discordUserID int64, partAt time.Time, r trends.ReminderReport,
) (bool, error) {
	if r.Empty() {
		return false, nil
	}
	var ids []int64
	for _, it := range append(append([]trends.RemindItem{}, r.Buy...), r.Sell...) {
		ids = append(ids, it.ItemID)
	}
	card := reminderCard(r, partAt, b.emoji.For(ctx, ids))
	return true, b.SendDM(ctx, discordUserID, discord.NewMessageCreateV2(card...))
}

// reminderCard is a reminder: what to buy materials for and what to sell, and why.
func reminderCard(r trends.ReminderReport, partAt time.Time, icons map[int64]string) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		head := fmt.Sprintf("## ⏰ Time to buy and sell · %s\n-# %s %s · <t:%d:t>%s", partNames[r.Part], r.Day,
			strings.ToLower(partNames[r.Part]), partAt.Unix(), style.note())
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		if len(r.Buy) > 0 {
			parts = append(parts, discord.NewTextDisplay(remindList("### 🛒 Buy materials for", r.Buy, true, style)))
		}
		if len(r.Sell) > 0 {
			if len(r.Buy) > 0 {
				parts = append(parts, discord.NewSmallSeparator())
			}
			parts = append(parts, discord.NewTextDisplay(remindList("### 🏷️ Sell", r.Sell, false, style)))
		}
		parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay("-# /now for prices right now · "+
			"/plan item:<craft> for a craft's plan · `/remind when:Off` stops these."))
		return planCard(parts)
	})
}

// remindList is one side of a reminder: each craft with why it's named.
func remindList(title string, items []trends.RemindItem, buy bool, style itemStyle) string {
	var b strings.Builder
	b.WriteString(title)
	for _, it := range items {
		fmt.Fprintf(&b, "\n**%s** · %s", style.name(it.ItemID, it.Item), remindWhy(it, buy))
	}
	return b.String()
}

// remindWhy says why a reminder names a craft, and what prices right now say.
func remindWhy(it trends.RemindItem, buy bool) string {
	var why string
	switch it.Reason {
	case trends.RemindPlan:
		why = "⏰ its plan sells " + strings.Trim(sellWhen(it.Plan.Sell, it.Plan.NextDay), "*")
		if !buy {
			why = fmt.Sprintf("⏰ its plan, **+%s** a craft", trends.Money(it.Plan.Gain))
		}
	case trends.RemindWeekPlan:
		why = "📅 its plan sells on " + it.WeekPlan.Sell.String() + "s"
		if it.WeekPlan.SameDay() {
			why = "📅 its plan sells today"
		}
		if !buy {
			why = fmt.Sprintf("📅 its plan, **+%s** a craft", trends.Money(it.WeekPlan.Gain))
		}
	case trends.RemindNow:
		why = "🎯 right now"
	}
	if it.Now == nil {
		return why
	}
	if ch, ok := it.Now.BuyChange(); buy && ok {
		return why + " · materials " + aboutUsual(ch)
	}
	if ch, ok := it.Now.SellChange(); !buy && ok {
		return why + " · selling " + aboutUsual(ch)
	}
	return why
}

// aboutUsual is a change from usual in words: "**12% under** usual", "about usual (+2%)".
func aboutUsual(ch float64) string {
	switch {
	case ch <= -trends.NowSignal:
		return "**" + percent(-ch) + " under** usual"
	case ch >= trends.NowSignal:
		return "**" + percent(ch) + " over** usual"
	}
	return "about usual (" + signedPercent(ch) + ")"
}
