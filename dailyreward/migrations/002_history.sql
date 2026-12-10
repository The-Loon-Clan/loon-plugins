-- Per-day history and attendance cards (2026-12-10).
--
-- daily_claims is one row per member per day they kept: 'claim' for a day
-- they pressed Claim, 'card' for a missed day they filled with an attendance
-- card from the calendar. The streak columns on daily_rewards stay the
-- fast path the claim reads; this table is what the calendar draws, and what
-- a fill recomputes the run from.
CREATE TABLE IF NOT EXISTS daily_claims (
    user_id BIGINT NOT NULL,
    day     DATE NOT NULL,
    kind    TEXT NOT NULL DEFAULT 'claim' CHECK (kind IN ('claim', 'card')),
    at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, day)
);

-- Attendance cards a member holds, bought in the store and spent on the
-- calendar, one per missed day.
ALTER TABLE daily_rewards ADD COLUMN IF NOT EXISTS cards INT NOT NULL DEFAULT 0;

-- The history begins now, but the current run is already a list of days: a
-- streak of N ending on last_claim means each of those N days was claimed.
-- Earlier runs are not recoverable and are not invented.
INSERT INTO daily_claims (user_id, day, kind)
SELECT r.user_id, (r.last_claim - g.n)::date, 'claim'
  FROM daily_rewards r
 CROSS JOIN LATERAL generate_series(0, r.streak - 1) AS g(n)
 WHERE r.last_claim IS NOT NULL AND r.streak > 0
ON CONFLICT DO NOTHING;

-- Operator knobs, overriding the code defaults (settings.go).
CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
