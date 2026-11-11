package digest_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

// failingSender has user 1001 on the evening slot every day, with Deliver failing the first fail calls (-1:
// always). It counts Deliver and Failed calls.
func failingSender(t *testing.T, now time.Time, fail int) (*digest.Sender, *int, *int) {
	t.Helper()
	sqlDB := fixture(t)
	evenings := digest.Schedule{Evening: true, Days: digest.AllDays}
	if err := digest.Save(t.Context(), sqlDB, 1001, evenings, now); err != nil {
		t.Fatal(err)
	}
	var calls, failed int
	s := newSender(sqlDB, &recorder{})
	deliver := s.Deliver
	s.Deliver = func(ctx context.Context, id int64, slot time.Time, chars []link.Character) error {
		calls++
		if fail < 0 || calls <= fail {
			return errors.New("50007: cannot send messages to this user")
		}
		return deliver(ctx, id, slot, chars)
	}
	s.Failed = func(_ context.Context, id int64, slot time.Time) error {
		if id != 1001 || !slot.Equal(at(2026, 11, 6, 18, 0)) {
			t.Errorf("Failed(%d, %v), want 1001's 6 PM digest", id, slot)
		}
		failed++
		return nil
	}
	return s, &calls, &failed
}

func claimed(t *testing.T, s *digest.Sender) bool {
	t.Helper()
	var n int
	if err := s.DB.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM digest_deliveries`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func TestSendDueRetriesFailedSends(t *testing.T) {
	s, calls, failed := failingSender(t, at(2026, 11, 6, 18, 1), -1)
	steps := []struct {
		hour, minute     int
		calls            int
		claimed, wantErr bool
	}{
		{18, 1, 1, false, true},  // fails: released, next try at 18:06
		{18, 2, 1, false, false}, // waiting
		{18, 6, 2, false, true},  // fails again: next try at 18:16
		{18, 10, 2, false, false},
		{18, 16, 3, true, true},  // the last try: stays claimed, and the user is told
		{18, 20, 3, true, false}, // nothing more for this slot
		{18, 40, 3, true, false},
	}
	for _, st := range steps {
		_, err := s.SendDue(t.Context(), at(2026, 11, 6, st.hour, st.minute))
		if (err != nil) != st.wantErr || *calls != st.calls || claimed(t, s) != st.claimed {
			t.Errorf("%d:%02d: err %v, %d calls, claimed %v; want error %v, %d calls, claimed %v",
				st.hour, st.minute, err, *calls, claimed(t, s), st.wantErr, st.calls, st.claimed)
		}
	}
	if *failed != 1 {
		t.Errorf("user told %d times, want once", *failed)
	}
}

func TestSendDueRetrySucceeds(t *testing.T) {
	s, calls, failed := failingSender(t, at(2026, 11, 6, 18, 1), 1)
	if _, err := s.SendDue(t.Context(), at(2026, 11, 6, 18, 1)); err == nil {
		t.Error("the first send fails")
	}
	if n, err := s.SendDue(t.Context(), at(2026, 11, 6, 18, 6)); err != nil || n != 1 {
		t.Errorf("retry: sent %d, %v; want 1", n, err)
	}
	if n, _ := s.SendDue(t.Context(), at(2026, 11, 6, 18, 30)); n != 0 || *calls != 2 || *failed != 0 {
		t.Errorf("after the retry sent it: sent %d more, %d calls, told %d times", n, *calls, *failed)
	}
}

func TestSendDueGivesUpWhenNoRetryFits(t *testing.T) {
	s, calls, failed := failingSender(t, at(2026, 11, 6, 18, 58), -1)
	_, _ = s.SendDue(t.Context(), at(2026, 11, 6, 18, 58)) // a retry at 19:03 is past the window
	if *calls != 1 || *failed != 1 || !claimed(t, s) {
		t.Errorf("%d calls, told %d times, claimed %v; want 1, once, claimed", *calls, *failed, claimed(t, s))
	}
}

func TestSendDueReleasesASendCutOffByShutdown(t *testing.T) {
	s, _, failed := failingSender(t, at(2026, 11, 6, 18, 1), 0)
	ctx, cancel := context.WithCancel(t.Context())
	s.Deliver = func(ctx context.Context, _ int64, _ time.Time, _ []link.Character) error {
		cancel()
		return ctx.Err()
	}
	if _, err := s.SendDue(ctx, at(2026, 11, 6, 18, 1)); !errors.Is(err, context.Canceled) {
		t.Errorf("SendDue = %v, want context.Canceled", err)
	}
	if claimed(t, s) || *failed != 0 {
		t.Errorf("claimed %v, told %d times: a send cut off by shutdown is released, for the next start",
			claimed(t, s), *failed)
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

// TestSendDueDoesNotRetryWhatMayHaveBeenSent: a send that may have reached the user (ErrMaybeSent) stays claimed
// and isn't tried again or followed by the failure DM, so nobody gets a digest twice, at shutdown either.
func TestSendDueDoesNotRetryWhatMayHaveBeenSent(t *testing.T) {
	s, calls, failed := failingSender(t, at(2026, 11, 6, 18, 1), 0)
	s.Deliver = func(context.Context, int64, time.Time, []link.Character) error {
		*calls++
		return fmt.Errorf("send DM: %w: context deadline exceeded", digest.ErrMaybeSent)
	}
	if _, err := s.SendDue(t.Context(), at(2026, 11, 6, 18, 1)); !errors.Is(err, digest.ErrMaybeSent) {
		t.Errorf("SendDue = %v, want the error reported", err)
	}
	for _, m := range []int{6, 16, 30} {
		if _, err := s.SendDue(t.Context(), at(2026, 11, 6, 18, m)); err != nil {
			t.Error(err)
		}
	}
	if *calls != 1 || *failed != 0 || !claimed(t, s) {
		t.Errorf("%d calls, told %d times, claimed %v; want 1, none, claimed", *calls, *failed, claimed(t, s))
	}

	s, _, _ = failingSender(t, at(2026, 11, 6, 18, 1), 0)
	ctx, cancel := context.WithCancel(t.Context())
	s.Deliver = func(context.Context, int64, time.Time, []link.Character) error {
		cancel()
		return fmt.Errorf("send DM: %w: %w", digest.ErrMaybeSent, context.Canceled)
	}
	if _, err := s.SendDue(ctx, at(2026, 11, 6, 18, 1)); !errors.Is(err, context.Canceled) {
		t.Errorf("SendDue = %v, want context.Canceled", err)
	}
	if !claimed(t, s) {
		t.Error("cut off by shutdown after it may have gone out: should stay claimed")
	}
}

// TestSendDueForgetsRetriesPastTheirWindow: a failed digest whose user leaves the slot (mutes, say) before its
// retry is dropped once the slot's window is over, not kept for the life of the process.
func TestSendDueForgetsRetriesPastTheirWindow(t *testing.T) {
	s, calls, _ := failingSender(t, at(2026, 11, 6, 18, 1), 1)
	if _, err := s.SendDue(t.Context(), at(2026, 11, 6, 18, 1)); err == nil {
		t.Fatal("the first send fails")
	}
	if ok, err := digest.SetMuted(t.Context(), s.DB, 1001, true, at(2026, 11, 6, 18, 2)); err != nil || !ok {
		t.Fatalf("SetMuted = %v, %v", ok, err)
	}
	if n := digest.PendingRetries(s); n != 1 {
		t.Fatalf("%d pending retries after the failure, want 1", n)
	}
	if _, err := s.SendDue(t.Context(), at(2026, 11, 6, 19, 1)); err != nil {
		t.Error(err)
	}
	if n := digest.PendingRetries(s); n != 0 || *calls != 1 {
		t.Errorf("%d pending retries and %d calls after the window, want none and 1", n, *calls)
	}
}
