-- +goose Up
-- Low-percentile prices, and prices by part of the day.
--
-- The cheapest unit jumps whenever an item sells out or someone lists one
-- stray unit cheap, and the median listed unit is pulled up by overpriced
-- listings that pile up unsold (overnight especially). The 10th and 25th
-- percentile units (weighted by quantity, like the median) are closer to what
-- buying a normal amount costs. NULL where they weren't recorded yet, and,
-- like the other prices, where every listing was bid-only.
ALTER TABLE item_prices ADD COLUMN p10_unit_buyout INTEGER;
ALTER TABLE item_prices ADD COLUMN p25_unit_buyout INTEGER;
-- In the daily summary: the median over the day's snapshots, like
-- min_unit_buyout and median_unit_buyout there.
ALTER TABLE item_prices_daily ADD COLUMN p10_unit_buyout INTEGER;
ALTER TABLE item_prices_daily ADD COLUMN p25_unit_buyout INTEGER;

-- Commodity prices (materials and consumables) by part of the New York day,
-- kept for good, for when in the day and week things are cheap or dear. Each
-- New York day has four parts: 0 night (00:00-06:00), 1 morning, 2
-- afternoon, 3 evening (18:00-24:00). Per auction house, item, day and part:
--   *_unit_buyout   median over the part's snapshots of each hourly price
--   quantity        average units listed per snapshot, counting the
--                   snapshots it was absent from as 0
--   snapshots       how many of the part's snapshots listed it
--   part_snapshots  how many snapshots the part had for that auction house
-- Hourly snapshots are pruned (commodities after six weeks, gear after two),
-- so past that this is the only history of the time of day. Days are
-- summarized once over; the first summarized day can be partial
-- (part_snapshots says so).
CREATE TABLE item_prices_parts (
    region             TEXT    NOT NULL,
    auction_house_id   INTEGER NOT NULL,
    item_id            INTEGER NOT NULL,
    day                TEXT    NOT NULL, -- YYYY-MM-DD, New York
    part               INTEGER NOT NULL CHECK (part BETWEEN 0 AND 3),
    min_unit_buyout    INTEGER,
    p10_unit_buyout    INTEGER,
    p25_unit_buyout    INTEGER,
    median_unit_buyout INTEGER,
    quantity           REAL    NOT NULL,
    snapshots          INTEGER NOT NULL,
    part_snapshots     INTEGER NOT NULL,
    PRIMARY KEY (region, auction_house_id, item_id, day, part)
) WITHOUT ROWID;

-- New York days summarized into item_prices_parts.
CREATE TABLE price_part_rollups (
    region       TEXT      NOT NULL,
    day          TEXT      NOT NULL, -- YYYY-MM-DD, New York
    rolled_up_at TIMESTAMP NOT NULL,
    PRIMARY KEY (region, day)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE price_part_rollups;
DROP TABLE item_prices_parts;
ALTER TABLE item_prices_daily DROP COLUMN p25_unit_buyout;
ALTER TABLE item_prices_daily DROP COLUMN p10_unit_buyout;
ALTER TABLE item_prices DROP COLUMN p25_unit_buyout;
ALTER TABLE item_prices DROP COLUMN p10_unit_buyout;
