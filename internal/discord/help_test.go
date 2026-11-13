package discord

import (
	"strings"
	"testing"
)

// /help lists every command exactly once, and nothing that isn't one.
func TestHelpCoversEveryCommand(t *testing.T) {
	listed := map[string]int{}
	for _, s := range helpSections {
		for _, e := range s.entries {
			listed[e.command]++
		}
	}
	for _, cmd := range commandList(nil) {
		name := cmd.Metadata.CommandName()
		switch listed[name] {
		case 0:
			t.Errorf("/%s is missing from /help", name)
		case 1:
		default:
			t.Errorf("/%s is in /help %d times", name, listed[name])
		}
		delete(listed, name)
	}
	for name := range listed {
		t.Errorf("/help lists /%s, which isn't a command", name)
	}
}

func TestHelpCard(t *testing.T) {
	text := cardText(t, helpCard())
	for _, want := range []string{
		"## ❓ What I can do",
		"### 🔗 Getting started\n**/link** · Link your Battle.net account",
		"**/remind** · A DM when it's time",
		"start with /link. Prices are from the PvP Horde auction house.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}
