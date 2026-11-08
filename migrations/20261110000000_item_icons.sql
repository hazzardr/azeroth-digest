-- +goose Up
-- Each item's icon URL from the static API's item media, looked up the first
-- time the item is in a digest. url is '' for an item the API has no icon
-- for, so it isn't asked again. The icons themselves are the bot's own Discord
-- emoji (item_<id>), uploaded from these URLs.
CREATE TABLE item_icons (
    item_id    INTEGER   PRIMARY KEY,
    url        TEXT      NOT NULL,
    fetched_at TIMESTAMP NOT NULL
);

-- +goose Down
DROP TABLE item_icons;
