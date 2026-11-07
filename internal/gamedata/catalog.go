// Package gamedata caches the static game data the digest's trends need: what each recipe a linked character
// knows makes and uses, and what each item is. It's static within a game version, so each recipe and item is
// fetched once.
package gamedata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
)

const (
	// workers is how many API requests a sync makes at once: well under Blizzard's 100 a second.
	workers = 4
	// listedWithin is how far back Sync looks for listed items: the last couple of hourly scrapes.
	listedWithin = 3 * time.Hour
	// unknownClass marks an item the API doesn't know, so it isn't asked for again.
	unknownClass = -1
	// professionsEvery is how often a profession's recipe list is fetched again, in case a patch adds recipes.
	professionsEvery = 7 * 24 * time.Hour
)

// Catalog fills the recipes, recipe_reagents and items tables from the static API.
type Catalog struct {
	Client *blizzard.Client
	DB     *sql.DB
	// Now is the clock; nil means time.Now.
	Now func() time.Time

	mu sync.Mutex // serializes writes from the fetch workers
}

// SyncResult counts what one Sync fetched.
type SyncResult struct {
	Professions, Recipes, Items, Failed int
}

// Sync fetches the recipe lists of the professions linked characters have, every recipe in them and the items
// they make and use, plus every item listed on an auction house recently, skipping anything already cached.
// The first sync after a fresh start fetches a few thousand recipes and items, a few minutes; later ones fetch
// only what's new. A failed fetch is retried next sync.
func (c *Catalog) Sync(ctx context.Context) (SyncResult, error) {
	var res SyncResult
	q := db.New(c.DB)

	profs, err := q.ListProfessionsToSync(ctx, c.now().Add(-professionsEvery))
	if err != nil {
		return res, fmt.Errorf("list professions to sync: %w", err)
	}
	res.Professions, res.Failed, err = c.fetchAll(ctx, profs, c.fetchProfession)
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	errs := []error{err}

	recipes, err := q.ListUnknownRecipes(ctx)
	if err != nil {
		return res, fmt.Errorf("list unknown recipes: %w", err)
	}
	recipesDone, failed, err := c.fetchAll(ctx, recipes, c.fetchRecipe)
	res.Recipes, res.Failed = recipesDone, res.Failed+failed
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	errs = append(errs, err)

	fromRecipes, err := q.ListUnknownRecipeItems(ctx)
	if err != nil {
		return res, fmt.Errorf("list recipe items: %w", err)
	}
	listed, err := q.ListUnknownListedItems(ctx, c.now().Add(-listedWithin))
	if err != nil {
		return res, fmt.Errorf("list listed items: %w", err)
	}
	used := make([]int64, 0, len(fromRecipes))
	for _, id := range fromRecipes {
		if id.Valid { // the query excludes NULLs; sqlc types the UNION as nullable anyway
			used = append(used, id.Int64)
		}
	}
	items, failed, err := c.fetchAll(ctx, union(used, listed), c.fetchItem)
	res.Items, res.Failed = items, res.Failed+failed
	return res, errors.Join(append(errs, err)...)
}

