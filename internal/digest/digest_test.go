package digest_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/link"
)

var ny = digest.Location

func at(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, ny) }

func TestNextFollowsNewYorkTime(t *testing.T) {
	everyMorning := digest.Schedule{Morning: true, Days: digest.AllDays}
	tests := []struct {
		name string
		s    digest.Schedule
		now  time.Time
		want time.Time
	}{
		{"before 9 AM today", everyMorning, at(2026, 11, 6, 8, 0), at(2026, 11, 6, 9, 0)},
		{"after 9 AM: tomorrow", everyMorning, at(2026, 11, 6, 9, 0), at(2026, 11, 7, 9, 0)},
		{"twice a day: evening next", digest.Schedule{Morning: true, Evening: true, Days: digest.AllDays},
			at(2026, 11, 6, 12, 0), at(2026, 11, 6, 18, 0)},
		// Friday 2026-11-06 evening -> Monday, skipping the weekend.
		{"weekdays skip the weekend", digest.Schedule{Morning: true, Days: 0b0111110},
			at(2026, 11, 6, 19, 0), at(2026, 11, 9, 9, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.s.Next(tt.now); !got.Equal(tt.want) {
				t.Errorf("Next(%v) = %v, want %v", tt.now, got, tt.want)
			}
		})
	}

	// Daylight saving ends 2026-11-01: 9 AM is 13:00 UTC on Saturday and 14:00 UTC on Sunday.
	sat := everyMorning.Next(at(2026, 10, 31, 0, 0))
	sun := everyMorning.Next(at(2026, 11, 1, 0, 0))
	if sat.UTC().Hour() != 13 || sun.UTC().Hour() != 14 {
		t.Errorf("9 AM across the DST change = %v and %v UTC, want 13:00 then 14:00", sat.UTC(), sun.UTC())
	}

	if got := (digest.Schedule{Morning: true}).Next(at(2026, 11, 6, 8, 0)); !got.IsZero() {
		t.Errorf("a schedule with no days has no next delivery, got %v", got)
	}
}

func TestDescribe(t *testing.T) {
	tests := []struct {
		s    digest.Schedule
		want string
	}{
		{digest.Schedule{Morning: true, Evening: true, Days: digest.AllDays},
			"twice a day (9 AM and 6 PM Eastern) every day"},
		{digest.Schedule{Evening: true, Days: 0b0111110}, "once a day at 6 PM Eastern on weekdays"},
		{digest.Schedule{Morning: true, Days: 0b1000001}, "once a day at 9 AM Eastern on weekends"},
		{digest.Schedule{Morning: true, Days: 1<<time.Monday | 1<<time.Sunday}, "once a day at 9 AM Eastern on Mon, Sun"},
	}
	for _, tt := range tests {
		if got := tt.s.Describe(); got != tt.want {
			t.Errorf("Describe() = %q, want %q", got, tt.want)
		}
	}
}

