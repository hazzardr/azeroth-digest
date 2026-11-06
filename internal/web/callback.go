package web

import (
	"context"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"azeroth-digest/internal/link"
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
		renderPage(w, http.StatusOK, "Not linked",
			"The Battle.net login was cancelled. Run /link in Discord to try again.")
		return
	}
	state, code := q.Get("state"), q.Get("code")
	if state == "" || code == "" {
		renderPage(w, http.StatusBadRequest, "Not linked",
			"This link is incomplete. Run /link in Discord to get a new one.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), callbackTimeout)
	defer cancel()
	linked, err := s.Linker.Complete(ctx, state, code)
	switch {
	case errors.Is(err, link.ErrUnknownState), errors.Is(err, link.ErrExpiredState):
		renderPage(w, http.StatusBadRequest, "Not linked",
			"This link has expired or was already used. Run /link in Discord to get a new one.")
		return
	case errors.Is(err, link.ErrNoCharacters):
		renderPage(w, http.StatusOK, "No characters found",
			"Battle.net doesn't list any WoW: Forever characters on this account yet. "+
				"Characters show up after you log in to the game and back out. Then run /link again.")
		return
	case err != nil:
		slog.ErrorContext(ctx, "battle.net link failed", slog.Any("err", err))
		renderPage(w, http.StatusBadGateway, "Not linked",
			"Something went wrong reading your characters from Battle.net. Run /link in Discord to try again.")
		return
	}

	slog.InfoContext(ctx, "battle.net account linked",
		slog.Int64("discord_user", linked.DiscordUserID), slog.Int("characters", len(linked.Characters)))
	if s.OnLinked != nil {
		s.OnLinked(context.WithoutCancel(ctx), linked)
	}
	renderPage(w, http.StatusOK, "Linked",
		"Your WoW: Forever characters are linked to your Discord account. You can close this tab; "+
			"the bot has sent you a summary in Discord.")
}

var page = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} · Azeroth Digest</title>
<style>
body { font: 16px/1.5 system-ui, sans-serif; max-width: 32rem; margin: 4rem auto; padding: 0 1rem;
       color: #1f2328; background: #fff; }
@media (prefers-color-scheme: dark) { body { color: #e6edf3; background: #0d1117; } }
h1 { font-size: 1.5rem; }
</style>
</head>
<body>
<h1>{{.Title}}</h1>
<p>{{.Message}}</p>
</body>
</html>
`))

// renderPage writes a small static page. The headers keep it from being framed, cached, or leaking the
// callback URL (which holds the code) in a Referer.
func renderPage(w http.ResponseWriter, status int, title, message string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := page.Execute(w, struct{ Title, Message string }{title, message}); err != nil {
		slog.Error("render page", slog.Any("err", err))
	}
}
