-- The role a user is aiming for: drives learning priorities (and later
-- matching). Values are the trend API's family / level names.
CREATE TABLE user_preferences (
    user_id    BIGINT      PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    family     TEXT        NOT NULL DEFAULT 'tech',
    level      TEXT        NOT NULL DEFAULT 'all',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
