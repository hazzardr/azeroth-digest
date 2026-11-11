// Package digest schedules the digest DMs: two fixed slots a day, 09:00 and 18:00 New York time, on the days
// each user picks. It decides who is due and claims each delivery once; rendering and sending are the bot's.
package digest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	_ "time/tzdata" // embed the zone database: the VM's may be minimal, and the slots must follow New York's DST

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/metrics"
)

// Location is where the slots' wall-clock times hold, through daylight saving.
var Location = mustLoad("America/New_York")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(fmt.Sprintf("load %s: %v", name, err)) // embedded by time/tzdata, so this can't fail at runtime
	}
	return loc
}

// Slot is one of the two daily delivery times.
type Slot int

const (
	Morning Slot = iota // 09:00 New York
	Evening             // 18:00 New York
)

var slotHours = map[Slot]int{Morning: 9, Evening: 18}

// String is how the slot reads to users.
func (s Slot) String() string {
	if s == Evening {
		return "6 PM"
	}
	return "9 AM"
}

// at is the slot's time on the New York date of day.
func (s Slot) at(day time.Time) time.Time {
	d := day.In(Location)
	return time.Date(d.Year(), d.Month(), d.Day(), slotHours[s], 0, 0, 0, Location)
}

// Window is how long after a slot's time a digest still goes out, so a restart just after 09:00 sends late
// rather than skipping the morning.
const Window = time.Hour

// AllDays is every weekday in the Days bitmask.
const AllDays = 1<<7 - 1

// Schedule is when one user gets their digest.
type Schedule struct {
	Morning, Evening bool
	// Days is a bitmask of New York weekdays: bit 0 Sunday through bit 6 Saturday (time.Weekday).
	Days  uint8
	Muted bool
}

// On reports whether the schedule includes a weekday.
func (s Schedule) On(d time.Weekday) bool { return s.Days&(1<<d) != 0 }

// slots lists the schedule's slots in delivery order.
func (s Schedule) slots() []Slot {
	var out []Slot
	if s.Morning {
		out = append(out, Morning)
	}
	if s.Evening {
		out = append(out, Evening)
	}
	return out
}

// Next is the schedule's next delivery strictly after now, ignoring Muted; zero if it has no slot or day.
func (s Schedule) Next(now time.Time) time.Time {
	for i := range 8 { // today plus the next 7 days covers every weekday
		day := now.In(Location).AddDate(0, 0, i)
		if !s.On(day.Weekday()) {
			continue
		}
		for _, slot := range s.slots() {
			if t := slot.at(day); t.After(now) {
				return t
			}
		}
	}
	return time.Time{}
}

// Describe says when the digest goes out, e.g. "twice a day (9 AM and 6 PM Eastern) on weekdays".
func (s Schedule) Describe() string {
	var when string
	switch {
	case s.Morning && s.Evening:
		when = "twice a day (9 AM and 6 PM Eastern)"
	case s.Evening:
		when = "once a day at 6 PM Eastern"
	default:
		when = "once a day at 9 AM Eastern"
	}
	return when + " " + describeDays(s.Days)
}

func describeDays(days uint8) string {
	switch days & AllDays {
	case AllDays:
		return "every day"
	case 0b0111110:
		return "on weekdays"
	case 0b1000001:
		return "on weekends"
	}
	var names []string
	for d := time.Monday; ; d = (d + 1) % 7 { // Monday first, Sunday last
		if days&(1<<d) != 0 {
			names = append(names, d.String()[:3])
		}
		if d == time.Sunday {
			break
		}
	}
	return "on " + strings.Join(names, ", ")
}

// Get returns the user's schedule; false if they haven't set one.
func Get(ctx context.Context, sqlDB *sql.DB, discordUserID int64) (Schedule, bool, error) {
	row, err := db.New(sqlDB).GetDigestSchedule(ctx, discordUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return Schedule{}, false, nil
	}
	if err != nil {
		return Schedule{}, false, fmt.Errorf("get digest schedule: %w", err)
	}
	days := uint8(row.Days) //nolint:gosec // a CHECK keeps days in 1..127
	return Schedule{Morning: row.Morning == 1, Evening: row.Evening == 1, Days: days, Muted: row.Muted == 1}, true, nil
}

// ErrNotLinked means the user has no linked Battle.net account, so there's nothing to schedule.
var ErrNotLinked = errors.New("no linked Battle.net account")

