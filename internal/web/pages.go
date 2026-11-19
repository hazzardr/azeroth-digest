package web

import (
	"html/template"
	"log/slog"
	"net/http"
	"strings"
)

// pages holds the server's HTML: the landing page and the pages after a Battle.net login. Everything is
// inline, so the strict Content-Security-Policy below holds.
var pages = template.Must(template.New("").Parse(`
{{define "head"}}<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.}}</title>
<link rel="icon" type="image/png" sizes="64x64" href="/favicon.png">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
<style>
:root {
  --bg: #f4f1ea; --card: #fffdf8; --text: #2b2620; --muted: #6b6257; --border: #e4ddd0;
  --success: #2f8f5b; --info: #b07a1f; --error: #b8433a; --brand: #5c5fea; --on-brand: #fff;
}
@media (prefers-color-scheme: dark) {
  :root { --bg: #15130f; --card: #201d18; --text: #efe8dc; --muted: #a89e90; --border: #36312a;
          --success: #5cc48a; --info: #e0aa4a; --error: #e7766c; --brand: #8d90ff; --on-brand: #15130f; }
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
.lead { font-size: 1.05rem; }
.button { display: inline-block; margin: 12px 0 8px; padding: 12px 28px; border-radius: 999px;
          background: var(--brand); color: var(--on-brand); font-weight: 600; text-decoration: none; }
.button:hover, .button:focus-visible { filter: brightness(1.08); }
.button:focus-visible { outline: 3px solid var(--brand); outline-offset: 3px; }
.steps { margin: 28px 0 0; padding: 24px 0 0; border-top: 1px solid var(--border); text-align: left;
         list-style: none; counter-reset: step; }
.steps li { position: relative; margin: 0 0 16px; padding-left: 44px; counter-increment: step; }
.steps li::before { content: counter(step); position: absolute; left: 0; top: 0; width: 28px; height: 28px;
                    border-radius: 50%; display: grid; place-items: center; font-size: 0.85rem; font-weight: 700;
                    color: var(--brand); background: color-mix(in srgb, var(--brand) 14%, transparent); }
code { font: 0.9em ui-monospace, SFMono-Regular, Menlo, monospace; padding: 1px 6px; border-radius: 6px;
       background: color-mix(in srgb, var(--text) 8%, transparent); }
.fine { margin: 20px 0 0; color: var(--muted); font-size: 0.85rem; }
.chars { margin: 24px 0 0; padding: 20px 0 0; border-top: 1px solid var(--border); list-style: none;
         display: grid; gap: 12px; text-align: left; }
.chars li { display: flex; align-items: center; gap: 14px; }
.chars img, .chars .avatar { flex: none; width: 52px; height: 52px; border-radius: 12px; object-fit: cover;
                             background: var(--border); border: 1px solid var(--border); }
.chars .avatar { display: grid; place-items: center; font-weight: 700; color: var(--muted); }
.chars small { display: block; color: var(--muted); font-size: 0.85rem; line-height: 1.3; }
.chars strong { display: block; line-height: 1.3; }
.chars .tag { margin-left: auto; padding: 2px 10px; border-radius: 999px; font-size: 0.75rem; white-space: nowrap;
              color: var(--muted); background: color-mix(in srgb, var(--text) 7%, transparent); }
.chars .waiting img, .chars .waiting .avatar { filter: grayscale(1); opacity: 0.55; }
.chars .waiting strong { color: var(--muted); }
</style>
</head>
<body>
{{end}}

{{define "landing"}}{{template "head" "Azeroth Digest"}}
<main>
<p class="brand">Azeroth Digest</p>
<h1>Auction house trends for the recipes you know</h1>
<p class="lead">Azeroth Digest sends you a personal profession digest for WoW: Forever in your Discord DMs. It
tracks auction house prices for your characters' professions and recipes, so you can see which crafts and
materials are worth your time.</p>
{{if .InstallURL}}<a class="button" href="{{.InstallURL}}">Add to Discord</a>{{end}}
<ol class="steps">
<li><strong>Add Azeroth Digest to your Discord account.</strong> It's installed to you, not to a server, so
there's nothing to set up.</li>
<li><strong>Link Battle.net.</strong> Azeroth Digest sends you a DM to say hello. Press <strong>Link
Battle.net</strong> there and log in, so it knows your characters' professions and recipes. No DM? Run
<code>/link</code> in any chat.</li>
<li><strong>Choose your professions.</strong> Tick the ones you want in your digest, and Azeroth Digest follows
the auction house prices behind those recipes. Run <code>/link</code> again any time to change them.</li>
</ol>
<p class="fine">Azeroth Digest reads your character list when you link and never keeps your Battle.net login.
Unlinking (from <code>/link</code>) deletes everything it stored. Not affiliated with Blizzard Entertainment.</p>
</main>
</body>
</html>
{{end}}

{{define "result"}}{{template "head" (printf "%s · Azeroth Digest" .Heading)}}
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
{{with .Characters}}<ul class="chars">
{{- range .}}
<li{{if .NoProfessions}} class="waiting"{{end}}>
{{- if .ImageURL}}<img src="{{.ImageURL}}" alt="" width="52" height="52" loading="lazy">
{{- else}}<span class="avatar" aria-hidden="true">{{.Initial}}</span>{{end}}
<span><strong>{{.Name}}</strong><small>{{.Detail}}</small></span>
{{- if .NoProfessions}}<span class="tag">No professions yet</span>{{end}}
</li>
{{- end}}
</ul>{{end}}
<p class="next">{{.Next}}</p>
</main>
</body>
</html>
{{end}}
`))

// setPageHeaders keeps a page from being framed or sniffed, and limits it to its own inline styles.
func setPageHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; "+
		"frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
}

func renderTemplate(w http.ResponseWriter, status int, name string, data any) {
	w.WriteHeader(status)
	if err := pages.ExecuteTemplate(w, name, data); err != nil {
		slog.Error("render page", slog.String("page", name), slog.Any("err", err))
	}
}

// landing is the home page, with the button that installs the bot to the visitor's Discord account.
func (s *Server) landing(w http.ResponseWriter, _ *http.Request) {
	setPageHeaders(w)
	w.Header().Set("Cache-Control", "public, max-age=300")
	renderTemplate(w, http.StatusOK, "landing", struct{ InstallURL string }{s.InstallURL})
}

// resultPage is a page after a Battle.net login.
type resultPage struct {
	Kind, Heading, Message, Next string
	Characters                   []pageCharacter // shown after a successful link
}

// pageCharacter is one linked character on the result page.
type pageCharacter struct {
	Name, Detail  string
	ImageURL      string // a Blizzard render; "" shows Initial instead
	Initial       string
	NoProfessions bool
}

func renderPage(w http.ResponseWriter, status int, kind, heading, message, next string) {
	renderResult(w, status, resultPage{Kind: kind, Heading: heading, Message: message, Next: next})
}

// renderResult writes a page after a Battle.net login. On top of the usual headers, it isn't cached, indexed,
// or allowed to leak the callback URL (which holds the code) in a Referer, and it may load character portraits
// from Blizzard's render host only.
func renderResult(w http.ResponseWriter, status int, page resultPage) {
	setPageHeaders(w)
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self' "+
		strings.TrimSuffix(portraitHost, "/")+"; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	renderTemplate(w, status, "result", page)
}
