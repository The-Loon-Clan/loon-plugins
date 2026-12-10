-- The shop page: a tier on the card, a Featured shelf, and limited-time items.
-- All presentation: none of the three changes a price or a grant. See
-- Item.Rarity / Item.Featured / Item.AvailableUntil.
ALTER TABLE items ADD COLUMN IF NOT EXISTS rarity TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN IF NOT EXISTS featured BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE items ADD COLUMN IF NOT EXISTS available_until TIMESTAMPTZ NULL;

-- Unlimited stock is -1, and ClaimStock used to decrement it anyway: every
-- purchase of an unlimited item walked it further negative (-37 on a live
-- site), while RestoreStock — guarded on stock >= 0 — never walked it back.
-- Harmless to the shop, which treats any negative as unlimited, but the
-- admin's edit form showed the number and saved it back. ClaimStock no
-- longer touches unlimited rows; this puts the drifted ones back.
UPDATE items SET stock = -1 WHERE stock < -1;
