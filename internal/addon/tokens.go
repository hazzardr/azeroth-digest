package addon

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/metrics"
)

// Tokens from /addon: one per user, anyone with a linked Battle.net account. The database keeps only each
// token's SHA-256. A token is 32 random bytes, so there's nothing to guess and no need for a salt or a slow
// hash, as passwords would need: one indexed lookup finds it.
//
// TODO: before the bot is opened to more people, make /addon ask, and have the bot's owner approve each
// request in a DM, rather than giving anyone linked a token.

// TokenPrefix starts every token /addon issues, so one pasted where it shouldn't be is easy to recognize.
const TokenPrefix = "azdg_"

// ErrNotLinked means the user has no linked Battle.net account, which a token needs.
var ErrNotLinked = errors.New("no linked Battle.net account")

// TokenInfo is what the bot keeps about a user's token.
type TokenInfo struct {
	Name     string
	Created  time.Time
	LastUsed time.Time // zero until a download uses it
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// ClientName is the name logs and metrics give a user's downloads: their Discord username, in the letters
// AZDG_ADDON_TOKENS names use (lowercase letters, digits, _ and -, up to 32).
func ClientName(username string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(username) {
		switch {
		case b.Len() >= 32:
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "user"
	}
	return b.String()
}

// Issue makes the user a new token, replacing any they had, and returns it: the one time it's seen.
// ErrNotLinked: they have no linked account.
func Issue(ctx context.Context, sqlDB *sql.DB, discordUserID int64, username string, now time.Time) (string, error) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // crypto/rand.Read doesn't fail
	token := TokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	name := ClientName(username)
	err := db.New(sqlDB).UpsertAddonToken(ctx, db.UpsertAddonTokenParams{
		DiscordUserID: discordUserID, TokenHash: hashToken(token), Name: name, CreatedAt: now.UTC(),
	})
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return "", ErrNotLinked
	}
	if err != nil {
		return "", fmt.Errorf("save addon token: %w", err)
	}
	metrics.StartAddonClients([]string{name})
	return token, nil
}

// Revoke deletes the user's token; false if they had none.
func Revoke(ctx context.Context, sqlDB *sql.DB, discordUserID int64) (bool, error) {
	n, err := db.New(sqlDB).DeleteAddonToken(ctx, discordUserID)
	if err != nil {
		return false, fmt.Errorf("delete addon token: %w", err)
	}
	return n > 0, nil
}

// Token is what the bot keeps about the user's token; false if they have none.
func Token(ctx context.Context, sqlDB *sql.DB, discordUserID int64) (TokenInfo, bool, error) {
	row, err := db.New(sqlDB).GetAddonToken(ctx, discordUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return TokenInfo{}, false, nil
	}
	if err != nil {
		return TokenInfo{}, false, fmt.Errorf("get addon token: %w", err)
	}
	info := TokenInfo{Name: row.Name, Created: row.CreatedAt}
	if row.LastUsedAt.Valid {
		info.LastUsed = row.LastUsedAt.Time
	}
	return info, true, nil
}

// TokenNames are the client names of every issued token, for starting their metrics.
func TokenNames(ctx context.Context, sqlDB *sql.DB) ([]string, error) {
	names, err := db.New(sqlDB).ListAddonTokenNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("list addon tokens: %w", err)
	}
	return names, nil
}

// issued is the user a /addon token belongs to, false for none. A download marks it used, if it can: a failed
// write is only logged.
func issued(ctx context.Context, sqlDB *sql.DB, token string, now time.Time) (int64, string, bool, error) {
	if !strings.HasPrefix(token, TokenPrefix) {
		return 0, "", false, nil
	}
	q := db.New(sqlDB)
	row, err := q.GetAddonTokenByHash(ctx, hashToken(token))
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", false, nil
	}
	if err != nil {
		return 0, "", false, fmt.Errorf("look up addon token: %w", err)
	}
	if err := q.TouchAddonToken(ctx, db.TouchAddonTokenParams{
		LastUsedAt: sql.NullTime{Time: now.UTC(), Valid: true}, DiscordUserID: row.DiscordUserID,
	}); err != nil { // only bookkeeping: the token is good, so the download goes ahead
		slog.WarnContext(ctx, "mark addon token used", slog.Int64("discord_user_id", row.DiscordUserID),
			slog.Any("err", err))
	}
	return row.DiscordUserID, row.Name, true, nil
}
