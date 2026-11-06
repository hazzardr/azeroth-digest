-- +goose Up
-- Battle.net links: which Discord user owns which WoW: Forever characters.
--
-- Model:
--   link_states                        (pending /link logins)
--   linked_accounts ─< characters ─< character_professions ─< character_recipes
--
-- /link stores a link_states row and DMs the user a Battle.net login URL that
-- carries a random OAuth state. Only the state's SHA-256 is stored. The
-- callback deletes the row as it reads it, so a state works once, and rejects
-- it after expires_at (10 minutes). The Discord user comes from this row,
-- never from the browser, so a login link sent to someone else can't attach
-- their Battle.net account to the wrong Discord user.
--
-- The Battle.net user token is never stored. The callback uses it once to read
-- the account's character list, then drops it. Professions and recipes come
-- from the public character profile, read with the app token.
--
-- One Battle.net account links to one Discord user: linking it again from a
-- different Discord user moves it (that user just proved they own it).
--
-- Discord user IDs are snowflakes, stored as INTEGER.
CREATE TABLE link_states (
    state_hash      BLOB      PRIMARY KEY,
    discord_user_id INTEGER   NOT NULL,
    expires_at      TIMESTAMP NOT NULL
) WITHOUT ROWID;

CREATE TABLE linked_accounts (
    discord_user_id      INTEGER   PRIMARY KEY,
    region               TEXT      NOT NULL CHECK (region IN ('us', 'eu', 'kr', 'tw')),
    battlenet_account_id INTEGER   NOT NULL,
    linked_at            TIMESTAMP NOT NULL,
    UNIQUE (region, battlenet_account_id)
);

-- slug is the API's name for the character ("shuggie-nite"): Forever names are
-- unique per region, so profile URLs have no realm.
CREATE TABLE characters (
    region          TEXT      NOT NULL,
    character_id    INTEGER   NOT NULL,
    discord_user_id INTEGER   NOT NULL REFERENCES linked_accounts (discord_user_id) ON DELETE CASCADE,
    slug            TEXT      NOT NULL,
    name            TEXT      NOT NULL,
    surname         TEXT      NOT NULL DEFAULT '',
    level           INTEGER   NOT NULL,
    class_name      TEXT      NOT NULL,
    race_name       TEXT      NOT NULL,
    faction         TEXT      NOT NULL,
    updated_at      TIMESTAMP NOT NULL,
    PRIMARY KEY (region, character_id)
);

CREATE INDEX characters_owner ON characters (discord_user_id);

-- Classic-era professions have a single skill tier; its skill is stored here.
-- secondary: Cooking, First Aid and Fishing, which don't count toward the two
-- primary professions.
CREATE TABLE character_professions (
    region           TEXT    NOT NULL,
    character_id     INTEGER NOT NULL,
    profession_id    INTEGER NOT NULL,
    name             TEXT    NOT NULL,
    secondary        INTEGER NOT NULL CHECK (secondary IN (0, 1)),
    skill_points     INTEGER NOT NULL,
    max_skill_points INTEGER NOT NULL,
    PRIMARY KEY (region, character_id, profession_id),
    FOREIGN KEY (region, character_id) REFERENCES characters (region, character_id) ON DELETE CASCADE
) WITHOUT ROWID;

CREATE TABLE character_recipes (
    region        TEXT    NOT NULL,
    character_id  INTEGER NOT NULL,
    profession_id INTEGER NOT NULL,
    recipe_id     INTEGER NOT NULL,
    name          TEXT    NOT NULL,
    PRIMARY KEY (region, character_id, profession_id, recipe_id),
    FOREIGN KEY (region, character_id, profession_id)
        REFERENCES character_professions (region, character_id, profession_id) ON DELETE CASCADE
) WITHOUT ROWID;

-- Who knows a recipe, for crafting lookups.
CREATE INDEX character_recipes_recipe ON character_recipes (recipe_id);

-- +goose Down
DROP TABLE character_recipes;
DROP TABLE character_professions;
DROP TABLE characters;
DROP TABLE linked_accounts;
DROP TABLE link_states;
