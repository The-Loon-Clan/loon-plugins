package cosmetics

import (
	"context"
	"fmt"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// itemType makes cosmetics purchasable.
//
// ONE kind rather than one per effect, and the def's reward_ref decides the
// shape of the buy control:
//
//	ref = ""            the item sells the CATALOGUE — the member picks
//	ref = "glow-gold"   the item sells that one effect, no chooser
//
// Both are real editorial choices an operator makes, which is why this follows
// the pattern the charity type already set (a pinned ratio band offers no band
// chooser). One shop row reading "Name effect — pick one" is the sane default;
// a pinned row is how you sell a single effect at a different price, or put a
// gold aura behind a donation tier without it appearing in the general list.
type itemType struct{ p *Plugin }

var _ pluginapi.StoreItemType = itemType{}

func (t itemType) Describe(ctx context.Context, ref string) pluginapi.StoreItemTypeInfo {
	info := pluginapi.StoreItemTypeInfo{
		Kind:     itemKind,
		Label:    "Name effect",
		RefLabel: "Effect",
		RefHelp: "The effect this item grants — any slug in the cosmetics catalogue " +
			"(aura, glow-gold, frame-ice, bg-aurora, ...). Leave blank to sell a " +
			"chooser of the name effects.",
		Icon:   "star",
		Reason: "spend_cosmetic",
	}
	if e, ok := pluginapi.EffectBySlug(ref); ok {
		// Pinned. The card says which one, because "Name effect" on a row that
		// only ever grants a gold aura is a card that mis-sells itself — and it
		// is shelved and drawn by the slot the effect is actually worn in.
		info.Note = e.Label + " — " + e.Description
		info.Category, info.Preview = shelf(e)
		return info
	}
	// The chooser sells NAME effects only. It used to offer the whole
	// catalogue under the heading "Name effect", so a member could pick a frame
	// from a dropdown that said it was for their username.
	info.Note = "Pick an effect for your username. You can own several and switch between them."
	info.Category = pluginapi.StoreCategoryNameStyles
	text := pluginapi.EffectsFor(pluginapi.SlotName)
	opts := make([]pluginapi.StoreOption, 0, len(text))
	for _, e := range text {
		opts = append(opts, pluginapi.StoreOption{Value: e.Slug, Label: e.Label})
	}
	info.Fields = []pluginapi.StoreField{{
		Name:    "effect",
		Label:   "Effect",
		Kind:    pluginapi.StoreFieldSelect,
		Help:    "Wearable straight away, and you can switch whenever you like.",
		Default: text[0].Slug,
		Options: opts,
	}}
	return info
}

// shelf is where an effect sits in the shop and how its card draws it — both
// read off the slot the effect is WORN in, so a frame is shelved with frames
// and drawn round an avatar rather than on a word.
func shelf(e pluginapi.Effect) (string, *pluginapi.StorePreview) {
	cls := pluginapi.EffectClass(e.Slug)
	switch {
	case e.FitsSlot(pluginapi.SlotAvatar):
		return pluginapi.StoreCategoryAvatarFrames,
			&pluginapi.StorePreview{Shape: pluginapi.StorePreviewAvatar, Class: cls}
	case e.FitsSlot(pluginapi.SlotProfile):
		return pluginapi.StoreCategoryBackgrounds,
			&pluginapi.StorePreview{Shape: pluginapi.StorePreviewGround, Class: cls}
	}
	return pluginapi.StoreCategoryNameStyles,
		&pluginapi.StorePreview{Shape: pluginapi.StorePreviewName, Class: cls}
}

// OwnedRefs is the member's live unlocks, keyed by slug — which is exactly a
// pinned item's reward_ref. A chooser item (ref "") is never owned: it sells
// any of several, and owning one of them is not owning the choice.
func (t itemType) OwnedRefs(ctx context.Context, userID int64) (map[string]bool, error) {
	owned, err := t.p.st.OwnedBy(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(owned))
	for _, o := range owned {
		out[o.Slug] = true
	}
	return out, nil
}

var _ pluginapi.StoreItemOwnership = itemType{}

// Validate refuses a mis-configured def at the admin form.
//
// The check that matters is a ref naming an effect the catalogue does not have:
// a typo there sells something that can never render, and the buyer finds out
// by their name looking exactly the same as before.
func (t itemType) Validate(ctx context.Context, ref string, days int) error {
	if ref == "" {
		return nil // the chooser; every option comes from the catalogue
	}
	if _, ok := pluginapi.EffectBySlug(ref); !ok {
		return fmt.Errorf("no effect called %q — see the help under this field for the list", ref)
	}
	return nil
}

// Grant unlocks the effect and, if the member is wearing nothing in that
// effect's slot, puts it on.
//
// AUTO-EQUIP on the first one only. Somebody who buys their first effect wants
// to see it, and making them visit a second page to turn on the thing they just
// paid for is the kind of step that gets read as "it didn't work". Somebody who
// already wears one has made a choice, and a purchase must not overwrite it —
// buying a second effect to look at is not the same as switching to it.
//
// The slot is the EFFECT's, not always the name. This used to check and equip
// the name slot for everything, so a bought frame was offered to the username,
// refused as not fitting, and left in the drawer — the one purchase whose
// whole point is being seen, unseen until the member went looking.
func (t itemType) Grant(ctx context.Context, pur pluginapi.StorePurchase) (string, error) {
	slug := pur.Ref
	if slug == "" {
		slug = pur.Field("effect")
	}
	e, ok := pluginapi.EffectBySlug(slug)
	if !ok {
		// Returning an error unwinds the sale — the store refunds the points
		// and restores the stock — which is the right outcome for a def
		// pointing at an effect that does not exist.
		return "", fmt.Errorf("cosmetics: no effect called %q", slug)
	}
	if err := t.p.st.Unlock(ctx, pur.UserID, e.Slug, SourceStore, pur.Days); err != nil {
		return "", err
	}
	t.p.emit(ctx, EventUnlocked, pur.UserID, Unlocked{
		Slug: e.Slug, Source: SourceStore, Days: pur.Days,
	})
	slot := e.Slots[0]
	worn, err := t.p.st.EquippedBy(ctx, pur.UserID, slot)
	if err == nil && worn == "" {
		if _, err := t.p.st.Equip(ctx, pur.UserID, slot, e.Slug); err != nil {
			// Not fatal: they own it, and the page they are about to be sent
			// to is exactly where you put one on. Unwinding a completed sale
			// over a failed convenience would be worse.
			return e.Label, nil
		}
		t.p.emit(ctx, EventEquipped, pur.UserID, Equipped{Slot: slot, Slug: e.Slug})
		return e.Label + ", now on " + wornOn(slot), nil
	}
	return e.Label, nil
}

// wornOn finishes "Gold frame, now on ..." for each slot.
func wornOn(slot string) string {
	switch slot {
	case pluginapi.SlotAvatar:
		return "your picture"
	case pluginapi.SlotProfile:
		return "your profile"
	case pluginapi.SlotTitle:
		return "your title"
	}
	return "your name"
}
