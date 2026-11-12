-- +goose Up
-- Crafted gear by part of the day, next to commodities.
--
-- item_prices_parts now also has the plain (no bonus) variant of items a
-- recipe makes that sell as single auctions: crafted gear. An item is either
-- a commodity or an auction, never both, so its rows don't mix. Their
-- units_sold come from the auctions sweep, which follows only those items
-- (see item_sales below).
--
-- Each kind is summarized on its own, so the days done are kept per kind. The
-- first gear rollup starts from the oldest auctions snapshot still stored (up
-- to 14 days back), so gear starts with that much history.
CREATE TABLE part_rollups (
    region       TEXT      NOT NULL,
    kind         TEXT      NOT NULL CHECK (kind IN ('auctions', 'commodities')),
    day          TEXT      NOT NULL, -- YYYY-MM-DD, New York
    rolled_up_at TIMESTAMP NOT NULL,
    PRIMARY KEY (region, kind, day)
) WITHOUT ROWID;

INSERT INTO part_rollups (region, kind, day, rolled_up_at)
SELECT region, 'commodities', day, rolled_up_at FROM price_part_rollups;

DROP TABLE price_part_rollups;

-- item_sales: on an auctions snapshot, units of crafted gear (the plain
-- variant of an item a recipe makes) sold since the one before. Auctions are
-- bought whole, cheapest first like commodities, so the estimate is the run
-- of cheapest listings that vanished, skipping ones that may have expired (a
-- short or medium time left). sales_estimated on auctions snapshots says the
-- same as on commodities.

-- +goose Down
CREATE TABLE price_part_rollups (
    region       TEXT      NOT NULL,
    day          TEXT      NOT NULL,
    rolled_up_at TIMESTAMP NOT NULL,
    PRIMARY KEY (region, day)
) WITHOUT ROWID;

INSERT INTO price_part_rollups (region, day, rolled_up_at)
SELECT region, day, rolled_up_at FROM part_rollups WHERE kind = 'commodities';

-- Gear rows stay in item_prices_parts: nothing there says which kind a row is.
DROP TABLE part_rollups;
