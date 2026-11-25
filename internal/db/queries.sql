-- name: InsertSnapshot :one
-- Returns sql.ErrNoRows when this publication is already stored.
INSERT INTO snapshots (region, ruleset_id, auction_house_id, kind, last_modified, fetched_at, listings,
                       sales_estimated)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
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
INSERT INTO item_prices (snapshot_id, item_id, bonus_lists, min_unit_buyout, p10_unit_buyout, p25_unit_buyout,
                         median_unit_buyout, quantity, auctions)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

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
                        faction, image_url, ruleset_id, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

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
SELECT region, character_id, slug, name, surname, level, class_name, race_name, faction, image_url, ruleset_id,
       updated_at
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

-- name: GetDigestSchedule :one
-- sql.ErrNoRows: the user has no schedule yet.
SELECT morning, evening, days, muted
FROM digest_schedules
WHERE discord_user_id = ?;

-- name: UpsertDigestSchedule :exec
-- Saving a schedule also unmutes it.
INSERT INTO digest_schedules (discord_user_id, morning, evening, days, muted, updated_at)
VALUES (?, ?, ?, ?, 0, ?)
ON CONFLICT (discord_user_id) DO UPDATE SET
    morning = excluded.morning,
    evening = excluded.evening,
    days = excluded.days,
    muted = 0,
    updated_at = excluded.updated_at;

-- name: SetDigestMuted :execrows
-- 0 rows: the user has no schedule.
UPDATE digest_schedules
SET muted = ?, updated_at = ?
WHERE discord_user_id = ?;

-- name: ListDueDigests :many
-- Users whose digest goes out in this slot: not muted, the slot and weekday chosen, at least one profession in
-- the digest, and not already claimed for this slot.
SELECT s.discord_user_id
FROM digest_schedules s
WHERE s.muted = 0
  AND CASE CAST(sqlc.arg(evening_slot) AS INTEGER) WHEN 1 THEN s.evening ELSE s.morning END = 1
  AND (s.days >> sqlc.arg(weekday)) & 1 = 1
  AND EXISTS (SELECT 1 FROM digest_professions d WHERE d.discord_user_id = s.discord_user_id)
  AND NOT EXISTS (
      SELECT 1 FROM digest_deliveries x
      WHERE x.discord_user_id = s.discord_user_id AND x.slot_at = sqlc.arg(slot_at)
  )
ORDER BY s.discord_user_id;

