package discord

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
)

const (
	// emojiPrefix names the bot's item emoji: item_2589 is Linen Cloth's icon.
	emojiPrefix = "item_"
	// maxEmoji is how many emoji Discord lets an application own. Past it, new items go without an icon.
	maxEmoji = 2000
	// iconWait bounds how long a digest waits for new items' icons. Ones not uploaded by then are tried again
	// by the next digest that has them.
	iconWait = 30 * time.Second
	// iconRetry is how long an item whose upload failed goes without an icon before it's tried again.
	iconRetry = time.Hour
	// maxIconBytes is Discord's emoji size limit; Blizzard's 56px icons are a few KB.
	maxIconBytes = 256 << 10
	// iconHost is where the API's icon URLs point. Images come only from there.
	iconHost = "render.worldofwarcraft.com"
)

// itemEmoji shows items' icons inline in digests, as the bot's own application emoji: each item's icon is
// uploaded once, the first time it's in a digest, and used from then on. The emoji live on Discord, so they're
// listed once per process, not stored here. iconURL comes from the game data cache, which asks Battle.net once
// per item; with nil, only icons already uploaded are shown.
type itemEmoji struct {
	rest    rest.Applications
	appID   snowflake.ID
	iconURL func(ctx context.Context, itemID int64) (string, error)
	// fetch downloads an icon; nil means fetchIcon.
	fetch func(ctx context.Context, url string) ([]byte, error)
	now   func() time.Time

	mu      sync.Mutex // one digest at a time, so two never upload the same item
	listed  bool
	mention map[int64]string    // item ID → "<:item_2589:123>"
	retryAt map[int64]time.Time // items whose upload failed
}

func newItemEmoji(r rest.Applications, appID snowflake.ID,
	iconURL func(context.Context, int64) (string, error),
) *itemEmoji {
	return &itemEmoji{rest: r, appID: appID, iconURL: iconURL, now: time.Now,
		mention: map[int64]string{}, retryAt: map[int64]time.Time{}}
}

// For is the emoji for each of items that has one, uploading any missing within iconWait. It never fails: an
// item without an icon is shown without one.
func (e *itemEmoji) For(ctx context.Context, items []int64) map[int64]string {
	if e == nil || len(items) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, iconWait)
	defer cancel()
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.listed {
		if err := e.list(ctx); err != nil {
			slog.WarnContext(ctx, "list item emoji", slog.Any("err", err))
			return nil
		}
	}
	out := make(map[int64]string, len(items))
	for _, id := range items {
		if m, ok := e.mention[id]; ok {
			out[id] = m
			continue
		}
		if e.iconURL == nil || len(e.mention) >= maxEmoji || e.now().Before(e.retryAt[id]) || ctx.Err() != nil {
			continue
		}
		m, err := e.upload(ctx, id)
		switch {
		case err != nil && ctx.Err() == nil:
			slog.WarnContext(ctx, "upload item emoji", slog.Int64("item", id), slog.Any("err", err))
			e.retryAt[id] = e.now().Add(iconRetry)
		case m != "":
			e.mention[id], out[id] = m, m
		}
	}
	return out
}

// list reads the item emoji the bot already has.
func (e *itemEmoji) list(ctx context.Context) error {
	emojis, err := e.rest.GetApplicationEmojis(e.appID, rest.WithCtx(ctx))
	if err != nil {
		return err
	}
	for _, em := range emojis {
		if id, ok := emojiItem(em.Name); ok {
			e.mention[id] = emojiMention(em)
		}
	}
	e.listed = true
	return nil
}

// upload makes the item's emoji from its icon; "" with no error if the item has no icon.
func (e *itemEmoji) upload(ctx context.Context, itemID int64) (string, error) {
	u, err := e.iconURL(ctx, itemID)
	if err != nil || u == "" {
		return "", err
	}
	fetch := e.fetch
	if fetch == nil {
		fetch = fetchIcon
	}
	img, err := fetch(ctx, u)
	if err != nil {
		return "", err
	}
	typ := discord.IconTypeJPEG
	if strings.HasSuffix(u, ".png") {
		typ = discord.IconTypePNG
	}
	em, err := e.rest.CreateApplicationEmoji(e.appID, discord.EmojiCreate{
		Name: emojiPrefix + strconv.FormatInt(itemID, 10), Image: *discord.NewIconRaw(typ, img),
	}, rest.WithCtx(ctx))
	if err != nil {
		return "", err
	}
	return emojiMention(*em), nil
}

// emojiItem is the item an emoji is the icon of, from its name.
func emojiItem(name string) (int64, bool) {
	s, ok := strings.CutPrefix(name, emojiPrefix)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(s, 10, 64)
	return id, err == nil && id > 0
}

func emojiMention(em discord.Emoji) string {
	return fmt.Sprintf("<:%s:%s>", em.Name, em.ID)
}

var iconClient = &http.Client{Timeout: 10 * time.Second}

// fetchIcon downloads an icon from Blizzard's render CDN.
func fetchIcon(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host != iconHost {
		return nil, fmt.Errorf("icon URL %q isn't on https://%s", rawURL, iconHost)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := iconClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get %s: HTTP %d", rawURL, res.StatusCode)
	}
	img, err := io.ReadAll(io.LimitReader(res.Body, maxIconBytes+1))
	if err != nil {
		return nil, err
	}
	if len(img) > maxIconBytes {
		return nil, errors.New("icon is over Discord's emoji size limit")
	}
	return img, nil
}
