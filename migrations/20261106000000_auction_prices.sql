-- +goose Up
-- Auction house price history for WoW: Forever.
--
-- Model:
--   snapshots ─< item_prices
--
-- A snapshot is one publication of one auction house's listings. Blizzard
-- republishes each AH roughly hourly and stamps it with Last-Modified, so
-- (region, ruleset_id, auction_house_id, kind, last_modified) identifies a
-- publication: the scraper inserts with ON CONFLICT DO NOTHING and skips the
-- AH when the row already exists.
--
-- kind: 'auctions' (gear and other non-stackables, priced per listing) or
-- 'commodities' (stackables, priced per unit). They are separate endpoints
-- with separate Last-Modified values, so they are separate snapshots.
--
-- ruleset_id: the URL segment the AH was fetched under. As of launch the same
-- AH id returns identical listings under every ruleset, so the scraper only
-- fetches one; it's kept in the key in case Blizzard starts partitioning.
--
-- item_prices keeps aggregates, not raw listings, one row per item variant
-- (a full region is ~35k rows per hour versus ~550k listings).
--
-- bonus_lists: the variant, as the listing's bonus IDs sorted ascending and
-- joined with ':' ('' for none, and always '' for commodities). Random-suffix
-- gear ("of the Bear", "of the Eagle", ...) differs only here and prices very
-- differently, so each suffix is its own row. Item context (how it dropped)
-- and modifiers (e.g. player level) aren't part of the variant.
--
-- Prices are copper per unit:
--   auctions:    buyout / quantity; bid-only listings (no buyout) count toward
--                quantity and auctions but not toward the price columns
--   commodities: unit_price
-- median_unit_buyout is weighted by quantity: the price of the median unit
-- listed, not of the median listing.
CREATE TABLE snapshots (
    id               INTEGER PRIMARY KEY,
    region           TEXT      NOT NULL CHECK (region IN ('us', 'eu', 'kr', 'tw')),
    ruleset_id       INTEGER   NOT NULL,
    auction_house_id INTEGER   NOT NULL,
    kind             TEXT      NOT NULL CHECK (kind IN ('auctions', 'commodities')),
    last_modified    TIMESTAMP NOT NULL,
    fetched_at       TIMESTAMP NOT NULL,
    listings         INTEGER   NOT NULL,
    UNIQUE (region, ruleset_id, auction_house_id, kind, last_modified)
);

CREATE TABLE item_prices (
    snapshot_id        INTEGER NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    item_id            INTEGER NOT NULL,
    bonus_lists        TEXT    NOT NULL DEFAULT '',
    min_unit_buyout    INTEGER, -- NULL: only bid-only listings
    median_unit_buyout INTEGER, -- NULL: only bid-only listings
    quantity           INTEGER NOT NULL,
    auctions           INTEGER NOT NULL,
    PRIMARY KEY (snapshot_id, item_id, bonus_lists)
) WITHOUT ROWID;

-- Price history for one item across snapshots.
CREATE INDEX item_prices_item ON item_prices (item_id, snapshot_id);

-- +goose Down
DROP TABLE item_prices;
DROP TABLE snapshots;
