-- +goose Up
-- Which characters' professions each user wants in their digest, and a
-- picture for each character.
--
-- digest_professions is keyed to the Discord user, not to the character rows:
-- re-linking and the hourly refresh rewrite characters and professions, and
-- the user's choices must survive that. Choices for a character or profession
-- the account no longer has are dropped when the link is stored. Unlinking, or
-- the Battle.net account moving to another Discord user, deletes them with the
-- linked_accounts row.
--
-- A character with at least one chosen profession is "selected": the hourly
-- refresh re-reads its professions and recipes.
CREATE TABLE digest_professions (
    discord_user_id INTEGER NOT NULL REFERENCES linked_accounts (discord_user_id) ON DELETE CASCADE,
    region          TEXT    NOT NULL,
    character_id    INTEGER NOT NULL,
    profession_id   INTEGER NOT NULL,
    PRIMARY KEY (discord_user_id, region, character_id, profession_id)
) WITHOUT ROWID;

-- The character's portrait (the profile's "avatar" render), or its class icon
-- when Blizzard hasn't rendered one; '' when neither could be read.
ALTER TABLE characters ADD COLUMN image_url TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE characters DROP COLUMN image_url;
DROP TABLE digest_professions;
