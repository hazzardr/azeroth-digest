// Package trends works out what the digest says: how prices move for the crafts and materials behind each
// user's professions, on the auction house their characters trade on.
//
// Everything is phrased as a trend over three windows: the last 24 hours against the 24 hours before
// (yesterday), against the past 7 days, and against the past 30 days. The last two read the daily summaries,
// so they appear once enough days have been summarized.
package trends

import "fmt"

// Market is one auction house a character can trade on: a ruleset and a faction.
type Market struct {
	Name         string // as users read it, e.g. "PvP Horde"
	Ruleset      int
	Faction      string // as characters store it: "Horde" or "Alliance"
	AuctionHouse int64
}

// Markets are the auction houses the digest follows. The API doesn't say which auction house serves which
// ruleset (every ruleset lists the same 15), so each entry is worked out by hand. Adding a market is adding an
// entry here.
//
// PvP Horde = 113 is unconfirmed: the IDs come in Alliance/Horde/Blackwater groups in ruleset order, and 113 is
// one of the two busiest Horde houses. Confirm it with a listing at a distinctive price.
var Markets = []Market{
	{Name: "PvP Horde", Ruleset: 1, Faction: "Horde", AuctionHouse: 113},
}

// MarketFor is the market a character with this ruleset and faction trades on, if the digest follows it.
func MarketFor(ruleset int, faction string) (Market, bool) {
	for _, m := range Markets {
		if m.Ruleset == ruleset && m.Faction == faction {
			return m, true
		}
	}
	return Market{}, false
}

var rulesetNames = map[int]string{1: "PvP", 2: "Normal", 3: "Roleplay", 15: "Roleplay PvP"}

// marketName names a ruleset and faction the way Markets does, for ones the digest doesn't follow yet.
func marketName(ruleset int, faction string) string {
	name, ok := rulesetNames[ruleset]
	if !ok {
		name = fmt.Sprintf("ruleset %d", ruleset)
	}
	return name + " " + faction
}
