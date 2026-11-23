package discord

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"

	"azeroth-digest/internal/addon"
)

// Every command must be installable to a user account and usable only in the bot's DM, except /link, which
// runs anywhere so people can start before they have a DM with the bot. A command without these fields would
// default to server install and every context.
func TestCommandsAreDMOnly(t *testing.T) {
	for _, cmd := range commandList(nil) {
		slash, ok := cmd.Metadata.(discord.SlashCommandCreate)
		if !ok {
			t.Errorf("%s: unexpected command type %T; extend this test for it", cmd.Path, cmd.Metadata)
			continue
		}
		if !slices.Equal(slash.IntegrationTypes, userInstall) {
			t.Errorf("%s: integration types %v, want user install only", cmd.Path, slash.IntegrationTypes)
		}
		want := botDMOnly
		if cmd.Path == "/link" {
			want = linkContexts
		}
		if !slices.Equal(slash.Contexts, want) {
			t.Errorf("%s: contexts %v, want %v", cmd.Path, slash.Contexts, want)
		}
	}
}

func TestAddonReplies(t *testing.T) {
	text := addonTokenText("https://azdg.example.com", "azdg_secret")
	for _, want := range []string{"only time it's shown", "AZDG_ADDON_URL=https://azdg.example.com",
		"AZDG_ADDON_TOKEN=azdg_secret", "/addon do:New token"} {
		if !strings.Contains(text, want) {
			t.Errorf("token reply lacks %q:\n%s", want, text)
		}
	}
	status := addonStatus(addon.TokenInfo{Created: time.Unix(1763820000, 0)})
	if !strings.Contains(status, "<t:1763820000:D>") || !strings.Contains(status, "Not used yet") ||
		strings.Contains(status, "azdg_") {
		t.Errorf("status = %q", status)
	}
	used := addonStatus(addon.TokenInfo{Created: time.Unix(1763820000, 0), LastUsed: time.Unix(1763830000, 0)})
	if !strings.Contains(used, "Last used <t:1763830000:R>") {
		t.Errorf("status after a download = %q", used)
	}
}
