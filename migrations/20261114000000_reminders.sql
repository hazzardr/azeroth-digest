-- +goose Up
-- Reminders: a DM at the start of a part of the day (New York) when it's
-- time to buy or sell one of the user's crafts, by its plan or its prices
-- right now. Opt in with /remind; a row here means they're on. night says
-- whether they also come at night (00:00-06:00).
CREATE TABLE reminder_settings (
    discord_user_id INTEGER   PRIMARY KEY REFERENCES linked_accounts (discord_user_id) ON DELETE CASCADE,
    night           INTEGER   NOT NULL CHECK (night IN (0, 1)),
    updated_at      TIMESTAMP NOT NULL
);

-- One row per part of the day each user's reminder was worked out for (the
-- part's start in UTC), claimed before it's worked out so it goes at most
-- once, whether or not there was anything to say. Kept a week.
CREATE TABLE reminder_deliveries (
    discord_user_id INTEGER   NOT NULL REFERENCES linked_accounts (discord_user_id) ON DELETE CASCADE,
    part_at         TIMESTAMP NOT NULL,
    sent_at         TIMESTAMP NOT NULL,
    PRIMARY KEY (discord_user_id, part_at)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE reminder_deliveries;
DROP TABLE reminder_settings;