// fixture is a database with one linked user (1001) whose character has Tailoring in the digest.
func fixture(t *testing.T) *sql.DB {
	t.Helper()
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	for _, stmt := range []string{
		`INSERT INTO linked_accounts VALUES (1001, 'us', 42, '2026-11-06 12:00:00+00:00')`,
		`INSERT INTO characters (region, character_id, discord_user_id, slug, name, surname, level, class_name,
			race_name, faction, updated_at) VALUES ('us', 7, 1001, 'shuggie-nite', 'Shuggie', 'Nite', 16, 'Mage',
			'Orc', 'Horde', '2026-11-06 12:00:00+00:00')`,
		`INSERT INTO character_professions VALUES ('us', 7, 197, 'Tailoring', 0, 44, 75)`,
		`INSERT INTO digest_professions VALUES (1001, 'us', 7, 197)`,
	} {
		if _, err := sqlDB.ExecContext(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	return sqlDB
}

type recorder struct{ slots []time.Time }

func (r *recorder) deliver(_ context.Context, _ int64, slot time.Time, chars []link.Character) error {
	if len(chars) != 1 {
		return errors.New("expected the user's character")
	}
	r.slots = append(r.slots, slot)
	return nil
}

func newSender(sqlDB *sql.DB, r *recorder) *digest.Sender {
	return &digest.Sender{
		DB: sqlDB,
		Characters: func(_ context.Context, _ int64) ([]link.Character, error) {
			return []link.Character{{Name: "Shuggie"}}, nil
		},
		Deliver: r.deliver,
	}
}

func TestSendDue(t *testing.T) {
	sqlDB := fixture(t)
	now := at(2026, 11, 6, 9, 5) // Friday morning, inside the 9 AM window
	if err := digest.Save(t.Context(), sqlDB, 1001,
		digest.Schedule{Morning: true, Days: 0b0111110}, now); err != nil { // weekdays
		t.Fatal(err)
	}
	r := &recorder{}
	s := newSender(sqlDB, r)

	send := func(at time.Time) int {
		t.Helper()
		n, err := s.SendDue(t.Context(), at)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	if n := send(at(2026, 11, 6, 8, 59)); n != 0 {
		t.Errorf("before the slot: sent %d", n)
	}
	if n := send(now); n != 1 || !r.slots[0].Equal(at(2026, 11, 6, 9, 0)) {
		t.Fatalf("in the window: sent %d, slots %v; want one 9 AM digest", n, r.slots)
	}
	if n := send(at(2026, 11, 6, 9, 30)); n != 0 {
		t.Errorf("same slot again (a later tick or a restart): sent %d, want 0", n)
	}
	if n := send(at(2026, 11, 6, 18, 5)); n != 0 {
		t.Errorf("evening slot not chosen: sent %d", n)
	}
	if n := send(at(2026, 11, 7, 9, 5)); n != 0 {
		t.Errorf("Saturday isn't a chosen day: sent %d", n)
	}
	if n := send(at(2026, 11, 9, 10, 0)); n != 0 {
		t.Errorf("Monday 10:00 is past the hour-long window: sent %d", n)
	}

	if ok, err := digest.SetMuted(t.Context(), sqlDB, 1001, true, now); err != nil || !ok {
		t.Fatalf("SetMuted = %v, %v", ok, err)
	}
	if n := send(at(2026, 11, 10, 9, 5)); n != 0 {
		t.Errorf("muted: sent %d", n)
	}
	// Saving the schedule again unmutes it.
	daily := digest.Schedule{Morning: true, Days: digest.AllDays}
	if err := digest.Save(t.Context(), sqlDB, 1001, daily, now); err != nil {
		t.Fatal(err)
	}
	if n := send(at(2026, 11, 11, 9, 5)); n != 1 {
		t.Errorf("after saving again: sent %d, want 1", n)
	}

	// No professions in the digest: nothing to send.
	if _, err := sqlDB.ExecContext(t.Context(), `DELETE FROM digest_professions`); err != nil {
		t.Fatal(err)
	}
	if n := send(at(2026, 11, 12, 9, 5)); n != 0 {
		t.Errorf("no professions chosen: sent %d", n)
	}
}

func TestSendDueDoesNotRetryFailedSends(t *testing.T) {
	sqlDB := fixture(t)
	now := at(2026, 11, 6, 18, 1)
	evenings := digest.Schedule{Evening: true, Days: digest.AllDays}
	if err := digest.Save(t.Context(), sqlDB, 1001, evenings, now); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s := newSender(sqlDB, nil)
	s.Deliver = func(context.Context, int64, time.Time, []link.Character) error {
		calls++
		return errors.New("50007: cannot send messages to this user")
	}
	if _, err := s.SendDue(t.Context(), now); err == nil {
		t.Error("a failed send should be reported")
	}
	if _, err := s.SendDue(t.Context(), now.Add(time.Minute)); err != nil {
		t.Error(err)
	}
	if calls != 1 {
		t.Errorf("Deliver called %d times, want 1 (claimed, not retried)", calls)
	}
}

func TestScheduleNeedsALinkAndGoesWithIt(t *testing.T) {
	sqlDB := fixture(t)
	now := at(2026, 11, 6, 12, 0)
	sundays := digest.Schedule{Morning: true, Days: 1}
	if err := digest.Save(t.Context(), sqlDB, 2002, sundays, now); !errors.Is(err, digest.ErrNotLinked) {
		t.Errorf("Save for an unlinked user = %v, want ErrNotLinked", err)
	}
	if ok, err := digest.SetMuted(t.Context(), sqlDB, 2002, true, now); err != nil || ok {
		t.Errorf("SetMuted without a schedule = %v, %v; want false", ok, err)
	}

	if err := digest.Save(t.Context(), sqlDB, 1001, sundays, now); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(t.Context(), `DELETE FROM linked_accounts WHERE discord_user_id = 1001`); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := digest.Get(t.Context(), sqlDB, 1001); err != nil || ok {
		t.Errorf("after unlink, schedule found = %v, %v; want gone", ok, err)
	}
}
