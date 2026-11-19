package web

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

// EventsPath receives Discord's webhook events. The Webhooks page of the app in the Developer Portal must have
// the base URL plus this path as its endpoint, with the APPLICATION_AUTHORIZED event turned on.
const EventsPath = "/discord/events"

const (
	// maxEventBody caps a webhook event's body; real ones are well under a kilobyte.
	maxEventBody = 64 << 10
	// welcomeTimeout bounds the welcome DM, which is sent after the event is answered.
	welcomeTimeout = 30 * time.Second
)

// Webhook payload and event types, from Discord's webhook events docs.
const (
	payloadPing  = 0 // Discord checking the endpoint; the 204 is all it needs
	payloadEvent = 1

	eventAppAuthorized   = "APPLICATION_AUTHORIZED"
	eventAppDeauthorized = "APPLICATION_DEAUTHORIZED"

	integrationUserInstall = 1
)

type webhookPayload struct {
	Type  int           `json:"type"`
	Event *webhookEvent `json:"event"`
}

type webhookEvent struct {
	Type string `json:"type"`
	Data *struct {
		IntegrationType *int `json:"integration_type"`
		User            *struct {
			ID string `json:"id"`
		} `json:"user"`
	} `json:"data"`
}

// discordEvents answers Discord's webhook events. Every request must carry Discord's signature: Discord sends
// badly signed ones on purpose, and removes the endpoint if they get anything but a 401. Everything else gets
// the 204 Discord expects within 3 seconds, so the welcome DM goes out after the response.
func (s *Server) discordEvents(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEventBody))
	if err != nil {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	if !signedByDiscord(s.DiscordKey, r.Header, body) {
		http.Error(w, "invalid request signature", http.StatusUnauthorized)
		return
	}
	var payload webhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		slog.WarnContext(r.Context(), "decode discord webhook event", slog.Any("err", err))
		http.Error(w, "malformed event", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)

	if payload.Type != payloadEvent || payload.Event == nil || payload.Event.Data == nil ||
		payload.Event.Data.User == nil {
		return // a PING, or an event with nothing to act on
	}
	userID, err := strconv.ParseInt(payload.Event.Data.User.ID, 10, 64)
	if err != nil {
		slog.WarnContext(r.Context(), "discord webhook event user", slog.String("event", payload.Event.Type),
			slog.Any("err", err))
		return
	}
	switch payload.Event.Type {
	case eventAppAuthorized:
		// A server install (integration type 0) has no use here: the bot's commands are user-install only.
		if it := payload.Event.Data.IntegrationType; it == nil || *it != integrationUserInstall {
			return
		}
		slog.InfoContext(r.Context(), "discord app installed", slog.Int64("discord_user", userID))
		if s.OnInstalled != nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), welcomeTimeout)
				defer cancel()
				s.OnInstalled(ctx, userID)
			}()
		}
	case eventAppDeauthorized:
		slog.InfoContext(r.Context(), "discord app removed", slog.Int64("discord_user", userID))
	}
}

// signedByDiscord checks a webhook event's Ed25519 signature, over the timestamp header then the raw body.
func signedByDiscord(key ed25519.PublicKey, h http.Header, body []byte) bool {
	timestamp := h.Get("X-Signature-Timestamp")
	sig, err := hex.DecodeString(h.Get("X-Signature-Ed25519"))
	if err != nil || len(sig) != ed25519.SignatureSize || timestamp == "" || len(key) != ed25519.PublicKeySize {
		return false
	}
	msg := make([]byte, 0, len(timestamp)+len(body))
	msg = append(append(msg, timestamp...), body...)
	return ed25519.Verify(key, msg, sig)
}
