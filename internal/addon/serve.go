// Package addon is the bot's side of the in-game addon: building its data file (docs/addon-data.md) after each
// scrape, serving it to `azeroth-digest addon sync` behind named tokens, and that sync itself.
package addon

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"azeroth-digest/internal/metrics"
	"azeroth-digest/internal/trends"
)

// DataPath is where the data file is served.
const DataPath = "/addon/data.lua"

// minTokenLen keeps tokens long enough not to guess.
const minTokenLen = 24

var clientName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Client is one name and token from AZDG_ADDON_TOKENS.
type Client struct {
	Name  string
	token []byte
}

// ParseTokens reads AZDG_ADDON_TOKENS: comma-separated name=token pairs. Names are lowercase letters, digits, _
// and -, up to 32; tokens at least minTokenLen characters. Both must be unique. Errors say which entry, by its
// place, and never quote it: it may hold a token.
func ParseTokens(s string) ([]Client, error) {
	var clients []Client
	names, tokens := map[string]bool{}, map[string]bool{}
	entry := 0
	for pair := range strings.SplitSeq(s, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		entry++
		name, token, ok := strings.Cut(pair, "=")
		name, token = strings.TrimSpace(name), strings.TrimSpace(token)
		switch {
		case !ok:
			return nil, fmt.Errorf("addon tokens: entry %d isn't name=token", entry)
		case !clientName.MatchString(name):
			return nil, fmt.Errorf("addon tokens: entry %d's name isn't lowercase letters, digits, _ and -, up to 32",
				entry)
		case len(token) < minTokenLen:
			return nil, fmt.Errorf("addon tokens: %s's token is under %d characters", name, minTokenLen)
		case names[name]:
			return nil, fmt.Errorf("addon tokens: %s is there twice", name)
		case tokens[token]:
			return nil, fmt.Errorf("addon tokens: %s shares its token with another name", name)
		}
		names[name], tokens[token] = true, true
		clients = append(clients, Client{Name: name, token: []byte(token)})
	}
	return clients, nil
}

// file is one build of the data file.
type file struct {
	body  []byte
	etag  string
	built time.Time
}

// Server builds the data file and serves the newest build.
type Server struct {
	Analyzer *trends.Analyzer
	Clients  []Client

	mu      sync.RWMutex
	current *file
}

// Build makes the data file from the database and serves it from now on. A failed build keeps the last one.
func (s *Server) Build(ctx context.Context, now time.Time) error {
	start := time.Now()
	markets, err := s.Analyzer.Export(ctx, now)
	if err != nil {
		metrics.AddonExports.WithLabelValues(metrics.ExportFailed).Inc()
		return fmt.Errorf("build addon data: %w", err)
	}
	body := trends.ExportLua(s.Analyzer.Region, now, markets)
	sum := sha256.Sum256(body)
	f := &file{body: body, etag: `"` + hex.EncodeToString(sum[:16]) + `"`, built: now}
	s.mu.Lock()
	s.current = f
	s.mu.Unlock()

	items := 0
	for _, m := range markets {
		items += len(m.Items)
	}
	metrics.AddonExports.WithLabelValues(metrics.ExportOK).Inc()
	metrics.AddonExportTime.Set(float64(now.Unix()))
	metrics.AddonExportItems.Set(float64(items))
	slog.InfoContext(ctx, "addon data built", slog.Int("items", items), slog.Int("bytes", len(body)),
		slog.Duration("took", time.Since(start)))
	return nil
}

// Handler is the server as a route, or nil (no route) for a nil server: downloads off.
func (s *Server) Handler() http.Handler {
	if s == nil {
		return nil
	}
	return s
}

// client is the name whose token the request carries, or "" for none.
func (s *Server) client(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return ""
	}
	name := ""
	for _, c := range s.Clients { // every one compared, in constant time, so timing says nothing
		if subtle.ConstantTimeCompare([]byte(token), c.token) == 1 {
			name = c.Name
		}
	}
	return name
}

// ServeHTTP answers GET DataPath. Each request is one log line with the client, its address and the result.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := s.client(r)
	result := s.serve(w, r, name)
	label := name
	if label == "" {
		label = metrics.AddonUnknownClient
	}
	metrics.AddonDownloads.WithLabelValues(label, result).Inc()
	if result == metrics.AddonOK || result == metrics.AddonNotModified {
		metrics.AddonLastPull.WithLabelValues(label).SetToCurrentTime()
	}
	level := slog.LevelInfo
	if result == metrics.AddonUnauthorized {
		level = slog.LevelWarn
	}
	slog.Log(r.Context(), level, "addon data request", slog.String("client", label),
		slog.String("result", result), slog.String("remote", remoteAddr(r)),
		slog.String("user_agent", r.UserAgent()))
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request, name string) string {
	if name == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="azeroth-digest addon"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return metrics.AddonUnauthorized
	}
	s.mu.RLock()
	f := s.current
	s.mu.RUnlock()
	if f == nil {
		w.Header().Set("Retry-After", "300")
		http.Error(w, "no addon data yet", http.StatusServiceUnavailable)
		return metrics.AddonUnavailable
	}
	w.Header().Set("ETag", f.etag)
	w.Header().Set("Last-Modified", f.built.UTC().Format(http.TimeFormat))
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == f.etag {
		w.WriteHeader(http.StatusNotModified)
		return metrics.AddonNotModified
	}
	w.Header().Set("Content-Type", "text/x-lua; charset=utf-8")
	_, _ = w.Write(f.body)
	return metrics.AddonOK
}

// remoteAddr is who's asking: the client address Cloudflare passes on, else the first X-Forwarded-For hop, else
// the connection's. For the log only, so a forged header misleads nothing but the log line.
func remoteAddr(r *http.Request) string {
	if ip := r.Header.Get("Cf-Connecting-Ip"); ip != "" {
		return ip
	}
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		first, _, _ := strings.Cut(fwd, ",")
		return strings.TrimSpace(first)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
