package addon

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"azeroth-digest/internal/link"
	"azeroth-digest/internal/trends"
)

// The digest in a user's data file: what /digest would send them, as a Lua table the addon's Digest tab shows.
// docs/addon-data.md ("The digest") has the fields.

// Digest states, for the table's state field: why there are no lists, or "ok".
const (
	DigestOK            = "ok"
	DigestUnlinked      = "unlinked"      // no linked characters (/link)
	DigestNoProfessions = "noprofessions" // none of the digest's professions chosen (/link)
	DigestUnfollowed    = "unfollowed"    // no digest character on a market the bot follows
	DigestNoHistory     = "nohistory"     // the market's first hours: too little history for trends
	DigestFailed        = "failed"        // the bot couldn't work it out for this build; the next download retries
)

// DigestState is what a user's digest can say: DigestOK when the report has lists. report is only read for
// linked users with professions chosen.
func DigestState(chars []link.Character, r trends.Report) string {
	switch {
	case len(chars) == 0:
		return DigestUnlinked
	case !anyProfession(chars):
		return DigestNoProfessions
	case !r.Followed:
		return DigestUnfollowed
	case !r.History:
		return DigestNoHistory
	}
	return DigestOK
}

func anyProfession(chars []link.Character) bool {
	for _, c := range chars {
		for _, p := range c.Professions {
			if p.Selected {
				return true
			}
		}
	}
	return false
}

// DigestLua is the digest table, as a field of AzerothDigestData ("  digest = {...},\n").
func DigestLua(chars []link.Character, r trends.Report) []byte {
	w := &luaWriter{depth: 1}
	w.open("digest")
	state := DigestState(chars, r)
	w.field("state", luaString(state))
	if r.Market.Name != "" {
		w.field("market", luaString(r.Market.Name))
	}
	w.open("characters")
	for _, c := range chars {
		var profs []string
		for _, p := range c.Professions {
			if p.Selected {
				profs = append(profs, p.Name)
			}
		}
		if len(profs) > 0 {
			w.item(fmt.Sprintf("{ name = %s, professions = %s }",
				luaString(strings.TrimSpace(c.Name+" "+c.Surname)), luaStrings(profs)))
		}
	}
	w.close()
	if state == DigestUnfollowed {
		w.field("unfollowed", luaStrings(r.Unfollowed))
	}
	if state == DigestOK {
		w.field("crafting", strconv.FormatBool(r.Crafting))
		w.field("gathering", strconv.FormatBool(r.Gathering))
		w.field("pending", strconv.FormatBool(r.Pending))
		writeCrafts(w, "crafts", r.Crafts)
		writeCrafts(w, "learnable", r.Learnable)
		writeMaterials(w, r.Materials)
		if t := r.Tip; t != nil {
			w.field("tip", fmt.Sprintf("{ item = %d, name = %s, part = %d, tomorrow = %t, change = %s }",
				t.ItemID, luaString(t.Item), t.Part, t.Tomorrow, luaFloat(t.Change, 3)))
		}
	}
	w.close()
	return w.b.Bytes()
}

// FailedDigestLua is the digest table for a user whose digest couldn't be worked out: DigestFailed alone.
func FailedDigestLua() []byte {
	w := &luaWriter{depth: 1}
	w.open("digest")
	w.field("state", luaString(DigestFailed))
	w.close()
	return w.b.Bytes()
}

// windowKeys name each compared window's field: vsYesterday, vsWeek, vsMonth.
var windowKeys = map[trends.Window]string{
	trends.Yesterday: "vsYesterday", trends.Week: "vsWeek", trends.Month: "vsMonth",
}

