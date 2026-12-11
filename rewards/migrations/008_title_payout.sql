-- A reward can pay a TITLE (2026-12-10): kind 'title', target the cosmetics
-- plugin's title slug. That is how an achievement hands a member a title,
-- through the reward it already pays (handled by the host, which calls
-- pluginapi.TitleGranter).
ALTER TABLE reward_payouts DROP CONSTRAINT IF EXISTS reward_payouts_kind_check;
ALTER TABLE reward_payouts ADD CONSTRAINT reward_payouts_kind_check
    CHECK (kind IN ('points','role','medal','achievement','username_fx','lootbox','title'));

ALTER TABLE reward_grant_payouts DROP CONSTRAINT IF EXISTS reward_grant_payouts_kind_check;
ALTER TABLE reward_grant_payouts ADD CONSTRAINT reward_grant_payouts_kind_check
    CHECK (kind IN ('points','role','medal','achievement','username_fx','lootbox','title'));