-- name: ClaimDigestDelivery :execrows
-- 0 rows: already claimed for this slot.
INSERT INTO digest_deliveries (discord_user_id, slot_at, sent_at)
VALUES (?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: ReleaseDigestDelivery :exec
-- Undoes a claim whose send failed, so the slot can be tried again.
DELETE FROM digest_deliveries
WHERE discord_user_id = ? AND slot_at = ?;

-- name: ListUnknownRecipes :many
-- Recipes a linked character knows, or that a linked character's profession has, that aren't cached yet.
SELECT recipe_id FROM (
    SELECT recipe_id FROM character_recipes
    UNION
    SELECT recipe_id FROM profession_recipes
) AS wanted
WHERE NOT EXISTS (SELECT 1 FROM recipes x WHERE x.recipe_id = wanted.recipe_id)
ORDER BY recipe_id;

-- name: ListProfessionsToSync :many
-- Professions a linked character has whose recipe list hasn't been fetched since the given time.
SELECT DISTINCT p.profession_id
FROM character_professions p
WHERE NOT EXISTS (
    SELECT 1 FROM professions_synced s
    WHERE s.profession_id = p.profession_id AND s.fetched_at >= sqlc.arg(since)
)
ORDER BY p.profession_id;

-- name: InsertProfessionRecipe :exec
INSERT INTO profession_recipes (profession_id, recipe_id)
VALUES (?, ?)
ON CONFLICT DO NOTHING;

-- name: MarkProfessionSynced :exec
INSERT INTO professions_synced (profession_id, fetched_at)
VALUES (?, ?)
ON CONFLICT (profession_id) DO UPDATE SET fetched_at = excluded.fetched_at;

-- name: InsertRecipe :exec
INSERT INTO recipes (recipe_id, name, crafted_item_id, crafted_quantity, fetched_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT (recipe_id) DO UPDATE SET
    name = excluded.name,
    crafted_item_id = excluded.crafted_item_id,
    crafted_quantity = excluded.crafted_quantity,
    fetched_at = excluded.fetched_at;

-- name: DeleteRecipeReagents :exec
DELETE FROM recipe_reagents
WHERE recipe_id = ?;

-- name: InsertRecipeReagent :exec
-- A recipe can list the same reagent twice; the quantities add up.
INSERT INTO recipe_reagents (recipe_id, item_id, quantity)
VALUES (?, ?, ?)
ON CONFLICT (recipe_id, item_id) DO UPDATE SET quantity = recipe_reagents.quantity + excluded.quantity;

-- name: ListUnknownRecipeItems :many
-- Items that cached recipes make or use, not cached yet.
SELECT item_id FROM (
    SELECT crafted_item_id AS item_id FROM recipes WHERE crafted_item_id IS NOT NULL
    UNION
    SELECT item_id FROM recipe_reagents
) AS used
WHERE NOT EXISTS (SELECT 1 FROM items i WHERE i.item_id = used.item_id)
ORDER BY item_id;

-- name: ListUnknownListedItems :many
-- Items listed in snapshots fetched since the given time, not cached yet.
SELECT DISTINCT p.item_id
FROM snapshots s
JOIN item_prices p ON p.snapshot_id = s.id
WHERE s.fetched_at >= ?
  AND NOT EXISTS (SELECT 1 FROM items i WHERE i.item_id = p.item_id)
ORDER BY p.item_id;

-- name: InsertItem :exec
INSERT INTO items (item_id, name, quality, item_class_id, item_subclass_id, purchase_price, sell_price, binding,
                   fetched_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (item_id) DO UPDATE SET
    name = excluded.name,
    quality = excluded.quality,
    item_class_id = excluded.item_class_id,
    item_subclass_id = excluded.item_subclass_id,
    purchase_price = excluded.purchase_price,
    sell_price = excluded.sell_price,
    binding = excluded.binding,
    fetched_at = excluded.fetched_at;

-- name: ListCharactersWithoutRuleset :many
-- Characters whose ruleset hasn't been read yet: linked before it was stored, or the read failed.
SELECT region, character_id, slug
FROM characters
WHERE region = ? AND ruleset_id = 0
ORDER BY character_id;

-- name: UpdateCharacterRuleset :exec
UPDATE characters
SET ruleset_id = ?
WHERE region = ? AND character_id = ?;

-- name: ListDaysToRollUp :many
-- UTC days with snapshots published before the given time that haven't been summarized yet. Times are stored in
-- UTC as "YYYY-MM-DD HH:MM:SS...", so the first 10 characters are the day.
SELECT DISTINCT CAST(substr(s.last_modified, 1, 10) AS TEXT) AS day
FROM snapshots s
WHERE s.region = sqlc.arg(region)
  AND s.last_modified < sqlc.arg(before)
  AND NOT EXISTS (
      SELECT 1 FROM price_rollups r WHERE r.region = s.region AND r.day = substr(s.last_modified, 1, 10)
  )
ORDER BY day;

-- name: ListDaySnapshots :many
-- The snapshots published in [from, to), for one day's rollup.
SELECT id, auction_house_id, kind, sales_estimated
FROM snapshots
WHERE region = sqlc.arg(region) AND last_modified >= sqlc.arg(from_time) AND last_modified < sqlc.arg(to_time)
ORDER BY auction_house_id, kind, last_modified;

-- name: ListSnapshotPrices :many
SELECT item_id, bonus_lists, min_unit_buyout, p10_unit_buyout, p25_unit_buyout, median_unit_buyout, quantity
FROM item_prices
WHERE snapshot_id = ?;

-- name: UpsertDailyPrice :exec
INSERT INTO item_prices_daily (region, auction_house_id, kind, item_id, bonus_lists, day, min_unit_buyout,
                               p10_unit_buyout, p25_unit_buyout, median_unit_buyout, quantity, snapshots,
                               day_snapshots, units_sold, sales_snapshots)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (region, auction_house_id, item_id, bonus_lists, day, kind) DO UPDATE SET
    units_sold = excluded.units_sold,
    sales_snapshots = excluded.sales_snapshots,
    min_unit_buyout = excluded.min_unit_buyout,
    p10_unit_buyout = excluded.p10_unit_buyout,
    p25_unit_buyout = excluded.p25_unit_buyout,
    median_unit_buyout = excluded.median_unit_buyout,
    quantity = excluded.quantity,
    snapshots = excluded.snapshots,
    day_snapshots = excluded.day_snapshots;

-- name: InsertRollup :exec
INSERT INTO price_rollups (region, day, rolled_up_at)
VALUES (?, ?, ?)
ON CONFLICT (region, day) DO UPDATE SET rolled_up_at = excluded.rolled_up_at;

-- name: DeleteSnapshotsBefore :execrows
-- Prunes up to batch hourly snapshots of one kind (cascading to their item prices) published before the given
-- time, and only on days already summarized into item_prices_daily. Called in a loop: small batches keep each
-- write short, so the bot isn't locked out of the database while millions of rows go.
DELETE FROM snapshots
WHERE id IN (
    SELECT s.id
    FROM snapshots s
    WHERE s.region = sqlc.arg(region)
      AND s.kind = sqlc.arg(kind)
      AND s.last_modified < sqlc.arg(before)
      AND EXISTS (
          SELECT 1 FROM price_rollups r
          WHERE r.region = s.region AND r.day = substr(s.last_modified, 1, 10)
      )
    ORDER BY s.last_modified
    LIMIT sqlc.arg(batch)
);

-- name: ListUserRecipes :many
-- Every recipe the user's characters know that makes an item, one row per character and recipe, with whether
-- that character's profession is in the digest.
SELECT r.character_id, r.recipe_id, x.name, CAST(x.crafted_item_id AS INTEGER) AS crafted_item_id,
       x.crafted_quantity, p.profession_id, p.name AS profession,
       CAST(EXISTS (
           SELECT 1 FROM digest_professions d
           WHERE d.discord_user_id = c.discord_user_id AND d.region = r.region AND d.character_id = r.character_id
             AND d.profession_id = r.profession_id
       ) AS INTEGER) AS selected
FROM characters c
JOIN character_recipes r ON r.region = c.region AND r.character_id = c.character_id
JOIN character_professions p
    ON p.region = r.region AND p.character_id = r.character_id AND p.profession_id = r.profession_id
JOIN recipes x ON x.recipe_id = r.recipe_id
WHERE c.discord_user_id = sqlc.arg(discord_user_id)
  AND c.region = sqlc.arg(region)
  AND x.crafted_item_id IS NOT NULL
ORDER BY r.recipe_id, r.character_id;

-- name: ListUnfetchedDigestRecipes :many
-- The user's characters and digest professions with known recipes the game data sync hasn't fetched yet, so the
-- digest can say they're on the way rather than that nothing is crafted.
SELECT DISTINCT r.character_id, r.profession_id
FROM digest_professions d
JOIN character_recipes r
    ON r.region = d.region AND r.character_id = d.character_id AND r.profession_id = d.profession_id
WHERE d.discord_user_id = sqlc.arg(discord_user_id)
  AND d.region = sqlc.arg(region)
  AND NOT EXISTS (SELECT 1 FROM recipes x WHERE x.recipe_id = r.recipe_id)
ORDER BY r.character_id, r.profession_id;

-- name: ListRecipeReagents :many
SELECT recipe_id, item_id, quantity
FROM recipe_reagents
WHERE recipe_id IN (sqlc.slice(recipe_ids))
ORDER BY recipe_id, item_id;

-- name: ListItems :many
SELECT item_id, name, binding, purchase_price, item_class_id
FROM items
WHERE item_id IN (sqlc.slice(item_ids));

-- name: ListItemClasses :many
-- Known items in some item classes, with their class and subclass, for the addon's starter groups.
SELECT item_id, item_class_id, item_subclass_id
FROM items
WHERE item_class_id IN (sqlc.slice(class_ids))
ORDER BY item_id;

-- name: ListMarketSnapshots :many
-- An auction house's snapshots published since a time, to know how many hours a window should have.
SELECT kind, last_modified
FROM snapshots
WHERE region = sqlc.arg(region) AND auction_house_id = sqlc.arg(auction_house_id)
  AND last_modified >= sqlc.arg(since)
ORDER BY last_modified;

-- name: ListHourlyPrices :many
-- Hourly prices of the plain (no bonus) variant of some items on one auction house, since a time.
SELECT s.last_modified, p.item_id, p.min_unit_buyout, p.quantity
FROM snapshots s
JOIN item_prices p ON p.snapshot_id = s.id
WHERE s.region = sqlc.arg(region) AND s.auction_house_id = sqlc.arg(auction_house_id)
  AND s.last_modified >= sqlc.arg(since)
  AND p.bonus_lists = ''
  AND p.item_id IN (sqlc.slice(item_ids));

-- name: ListRolledUpDaysSince :many
SELECT day
FROM price_rollups
WHERE region = sqlc.arg(region) AND day >= sqlc.arg(since_day)
ORDER BY day;

-- name: ListDailyPrices :many
-- Daily prices of the plain variant of some items on one auction house, from a day on.
SELECT day, item_id, min_unit_buyout, quantity
FROM item_prices_daily
WHERE region = sqlc.arg(region) AND auction_house_id = sqlc.arg(auction_house_id)
  AND day >= sqlc.arg(since_day)
  AND bonus_lists = ''
  AND snapshots > 0 -- not items that only sold out
  AND item_id IN (sqlc.slice(item_ids));

-- name: ListAuctionItemsWithHistory :many
-- Items sold as single auctions (gear, recipes and the like) whose plain variant has a daily price on at least
-- min_days days from since_day on one auction house, poor (grey) items left out: the addon export's gear.
SELECT d.item_id
FROM item_prices_daily d
LEFT JOIN items i ON i.item_id = d.item_id
WHERE d.region = sqlc.arg(region) AND d.auction_house_id = sqlc.arg(auction_house_id)
  AND d.kind = 'auctions' AND d.bonus_lists = '' AND d.snapshots > 0
  AND d.day >= sqlc.arg(since_day)
  AND COALESCE(i.quality, '') != 'POOR'
GROUP BY d.item_id
HAVING COUNT(DISTINCT d.day) >= CAST(sqlc.arg(min_days) AS INTEGER)
ORDER BY d.item_id;

-- name: ListUnknownProfessionRecipes :many
-- Recipes in the given professions that make an item none of the user's characters know, for suggesting
-- recipes worth learning.
SELECT pr.profession_id, x.recipe_id, x.name, CAST(x.crafted_item_id AS INTEGER) AS crafted_item_id,
       x.crafted_quantity
FROM profession_recipes pr
JOIN recipes x ON x.recipe_id = pr.recipe_id
WHERE pr.profession_id IN (sqlc.slice(profession_ids))
  AND x.crafted_item_id IS NOT NULL
  AND NOT EXISTS (
      SELECT 1
      FROM character_recipes r
      JOIN characters c ON c.region = r.region AND c.character_id = r.character_id
      WHERE c.discord_user_id = sqlc.arg(discord_user_id) AND r.recipe_id = pr.recipe_id
  )
ORDER BY x.recipe_id;

-- name: GetItemIcon :one
SELECT url FROM item_icons WHERE item_id = ?;

-- name: InsertItemIcon :exec
INSERT INTO item_icons (item_id, url, fetched_at) VALUES (?, ?, ?)
ON CONFLICT (item_id) DO UPDATE SET url = excluded.url, fetched_at = excluded.fetched_at;

-- name: LatestPartRollup :one
-- The last New York day of a kind summarized into item_prices_parts; '' for none yet.
SELECT CAST(COALESCE(MAX(day), '') AS TEXT) AS day
FROM part_rollups
WHERE region = ? AND kind = ?;

-- name: FirstSnapshot :one
-- When the oldest snapshot of a kind still stored was published.
SELECT last_modified
FROM snapshots
WHERE region = ? AND kind = ?
ORDER BY last_modified
LIMIT 1;

-- name: ListKindSnapshots :many
-- The snapshots of a kind published in [from, to), for one New York day's parts.
SELECT id, auction_house_id, last_modified, sales_estimated
FROM snapshots
WHERE region = sqlc.arg(region) AND kind = sqlc.arg(kind)
  AND last_modified >= sqlc.arg(from_time) AND last_modified < sqlc.arg(to_time)
ORDER BY auction_house_id, last_modified;

-- name: ListSnapshotCraftedPrices :many
-- ListSnapshotPrices for crafted gear only: the plain variant of items a recipe makes.
SELECT item_id, bonus_lists, min_unit_buyout, p10_unit_buyout, p25_unit_buyout, median_unit_buyout, quantity
FROM item_prices
WHERE snapshot_id = sqlc.arg(snapshot_id)
  AND bonus_lists = ''
  AND item_id IN (SELECT crafted_item_id FROM recipes WHERE crafted_item_id IS NOT NULL);

-- name: ListCraftingRecipes :many
-- Every recipe that makes an item, for the addon data file's material costs.
SELECT recipe_id, name, CAST(crafted_item_id AS INTEGER) AS crafted_item_id, crafted_quantity
FROM recipes
WHERE crafted_item_id IS NOT NULL
ORDER BY recipe_id;

-- name: ListCraftedItems :many
-- Every item a recipe makes.
SELECT DISTINCT CAST(crafted_item_id AS INTEGER) AS item_id
FROM recipes
WHERE crafted_item_id IS NOT NULL;

-- name: UpsertPartPrice :exec
INSERT INTO item_prices_parts (region, auction_house_id, item_id, day, part, min_unit_buyout, p10_unit_buyout,
                               p25_unit_buyout, median_unit_buyout, quantity, snapshots, part_snapshots,
                               units_sold, sales_snapshots)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (region, auction_house_id, item_id, day, part) DO UPDATE SET
    units_sold = excluded.units_sold,
    sales_snapshots = excluded.sales_snapshots,
    min_unit_buyout = excluded.min_unit_buyout,
    p10_unit_buyout = excluded.p10_unit_buyout,
    p25_unit_buyout = excluded.p25_unit_buyout,
    median_unit_buyout = excluded.median_unit_buyout,
    quantity = excluded.quantity,
    snapshots = excluded.snapshots,
    part_snapshots = excluded.part_snapshots;

-- name: InsertPartRollup :exec
INSERT INTO part_rollups (region, kind, day, rolled_up_at)
VALUES (?, ?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: ListPartPrices :many
-- Every commodity's prices by part of day on one auction house, for New York days in [from_day, to_day).
SELECT item_id, day, part, min_unit_buyout, p25_unit_buyout, quantity, snapshots, part_snapshots,
       units_sold, sales_snapshots
FROM item_prices_parts
WHERE region = sqlc.arg(region) AND auction_house_id = sqlc.arg(auction_house_id)
  AND day >= sqlc.arg(from_day) AND day < sqlc.arg(to_day)
ORDER BY item_id, day, part;

-- name: SearchPartItems :many
-- Items with prices by part of day on an auction house whose name contains the query, names starting with it
-- first, for /timing's autocomplete. Items the static API doesn't know have no name (''), which Discord rejects
-- as a choice name, so they're left out.
SELECT i.item_id, i.name, CAST(i.name LIKE sqlc.arg(query) || '%' AS INTEGER) AS starts
FROM items i
WHERE i.name LIKE '%' || sqlc.arg(query) || '%'
  AND i.name != ''
  AND EXISTS (
      SELECT 1 FROM item_prices_parts p
      WHERE p.region = sqlc.arg(region) AND p.auction_house_id = sqlc.arg(auction_house_id)
        AND p.item_id = i.item_id
  )
ORDER BY starts DESC, i.name
LIMIT 25;

-- name: ListItemPartPrices :many
-- ListPartPrices for some items only.
SELECT item_id, day, part, min_unit_buyout, p25_unit_buyout, quantity, snapshots, part_snapshots,
       units_sold, sales_snapshots
FROM item_prices_parts
WHERE region = sqlc.arg(region) AND auction_house_id = sqlc.arg(auction_house_id)
  AND day >= sqlc.arg(from_day) AND day < sqlc.arg(to_day)
  AND item_id IN (sqlc.slice(item_ids))
ORDER BY item_id, day, part;

-- name: UsageStats :one
-- Counts for the /metrics gauges. A digest user has at least one profession in their digest; active and muted
-- split those with a schedule by its mute, as ListDueDigests does. last_snapshot is the Unix time of the newest
-- stored auction house publication, 0 for none.
SELECT
    (SELECT COUNT(*) FROM linked_accounts) AS linked_users,
    (SELECT COUNT(*) FROM characters) AS characters,
    (SELECT COUNT(DISTINCT discord_user_id) FROM digest_professions) AS digest_users,
    (SELECT COUNT(*)
     FROM digest_schedules s
     WHERE s.muted = 0
       AND EXISTS (SELECT 1 FROM digest_professions d WHERE d.discord_user_id = s.discord_user_id)) AS active_digests,
    (SELECT COUNT(*)
     FROM digest_schedules s
     WHERE s.muted = 1
       AND EXISTS (SELECT 1 FROM digest_professions d WHERE d.discord_user_id = s.discord_user_id)) AS muted_digests,
    (SELECT CAST(COALESCE(STRFTIME('%s', MAX(fetched_at)), 0) AS INTEGER) FROM snapshots) AS last_snapshot;

-- name: InsertItemSale :exec
INSERT INTO item_sales (snapshot_id, item_id, units_sold)
VALUES (?, ?, ?);

-- name: ListSnapshotSales :many
SELECT item_id, units_sold
FROM item_sales
WHERE snapshot_id = ?;

-- name: LatestMarketSnapshots :many
-- An auction house's newest snapshot of each kind, for prices right now.
SELECT s.id, s.kind, s.last_modified
FROM snapshots s
WHERE s.region = sqlc.arg(region) AND s.auction_house_id = sqlc.arg(auction_house_id)
  AND s.last_modified = (
      SELECT MAX(s2.last_modified)
      FROM snapshots s2
      WHERE s2.region = s.region AND s2.auction_house_id = s.auction_house_id AND s2.kind = s.kind
  );

-- name: ListSnapshotItemPrices :many
-- Some items' plain (no bonus) variant in one snapshot.
SELECT item_id, min_unit_buyout, p10_unit_buyout, p25_unit_buyout, median_unit_buyout, quantity
FROM item_prices
WHERE snapshot_id = sqlc.arg(snapshot_id) AND bonus_lists = '' AND item_id IN (sqlc.slice(item_ids));

-- name: GetReminders :one
-- sql.ErrNoRows: reminders are off.
SELECT night FROM reminder_settings WHERE discord_user_id = ?;

-- name: UpsertReminders :exec
INSERT INTO reminder_settings (discord_user_id, night, updated_at)
VALUES (?, ?, ?)
ON CONFLICT (discord_user_id) DO UPDATE SET night = excluded.night, updated_at = excluded.updated_at;

-- name: DeleteReminders :exec
DELETE FROM reminder_settings WHERE discord_user_id = ?;

-- name: ListDueReminders :many
-- Users with reminders on for this part of the day (night only with night), at least one profession in the
-- digest, and none claimed for it yet.
SELECT r.discord_user_id
FROM reminder_settings r
WHERE (CAST(sqlc.arg(night_part) AS INTEGER) = 0 OR r.night = 1)
  AND EXISTS (SELECT 1 FROM digest_professions d WHERE d.discord_user_id = r.discord_user_id)
  AND NOT EXISTS (
      SELECT 1 FROM reminder_deliveries x
      WHERE x.discord_user_id = r.discord_user_id AND x.part_at = sqlc.arg(part_at)
  )
ORDER BY r.discord_user_id;

-- name: ClaimReminder :execrows
-- 0 rows: already claimed for this part of the day.
INSERT INTO reminder_deliveries (discord_user_id, part_at, sent_at)
VALUES (?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: DeleteRemindersBefore :exec
DELETE FROM reminder_deliveries WHERE part_at < ?;

-- name: UpsertAddonToken :exec
-- A user's new addon token, replacing the one they had.
INSERT INTO addon_tokens (discord_user_id, token_hash, name, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (discord_user_id) DO UPDATE SET
    token_hash = excluded.token_hash, name = excluded.name, created_at = excluded.created_at, last_used_at = NULL;

-- name: GetAddonTokenByHash :one
-- sql.ErrNoRows: no such token.
SELECT discord_user_id, name FROM addon_tokens WHERE token_hash = ?;

-- name: GetAddonToken :one
-- sql.ErrNoRows: the user has no token.
SELECT name, created_at, last_used_at FROM addon_tokens WHERE discord_user_id = ?;

-- name: TouchAddonToken :exec
UPDATE addon_tokens SET last_used_at = ? WHERE discord_user_id = ?;

-- name: DeleteAddonToken :execrows
DELETE FROM addon_tokens WHERE discord_user_id = ?;

-- name: ListAddonTokenNames :many
SELECT name FROM addon_tokens ORDER BY name;
