// Package addon is the bot's side of the in-game addon: building its data file (docs/addon-data.md) after each
// scrape, serving it to `azeroth-digest addon sync` behind tokens from /addon (or AZDG_ADDON_TOKENS), with
// each /addon user's digest in theirs, and that sync itself.
package addon

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"azeroth-digest/internal/link"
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

// file is one build's data file: the one without a digest, or a user's. A user's shares the plain file's body
// and adds its digest, so each user costs their digest's bytes, not a copy of the markets.
type file struct {
	parts [][]byte // the body, in pieces
	etag  string
	built time.Time
}

func newFile(built time.Time, parts ...[]byte) *file {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
	}
	return &file{parts: parts, etag: `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`, built: built}
}

func (f *file) size() int {
	n := 0
	for _, p := range f.parts {
		n += len(p)
	}
	return n
}

// fileEnd closes AzerothDigestData: the plain file's last bytes, which a user's digest goes before.
const fileEnd = "}\n"

// withDigest is the plain file with a digest table (DigestLua) as the last field of AzerothDigestData: the
// same bytes as trends.ExportLuaWith gives.
func withDigest(plain *file, digest []byte) *file {
	body := plain.parts[0]
	return newFile(plain.built, body[:len(body)-len(fileEnd)], digest, []byte(fileEnd))
}

// build is one hourly build: the file without a digest, and each /addon user's file, worked out at their first
// download of it. A new build starts with none, so users who stopped downloading cost nothing.
type build struct {
	plain *file

	mu    sync.Mutex
	users map[int64]*userFile
}

// userFile is one user's file from a build. The first of their downloads works it out; any others wait for it.
type userFile struct {
	done chan struct{}
	f    *file // set before done closes
}

// digestTimeout bounds working out one user's digest, which carries on if the download that started it gives up:
// other downloads may be waiting for it.
const digestTimeout = 2 * time.Minute

// Server builds the data file and serves the newest build: the markets to everyone, and with them each /addon
// user's digest, worked out the first time they download a build.
type Server struct {
	Analyzer *trends.Analyzer
	// DB holds /addon's tokens; nil takes AZDG_ADDON_TOKENS' only.
	DB *sql.DB
	// Clients are AZDG_ADDON_TOKENS' names. They belong to no Discord user, so their file has no digest.
	Clients []Client
	// Characters are a user's linked characters, for their digest.
	Characters func(ctx context.Context, discordUserID int64) ([]link.Character, error)

	mu      sync.RWMutex
	current *build
}

// Build makes the data file from the database and serves it from now on. A failed build keeps the last one.
func (s *Server) Build(ctx context.Context, now time.Time) error {
	start := time.Now()
	markets, err := s.Analyzer.Export(ctx, now)
	if err != nil {
		metrics.AddonExports.WithLabelValues(metrics.ExportFailed).Inc()
		return fmt.Errorf("build addon data: %w", err)
	}
	groups, err := s.Analyzer.StarterGroups(ctx, markets)
	if err != nil {
		metrics.AddonExports.WithLabelValues(metrics.ExportFailed).Inc()
		return fmt.Errorf("build addon data: %w", err)
	}
	b := &build{plain: newFile(now, trends.ExportLuaWith(s.Analyzer.Region, now, markets, trends.GroupsLua(groups)))}
	s.mu.Lock()
	s.current = b
	s.mu.Unlock()

	items := 0
	for _, m := range markets {
		items += len(m.Items)
	}
	metrics.AddonExports.WithLabelValues(metrics.ExportOK).Inc()
	metrics.AddonExportTime.Set(float64(now.Unix()))
	metrics.AddonExportItems.Set(float64(items))
	slog.InfoContext(ctx, "addon data built", slog.Int("items", items), slog.Int("bytes", b.plain.size()),
		slog.Duration("took", time.Since(start)))
	return nil
}

