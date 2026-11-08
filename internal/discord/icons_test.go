package discord

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
)

// fakeEmoji is the bot's application emoji on Discord. Only listing and creating them are implemented.
type fakeEmoji struct {
	rest.Applications
	emoji          []discord.Emoji
	lists, creates int
	failCreate     bool
}

func (f *fakeEmoji) GetApplicationEmojis(snowflake.ID, ...rest.RequestOpt) ([]discord.Emoji, error) {
	f.lists++
	return f.emoji, nil
}

func (f *fakeEmoji) CreateApplicationEmoji(_ snowflake.ID, c discord.EmojiCreate, _ ...rest.RequestOpt,
) (*discord.Emoji, error) {
	f.creates++
	if f.failCreate {
		return nil, errors.New("discord is down")
	}
	em := discord.Emoji{ID: snowflake.ID(1000 + len(f.emoji)), Name: c.Name}
	f.emoji = append(f.emoji, em)
	return &em, nil
}

func TestItemEmoji(t *testing.T) {
	f := &fakeEmoji{emoji: []discord.Emoji{
		{ID: 7, Name: "item_2589"}, // uploaded before this process started
		{ID: 8, Name: "party_parrot"},
	}}
	lookups := map[int64]int{}
	// 2996 has an icon; 2318 has none.
	icons := map[int64]string{
		2589: "https://render.worldofwarcraft.com/a.jpg",
		2996: "https://render.worldofwarcraft.com/b.jpg",
	}
	e := newItemEmoji(f, 1, func(_ context.Context, id int64) (string, error) {
		lookups[id]++
		return icons[id], nil
	})
	clock := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	e.now = func() time.Time { return clock }
	e.fetch = func(context.Context, string) ([]byte, error) { return []byte("jpg"), nil }

	want := map[int64]string{2589: "<:item_2589:7>", 2996: "<:item_2996:1002>"}
	for range 2 {
		if got := e.For(t.Context(), []int64{2589, 2996, 2318}); !maps.Equal(got, want) {
			t.Errorf("For = %v, want %v", got, want)
		}
	}
	if f.lists != 1 || f.creates != 1 {
		t.Errorf("listed %d times and uploaded %d: want the list once and one upload, for 2996", f.lists, f.creates)
	}
	// Uploaded icons aren't looked up again. 2318, with none, is: the game data cache answers it.
	if lookups[2589] != 0 || lookups[2996] != 1 {
		t.Errorf("icon lookups %v: want none for 2589 and one for 2996", lookups)
	}

	// A failed upload waits iconRetry before the item is tried again.
	f.failCreate = true
	icons[4306] = "https://render.worldofwarcraft.com/c.jpg"
	e.For(t.Context(), []int64{4306})
	e.For(t.Context(), []int64{4306})
	if f.creates != 2 {
		t.Errorf("%d uploads: a failed one shouldn't be retried at once", f.creates)
	}
	f.failCreate = false
	clock = clock.Add(iconRetry)
	if got := e.For(t.Context(), []int64{4306}); got[4306] == "" || f.creates != 3 {
		t.Errorf("after iconRetry the upload should be tried again: %v, %d uploads", got, f.creates)
	}
}

func TestItemEmojiWithoutLookup(t *testing.T) {
	f := &fakeEmoji{emoji: []discord.Emoji{{ID: 7, Name: "item_2589"}}}
	e := newItemEmoji(f, 1, nil)
	got := e.For(t.Context(), []int64{2589, 2996})
	if !maps.Equal(got, map[int64]string{2589: "<:item_2589:7>"}) || f.creates != 0 {
		t.Errorf("For = %v with %d uploads: want only the icon already uploaded", got, f.creates)
	}
	var none *itemEmoji
	if none.For(t.Context(), []int64{2589}) != nil {
		t.Error("a nil itemEmoji should show no icons")
	}
}

func TestFetchIconOnlyFromRenderCDN(t *testing.T) {
	for _, u := range []string{"http://render.worldofwarcraft.com/a.jpg", "https://example.com/a.jpg", "::"} {
		if _, err := fetchIcon(t.Context(), u); err == nil {
			t.Errorf("fetchIcon(%q) should refuse it", u)
		}
	}
}
