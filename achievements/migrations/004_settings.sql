-- Operator knobs for the achievements surfaces (2026-12-10). First one: which
-- badge series the home-page milestone track follows (track.go).
CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
