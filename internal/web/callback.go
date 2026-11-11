package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"azeroth-digest/internal/link"
	"azeroth-digest/internal/metrics"
)

// CallbackPath is where Battle.net sends the browser after login. The redirect URL registered on the Battle.net
// client must be the base URL plus this path, exactly.
const CallbackPath = "/auth/battlenet/callback"

// callbackTimeout bounds the whole callback: the code exchange, the account profile and each character's
// professions.
const callbackTimeout = 40 * time.Second

// battlenetCallback finishes a /link. The state ties the browser back to the Discord user who ran /link; the
// code becomes a user token that's used once and dropped. The page never echoes anything from the request.
func (s *Server) battlenetCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("error") != "" { // the player declined, or Battle.net refused the request
		slog.InfoContext(r.Context(), "battle.net login not completed", slog.String("error", q.Get("error")))
		metrics.Links.WithLabelValues(metrics.LinkCancelled).Inc()
		renderPage(w, http.StatusOK, pageInfo, "Login cancelled",
			"Your Battle.net account wasn't linked.", "Run /link in your DM with Azeroth Digest to try again.")
		return
	}
	state, code := q.Get("state"), q.Get("code")
	if state == "" || code == "" {
		metrics.Links.WithLabelValues(metrics.LinkIncomplete).Inc()
		renderPage(w, http.StatusBadRequest, pageError, "Link incomplete",
			"This link is missing part of the Battle.net login.",
			"Run /link in your DM with Azeroth Digest to get a new one.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), callbackTimeout)
	defer cancel()
	linked, err := s.Linker.Complete(ctx, state, code)
	switch {
	case errors.Is(err, link.ErrUnknownState), errors.Is(err, link.ErrExpiredState):
		metrics.Links.WithLabelValues(metrics.LinkExpired).Inc()
		renderPage(w, http.StatusBadRequest, pageError, "Link expired",
			"This login link has expired or was already used. Each one works once, for 10 minutes.",
			"Run /link in your DM with Azeroth Digest to get a new one.")
		return
	case errors.Is(err, link.ErrNoCharacters):
		metrics.Links.WithLabelValues(metrics.LinkNoCharacters).Inc()
		renderPage(w, http.StatusOK, pageInfo, "No characters yet",
			"Battle.net doesn't list any WoW: Forever characters on this account yet. "+
				"Characters show up after you log in to the game with them and back out.",
			"Then run /link again.")
		return
	case err != nil:
		slog.ErrorContext(ctx, "battle.net link failed", slog.Any("err", err))
		metrics.Links.WithLabelValues(metrics.LinkFailed).Inc()
		renderPage(w, http.StatusBadGateway, pageError, "Something went wrong",
			"Azeroth Digest couldn't read your characters from Battle.net.",
			"Run /link in your DM with Azeroth Digest to try again.")
		return
	}

	slog.InfoContext(ctx, "battle.net account linked",
		slog.Int64("discord_user", linked.DiscordUserID), slog.Int("characters", len(linked.Characters)))
	metrics.Links.WithLabelValues(metrics.LinkLinked).Inc()
	if s.OnLinked != nil {
		s.OnLinked(context.WithoutCancel(ctx), linked)
	}
	renderResult(w, http.StatusOK, linkedPage(linked))
}

// portraitHost serves Blizzard's character renders and icons, the only images the result page shows.
const portraitHost = "https://render.worldofwarcraft.com/"

// linkedPage shows what was linked: each character with its portrait, and a note that only characters with a
// profession can go in the digest.
func linkedPage(linked link.Linked) resultPage {
	chars := slices.Clone(linked.Characters)
	slices.SortStableFunc(chars, func(a, b link.Character) int {
		if hasA, hasB := len(a.Professions) > 0, len(b.Professions) > 0; hasA != hasB {
			if hasA {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.Level, a.Level)
	})
	withProfessions := 0
	cards := make([]pageCharacter, 0, len(chars))
	for _, c := range chars {
		name := strings.TrimSpace(c.Name + " " + c.Surname)
		card := pageCharacter{
			Name:          name,
			Detail:        fmt.Sprintf("Level %d %s", c.Level, c.Class),
			NoProfessions: len(c.Professions) == 0,
		}
		if strings.HasPrefix(c.ImageURL, portraitHost) {
			card.ImageURL = c.ImageURL
		} else if r := []rune(name); len(r) > 0 {
			card.Initial = string(r[0])
		}
		if !card.NoProfessions {
			withProfessions++
		}
		cards = append(cards, card)
	}

	const later = "Characters without professions join once they've learned one; Azeroth Digest checks every hour."
	page := resultPage{
		Kind:    pageSuccess,
		Heading: "Account successfully linked!",
		Message: fmt.Sprintf("Welcome to Azeroth Digest! We found %s on your Battle.net account.",
			plural(len(chars), "WoW: Forever character")),
		Characters: cards,
	}
	switch withProfessions {
	case 0:
		page.Next = "None of these characters has a profession yet, and only characters with professions can go " +
			"in your digest. " + later + " You can close this tab."
	case len(chars):
		page.Next = "Head back to Discord: your DM with Azeroth Digest lists them. Choose the professions you " +
			"want in your digest, and you're all set. You can close this tab."
	default:
		page.Next = "Head back to Discord to choose professions for your digest in your DM with Azeroth Digest. " +
			later + " You can close this tab."
	}
	return page
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// Page kinds pick the icon and accent color.
const (
	pageSuccess = "success"
	pageInfo    = "info"
	pageError   = "error"
)
