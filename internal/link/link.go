// Package link connects a Discord user to their Battle.net account's WoW: Forever characters.
//
// /link calls Start, which stores a single-use OAuth state bound to the Discord user and returns the Battle.net
// login URL. Battle.net redirects the browser to the callback, which calls Complete: it takes the state, trades
// the code for a user token, reads the account's characters with it, and stores them. The token is then dropped;
// it is never stored or logged. Professions come from the public character profile, read with the app token.
package link

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
)

// StateTTL is how long a /link login URL works.
const StateTTL = 10 * time.Minute

var (
	// ErrUnknownState means the callback's state was never issued or was already used.
	ErrUnknownState = errors.New("unknown or already used login link")
	// ErrExpiredState means the login took longer than StateTTL.
	ErrExpiredState = errors.New("login link expired")
	// ErrNoCharacters means the Battle.net account has no WoW: Forever characters the API can see yet. Characters
	// appear after the player logs in to the game and back out. Nothing is stored.
	ErrNoCharacters = errors.New("no WoW: Forever characters on this Battle.net account")
)

// Linker runs the Battle.net link flow for one region.
type Linker struct {
	DB     *sql.DB
	OAuth  *oauth2.Config
	Region blizzard.Region
	// App reads public character profiles (professions) with the app token.
	App *blizzard.Client
	// APIBaseURL is the API host for user-token requests; empty means Region.BaseURL(). For tests.
	APIBaseURL string
	// HTTP carries the code exchange and user-token requests; nil means blizzard.HTTPClient().
	HTTP *http.Client
	// Now is the clock; nil means time.Now.
	Now func() time.Time

	classIconsMu sync.Mutex
	classIcons   map[int]string // class ID -> icon URL; static data, so cached for the process
}

// Character is a linked character with its professions.
type Character struct {
	ID            int64
	Name, Surname string
	Level         int
	Class, Race   string
	Faction       string
	// ImageURL is the character's portrait, or its class icon; "" if neither could be read.
	ImageURL string
	// Ruleset is the character's ruleset ID (1 PvP, 2 Normal, 3 Roleplay, 15 Roleplay PvP); 0 until it's been
	// read from the public profile.
	Ruleset     int
	Professions []Profession
}

// Profession is one profession a character has learned.
type Profession struct {
	ID              int
	Name            string
	Skill, MaxSkill int
	Secondary       bool
	// Selected means the user wants this profession in their digest.
	Selected bool
}

// Linked is the result of a completed link.
type Linked struct {
	DiscordUserID int64
	Characters    []Character
}

// Start begins a link for a Discord user and returns the Battle.net login URL. The URL works once, for
// StateTTL, and only links to this Discord user, whoever opens it.
func (l *Linker) Start(ctx context.Context, discordUserID int64) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate state: %w", err)
	}
	state := base64.RawURLEncoding.EncodeToString(raw)

	q := db.New(l.DB)
	now := l.now()
	if err := q.DeleteExpiredLinkStates(ctx, now); err != nil {
		return "", fmt.Errorf("delete expired link states: %w", err)
	}
	if err := q.InsertLinkState(ctx, db.InsertLinkStateParams{
		StateHash:     hashState(state),
		DiscordUserID: discordUserID,
		ExpiresAt:     now.Add(StateTTL),
	}); err != nil {
		return "", fmt.Errorf("store link state: %w", err)
	}
	return l.OAuth.AuthCodeURL(state), nil
}

// Complete finishes a link from Battle.net's callback. ErrUnknownState, ErrExpiredState and ErrNoCharacters mean
// the user should run /link again (after logging in to the game, for ErrNoCharacters).
func (l *Linker) Complete(ctx context.Context, state, code string) (Linked, error) {
	row, err := db.New(l.DB).TakeLinkState(ctx, hashState(state))
	if errors.Is(err, sql.ErrNoRows) {
		return Linked{}, ErrUnknownState
	}
	if err != nil {
		return Linked{}, fmt.Errorf("take link state: %w", err)
	}
	if !l.now().Before(row.ExpiresAt) {
		return Linked{}, ErrExpiredState
	}

	profile, err := l.readAccount(ctx, code)
	if err != nil {
		return Linked{}, err
	}

	linked := Linked{DiscordUserID: row.DiscordUserID}
	var chars []storedCharacter
	for _, wa := range profile.WoWAccounts {
		for _, ac := range wa.Characters {
			sc, err := l.fetchCharacter(ctx, ac)
			if err != nil {
				return Linked{}, err
			}
			chars = append(chars, sc)
			linked.Characters = append(linked.Characters, sc.Character)
		}
	}
	if err := l.store(ctx, row.DiscordUserID, profile.ID, chars); err != nil {
		return Linked{}, err
	}
	return linked, nil
}

