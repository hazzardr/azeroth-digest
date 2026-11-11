-- +goose Up
-- Estimated sales of commodities, from comparing each hourly snapshot with the
-- one before it. The API lists only what's for sale, but every listing keeps
-- its ID: a buyer takes the cheapest units first, so the run of an item's
-- cheapest listings that vanished, plus the units taken off the listing that
-- ends the run (a partial buy; listings never grow or change price), is what
-- sold. Sellers cancel undercut listings, which sit above the run, so they
-- aren't counted. Units posted and bought within the hour aren't seen, so it's
-- a lower bound.
--
-- sales_estimated is 1 on a commodity snapshot compared with the previous
-- one of its auction house, which the scraper keeps in memory: not the first
-- after a restart, nor one more than a couple of hours after the last.
ALTER TABLE snapshots ADD COLUMN sales_estimated INTEGER NOT NULL DEFAULT 0;

-- Items with units sold since the previous snapshot; none listed means none.
CREATE TABLE item_sales (
    snapshot_id INTEGER NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    item_id     INTEGER NOT NULL,
    units_sold  INTEGER NOT NULL,
    PRIMARY KEY (snapshot_id, item_id)
) WITHOUT ROWID;

-- In the daily and part-of-day summaries: units_sold is the sum over the
-- period's snapshots, and sales_snapshots how many of the auction house's
-- snapshots in it had an estimate, to scale units_sold to the whole period.
-- An item that sold out within the hour has a row with snapshots 0.
ALTER TABLE item_prices_daily ADD COLUMN units_sold INTEGER NOT NULL DEFAULT 0;
ALTER TABLE item_prices_daily ADD COLUMN sales_snapshots INTEGER NOT NULL DEFAULT 0;
ALTER TABLE item_prices_parts ADD COLUMN units_sold INTEGER NOT NULL DEFAULT 0;
ALTER TABLE item_prices_parts ADD COLUMN sales_snapshots INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE item_prices_parts DROP COLUMN sales_snapshots;
ALTER TABLE item_prices_parts DROP COLUMN units_sold;
ALTER TABLE item_prices_daily DROP COLUMN sales_snapshots;
ALTER TABLE item_prices_daily DROP COLUMN units_sold;
DROP TABLE item_sales;
ALTER TABLE snapshots DROP COLUMN sales_estimated;
