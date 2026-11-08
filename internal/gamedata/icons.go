package gamedata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
)

// Icon is the URL of an item's icon, "" if the API has none. Each item's is looked up once and kept in
// item_icons, an icon-less item included; a failed lookup isn't kept, so the next call tries again.
func (c *Catalog) Icon(ctx context.Context, itemID int64) (string, error) {
	q := db.New(c.DB)
	url, err := q.GetItemIcon(ctx, itemID)
	if err == nil {
		return url, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("read icon of item %d: %w", itemID, err)
	}
	url, err = c.Client.ItemIcon(ctx, int(itemID))
	if err != nil && !errors.Is(err, blizzard.ErrNotFound) {
		return "", fmt.Errorf("icon of item %d: %w", itemID, err)
	}
	if err := q.InsertItemIcon(ctx, db.InsertItemIconParams{ItemID: itemID, Url: url, FetchedAt: c.now()}); err != nil {
		return "", fmt.Errorf("store icon of item %d: %w", itemID, err)
	}
	return url, nil
}