// readAccount trades the code for a user token and reads the account profile with it. The token goes no further
// than this function.
func (l *Linker) readAccount(ctx context.Context, code string) (blizzard.AccountProfile, error) {
	tok, err := l.OAuth.Exchange(context.WithValue(ctx, oauth2.HTTPClient, l.http()), code)
	if err != nil {
		return blizzard.AccountProfile{}, fmt.Errorf("exchange code: %w", err)
	}
	profile, err := blizzard.NewUserClient(ctx, l.Region, l.apiBaseURL(), l.http(), tok).AccountProfile(ctx)
	if errors.Is(err, blizzard.ErrNoCharacters) {
		return blizzard.AccountProfile{}, ErrNoCharacters
	}
	if err != nil {
		return blizzard.AccountProfile{}, fmt.Errorf("read account profile: %w", err)
	}
	return profile, nil
}

// storedCharacter is a character with what the database needs beyond the display fields.
type storedCharacter struct {
	Character
	id          int64
	slug        string
	professions blizzard.CharacterProfessions
}

func (l *Linker) fetchCharacter(ctx context.Context, ac blizzard.AccountCharacter) (storedCharacter, error) {
	slug, err := ac.Slug()
	if err != nil {
		return storedCharacter{}, err
	}
	sc := storedCharacter{
		Character: Character{
			ID: ac.ID, Name: ac.Name, Surname: ac.Surname, Level: ac.Level,
			Class: ac.PlayableClass.Name, Race: ac.PlayableRace.Name, Faction: ac.Faction.Name,
			ImageURL: l.characterImage(ctx, slug, ac.PlayableClass.ID),
		},
		id:   ac.ID,
		slug: slug,
	}
	// The ruleset decides which auction house the digest follows. A failure leaves 0, and the hourly refresh
	// tries again.
	if sc.Ruleset, err = l.App.CharacterRuleset(ctx, slug); err != nil {
		slog.WarnContext(ctx, "read character ruleset", slog.String("character", slug), slog.Any("err", err))
	}
	// Professions are a bonus: a failure here shouldn't cost the user their link.
	profs, err := l.App.CharacterProfessions(ctx, slug)
	if err != nil {
		slog.WarnContext(ctx, "read character professions", slog.String("character", slug), slog.Any("err", err))
		return sc, nil
	}
	sc.professions = profs
	for _, p := range profs.Primaries {
		sc.Professions = append(sc.Professions, toProfession(p, false))
	}
	for _, p := range profs.Secondaries {
		sc.Professions = append(sc.Professions, toProfession(p, true))
	}
	return sc, nil
}

func toProfession(p blizzard.ProfessionProgress, secondary bool) Profession {
	prof := Profession{ID: p.Profession.ID, Name: p.Profession.Name, Secondary: secondary}
	if len(p.Tiers) > 0 { // Classic-era professions have one tier
		prof.Skill, prof.MaxSkill = p.Tiers[0].SkillPoints, p.Tiers[0].MaxSkillPoints
	}
	return prof
}

