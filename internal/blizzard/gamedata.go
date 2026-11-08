package blizzard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// ErrNotFound is returned by Recipe and Item when the API has no such ID (404).
var ErrNotFound = errors.New("blizzard api: not found")

func notFound(err error) error {
	if se := (*StatusError)(nil); errors.As(err, &se) && se.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	return err
}

// Recipe is what a profession recipe makes and uses (/data/wow/recipe/{id}).
type Recipe struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	// CraftedItem is nil for a recipe that makes no item, such as an enchant.
	CraftedItem *NamedRef `json:"crafted_item"`
	// CraftedQuantity is how many one craft makes; fractional for random yields. Absent means 1.
	CraftedQuantity *struct {
		Value float64 `json:"value"`
	} `json:"crafted_quantity"`
	Reagents []struct {
		Reagent  NamedRef `json:"reagent"`
		Quantity int      `json:"quantity"`
	} `json:"reagents"`
}

// Makes is how many items one craft makes, 1 when the API doesn't say.
func (r Recipe) Makes() float64 {
	if r.CraftedQuantity == nil || r.CraftedQuantity.Value <= 0 {
		return 1
	}
	return r.CraftedQuantity.Value
}

// Recipe reads a recipe from the static namespace. ErrNotFound means the API doesn't know it.
func (c *Client) Recipe(ctx context.Context, id int) (Recipe, error) {
	var r Recipe
	_, err := c.get(ctx, fmt.Sprintf("/data/wow/recipe/%d", id), c.region.StaticNamespace(), time.Time{}, &r)
	return r, notFound(err)
}

// ItemData is an item's static data (/data/wow/item/{id}). Prices are copper.
type ItemData struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Quality struct {
		Type string `json:"type"`
	} `json:"quality"`
	ItemClass    NamedRef `json:"item_class"`
	ItemSubclass NamedRef `json:"item_subclass"`
	// PurchasePrice is what a vendor would charge. Every item has one, whether or not a vendor sells it.
	PurchasePrice int64 `json:"purchase_price"`
	// SellPrice is what a vendor pays for one.
	SellPrice   int64 `json:"sell_price"`
	PreviewItem struct {
		Binding *struct {
			Type string `json:"type"` // ON_ACQUIRE, ON_EQUIP, ...
		} `json:"binding"`
	} `json:"preview_item"`
}

// Binding is the item's binding type, or "" if it doesn't bind.
func (i ItemData) Binding() string {
	if i.PreviewItem.Binding == nil {
		return ""
	}
	return i.PreviewItem.Binding.Type
}

// Item reads an item from Forever's static namespace, falling back to Classic Era's for the many items Forever's
// is missing. ErrNotFound means neither knows it.
func (c *Client) Item(ctx context.Context, id int) (ItemData, error) {
	path := fmt.Sprintf("/data/wow/item/%d", id)
	var i ItemData
	_, err := c.get(ctx, path, c.region.StaticNamespace(), time.Time{}, &i)
	if !errors.Is(notFound(err), ErrNotFound) {
		return i, err
	}
	_, err = c.get(ctx, path, c.region.ClassicStaticNamespace(), time.Time{}, &i)
	return i, notFound(err)
}

// CharacterRuleset is the ruleset ID (1 PvP, 2 Normal, ...) from a character's public profile, or 0 if the API
// hasn't published the character (404).
func (c *Client) CharacterRuleset(ctx context.Context, slug string) (int, error) {
	var p struct {
		Ruleset *NamedRef `json:"ruleset"`
	}
	_, err := c.get(ctx, "/profile/wow/character/"+url.PathEscape(slug), c.region.ProfileNamespace(), time.Time{}, &p)
	if errors.Is(notFound(err), ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if p.Ruleset == nil {
		return 0, nil
	}
	return p.Ruleset.ID, nil
}

// ProfessionRecipes lists every recipe a profession has, across its skill tiers. A profession with no tiers
// (some secondary skills) has none.
func (c *Client) ProfessionRecipes(ctx context.Context, professionID int) ([]NamedRef, error) {
	var prof struct {
		SkillTiers []NamedRef `json:"skill_tiers"`
	}
	ns := c.region.StaticNamespace()
	if _, err := c.get(ctx, fmt.Sprintf("/data/wow/profession/%d", professionID), ns, time.Time{}, &prof); err != nil {
		return nil, notFound(err)
	}
	var out []NamedRef
	for _, tier := range prof.SkillTiers {
		var t struct {
			Categories []struct {
				Recipes []NamedRef `json:"recipes"`
			} `json:"categories"`
		}
		path := fmt.Sprintf("/data/wow/profession/%d/skill-tier/%d", professionID, tier.ID)
		if _, err := c.get(ctx, path, ns, time.Time{}, &t); err != nil {
			return nil, fmt.Errorf("skill tier %d: %w", tier.ID, notFound(err))
		}
		for _, cat := range t.Categories {
			out = append(out, cat.Recipes...)
		}
	}
	return out, nil
}

// itemMedia is an item's media (/data/wow/media/item/{id}): its icon, among the assets.
type itemMedia struct {
	Assets []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"assets"`
}

// ItemIcon is the URL of an item's 56px icon on Blizzard's render CDN, from Forever's static namespace, falling
// back to Classic Era's like Item. ErrNotFound means neither has an icon for it.
func (c *Client) ItemIcon(ctx context.Context, id int) (string, error) {
	path := fmt.Sprintf("/data/wow/media/item/%d", id)
	for _, ns := range []string{c.region.StaticNamespace(), c.region.ClassicStaticNamespace()} {
		var m itemMedia
		_, err := c.get(ctx, path, ns, time.Time{}, &m)
		if err = notFound(err); errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return "", err
		}
		for _, a := range m.Assets {
			if a.Key == "icon" && a.Value != "" {
				return a.Value, nil
			}
		}
	}
	return "", ErrNotFound
}
