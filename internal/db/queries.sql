-- name: InsertSnapshot :one
-- Returns sql.ErrNoRows when this publication is already stored.
INSERT INTO snapshots (region, ruleset_id, auction_house_id, kind, last_modified, fetched_at, listings)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING
RETURNING id;

-- name: InsertItemPrice :exec
INSERT INTO item_prices (snapshot_id, item_id, min_unit_buyout, median_unit_buyout, quantity, auctions)
VALUES (?, ?, ?, ?, ?, ?);

-- name: LatestItemPrices :many
-- An item's prices in the newest snapshot of each auction house and kind it appears in, for one region.
SELECT s.auction_house_id, s.kind, s.last_modified, p.min_unit_buyout, p.median_unit_buyout, p.quantity, p.auctions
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
ORDER BY s.auction_house_id, s.kind;
