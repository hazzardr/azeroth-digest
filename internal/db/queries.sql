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