// Save stores the user's schedule and unmutes it.
func Save(ctx context.Context, sqlDB *sql.DB, discordUserID int64, s Schedule, now time.Time) error {
	if !s.Morning && !s.Evening {
		return errors.New("a schedule needs a slot")
	}
	if s.Days&AllDays == 0 {
		return errors.New("a schedule needs a day")
	}
	err := db.New(sqlDB).UpsertDigestSchedule(ctx, db.UpsertDigestScheduleParams{
		DiscordUserID: discordUserID, Morning: boolInt(s.Morning), Evening: boolInt(s.Evening),
		Days: int64(s.Days & AllDays), UpdatedAt: now.UTC(),
	})
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return ErrNotLinked
	}
	if err != nil {
		return fmt.Errorf("save digest schedule: %w", err)
	}
	return nil
}

// SetMuted mutes or unmutes the user's schedule; false if they have none.
func SetMuted(ctx context.Context, sqlDB *sql.DB, discordUserID int64, muted bool, now time.Time) (bool, error) {
	n, err := db.New(sqlDB).SetDigestMuted(ctx, db.SetDigestMutedParams{
		Muted: boolInt(muted), UpdatedAt: now.UTC(), DiscordUserID: discordUserID,
	})
	if err != nil {
		return false, fmt.Errorf("set digest muted: %w", err)
	}
	return n > 0, nil
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// Deliver renders and sends one digest. The slot is when it was due. An error wrapping ErrMaybeSent means the
// digest may have reached the user anyway.
type Deliver func(ctx context.Context, discordUserID int64, slot time.Time, chars []link.Character) error

// ErrMaybeSent marks a send that failed after the message may have gone out: the request reached Discord, but
// no answer came back (a timeout, a dropped connection, shutdown) or Discord failed on its side. Such a digest
// stays claimed and isn't tried again, so it's never sent twice.
var ErrMaybeSent = errors.New("the digest may have been sent")

// retryAfter is how long a failed digest waits before each try again: 5 then 10 minutes, all inside Window.
var retryAfter = []time.Duration{5 * time.Minute, 10 * time.Minute}

// retryKey is one user's digest for one slot.
type retryKey struct {
	userID int64
	slot   time.Time
}

// retry is a failed digest waiting to be tried again.
type retry struct {
	failures int
	next     time.Time
}

// Sender sends the digests that are due.
type Sender struct {
	DB         *sql.DB
	Characters func(ctx context.Context, discordUserID int64) ([]link.Character, error)
	Deliver    Deliver
	// Failed tells the user their digest for slot couldn't be sent after every try; nil skips it.
	Failed func(ctx context.Context, discordUserID int64, slot time.Time) error

	retries map[retryKey]retry // failed digests waiting to be tried again; one goroutine runs SendDue
}

// SendDue sends every digest due at now: for each slot whose window holds now, every user on that slot and
// weekday who hasn't had it yet. Each delivery is claimed in the database before it's sent, so it goes out at
// most once even across restarts. A failed one is released and tried again after each of retryAfter, inside
// the slot's window; after the last try it stays claimed and Failed tells the user. A send cut off by shutdown
// is released, for the next start to pick up, unless it may have gone out (ErrMaybeSent): that one stays claimed.
// It returns how many were sent.
func (s *Sender) SendDue(ctx context.Context, now time.Time) (int, error) {
	for k := range s.retries { // retries whose slot's window is over, say after the user muted
		if !now.Before(k.slot.Add(Window)) {
			delete(s.retries, k)
		}
	}
	sent := 0
	var errs []error
	for _, slot := range []Slot{Morning, Evening} {
		at := slot.at(now)
		if now.Before(at) || !now.Before(at.Add(Window)) {
			continue
		}
		n, err := s.sendSlot(ctx, slot, at, now)
		sent += n
		if ctx.Err() != nil {
			return sent, ctx.Err()
		}
		errs = append(errs, err)
	}
	return sent, errors.Join(errs...)
}

// sendSlot sends the slot's due digests, skipping failed ones still waiting to be tried again.
func (s *Sender) sendSlot(ctx context.Context, slot Slot, at, now time.Time) (int, error) {
	due, err := db.New(s.DB).ListDueDigests(ctx, db.ListDueDigestsParams{
		EveningSlot: int64(slot), Weekday: int64(at.Weekday()), SlotAt: at.UTC(),
	})
	if err != nil {
		return 0, fmt.Errorf("list due digests: %w", err)
	}
	sent := 0
	var errs []error
	for _, userID := range due {
		key := retryKey{userID, at}
		if r, ok := s.retries[key]; ok && now.Before(r.next) {
			continue
		}
		ok, err := s.sendOne(ctx, userID, at, now)
		switch {
		case errors.Is(err, ErrMaybeSent):
			delete(s.retries, key)
			metrics.Digests.WithLabelValues(metrics.DigestMaybeSent).Inc()
			slog.WarnContext(ctx, "send digest, may have been sent, so not trying again",
				slog.Int64("discord_user", userID), slog.Any("err", err))
			if ctx.Err() != nil {
				return sent, ctx.Err()
			}
			errs = append(errs, err)
		case err != nil && ctx.Err() != nil:
			s.release(ctx, userID, at)
			return sent, ctx.Err()
		case err != nil:
			errs = append(errs, s.failed(ctx, key, now, err))
		default:
			delete(s.retries, key)
			if ok {
				sent++
				metrics.Digests.WithLabelValues(metrics.DigestSent).Inc()
			}
		}
	}
	return sent, errors.Join(errs...)
}

// failed handles a digest whose send failed: released for another try if one fits in the slot's window,
// otherwise left claimed with the user told. It returns err, for SendDue to report.
func (s *Sender) failed(ctx context.Context, key retryKey, now time.Time, err error) error {
	r := s.retries[key]
	r.failures++
	if r.failures <= len(retryAfter) {
		r.next = now.Add(retryAfter[r.failures-1])
		if r.next.Before(key.slot.Add(Window)) {
			if s.retries == nil {
				s.retries = map[retryKey]retry{}
			}
			s.retries[key] = r
			s.release(ctx, key.userID, key.slot)
			metrics.Digests.WithLabelValues(metrics.DigestRetrying).Inc()
			slog.WarnContext(ctx, "send digest, will try again", slog.Int64("discord_user", key.userID),
				slog.Int("failures", r.failures), slog.Time("next", r.next), slog.Any("err", err))
			return err
		}
	}
	delete(s.retries, key)
	metrics.Digests.WithLabelValues(metrics.DigestFailed).Inc()
	slog.WarnContext(ctx, "send digest, giving up", slog.Int64("discord_user", key.userID),
		slog.Int("failures", r.failures), slog.Any("err", err))
	if s.Failed != nil {
		if ferr := s.Failed(ctx, key.userID, key.slot); ferr != nil {
			slog.WarnContext(ctx, "tell user their digest failed", slog.Int64("discord_user", key.userID),
				slog.Any("err", ferr))
		}
	}
	return err
}

// release undoes a delivery's claim, so the slot is due again. It runs even after ctx is done (a send cut off by
// shutdown), so it isn't cancelled with ctx.
func (s *Sender) release(ctx context.Context, userID int64, slot time.Time) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := db.New(s.DB).ReleaseDigestDelivery(ctx, db.ReleaseDigestDeliveryParams{
		DiscordUserID: userID, SlotAt: slot.UTC(),
	}); err != nil {
		slog.WarnContext(ctx, "release digest claim", slog.Int64("discord_user", userID), slog.Any("err", err))
	}
}

func (s *Sender) sendOne(ctx context.Context, userID int64, slot, now time.Time) (bool, error) {
	claimed, err := db.New(s.DB).ClaimDigestDelivery(ctx, db.ClaimDigestDeliveryParams{
		DiscordUserID: userID, SlotAt: slot.UTC(), SentAt: now.UTC(),
	})
	if err != nil {
		return false, fmt.Errorf("claim delivery: %w", err)
	}
	if claimed == 0 {
		return false, nil // another tick got it
	}
	chars, err := s.Characters(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("read characters: %w", err)
	}
	if err := s.Deliver(ctx, userID, slot, chars); err != nil {
		return false, fmt.Errorf("deliver: %w", err)
	}
	return true, nil
}

// Run checks for due digests every minute until ctx is done.
func (s *Sender) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if n, err := s.SendDue(ctx, time.Now()); n > 0 || err != nil {
			slog.InfoContext(ctx, "digests sent", slog.Int("sent", n), slog.Bool("errors", err != nil))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
