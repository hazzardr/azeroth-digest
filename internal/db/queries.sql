-- name: InsertSnapshot :one
-- Returns sql.ErrNoRows when this publication is already stored.
INSERT INTO snapshots (region, ruleset_id, auction_house_id, kind, last_modified, fetched_at, listings)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING
RETURNING id;

-- name: LatestSnapshotTime :one
-- The newest stored publication of one AH and kind, for If-Modified-Since. sql.ErrNoRows: none stored yet.
-- Times are stored in UTC in one fixed format, so text order is time order.
SELECT last_modified
FROM snapshots
WHERE region = ? AND ruleset_id = ? AND auction_house_id = ? AND kind = ?
ORDER BY last_modified DESC
LIMIT 1;

-- name: InsertItemPrice :exec
INSERT INTO item_prices (snapshot_id, item_id, bonus_lists, min_unit_buyout, median_unit_buyout, quantity, auctions)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: LatestItemPrices :many
-- An item's prices, per variant, in the newest snapshot of each auction house and kind it appears in.
SELECT s.auction_house_id, s.kind, s.last_modified, p.bonus_lists, p.min_unit_buyout, p.median_unit_buyout, p.quantity, p.auctions
FROM item_prices p
JOIN snapshots s ON s.id = p.snapshot_id
WHERE p.item_id = sqlc.arg(item_id)
  AND s.region = sqlc.arg(region)
  AND s.last_modified = (
      SELECT MAX(s2.last_modified)
      FROM snapshots s2
      WHERE s2.region = s.region
        AND s2.ruleset_id = s.ruleset_id
        AND s2.auction_house_id = s.auction_house_id
        AND s2.kind = s.kind
  )
ORDER BY s.auction_house_id, s.kind, p.bonus_lists;

-- name: InsertLinkState :exec
INSERT INTO link_states (state_hash, discord_user_id, expires_at)
VALUES (?, ?, ?);

-- name: DeleteExpiredLinkStates :exec
DELETE FROM link_states
WHERE expires_at <= ?;

-- name: TakeLinkState :one
-- Deletes and returns a pending login, so each state works once. sql.ErrNoRows: unknown or already used.
DELETE FROM link_states
WHERE state_hash = ?
RETURNING discord_user_id, expires_at;

-- name: DeleteOtherLinksToAccount :exec
-- Before linking a Battle.net account, detach it from any other Discord user (cascades to their characters).
DELETE FROM linked_accounts
WHERE region = ? AND battlenet_account_id = ? AND discord_user_id != ?;

-- name: UpsertLinkedAccount :exec
INSERT INTO linked_accounts (discord_user_id, region, battlenet_account_id, linked_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (discord_user_id) DO UPDATE SET
    region = excluded.region,
    battlenet_account_id = excluded.battlenet_account_id,
    linked_at = excluded.linked_at;

-- name: DeleteCharactersForUser :exec
-- Cascades to professions and recipes; a re-link stores the account's current characters fresh.
DELETE FROM characters
WHERE discord_user_id = ?;

-- name: InsertCharacter :exec
INSERT INTO characters (region, character_id, discord_user_id, slug, name, surname, level, class_name, race_name,
                        faction, image_url, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: InsertCharacterProfession :exec
INSERT INTO character_professions (region, character_id, profession_id, name, secondary, skill_points,
                                   max_skill_points)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: InsertCharacterRecipe :exec
INSERT INTO character_recipes (region, character_id, profession_id, recipe_id, name)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: DeleteLinkedAccount :execrows
-- Unlink: cascades to the user's characters, professions and recipes.
DELETE FROM linked_accounts
WHERE discord_user_id = ?;

-- name: ListCharacters :many
SELECT region, character_id, slug, name, surname, level, class_name, race_name, faction, image_url, updated_at
FROM characters
WHERE discord_user_id = ?
ORDER BY level DESC, name, surname;

-- name: ListCharacterProfessions :many
SELECT p.character_id, p.profession_id, p.name, p.secondary, p.skill_points, p.max_skill_points
FROM character_professions p
JOIN characters c ON c.region = p.region AND c.character_id = p.character_id
WHERE c.discord_user_id = ?
ORDER BY p.character_id, p.secondary, p.name;

-- name: ListDigestProfessions :many
SELECT character_id, profession_id
FROM digest_professions
WHERE discord_user_id = ?;

-- name: DeleteDigestProfessionsForCharacter :exec
DELETE FROM digest_professions
WHERE discord_user_id = ? AND region = ? AND character_id = ?;

-- name: InsertDigestProfession :exec
-- Only stores a profession the user's own character has, so a forged modal can't select anyone else's.
INSERT INTO digest_professions (discord_user_id, region, character_id, profession_id)
SELECT c.discord_user_id, p.region, p.character_id, p.profession_id
FROM character_professions p
JOIN characters c ON c.region = p.region AND c.character_id = p.character_id
WHERE c.discord_user_id = sqlc.arg(discord_user_id)
  AND p.region = sqlc.arg(region)
  AND p.character_id = sqlc.arg(character_id)
  AND p.profession_id = sqlc.arg(profession_id)
ON CONFLICT DO NOTHING;

-- name: DeleteStaleDigestProfessions :exec
-- Drops choices for characters or professions the user's account no longer has.
DELETE FROM digest_professions
WHERE digest_professions.discord_user_id = ?
  AND NOT EXISTS (
      SELECT 1
      FROM character_professions p
      JOIN characters c ON c.region = p.region AND c.character_id = p.character_id
      WHERE c.discord_user_id = digest_professions.discord_user_id
        AND p.region = digest_professions.region
        AND p.character_id = digest_professions.character_id
        AND p.profession_id = digest_professions.profession_id
  );

-- name: ListSelectedCharacters :many
-- Characters with at least one profession in someone's digest, for the hourly refresh.
SELECT DISTINCT c.region, c.character_id, c.slug
FROM characters c
JOIN digest_professions d ON d.region = c.region AND d.character_id = c.character_id
WHERE c.region = ?
ORDER BY c.character_id;

-- name: DeleteCharacterProfessions :exec
-- Cascades to recipes; the refresh stores the character's current professions fresh.
DELETE FROM character_professions
WHERE region = ? AND character_id = ?;

-- name: TouchCharacter :exec
UPDATE characters
SET updated_at = ?
WHERE region = ? AND character_id = ?;

-- name: ListCharactersWithoutProfessions :many
-- Linked characters with no professions stored, usually because Blizzard hasn't published their profile yet;
-- the hourly refresh checks them so new professions show up without a re-link.
SELECT c.region, c.character_id, c.slug
FROM characters c
WHERE c.region = ?
  AND NOT EXISTS (
      SELECT 1 FROM character_professions p
      WHERE p.region = c.region AND p.character_id = c.character_id
  )
ORDER BY c.character_id;

-- name: UpdateCharacterImage :exec
UPDATE characters
SET image_url = ?
WHERE region = ? AND character_id = ?;