// store replaces the Discord user's link and characters in one transaction.
func (l *Linker) store(ctx context.Context, discordUserID, accountID int64, chars []storedCharacter) error {
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	q := db.New(tx)
	region := string(l.Region)
	now := l.now()
	if err := q.DeleteOtherLinksToAccount(ctx, db.DeleteOtherLinksToAccountParams{
		Region: region, BattlenetAccountID: accountID, DiscordUserID: discordUserID,
	}); err != nil {
		return fmt.Errorf("detach account from other users: %w", err)
	}
	if err := q.UpsertLinkedAccount(ctx, db.UpsertLinkedAccountParams{
		DiscordUserID: discordUserID, Region: region, BattlenetAccountID: accountID, LinkedAt: now,
	}); err != nil {
		return fmt.Errorf("store linked account: %w", err)
	}
	if err := q.DeleteCharactersForUser(ctx, discordUserID); err != nil {
		return fmt.Errorf("delete old characters: %w", err)
	}
	for _, c := range chars {
		if err := storeCharacter(ctx, q, region, discordUserID, now, c); err != nil {
			return fmt.Errorf("store character %s: %w", c.slug, err)
		}
	}
	// Digest choices outlive the character rows; drop the ones whose character or profession is gone.
	if err := q.DeleteStaleDigestProfessions(ctx, discordUserID); err != nil {
		return fmt.Errorf("drop stale digest choices: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func storeCharacter(ctx context.Context, q *db.Queries, region string, discordUserID int64, now time.Time,
	c storedCharacter,
) error {
	if err := q.InsertCharacter(ctx, db.InsertCharacterParams{
		Region: region, CharacterID: c.id, DiscordUserID: discordUserID, Slug: c.slug,
		Name: c.Name, Surname: c.Surname, Level: int64(c.Level),
		ClassName: c.Class, RaceName: c.Race, Faction: c.Faction, ImageUrl: c.ImageURL,
		RulesetID: int64(c.Ruleset), UpdatedAt: now,
	}); err != nil {
		return err
	}
	return storeProfessions(ctx, q, region, c.id, c.professions)
}

// storeProfessions inserts a character's professions and known recipes.
func storeProfessions(ctx context.Context, q *db.Queries, region string, characterID int64,
	profs blizzard.CharacterProfessions,
) error {
	insert := func(p blizzard.ProfessionProgress, secondary bool) error {
		prof := toProfession(p, secondary)
		var sec int64
		if secondary {
			sec = 1
		}
		if err := q.InsertCharacterProfession(ctx, db.InsertCharacterProfessionParams{
			Region: region, CharacterID: characterID, ProfessionID: int64(p.Profession.ID), Name: prof.Name,
			Secondary: sec, SkillPoints: int64(prof.Skill), MaxSkillPoints: int64(prof.MaxSkill),
		}); err != nil {
			return fmt.Errorf("profession %d: %w", p.Profession.ID, err)
		}
		for _, tier := range p.Tiers {
			for _, r := range tier.KnownRecipes {
				if err := q.InsertCharacterRecipe(ctx, db.InsertCharacterRecipeParams{
					Region: region, CharacterID: characterID, ProfessionID: int64(p.Profession.ID),
					RecipeID: int64(r.ID), Name: r.Name,
				}); err != nil {
					return fmt.Errorf("recipe %d: %w", r.ID, err)
				}
			}
		}
		return nil
	}
	for _, p := range profs.Primaries {
		if err := insert(p, false); err != nil {
			return err
		}
	}
	for _, p := range profs.Secondaries {
		if err := insert(p, true); err != nil {
			return err
		}
	}
	return nil
}

// characterImage is the character's portrait, falling back to its class icon. Images are decoration, so a
// failure is logged and gives "".
func (l *Linker) characterImage(ctx context.Context, slug string, classID int) string {
	avatar, err := l.App.CharacterAvatar(ctx, slug)
	if err != nil {
		slog.WarnContext(ctx, "read character portrait", slog.String("character", slug), slog.Any("err", err))
	}
	if avatar != "" {
		return avatar
	}
	return l.classIcon(ctx, classID)
}

func (l *Linker) classIcon(ctx context.Context, classID int) string {
	l.classIconsMu.Lock()
	defer l.classIconsMu.Unlock()
	if icon, ok := l.classIcons[classID]; ok {
		return icon
	}
	icon, err := l.App.ClassIcon(ctx, classID)
	if err != nil {
		slog.WarnContext(ctx, "read class icon", slog.Int("class", classID), slog.Any("err", err))
		return "" // not cached: try again next time
	}
	if l.classIcons == nil {
		l.classIcons = map[int]string{}
	}
	l.classIcons[classID] = icon
	return icon
}

// Unlink deletes the Discord user's link and characters. It reports whether there was a link.
func (l *Linker) Unlink(ctx context.Context, discordUserID int64) (bool, error) {
	n, err := db.New(l.DB).DeleteLinkedAccount(ctx, discordUserID)
	if err != nil {
		return false, fmt.Errorf("delete linked account: %w", err)
	}
	return n > 0, nil
}

func hashState(state string) []byte {
	sum := sha256.Sum256([]byte(state))
	return sum[:]
}

func (l *Linker) now() time.Time {
	if l.Now != nil {
		return l.Now().UTC()
	}
	return time.Now().UTC()
}

func (l *Linker) http() *http.Client {
	if l.HTTP != nil {
		return l.HTTP
	}
	return blizzard.HTTPClient()
}

func (l *Linker) apiBaseURL() string {
	if l.APIBaseURL != "" {
		return l.APIBaseURL
	}
	return l.Region.BaseURL()
}
