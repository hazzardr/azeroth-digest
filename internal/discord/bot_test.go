package discord

import (
	"slices"
	"testing"

	"github.com/disgoorg/disgo/discord"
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
