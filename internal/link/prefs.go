package link

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"azeroth-digest/internal/db"
)

// Characters lists the Discord user's linked characters, highest level first, with their professions and
// which of those are in the user's digest.
func (l *Linker) Characters(ctx context.Context, discordUserID int64) ([]Character, error) {
	q := db.New(l.DB)
	rows, err := q.ListCharacters(ctx, discordUserID)
	if err != nil {
		return nil, fmt.Errorf("list characters: %w", err)
	}
	profRows, err := q.ListCharacterProfessions(ctx, discordUserID)
	if err != nil {
		return nil, fmt.Errorf("list professions: %w", err)
	}
	chosenRows, err := q.ListDigestProfessions(ctx, discordUserID)
	if err != nil {
		return nil, fmt.Errorf("list digest choices: %w", err)
	}
	type key struct{ character, profession int64 }
	chosen := make(map[key]bool, len(chosenRows))
	for _, c := range chosenRows {
		chosen[key{c.CharacterID, c.ProfessionID}] = true
	}
	profs := map[int64][]Profession{}
	for _, p := range profRows {
		profs[p.CharacterID] = append(profs[p.CharacterID], Profession{
			ID: int(p.ProfessionID), Name: p.Name, Skill: int(p.SkillPoints), MaxSkill: int(p.MaxSkillPoints),
			Secondary: p.Secondary == 1, Selected: chosen[key{p.CharacterID, p.ProfessionID}],
		})
	}
	chars := make([]Character, 0, len(rows))
	for _, r := range rows {
		chars = append(chars, Character{
			ID: r.CharacterID, Name: r.Name, Surname: r.Surname, Level: int(r.Level),
			Class: r.ClassName, Race: r.RaceName, Faction: r.Faction, ImageURL: r.ImageUrl,
			Professions: profs[r.CharacterID],
		})
	}
	return chars, nil
}

// SaveChoices replaces the digest professions for each character in choices (character ID -> profession IDs;
// an empty list clears that character). Characters not in choices keep theirs. Only the user's own characters
// and their professions can be chosen; anything else is ignored.
func (l *Linker) SaveChoices(ctx context.Context, discordUserID int64, choices map[int64][]int) error {
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	q := db.New(tx)
	region := string(l.Region)
	for characterID, professionIDs := range choices {
		if err := q.DeleteDigestProfessionsForCharacter(ctx, db.DeleteDigestProfessionsForCharacterParams{
			DiscordUserID: discordUserID, Region: region, CharacterID: characterID,
		}); err != nil {
			return fmt.Errorf("clear choices for character %d: %w", characterID, err)
		}
		for _, professionID := range professionIDs {
			if err := q.InsertDigestProfession(ctx, db.InsertDigestProfessionParams{
				DiscordUserID: discordUserID, Region: region, CharacterID: characterID,
				ProfessionID: int64(professionID),
			}); err != nil {
				return fmt.Errorf("choose profession %d for character %d: %w", professionID, characterID, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// RefreshSelected re-reads the professions and recipes of every character with a profession in someone's
// digest, from the public profile with the app token. It keeps going after a per-character failure and returns
// the joined errors.
func (l *Linker) RefreshSelected(ctx context.Context) error {
	rows, err := db.New(l.DB).ListSelectedCharacters(ctx, string(l.Region))
	if err != nil {
		return fmt.Errorf("list selected characters: %w", err)
	}
	var errs []error
	refreshed := 0
	for _, r := range rows {
		ok, err := l.refreshCharacter(ctx, r.CharacterID, r.Slug)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			errs = append(errs, fmt.Errorf("character %s: %w", r.Slug, err))
			continue
		}
		if ok {
			refreshed++
		}
	}
	slog.InfoContext(ctx, "refreshed selected characters",
		slog.Int("selected", len(rows)), slog.Int("refreshed", refreshed), slog.Int("failed", len(errs)))
	return errors.Join(errs...)
}

// refreshCharacter replaces one character's professions. It reports false, changing nothing, when the API
// returns no professions at all: a profile that was readable at link time going blank is far more likely an
// API hiccup than the character unlearning everything, and the user's choices would otherwise lose their rows.
func (l *Linker) refreshCharacter(ctx context.Context, characterID int64, slug string) (bool, error) {
	profs, err := l.App.CharacterProfessions(ctx, slug)
	if err != nil {
		return false, err
	}
	if len(profs.Primaries) == 0 && len(profs.Secondaries) == 0 {
		return false, nil
	}

	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	q := db.New(tx)
	region := string(l.Region)
	if err := q.DeleteCharacterProfessions(ctx, db.DeleteCharacterProfessionsParams{
		Region: region, CharacterID: characterID,
	}); err != nil {
		return false, fmt.Errorf("delete old professions: %w", err)
	}
	if err := storeProfessions(ctx, q, region, characterID, profs); err != nil {
		return false, err
	}
	if err := q.TouchCharacter(ctx, db.TouchCharacterParams{
		UpdatedAt: l.now(), Region: region, CharacterID: characterID,
	}); err != nil {
		return false, fmt.Errorf("touch character: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	return true, nil
}
