package blizzard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"time"

	"golang.org/x/oauth2"
)

const authorizeURL = "https://oauth.battle.net/authorize"

// ScopeProfile lets a user token read the account's WoW characters (/profile/user/wow).
const ScopeProfile = "wow.profile"

// OAuthConfig is the authorization code flow a player logs in through. The token it yields reads that player's
// account profile; see NewUserClient.
func OAuthConfig(clientID, clientSecret, redirectURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint: oauth2.Endpoint{
			AuthURL:   authorizeURL,
			TokenURL:  tokenURL,
			AuthStyle: oauth2.AuthStyleInHeader,
		},
		RedirectURL: redirectURL,
		Scopes:      []string{ScopeProfile},
	}
}

// HTTPClient is the plain client for Battle.net requests outside the app-token client: the OAuth code exchange
// and user-token requests.
func HTTPClient() *http.Client { return &http.Client{Timeout: 30 * time.Second} }

// NewUserClient builds a client that authenticates as one player with their user token, against baseURL
// (normally region.BaseURL()). base carries timeouts; nil uses HTTPClient.
func NewUserClient(ctx context.Context, region Region, baseURL string, base *http.Client, tok *oauth2.Token) *Client {
	if base == nil {
		base = HTTPClient()
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, base)
	return NewClientWithHTTP(region, baseURL, oauth2.NewClient(ctx, oauth2.StaticTokenSource(tok)))
}

// NamedRef is the {"id": …, "name": …} pair the API uses for classes, races, professions and recipes.
type NamedRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// AccountProfile is a Battle.net account's WoW: Forever characters (/profile/user/wow, user token only).
type AccountProfile struct {
	ID          int64        `json:"id"` // the Battle.net account
	WoWAccounts []WoWAccount `json:"wow_accounts"`
}

// WoWAccount is one game license on the Battle.net account.
type WoWAccount struct {
	ID         int64              `json:"id"`
	Characters []AccountCharacter `json:"characters"`
}

// AccountCharacter is a character as the account profile lists it. Forever characters have a surname and no
// realm.
type AccountCharacter struct {
	Character struct {
		Href string `json:"href"`
	} `json:"character"`
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Surname       string   `json:"surname"`
	Level         int      `json:"level"`
	PlayableClass NamedRef `json:"playable_class"`
	PlayableRace  NamedRef `json:"playable_race"`
	Faction       struct {
		Type string `json:"type"` // "HORDE" or "ALLIANCE"
		Name string `json:"name"`
	} `json:"faction"`
}

// Slug is the character's profile path segment ("davina-asaria"), taken from the API's own link so names with
// non-ASCII letters come out exactly as Blizzard expects them.
func (c AccountCharacter) Slug() (string, error) {
	u, err := url.Parse(c.Character.Href)
	if err != nil || u.Path == "" {
		return "", fmt.Errorf("character %d: bad profile link %q", c.ID, c.Character.Href)
	}
	return path.Base(u.Path), nil
}

// ErrNoCharacters is returned by AccountProfile for an account with no WoW: Forever characters: the API answers
// 404 rather than an empty list. Characters also only appear after the player has logged in to the game once.
var ErrNoCharacters = errors.New("blizzard api: no WoW: Forever characters on this account")

// AccountProfile reads the account's characters. It needs a user token (NewUserClient); the app token gets 403.
func (c *Client) AccountProfile(ctx context.Context) (AccountProfile, error) {
	var p AccountProfile
	_, err := c.get(ctx, "/profile/user/wow", c.region.ProfileNamespace(), time.Time{}, &p)
	if se := (*StatusError)(nil); errors.As(err, &se) && se.StatusCode == http.StatusNotFound {
		return AccountProfile{}, ErrNoCharacters
	}
	return p, err
}

// CharacterProfessions is a character's professions and known recipes, from the public profile.
type CharacterProfessions struct {
	Primaries   []ProfessionProgress `json:"primaries"`
	Secondaries []ProfessionProgress `json:"secondaries"`
}

// ProfessionProgress is one profession a character has learned.
type ProfessionProgress struct {
	Profession NamedRef `json:"profession"`
	Tiers      []struct {
		Tier           NamedRef   `json:"tier"`
		SkillPoints    int        `json:"skill_points"`
		MaxSkillPoints int        `json:"max_skill_points"`
		KnownRecipes   []NamedRef `json:"known_recipes"`
	} `json:"tiers"`
}

// CharacterProfessions reads a character's professions with the app token. A character the API hasn't
// published (404, e.g. one that hasn't logged in since creation) has none.
func (c *Client) CharacterProfessions(ctx context.Context, slug string) (CharacterProfessions, error) {
	var p CharacterProfessions
	_, err := c.get(ctx, "/profile/wow/character/"+url.PathEscape(slug)+"/professions",
		c.region.ProfileNamespace(), time.Time{}, &p)
	if se := (*StatusError)(nil); errors.As(err, &se) && se.StatusCode == http.StatusNotFound {
		return CharacterProfessions{}, nil
	}
	return p, err
}

// media is the API's list of rendered images for a character or game object.
type media struct {
	Assets []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"assets"`
}

func (m media) asset(key string) string {
	for _, a := range m.Assets {
		if a.Key == key {
			return a.Value
		}
	}
	return ""
}

// CharacterAvatar is the URL of the character's small portrait render, or "" if Blizzard hasn't rendered one
// (404).
func (c *Client) CharacterAvatar(ctx context.Context, slug string) (string, error) {
	var m media
	_, err := c.get(ctx, "/profile/wow/character/"+url.PathEscape(slug)+"/character-media",
		c.region.ProfileNamespace(), time.Time{}, &m)
	if se := (*StatusError)(nil); errors.As(err, &se) && se.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return m.asset("avatar"), nil
}

// ClassIcon is the URL of a playable class's icon.
func (c *Client) ClassIcon(ctx context.Context, classID int) (string, error) {
	var m media
	if _, err := c.get(ctx, fmt.Sprintf("/data/wow/media/playable-class/%d", classID),
		c.region.StaticNamespace(), time.Time{}, &m); err != nil {
		return "", err
	}
	return m.asset("icon"), nil
}
