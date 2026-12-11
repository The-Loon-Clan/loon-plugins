-- Titles become a catalogue (operator, 2026-12-10): defined by staff, earned
-- from achievements or bought, collected by members, one worn at a time.
-- Replaces the make-your-own custom title; cosmetic_titles stays (append-only
-- migrations) and is no longer read.

CREATE TABLE IF NOT EXISTS title_catalog (
    slug        TEXT PRIMARY KEY,
    text        TEXT NOT NULL,
    -- The colour, on the store's rarity ladder.
    rarity      TEXT NOT NULL DEFAULT 'common'
                CHECK (rarity IN ('common', 'rare', 'legendary', 'mythic')),
    -- How to get it, shown to members who do not hold it yet.
    description TEXT NOT NULL DEFAULT '',
    -- A retired title stops rendering and cannot be granted, but stays in
    -- every collection that holds it, so bringing it back restores it.
    active      BOOLEAN NOT NULL DEFAULT TRUE,
    ordinal     INTEGER NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- A member's collection. Permanent: a title, once earned or bought, is kept.
CREATE TABLE IF NOT EXISTS member_titles (
    user_id    BIGINT NOT NULL,
    slug       TEXT NOT NULL REFERENCES title_catalog (slug) ON UPDATE CASCADE ON DELETE CASCADE,
    -- store | grant | reward
    source     TEXT NOT NULL DEFAULT '',
    granted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, slug)
);

-- The one a member wears. The foreign key into the collection is the rule
-- that you can only wear what you hold, kept by the database.
CREATE TABLE IF NOT EXISTS worn_titles (
    user_id    BIGINT PRIMARY KEY,
    slug       TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (user_id, slug) REFERENCES member_titles (user_id, slug)
        ON UPDATE CASCADE ON DELETE CASCADE
);
