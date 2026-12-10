-- The rarity ladder is four words now: common, rare, legendary, mythic
-- (operator, 2026-12-10). 004 shipped a seven-step gacha ladder (N..EX); its
-- keys map onto the new tiers here. Idempotent: the new keys are not in the
-- IN list, so a second run touches nothing.
UPDATE items SET rarity = CASE rarity
        WHEN 'N'   THEN 'common'
        WHEN 'R'   THEN 'common'
        WHEN 'SR'  THEN 'rare'
        WHEN 'SSR' THEN 'legendary'
        ELSE 'mythic'            -- UR, LR, EX
    END
 WHERE rarity IN ('N', 'R', 'SR', 'SSR', 'UR', 'LR', 'EX');
