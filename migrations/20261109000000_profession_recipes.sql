-- +goose Up
-- Every recipe each profession has, from the static API (profession ->
-- skill tier -> categories), for professions a linked character has learned.
-- The digest prices the ones a user doesn't know yet, to suggest recipes
-- worth learning. professions_synced records when each list was fetched.
CREATE TABLE profession_recipes (
    profession_id INTEGER NOT NULL,
    recipe_id     INTEGER NOT NULL,
    PRIMARY KEY (profession_id, recipe_id)
) WITHOUT ROWID;

CREATE TABLE professions_synced (
    profession_id INTEGER   PRIMARY KEY,
    fetched_at    TIMESTAMP NOT NULL
);

-- +goose Down
DROP TABLE professions_synced;
DROP TABLE profession_recipes;