// fetchAll runs fetch on every ID with a few workers. It returns how many succeeded and failed, and the first
// failure; it stops early only when ctx is done.
func (c *Catalog) fetchAll(ctx context.Context, ids []int64, fetch func(context.Context, int64) error) (
	int, int, error,
) {
	work := make(chan int64)
	var (
		wg           sync.WaitGroup
		mu           sync.Mutex
		done, failed int
		first        error
	)
	for range workers {
		wg.Go(func() {
			for id := range work {
				err := fetch(ctx, id)
				mu.Lock()
				if err != nil {
					failed++
					if first == nil {
						first = err
					}
				} else {
					done++
				}
				mu.Unlock()
			}
		})
	}
	for _, id := range ids {
		select {
		case work <- id:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(work)
	wg.Wait()
	if first != nil {
		return done, failed, fmt.Errorf("%d of %d failed, first: %w", failed, len(ids), first)
	}
	return done, failed, nil
}

func (c *Catalog) fetchProfession(ctx context.Context, id int64) error {
	recipes, err := c.Client.ProfessionRecipes(ctx, int(id))
	if err != nil && !errors.Is(err, blizzard.ErrNotFound) {
		return fmt.Errorf("profession %d: %w", id, err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := db.New(tx)
	for _, r := range recipes {
		if err := q.InsertProfessionRecipe(ctx, db.InsertProfessionRecipeParams{
			ProfessionID: id, RecipeID: int64(r.ID),
		}); err != nil {
			return fmt.Errorf("store recipe %d of profession %d: %w", r.ID, id, err)
		}
	}
	synced := db.MarkProfessionSyncedParams{ProfessionID: id, FetchedAt: c.now()}
	if err := q.MarkProfessionSynced(ctx, synced); err != nil {
		return fmt.Errorf("mark profession %d synced: %w", id, err)
	}
	return tx.Commit()
}

func (c *Catalog) fetchRecipe(ctx context.Context, id int64) error {
	r, err := c.Client.Recipe(ctx, int(id))
	if errors.Is(err, blizzard.ErrNotFound) {
		// Store it empty, so it isn't asked for again; a recipe with no item is simply never crafted for profit.
		slog.DebugContext(ctx, "recipe not in the static API", slog.Int64("recipe", id))
		r = blizzard.Recipe{ID: int(id)}
	} else if err != nil {
		return fmt.Errorf("recipe %d: %w", id, err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := db.New(tx)
	var crafted sql.NullInt64
	if r.CraftedItem != nil {
		crafted = sql.NullInt64{Int64: int64(r.CraftedItem.ID), Valid: true}
	}
	if err := q.InsertRecipe(ctx, db.InsertRecipeParams{
		RecipeID: id, Name: r.Name, CraftedItemID: crafted, CraftedQuantity: r.Makes(), FetchedAt: c.now(),
	}); err != nil {
		return fmt.Errorf("store recipe %d: %w", id, err)
	}
	if err := q.DeleteRecipeReagents(ctx, id); err != nil {
		return fmt.Errorf("clear reagents of recipe %d: %w", id, err)
	}
	for _, rg := range r.Reagents {
		if err := q.InsertRecipeReagent(ctx, db.InsertRecipeReagentParams{
			RecipeID: id, ItemID: int64(rg.Reagent.ID), Quantity: int64(rg.Quantity),
		}); err != nil {
			return fmt.Errorf("store reagent %d of recipe %d: %w", rg.Reagent.ID, id, err)
		}
	}
	return tx.Commit()
}

func (c *Catalog) fetchItem(ctx context.Context, id int64) error {
	it, err := c.Client.Item(ctx, int(id))
	params := db.InsertItemParams{ItemID: id, FetchedAt: c.now()}
	switch {
	case errors.Is(err, blizzard.ErrNotFound):
		slog.DebugContext(ctx, "item not in the static API", slog.Int64("item", id))
		params.ItemClassID, params.ItemSubclassID = unknownClass, unknownClass
	case err != nil:
		return fmt.Errorf("item %d: %w", id, err)
	default:
		params.Name, params.Quality = it.Name, it.Quality.Type
		params.ItemClassID, params.ItemSubclassID = int64(it.ItemClass.ID), int64(it.ItemSubclass.ID)
		params.PurchasePrice, params.SellPrice, params.Binding = it.PurchasePrice, it.SellPrice, it.Binding()
		params.Level = int64(it.Level)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := db.New(c.DB).InsertItem(ctx, params); err != nil {
		return fmt.Errorf("store item %d: %w", id, err)
	}
	return nil
}

func (c *Catalog) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

// union merges two ID lists, dropping duplicates.
func union(a, b []int64) []int64 {
	seen := make(map[int64]bool, len(a)+len(b))
	out := make([]int64, 0, len(a)+len(b))
	for _, list := range [][]int64{a, b} {
		for _, id := range list {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}