func writeCrafts(w *luaWriter, key string, crafts []trends.Craft) {
	w.open(key)
	for _, c := range crafts {
		f := []string{
			"item = " + strconv.FormatInt(c.ItemID, 10), "name = " + luaString(c.Item),
			"recipe = " + luaString(c.Recipe), "profession = " + luaString(c.Profession),
			"makes = " + luaFloat(c.Makes, 2), "profit = " + strconv.FormatInt(c.Profit[trends.Now], 10),
			"sell = " + strconv.FormatInt(c.Sell, 10), "cost = " + strconv.FormatInt(c.Cost, 10),
		}
		if perDay, ok := c.ProfitPerDay(); ok {
			f = append(f, "perDay = "+strconv.FormatInt(perDay, 10))
		}
		if c.SoldOK {
			f = append(f, "sold = "+luaFloat(c.SoldPerDay, 1))
		}
		if len(c.Made) > 0 {
			f = append(f, "made = "+luaStrings(c.Made))
		}
		for _, win := range trends.Compared {
			if d, ok := c.ProfitChange(win); ok {
				f = append(f, windowKeys[win]+" = "+strconv.FormatInt(d, 10))
			}
		}
		w.item("{ " + strings.Join(f, ", ") + " }")
	}
	w.close()
}

func writeMaterials(w *luaWriter, materials []trends.Material) {
	w.open("materials")
	for _, m := range materials {
		s := m.Series
		f := []string{
			"item = " + strconv.FormatInt(m.ItemID, 10), "name = " + luaString(m.Item),
			"profession = " + luaString(m.Profession), "price = " + strconv.FormatInt(s[trends.Now].Price, 10),
			"listed = " + luaFloat(s[trends.Now].Supply, 0),
		}
		for _, win := range trends.Compared {
			if d, ok := s.PriceChange(win); ok {
				f = append(f, windowKeys[win]+" = "+luaFloat(d, 3))
			}
		}
		// Supply against the longest window with data, as the digest says it.
		for _, win := range []trends.Window{trends.Month, trends.Week, trends.Yesterday} {
			if d, ok := s.SupplyChange(win); ok {
				f = append(f, "supplyVs = "+luaFloat(d, 3), "supplyWindow = "+luaString(win.Label()))
				break
			}
		}
		if m.SoldOK {
			f = append(f, "sold = "+luaFloat(m.SoldPerDay, 1))
		}
		if days, ok := m.DaysOfStock(); ok {
			f = append(f, "stockDays = "+luaFloat(days, 1))
		}
		w.item("{ " + strings.Join(f, ", ") + " }")
	}
	w.close()
}

// luaWriter writes nested Lua tables, two spaces a level.
type luaWriter struct {
	b     bytes.Buffer
	depth int
}

func (w *luaWriter) indent() { w.b.WriteString(strings.Repeat("  ", w.depth)) }

func (w *luaWriter) open(key string) {
	w.indent()
	w.b.WriteString(key + " = {\n")
	w.depth++
}

func (w *luaWriter) close() {
	w.depth--
	w.indent()
	w.b.WriteString("},\n")
}

func (w *luaWriter) field(key, value string) {
	w.indent()
	w.b.WriteString(key + " = " + value + ",\n")
}

func (w *luaWriter) item(value string) {
	w.indent()
	w.b.WriteString(value + ",\n")
}

// luaString quotes s for Lua 5.1, which the game runs: no \u or \x escapes, so anything that isn't printable
// ASCII or valid UTF-8 is written as a decimal byte escape. UTF-8 goes through as it is.
func luaString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteByte(s[i])
		case r == utf8.RuneError && size == 1, r < 0x20, r == 0x7f:
			fmt.Fprintf(&b, "\\%03d", s[i])
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	b.WriteByte('"')
	return b.String()
}

func luaStrings(ss []string) string {
	q := make([]string, len(ss))
	for i, s := range ss {
		q[i] = luaString(s)
	}
	return "{ " + strings.Join(q, ", ") + " }"
}

// luaFloat is f rounded to places, without trailing zeros.
func luaFloat(f float64, places int) string {
	p := math.Pow(10, float64(places))
	return strconv.FormatFloat(math.Round(f*p)/p, 'f', -1, 64)
}