// userFile is the build with the user's digest in it, worked out once a build. Users don't wait for each other,
// only for their own digest. If it can't be worked out, the file's digest says so (DigestFailed), and the
// user's next download tries again.
func (s *Server) userFile(ctx context.Context, b *build, discordUserID int64) *file {
	b.mu.Lock()
	u := b.users[discordUserID]
	first := u == nil
	if first {
		u = &userFile{done: make(chan struct{})}
		if b.users == nil {
			b.users = map[int64]*userFile{}
		}
		b.users[discordUserID] = u
	}
	b.mu.Unlock()
	if !first {
		<-u.done
		return u.f
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), digestTimeout)
	defer cancel()
	digest, err := Digest(ctx, s.Analyzer, s.Characters, discordUserID, b.plain.built)
	if err != nil {
		slog.WarnContext(ctx, "addon digest", slog.Int64("discord_user_id", discordUserID), slog.Any("err", err))
		digest = FailedDigestLua()
		b.mu.Lock()
		delete(b.users, discordUserID) // the next download tries again
		b.mu.Unlock()
	}
	u.f = withDigest(b.plain, digest)
	close(u.done)
	return u.f
}

// Digest is the user's digest table (DigestLua), as /digest would work it out at now.
func Digest(ctx context.Context, analyzer *trends.Analyzer,
	characters func(context.Context, int64) ([]link.Character, error), discordUserID int64, now time.Time,
) ([]byte, error) {
	chars, err := characters(ctx, discordUserID)
	if err != nil {
		return nil, err
	}
	var report trends.Report
	if DigestState(chars, trends.Report{Followed: true, History: true}) == DigestOK {
		if report, err = analyzer.Report(ctx, discordUserID, chars, now); err != nil {
			return nil, fmt.Errorf("work out trends: %w", err)
		}
	}
	return DigestLua(chars, report), nil
}

// Handler is the server as a route, or nil (no route) for a nil server: downloads off.
func (s *Server) Handler() http.Handler {
	if s == nil {
		return nil
	}
	return s
}

// who is whose token a request carries: an AZDG_ADDON_TOKENS name (user 0), or a /addon user.
type who struct {
	name   string // "" for none
	userID int64
}

// client is whose token the request carries.
func (s *Server) client(r *http.Request) (who, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return who{}, nil
	}
	name := ""
	for _, c := range s.Clients { // every one compared, in constant time, so timing says nothing
		if subtle.ConstantTimeCompare([]byte(token), c.token) == 1 {
			name = c.Name
		}
	}
	if name != "" || s.DB == nil {
		return who{name: name}, nil
	}
	userID, name, ok, err := issued(r.Context(), s.DB, token, time.Now())
	if err != nil || !ok {
		return who{}, err
	}
	return who{name: name, userID: userID}, nil
}

// ServeHTTP answers GET DataPath. Each request is one log line with the client, its address and the result.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, err := s.client(r)
	var result string
	if err != nil {
		slog.ErrorContext(r.Context(), "addon token", slog.Any("err", err))
		w.Header().Set("Retry-After", "300")
		http.Error(w, "try again later", http.StatusServiceUnavailable)
		result = metrics.AddonUnavailable
	} else {
		result = s.serve(w, r, c)
	}
	label := c.name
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

func (s *Server) serve(w http.ResponseWriter, r *http.Request, c who) string {
	if c.name == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="azeroth-digest addon"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return metrics.AddonUnauthorized
	}
	s.mu.RLock()
	b := s.current
	s.mu.RUnlock()
	if b == nil {
		w.Header().Set("Retry-After", "300")
		http.Error(w, "no addon data yet", http.StatusServiceUnavailable)
		return metrics.AddonUnavailable
	}
	f := b.plain
	if c.userID != 0 {
		f = s.userFile(r.Context(), b, c.userID)
	}
	w.Header().Set("ETag", f.etag)
	w.Header().Set("Last-Modified", f.built.UTC().Format(http.TimeFormat))
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == f.etag {
		w.WriteHeader(http.StatusNotModified)
		return metrics.AddonNotModified
	}
	w.Header().Set("Content-Type", "text/x-lua; charset=utf-8")
	for _, p := range f.parts {
		_, _ = w.Write(p)
	}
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
