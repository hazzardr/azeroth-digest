package blizzard

import (
	"context"
	"fmt"
	"time"
)

// Forever has no player-facing realms. Auctions are keyed by ruleset (PvP, Normal, Roleplay, ...)
// and then by auction house id.

// Ruleset is a Forever ruleset, the replacement for realms in the API.
type Ruleset struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status struct {
		Type string `json:"type"` // "UP" or "DOWN"
	} `json:"status"`
}

// AuctionHouseRef identifies one auction house within a ruleset.
type AuctionHouseRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Item is the item listed in an auction.
type Item struct {
	ID         int        `json:"id"`
	Context    int        `json:"context,omitzero"`
	BonusLists []int      `json:"bonus_lists,omitempty"`
	Modifiers  []Modifier `json:"modifiers,omitempty"`
}

// Modifier is an item modifier, e.g. type 28 (player level when crafted/looted).
type Modifier struct {
	Type  int `json:"type"`
	Value int `json:"value"`
}

// Auction is a non-commodity listing. Prices are in copper. Buyout is 0 for bid-only auctions.
type Auction struct {
	ID       int64  `json:"id"`
	Item     Item   `json:"item"`
	Bid      int64  `json:"bid,omitzero"`
	Buyout   int64  `json:"buyout,omitzero"`
	Quantity int    `json:"quantity"`
	TimeLeft string `json:"time_left"`
}

// Commodity is a stackable listing priced per unit, in copper.
type Commodity struct {
	ID        int64  `json:"id"`
	Item      Item   `json:"item"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
	TimeLeft  string `json:"time_left"`
}

// AuctionSnapshot is one auction house's listings at LastModified.
type AuctionSnapshot struct {
	Region       Region    `json:"region"`
	RulesetID    int       `json:"ruleset_id"`
	AuctionHouse int       `json:"auction_house_id"`
	Name         string    `json:"name"`
	LastModified time.Time `json:"last_modified"`
	Auctions     []Auction `json:"auctions"`
}

// CommoditySnapshot is one auction house's commodity listings at LastModified.
type CommoditySnapshot struct {
	Region       Region      `json:"region"`
	RulesetID    int         `json:"ruleset_id"`
	AuctionHouse int         `json:"auction_house_id"`
	LastModified time.Time   `json:"last_modified"`
	Commodities  []Commodity `json:"commodities"`
}

// Rulesets lists the ruleset ids for the region.
func (c *Client) Rulesets(ctx context.Context) ([]int, error) {
	var doc struct {
		Rulesets []struct {
			ID int `json:"id"`
		} `json:"rulesets"`
	}
	if _, err := c.get(ctx, "/data/wow/ruleset/index", c.region.DynamicNamespace(), time.Time{}, &doc); err != nil {
		return nil, err
	}
	ids := make([]int, len(doc.Rulesets))
	for i, r := range doc.Rulesets {
		ids[i] = r.ID
	}
	return ids, nil
}

// Ruleset fetches one ruleset's details.
func (c *Client) Ruleset(ctx context.Context, rulesetID int) (Ruleset, error) {
	var rs Ruleset
	_, err := c.get(ctx, fmt.Sprintf("/data/wow/ruleset/%d", rulesetID), c.region.DynamicNamespace(), time.Time{}, &rs)
	return rs, err
}

// AuctionHouses lists the auction houses in a ruleset.
func (c *Client) AuctionHouses(ctx context.Context, rulesetID int) ([]AuctionHouseRef, error) {
	var doc struct {
		Auctions []AuctionHouseRef `json:"auctions"`
	}
	path := fmt.Sprintf("/data/wow/ruleset/%d/auctions/index", rulesetID)
	if _, err := c.get(ctx, path, c.region.DynamicNamespace(), time.Time{}, &doc); err != nil {
		return nil, err
	}
	return doc.Auctions, nil
}

// Auctions fetches all non-commodity listings for one auction house. With a non-zero since, it returns
// ErrNotModified instead when the AH hasn't been republished since then.
func (c *Client) Auctions(ctx context.Context, rulesetID, ahID int, since time.Time) (AuctionSnapshot, error) {
	var doc struct {
		Name     string    `json:"name"`
		Auctions []Auction `json:"auctions"`
	}
	path := fmt.Sprintf("/data/wow/ruleset/%d/auctions/%d", rulesetID, ahID)
	lm, err := c.get(ctx, path, c.region.DynamicNamespace(), since, &doc)
	if err != nil {
		return AuctionSnapshot{}, err
	}
	return AuctionSnapshot{
		Region:       c.region,
		RulesetID:    rulesetID,
		AuctionHouse: ahID,
		Name:         doc.Name,
		LastModified: lm,
		Auctions:     doc.Auctions,
	}, nil
}

// Commodities fetches all commodity listings for one auction house. since works as in Auctions.
func (c *Client) Commodities(ctx context.Context, rulesetID, ahID int, since time.Time) (CommoditySnapshot, error) {
	var doc struct {
		Auctions []Commodity `json:"auctions"`
	}
	path := fmt.Sprintf("/data/wow/ruleset/%d/auctions/%d/commodities", rulesetID, ahID)
	lm, err := c.get(ctx, path, c.region.DynamicNamespace(), since, &doc)
	if err != nil {
		return CommoditySnapshot{}, err
	}
	return CommoditySnapshot{
		Region:       c.region,
		RulesetID:    rulesetID,
		AuctionHouse: ahID,
		LastModified: lm,
		Commodities:  doc.Auctions,
	}, nil
}

// Check makes one small authenticated request, the ruleset index, to confirm the credentials work and the
// API answers.
func (c *Client) Check(ctx context.Context) error {
	_, err := c.Rulesets(ctx)
	return err
}
