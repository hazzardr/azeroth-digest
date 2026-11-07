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
			Ruleset: int(r.RulesetID), Professions: profs[r.CharacterID],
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

// RefreshCharacters keeps stored professions current without a re-link. It re-reads the professions and
// recipes of every character with a profession in someone's digest, and checks every linked character that
// has none yet (usually one Blizzard hasn't published), picking up its portrait too once it appears. It reads
// public profiles with the app token, keeps going after a per-character failure and returns the joined errors.
func (l *Linker) RefreshCharacters(ctx context.Context) error {
	q := db.New(l.DB)
	region := string(l.Region)
	selected, err := q.ListSelectedCharacters(ctx, region)
	if err != nil {
		return fmt.Errorf("list selected characters: %w", err)
	}
	pending, err := q.ListCharactersWithoutProfessions(ctx, region)
	if err != nil {
		return fmt.Errorf("list characters without professions: %w", err)
	}

	var errs []error
	refreshed, found := 0, 0
	for _, r := range selected {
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
	for _, r := range pending {
		ok, err := l.refreshCharacter(ctx, r.CharacterID, r.Slug)
		if err == nil && ok {
			found++
			err = l.refreshImage(ctx, r.CharacterID, r.Slug)
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			errs = append(errs, fmt.Errorf("character %s: %w", r.Slug, err))
		}
	}
	rulesets, err := l.refreshRulesets(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	errs = append(errs, err) // errors.Join drops a nil
	slog.InfoContext(ctx, "refreshed characters",
		slog.Int("selected", len(selected)), slog.Int("refreshed", refreshed),
		slog.Int("without_professions", len(pending)), slog.Int("newly_found", found),
		slog.Int("rulesets_read", rulesets), slog.Bool("failed", errors.Join(errs...) != nil))
	return errors.Join(errs...)
}

// refreshRulesets reads the ruleset of every character that doesn't have one stored: those linked before rulesets
// were stored, and those whose profile wasn't published at link time. It returns how many it stored.
func (l *Linker) refreshRulesets(ctx context.Context) (int, error) {
	q := db.New(l.DB)
	region := string(l.Region)
	rows, err := q.ListCharactersWithoutRuleset(ctx, region)
	if err != nil {
		return 0, fmt.Errorf("list characters without ruleset: %w", err)
	}
	var (
		errs   []error
		stored int
	)
	for _, r := range rows {
		ruleset, err := l.App.CharacterRuleset(ctx, r.Slug)
		if err == nil && ruleset != 0 {
			err = q.UpdateCharacterRuleset(ctx, db.UpdateCharacterRulesetParams{
				RulesetID: int64(ruleset), Region: region, CharacterID: r.CharacterID,
			})
			if err == nil {
				stored++
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return stored, ctx.Err()
			}
			errs = append(errs, fmt.Errorf("character %s ruleset: %w", r.Slug, err))
		}
	}
	return stored, errors.Join(errs...)
}

// refreshImage stores the character's portrait if Blizzard has rendered one; otherwise the stored class icon
// stays.
func (l *Linker) refreshImage(ctx context.Context, characterID int64, slug string) error {
	avatar, err := l.App.CharacterAvatar(ctx, slug)
	if err != nil || avatar == "" {
		return err
	}
	if err := db.New(l.DB).UpdateCharacterImage(ctx, db.UpdateCharacterImageParams{
		ImageUrl: avatar, Region: string(l.Region), CharacterID: characterID,
	}); err != nil {
		return fmt.Errorf("store portrait: %w", err)
	}
	return nil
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
