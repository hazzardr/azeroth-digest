-- +goose Up
-- Game data for the digest's trends: what recipes make and use, what items
-- are, which ruleset each character plays on, and a daily summary of prices
-- so trends can look back 30 days and more while hourly rows are pruned.

-- Items from the static API (/data/wow/item/{id}), cached once: they don't
-- change within a game version. An item the API doesn't know (404) is stored
-- with class -1 and an empty name, so it isn't asked for again.
--
-- purchase_price is what a vendor charges and sell_price what a vendor pays,
-- in copper. Every item has a purchase_price, sold by a vendor or not; which
-- materials vendors actually sell is a list in the code (gamedata.VendorItems).
CREATE TABLE items (
    item_id          INTEGER   PRIMARY KEY,
    name             TEXT      NOT NULL,
    quality          TEXT      NOT NULL, -- POOR, COMMON, UNCOMMON, RARE, EPIC, ...
    item_class_id    INTEGER   NOT NULL, -- 7 Trade Goods, 4 Armor, ...; -1 unknown to the API
    item_subclass_id INTEGER   NOT NULL,
    purchase_price   INTEGER   NOT NULL,
    sell_price       INTEGER   NOT NULL,
    binding          TEXT      NOT NULL, -- ON_ACQUIRE, ON_EQUIP, ...; '' for none
    fetched_at       TIMESTAMP NOT NULL
);

-- Recipes from the static API (/data/wow/recipe/{id}), cached once, for every
-- recipe a linked character knows. crafted_item_id is NULL for a recipe that
-- makes no item (an enchant, a profession's own spell) or one the API doesn't
-- know (404). crafted_quantity is fractional for random-yield recipes.
CREATE TABLE recipes (
    recipe_id        INTEGER   PRIMARY KEY,
    name             TEXT      NOT NULL,
    crafted_item_id  INTEGER,
    crafted_quantity REAL      NOT NULL DEFAULT 1,
    fetched_at       TIMESTAMP NOT NULL
);

CREATE TABLE recipe_reagents (
    recipe_id INTEGER NOT NULL REFERENCES recipes (recipe_id) ON DELETE CASCADE,
    item_id   INTEGER NOT NULL,
    quantity  INTEGER NOT NULL,
    PRIMARY KEY (recipe_id, item_id)
) WITHOUT ROWID;

CREATE INDEX recipe_reagents_item ON recipe_reagents (item_id);

-- The ruleset (1 PvP, 2 Normal, 3 Roleplay, 15 Roleplay PvP) from the
-- character's public profile; with the faction it decides which auction house
-- the character trades on. 0 until it has been read.
ALTER TABLE characters ADD COLUMN ruleset_id INTEGER NOT NULL DEFAULT 0;

-- One row per auction house, kind, item variant and UTC day, summarizing that
-- day's hourly item_prices:
--   min_unit_buyout     median over the day's snapshots of the cheapest unit
--   median_unit_buyout  median over the day's snapshots of the median unit
--   quantity            average units listed per snapshot, counting the
--                       snapshots it was absent from as 0
--   snapshots           how many of the day's snapshots listed it at all
--   day_snapshots       how many snapshots the day had, for that AH and kind
-- Prices are NULL when every listing that day was bid-only.
CREATE TABLE item_prices_daily (
    region             TEXT    NOT NULL,
    auction_house_id   INTEGER NOT NULL,
    kind               TEXT    NOT NULL,
    item_id            INTEGER NOT NULL,
    bonus_lists        TEXT    NOT NULL DEFAULT '',
    day                TEXT    NOT NULL, -- YYYY-MM-DD, UTC
    min_unit_buyout    INTEGER,
    median_unit_buyout INTEGER,
    quantity           REAL    NOT NULL,
    snapshots          INTEGER NOT NULL,
    day_snapshots      INTEGER NOT NULL,
    PRIMARY KEY (region, auction_house_id, item_id, bonus_lists, day, kind)
) WITHOUT ROWID;

-- Days whose snapshots have been summarized into item_prices_daily, for every
-- auction house at once. Hourly snapshots of a summarized day can be pruned.
CREATE TABLE price_rollups (
    region       TEXT      NOT NULL,
    day          TEXT      NOT NULL, -- YYYY-MM-DD, UTC
    rolled_up_at TIMESTAMP NOT NULL,
    PRIMARY KEY (region, day)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE price_rollups;
DROP TABLE item_prices_daily;
ALTER TABLE characters DROP COLUMN ruleset_id;
DROP TABLE recipe_reagents;
DROP TABLE recipes;
DROP TABLE items;
