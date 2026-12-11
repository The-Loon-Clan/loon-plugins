package cosmetics

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// Titles sold in the store. The item's reward_ref is a catalogue title's
// slug; buying it adds that title to the member's collection, for good.
//
// Grant-only, like every store type: the store has already taken the points.
type titleItemType struct{ p *Plugin }

var _ pluginapi.StoreItemType = titleItemType{}
var _ pluginapi.StoreItemOwnership = titleItemType{}

// titleShelf is the store section titles are listed under.
const titleShelf = "Titles"

func (t titleItemType) title(ctx context.Context, slug string) (TitleDef, bool) {
	if t.p == nil || t.p.st == nil || slug == "" {
		return TitleDef{}, false
	}
	all, err := t.p.st.ListTitles(ctx, true)
	if err != nil {
		return TitleDef{}, false
	}
	for _, d := range all {
		if d.Slug == slug {
			return d, true
		}
	}
	return TitleDef{}, false
}

func (t titleItemType) Describe(ctx context.Context, ref string) pluginapi.StoreItemTypeInfo {
	info := pluginapi.StoreItemTypeInfo{
		Kind:       titleKind,
		Label:      "Title",
		RefLabel:   "title slug",
		RefHelp:    "A title from the catalogue at /admin/p/titles.",
		Icon:       "tag",
		Note:       "A title to wear under your name. Yours to keep.",
		Reason:     "spend_cosmetic",
		LedgerNote: "Bought a title",
		Category:   titleShelf,
	}
	if d, ok := t.title(ctx, ref); ok {
		info.Note = fmt.Sprintf("Wear “%s” under your name. A %s title, yours to keep.",
			d.Text, d.Rarity)
	}
	return info
}

func (t titleItemType) Validate(ctx context.Context, ref string, days int) error {
	if _, ok := t.title(ctx, strings.TrimSpace(ref)); !ok {
		return errors.New("a title item needs the slug of a catalogue title in reward ref (see /admin/p/titles)")
	}
	if days != 0 {
		return errors.New("titles are kept for good; leave the duration at 0")
	}
	return nil
}

// OwnedRefs is the member's collection, so the store marks a held title
// Owned and will not sell it twice.
func (t titleItemType) OwnedRefs(ctx context.Context, userID int64) (map[string]bool, error) {
	held, err := t.p.st.HeldTitles(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(held))
	for slug := range held {
		out[slug] = true
	}
	return out, nil
}

func (t titleItemType) Grant(ctx context.Context, pur pluginapi.StorePurchase) (string, error) {
	d, ok := t.title(ctx, pur.Ref)
	if !ok {
		return "", fmt.Errorf("title item %d: no catalogue title %q", pur.ItemID, pur.Ref)
	}
	granted, err := t.p.st.GrantTitle(ctx, pur.UserID, d.Slug, SourceStore)
	if errors.Is(err, errUnknownTitle) {
		return "", pluginapi.StoreRefusal("That title is not available any more.")
	}
	if err != nil {
		return "", err
	}
	if !granted {
		return "", pluginapi.StoreRefusal("You already have that title.")
	}
	return fmt.Sprintf("the title “%s” — wear it on your Appearance tab", d.Text), nil
}

// titleGranter is pluginapi.TitleGranter: how a reward (an achievement's,
// usually) hands a member a title.
type titleGranter struct{ p *Plugin }

var _ pluginapi.TitleGranter = titleGranter{}

func (g titleGranter) GrantTitle(ctx context.Context, userID int64, slug, source string) (bool, error) {
	if source == "" {
		source = SourceGrant
	}
	return g.p.st.GrantTitle(ctx, userID, slug, source)
}

func (g titleGranter) Titles(ctx context.Context) ([]pluginapi.TitleInfo, error) {
	all, err := g.p.st.ListTitles(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]pluginapi.TitleInfo, 0, len(all))
	for _, d := range all {
		out = append(out, pluginapi.TitleInfo{Slug: d.Slug, Text: d.Text, Rarity: d.Rarity})
	}
	return out, nil
}
