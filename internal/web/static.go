package web

import (
	"embed"
	"net/http"
)

// static holds the site icons: the bot's Discord profile picture, at 64 px for browser tabs and at its full
// 225 px for home-screen shortcuts.
//
//go:embed static/favicon.png static/apple-touch-icon.png
var static embed.FS

// serveIcon serves one embedded PNG. /favicon.ico gets the PNG too: browsers that ask for it by default accept
// PNG data there.
func serveIcon(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := static.ReadFile("static/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "image/png")
		h.Set("Cache-Control", "public, max-age=86400")
		h.Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(data)
	}
}
