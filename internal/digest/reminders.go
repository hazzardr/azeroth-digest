package digest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/pricing"
)

// Reminders go out at the start of each part of the day (New York: midnight, 6 AM, noon and 6 PM), once the
// part's first hourly prices are in: from ReminderDelay after the start until ReminderWindow. Each is claimed
// before it's worked out, so it goes at most once; one that fails isn't tried again, since it's about now.
const (
	ReminderDelay  = 30 * time.Minute
	ReminderWindow = 2 * time.Hour
	// reminderKeep is how long claims are kept.
	reminderKeep = 7 * 24 * time.Hour
)

// Remind works out and sends one user's reminder for the part of the day starting at partAt; false when there
// was nothing to say. first says whether it's the user's first reminder of the day.
type Remind func(ctx context.Context, discordUserID int64, partAt time.Time, chars []link.Character, first bool,
) (bool, error)

// Reminders are a user's reminder settings: Night is true when they also come at night.
type Reminders struct {
	On, Night bool
}

// GetReminders reads a user's reminder settings.
func GetReminders(ctx context.Context, sqlDB *sql.DB, discordUserID int64) (Reminders, error) {
	night, err := db.New(sqlDB).GetReminders(ctx, discordUserID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Reminders{}, nil
	case err != nil:
		return Reminders{}, fmt.Errorf("get reminders: %w", err)
	}
	return Reminders{On: true, Night: night == 1}, nil
}

// SaveReminders turns a user's reminders on (with or without nights) or off. ErrNotLinked: no linked account.
func SaveReminders(ctx context.Context, sqlDB *sql.DB, discordUserID int64, r Reminders, now time.Time) error {
	q := db.New(sqlDB)
	if !r.On {
		if err := q.DeleteReminders(ctx, discordUserID); err != nil {
			return fmt.Errorf("delete reminders: %w", err)
		}
		return nil
	}
	err := q.UpsertReminders(ctx, db.UpsertRemindersParams{
		DiscordUserID: discordUserID, Night: boolInt(r.Night), UpdatedAt: now.UTC(),
	})
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return ErrNotLinked
	}
	if err != nil {
		return fmt.Errorf("save reminders: %w", err)
	}
	return nil
}

// ReminderSender sends the reminders that are due.
type ReminderSender struct {
	DB         *sql.DB
	Characters func(ctx context.Context, discordUserID int64) ([]link.Character, error)
	Remind     Remind
}

// SendDue sends the reminders for the part of the day now is in, when now is inside its window. It returns how
// many had something to say.
func (s *ReminderSender) SendDue(ctx context.Context, now time.Time) (int, error) {
	day, part := pricing.PartOf(now)
	partAt := day.Add(time.Duration(part) * 6 * time.Hour)
	if now.Before(partAt.Add(ReminderDelay)) || !now.Before(partAt.Add(ReminderWindow)) {
		return 0, nil
	}
	q := db.New(s.DB)
	if err := q.DeleteRemindersBefore(ctx, now.Add(-reminderKeep).UTC()); err != nil {
		return 0, fmt.Errorf("prune reminders: %w", err)
	}
	due, err := q.ListDueReminders(ctx, db.ListDueRemindersParams{
		NightPart: boolInt(part == pricing.Night), PartAt: partAt.UTC(),
	})
	if err != nil {
		return 0, fmt.Errorf("list due reminders: %w", err)
	}
	sent := 0
	var errs []error
	for _, userID := range due {
		ok, err := s.sendOne(ctx, q, userID, partAt, now)
		if ctx.Err() != nil {
			return sent, ctx.Err()
		}
		if err != nil {
			slog.WarnContext(ctx, "send reminder", slog.Int64("discord_user", userID), slog.Any("err", err))
			errs = append(errs, err)
		}
		if ok {
			sent++
		}
	}
	return sent, errors.Join(errs...)
}

func (s *ReminderSender) sendOne(ctx context.Context, q *db.Queries, userID int64, partAt, now time.Time) (
	bool, error,
) {
	claimed, err := q.ClaimReminder(ctx, db.ClaimReminderParams{
		DiscordUserID: userID, PartAt: partAt.UTC(), SentAt: now.UTC(),
	})
	if err != nil || claimed == 0 {
		return false, err
	}
	settings, err := GetReminders(ctx, s.DB, userID)
	if err != nil {
		return false, err
	}
	_, part := pricing.PartOf(partAt)
	first := part == pricing.Night || (part == pricing.Morning && !settings.Night)
	chars, err := s.Characters(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("read characters: %w", err)
	}
	return s.Remind(ctx, userID, partAt, chars, first)
}

// Run checks for due reminders every minute until ctx is done.
func (s *ReminderSender) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if n, err := s.SendDue(ctx, time.Now()); n > 0 || err != nil {
			slog.InfoContext(ctx, "reminders sent", slog.Int("sent", n), slog.Bool("errors", err != nil))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
