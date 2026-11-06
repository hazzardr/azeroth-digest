package web

import (
	"context"
	"errors"
	"fmt"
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
		renderPage(w, http.StatusOK, pageInfo, "Login cancelled",
			"Your Battle.net account wasn't linked.", "Run /link in your DM with Azeroth Digest to try again.")
		return
	}
	state, code := q.Get("state"), q.Get("code")
	if state == "" || code == "" {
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
		renderPage(w, http.StatusBadRequest, pageError, "Link expired",
			"This login link has expired or was already used. Each one works once, for 10 minutes.",
			"Run /link in your DM with Azeroth Digest to get a new one.")
		return
	case errors.Is(err, link.ErrNoCharacters):
		renderPage(w, http.StatusOK, pageInfo, "No characters yet",
			"Battle.net doesn't list any WoW: Forever characters on this account yet. "+
				"Characters show up after you log in to the game with them and back out.",
			"Then run /link again.")
		return
	case err != nil:
		slog.ErrorContext(ctx, "battle.net link failed", slog.Any("err", err))
		renderPage(w, http.StatusBadGateway, pageError, "Something went wrong",
			"Azeroth Digest couldn't read your characters from Battle.net.",
			"Run /link in your DM with Azeroth Digest to try again.")
		return
	}

	slog.InfoContext(ctx, "battle.net account linked",
		slog.Int64("discord_user", linked.DiscordUserID), slog.Int("characters", len(linked.Characters)))
	if s.OnLinked != nil {
		s.OnLinked(context.WithoutCancel(ctx), linked)
	}
	message, next := linkedSummary(linked)
	renderPage(w, http.StatusOK, pageSuccess, "Account successfully linked!", message, next)
}

// linkedSummary explains what was found, and that only characters with a profession can go in the digest.
func linkedSummary(linked link.Linked) (string, string) {
	withProfessions := 0
	for _, c := range linked.Characters {
		if len(c.Professions) > 0 {
			withProfessions++
		}
	}
	found := fmt.Sprintf("Welcome to Azeroth Digest! We found %s on your Battle.net account",
		plural(len(linked.Characters), "WoW: Forever character"))
	const later = "Characters without professions show up once they've learned one: Blizzard can take a while to " +
		"publish new or low-level characters, and Azeroth Digest checks for them every hour."
	switch {
	case withProfessions == 0:
		return found + ", but none of them has a profession yet. Only characters with professions can go in " +
				"your digest.",
			later + " You can close this tab."
	case withProfessions == len(linked.Characters):
		return found + ".",
			"Head back to Discord: your DM with Azeroth Digest lists them. Choose the professions you want in " +
				"your digest, and you're all set. You can close this tab."
	default:
		verb := "have"
		if withProfessions == 1 {
			verb = "has"
		}
		return fmt.Sprintf("%s, and %d of them %s professions you can add to your digest.",
				found, withProfessions, verb),
			"Head back to Discord to choose them in your DM with Azeroth Digest. " + later +
				" You can close this tab."
	}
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

var page = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Heading}} · Azeroth Digest</title>
<style>
:root {
  --bg: #f4f1ea; --card: #fffdf8; --text: #2b2620; --muted: #6b6257; --border: #e4ddd0;
  --success: #2f8f5b; --info: #b07a1f; --error: #b8433a;
}
@media (prefers-color-scheme: dark) {
  :root { --bg: #15130f; --card: #201d18; --text: #efe8dc; --muted: #a89e90; --border: #36312a;
          --success: #5cc48a; --info: #e0aa4a; --error: #e7766c; }
}
* { box-sizing: border-box; }
body { margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 24px 16px;
       font: 16px/1.6 ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif;
       color: var(--text); background: var(--bg); }
main { width: 100%; max-width: 30rem; background: var(--card); border: 1px solid var(--border);
       border-radius: 16px; padding: 40px 32px 32px; text-align: center;
       box-shadow: 0 1px 2px rgb(0 0 0 / 0.04), 0 12px 32px rgb(0 0 0 / 0.08); }
.brand { margin: 0 0 28px; font-size: 0.8rem; font-weight: 600; letter-spacing: 0.12em;
         text-transform: uppercase; color: var(--muted); }
.icon { width: 64px; height: 64px; margin: 0 auto 20px; color: var(--accent); }
.success { --accent: var(--success); } .info { --accent: var(--info); } .error { --accent: var(--error); }
h1 { margin: 0 0 12px; font-size: 1.6rem; line-height: 1.25; }
p { margin: 0 0 12px; }
.next { margin-top: 20px; padding-top: 20px; border-top: 1px solid var(--border); color: var(--muted);
        font-size: 0.95rem; }
</style>
</head>
<body>
<main class="{{.Kind}}">
<p class="brand">Azeroth Digest</p>
<svg class="icon" viewBox="0 0 64 64" aria-hidden="true">
<circle cx="32" cy="32" r="30" fill="currentColor" opacity="0.14"/>
{{if eq .Kind "success"}}<path d="M19 33.5l8.5 8.5L45 24.5" fill="none" stroke="currentColor" stroke-width="5"
  stroke-linecap="round" stroke-linejoin="round"/>
{{- else if eq .Kind "info"}}<path d="M32 29v15" stroke="currentColor" stroke-width="5" stroke-linecap="round"/>
<circle cx="32" cy="20" r="3.2" fill="currentColor"/>
{{- else}}<path d="M23 23l18 18M41 23L23 41" stroke="currentColor" stroke-width="5" stroke-linecap="round"/>
{{- end}}
</svg>
<h1>{{.Heading}}</h1>
<p>{{.Message}}</p>
<p class="next">{{.Next}}</p>
</main>
</body>
</html>
`))

// renderPage writes a small static page. The headers keep it from being framed, cached, indexed, or leaking
// the callback URL (which holds the code) in a Referer.
func renderPage(w http.ResponseWriter, status int, kind, heading, message, next string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	data := struct{ Kind, Heading, Message, Next string }{kind, heading, message, next}
	if err := page.Execute(w, data); err != nil {
		slog.Error("render page", slog.Any("err", err))
	}
}
