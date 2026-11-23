-- +goose Up
-- Addon download tokens, issued with /addon: one per user. Only the token's
-- SHA-256 is kept, never the token, so a copy of the database lets no one
-- download. name is the user's Discord username when it was issued, which
-- logs and metrics label their downloads with. Unlinking removes it along
-- with the account.
CREATE TABLE addon_tokens (
    discord_user_id INTEGER   PRIMARY KEY REFERENCES linked_accounts (discord_user_id) ON DELETE CASCADE,
    token_hash      BLOB      NOT NULL UNIQUE,
    name            TEXT      NOT NULL,
    created_at      TIMESTAMP NOT NULL,
    last_used_at    TIMESTAMP
);

-- +goose Down
DROP TABLE addon_tokens;
