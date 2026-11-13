package digest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/link"
)

type reminded struct {
	partAt time.Time
	first  bool
}

func reminderSender(t *testing.T, night bool) (*digest.ReminderSender, *[]reminded) {
	t.Helper()
	sqlDB := fixture(t)
	if err := digest.SaveReminders(t.Context(), sqlDB, 1001, digest.Reminders{On: true, Night: night},
		at(2026, 11, 6, 8, 0)); err != nil {
		t.Fatal(err)
	}
	var got []reminded
	s := &digest.ReminderSender{
		DB: sqlDB,
		Characters: func(_ context.Context, _ int64) ([]link.Character, error) {
			return []link.Character{{Name: "Shuggie"}}, nil
		},
		Remind: func(_ context.Context, _ int64, partAt time.Time, _ []link.Character, first bool) (bool, error) {
			got = append(got, reminded{partAt, first})
			return true, nil
		},
	}
	return s, &got
}

func TestRemindersGoOnceAPartOfTheDay(t *testing.T) {
	s, got := reminderSender(t, false)
	for _, tc := range []struct {
		now  time.Time
		sent int
	}{
		{at(2026, 11, 6, 6, 10), 0},  // before the part's first prices
		{at(2026, 11, 6, 6, 30), 1},  // the morning's
		{at(2026, 11, 6, 6, 31), 0},  // already sent
		{at(2026, 11, 6, 8, 0), 0},   // past its window
		{at(2026, 11, 6, 12, 45), 1}, // the afternoon's
		{at(2026, 11, 7, 0, 30), 0},  // no nights
	} {
		if n, err := s.SendDue(t.Context(), tc.now); err != nil || n != tc.sent {
			t.Errorf("SendDue(%v) = %d, %v; want %d", tc.now, n, err, tc.sent)
		}
	}
	if len(*got) != 2 || !(*got)[0].partAt.Equal(at(2026, 11, 6, 6, 0)) || !(*got)[0].first || (*got)[1].first {
		t.Errorf("reminded %+v, want the morning (the day's first) then the afternoon", *got)
	}
}

func TestRemindersAtNight(t *testing.T) {
	s, got := reminderSender(t, true)
	for _, now := range []time.Time{at(2026, 11, 7, 0, 30), at(2026, 11, 7, 6, 30)} {
		if n, err := s.SendDue(t.Context(), now); err != nil || n != 1 {
			t.Errorf("SendDue(%v) = %d, %v", now, n, err)
		}
	}
	if len(*got) != 2 || !(*got)[0].first || (*got)[1].first {
		t.Errorf("reminded %+v, want the night first, then the morning", *got)
	}
}

// On daylight saving days, parts still start on the hour: 6 AM is 6 AM, not midnight plus 6 hours.
func TestRemindersOnDaylightSavingDays(t *testing.T) {
	for _, day := range []int{8, 1} { // spring forward on 2026-03-08, fall back on 2026-11-01
		month := time.March
		if day == 1 {
			month = time.November
		}
		s, got := reminderSender(t, false)
		if n, err := s.SendDue(t.Context(), at(2026, month, day, 6, 30)); err != nil || n != 1 {
			t.Errorf("%s %d, 6:30 AM: SendDue = %d, %v; want the morning's", month, day, n, err)
			continue
		}
		if r := (*got)[0]; !r.partAt.Equal(at(2026, month, day, 6, 0)) || !r.first {
			t.Errorf("%s %d: reminded %+v, want 6 AM, the day's first", month, day, r)
		}
		if n, _ := s.SendDue(t.Context(), at(2026, month, day, 12, 30)); n != 1 || (*got)[1].first {
			t.Errorf("%s %d, 12:30 PM: sent %d, %+v; want the afternoon's, not the day's first", month, day, n, *got)
		}
	}
}

func TestRemindersOffAndUnlinked(t *testing.T) {
	s, got := reminderSender(t, false)
	if r, err := digest.GetReminders(t.Context(), s.DB, 1001); err != nil || !r.On || r.Night {
		t.Errorf("GetReminders = %+v, %v; want daytime", r, err)
	}
	if err := digest.SaveReminders(t.Context(), s.DB, 1001, digest.Reminders{}, at(2026, 11, 6, 8, 0)); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.SendDue(t.Context(), at(2026, 11, 6, 6, 30)); n != 0 || len(*got) != 0 {
		t.Errorf("off: sent %d", n)
	}
	err := digest.SaveReminders(t.Context(), s.DB, 999, digest.Reminders{On: true}, at(2026, 11, 6, 8, 0))
	if !errors.Is(err, digest.ErrNotLinked) {
		t.Errorf("unlinked user: %v, want ErrNotLinked", err)
	}
	// Unlinking deletes them.
	err = digest.SaveReminders(t.Context(), s.DB, 1001, digest.Reminders{On: true}, at(2026, 11, 6, 8, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(t.Context(), `DELETE FROM linked_accounts WHERE discord_user_id = 1001`); err != nil {
		t.Fatal(err)
	}
	if r, err := digest.GetReminders(t.Context(), s.DB, 1001); err != nil || r.On {
		t.Errorf("after unlinking: %+v, %v", r, err)
	}
}
