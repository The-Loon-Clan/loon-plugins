package cosmetics

import (
	"context"
	"testing"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// A pinned effect is shelved, and drawn, by the slot it is worn in. Every
// entry in the catalogue is checked rather than one per slot, so an effect
// added later lands on the right shelf or fails here.
func TestPinnedEffectsAreShelvedBySlot(t *testing.T) {
	want := map[string]struct{ cat, shape string }{
		pluginapi.SlotName:    {pluginapi.StoreCategoryNameStyles, pluginapi.StorePreviewName},
		pluginapi.SlotAvatar:  {pluginapi.StoreCategoryAvatarFrames, pluginapi.StorePreviewAvatar},
		pluginapi.SlotProfile: {pluginapi.StoreCategoryBackgrounds, pluginapi.StorePreviewGround},
	}
	for _, e := range pluginapi.Effects {
		info := itemType{}.Describe(context.Background(), e.Slug)
		w := want[e.Slots[0]]
		if info.Category != w.cat || info.Preview == nil || info.Preview.Shape != w.shape {
			t.Errorf("%s: shelved %q drawn %+v, want %q drawn as %q", e.Slug, info.Category, info.Preview, w.cat, w.shape)
			continue
		}
		if info.Preview.Class != pluginapi.EffectClass(e.Slug) {
			t.Errorf("%s: preview class %q is not the class the host draws", e.Slug, info.Preview.Class)
		}
		if len(info.Fields) != 0 {
			t.Errorf("%s: a pinned item offered a chooser", e.Slug)
		}
	}
}

// The chooser is headed "Name effect", so it offers name effects — it used to
// list frames and backgrounds too.
func TestTheChooserOffersOnlyNameEffects(t *testing.T) {
	info := itemType{}.Describe(context.Background(), "")
	if len(info.Fields) != 1 {
		t.Fatalf("fields = %+v", info.Fields)
	}
	opts := info.Fields[0].Options
	if len(opts) != len(pluginapi.EffectsFor(pluginapi.SlotName)) {
		t.Errorf("chooser offers %d effects, want the %d name effects", len(opts), len(pluginapi.EffectsFor(pluginapi.SlotName)))
	}
	for _, o := range opts {
		e, _ := pluginapi.EffectBySlug(o.Value)
		if !e.FitsSlot(pluginapi.SlotName) {
			t.Errorf("chooser offers %q, which cannot be worn on a name", o.Value)
		}
	}
}
