-- A reward can pay a RANK (2026-12-10): kind 'rank', target the rank's slug,
-- amount the days (0 = for life). How a donation achievement hands over a
-- lifetime rank. Handled by the host, through the ranks plugin's
-- pluginapi.RankLifetime.
ALTER TABLE reward_payouts DROP CONSTRAINT IF EXISTS reward_payouts_kind_check;
ALTER TABLE reward_payouts ADD CONSTRAINT reward_payouts_kind_check
    CHECK (kind IN ('points','role','medal','achievement','username_fx','lootbox','title','rank'));

ALTER TABLE reward_grant_payouts DROP CONSTRAINT IF EXISTS reward_grant_payouts_kind_check;
ALTER TABLE reward_grant_payouts ADD CONSTRAINT reward_grant_payouts_kind_check
    CHECK (kind IN ('points','role','medal','achievement','username_fx','lootbox','title','rank'));
