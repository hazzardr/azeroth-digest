-- +goose Up
-- When each user gets their digest DM, and which digests have gone out.
--
-- Digests go out in two fixed slots, 09:00 and 18:00 New York time
-- (America/New_York, so the wall-clock time holds through daylight saving).
-- A user picks the slots and the days of the week; there is no schedule until
-- they run /schedule. muted keeps the schedule but sends nothing (/mute
-- toggles it; saving /schedule clears it). Both tables go with the
-- linked_accounts row on /unlink.
--
-- days is a bitmask of New York weekdays, bit 0 Sunday through bit 6
-- Saturday (Go's time.Weekday), 1..127: a schedule always has at least one day.
CREATE TABLE digest_schedules (
    discord_user_id INTEGER   PRIMARY KEY REFERENCES linked_accounts (discord_user_id) ON DELETE CASCADE,
    morning         INTEGER   NOT NULL CHECK (morning IN (0, 1)),
    evening         INTEGER   NOT NULL CHECK (evening IN (0, 1)),
    days            INTEGER   NOT NULL CHECK (days BETWEEN 1 AND 127),
    muted           INTEGER   NOT NULL DEFAULT 0 CHECK (muted IN (0, 1)),
    updated_at      TIMESTAMP NOT NULL,
    CHECK (morning = 1 OR evening = 1)
);

-- One row per digest claimed for sending, keyed by the slot it belongs to (the
-- slot's time in UTC). The sender inserts the row before sending, so a
-- restart or a second tick inside the same slot never sends twice. A send
-- that fails (for example the user blocked DMs from apps) isn't retried.
CREATE TABLE digest_deliveries (
    discord_user_id INTEGER   NOT NULL REFERENCES linked_accounts (discord_user_id) ON DELETE CASCADE,
    slot_at         TIMESTAMP NOT NULL,
    sent_at         TIMESTAMP NOT NULL,
    PRIMARY KEY (discord_user_id, slot_at)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE digest_deliveries;
DROP TABLE digest_schedules;
