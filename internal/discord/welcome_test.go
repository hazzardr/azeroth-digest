package discord

import (
	"fmt"
	"strings"
	"testing"
)

func TestWelcomeMessage(t *testing.T) {
	fresh := fmt.Sprint(welcomeMessage(false))
	// The button opens the ephemeral login, like Relink, so no login link stays in the DM.
	if !strings.Contains(fresh, relinkID) || !strings.Contains(fresh, "Link Battle.net") {
		t.Errorf("new install's welcome has no Link Battle.net button: %s", fresh)
	}
	if strings.Contains(fresh, "https://") {
		t.Errorf("welcome holds a link, want the login only behind the button: %s", fresh)
	}

	back := fmt.Sprint(welcomeMessage(true))
	if !strings.Contains(back, "still linked") || strings.Contains(back, relinkID) {
		t.Errorf("linked user's welcome should say they're linked, with no login button: %s", back)
	}
}
