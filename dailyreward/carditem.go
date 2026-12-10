package dailyreward

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// Attendance cards, sold in the points store (pluginapi/storeitems.go). A card
// fills one missed day on the streak calendar, spent by clicking the day.
//
// Grant-only, like every store type: the store has already taken the points,
// so Grant only credits cards. The reward_ref is the pack size ("3" sells
// three cards); blank is one.
type cardItemType struct{ p *Plugin }

// CardItemKind is the reward_type of an attendance-card item.
const CardItemKind = "attendance_card"

// cardRefusal is a sentence the buyer reads; the store refunds either way.
type cardRefusal = pluginapi.StoreRefusal

// packSize reads the reward_ref.
func packSize(ref string) (int, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 1, true
	}
	n, err := strconv.Atoi(ref)
	if err != nil || n < 1 || n > 100 {
		return 0, false
	}
	return n, true
}

func cardsWord(n int) string {
	if n == 1 {
		return "1 attendance card"
	}
	return fmt.Sprintf("%d attendance cards", n)
}

func (t cardItemType) Describe(ctx context.Context, ref string) pluginapi.StoreItemTypeInfo {
	cfg := defaultConfig()
	if t.p != nil && t.p.cal != nil {
		if got, err := t.p.cal.Settings(ctx); err == nil {
			cfg = got
		}
	}
	n, ok := packSize(ref)
	if !ok {
		n = 1
	}
	note := fmt.Sprintf("Fills a missed day on your streak calendar, up to %d days back. Pick the day yourself.", cfg.FillWindow)
	if n > 1 {
		note = fmt.Sprintf("%d cards. Each fills a missed day on your streak calendar, up to %d days back.", n, cfg.FillWindow)
	}
	return pluginapi.StoreItemTypeInfo{
		Kind:     CardItemKind,
		Label:    "Attendance card",
		RefLabel: "cards in the pack (blank is 1)",
		RefHelp:  "How many attendance cards one purchase gives, 1 to 100.",
		Icon:     "calendar",
		Note:     note,
		Category: cardShelf,
	}
}

func (t cardItemType) Validate(_ context.Context, ref string, days int) error {
	if _, ok := packSize(ref); !ok {
		return errors.New("attendance cards need a pack size from 1 to 100 in reward ref, or blank for 1")
	}
	if days != 0 {
		return errors.New("attendance cards do not expire; leave the duration at 0")
	}
	return nil
}

func (t cardItemType) Grant(ctx context.Context, pur pluginapi.StorePurchase) (string, error) {
	n, ok := packSize(pur.Ref)
	if !ok {
		return "", fmt.Errorf("attendance card item %d: bad pack size %q", pur.ItemID, pur.Ref)
	}
	cfg, err := t.p.cal.Settings(ctx)
	if err != nil {
		return "", err
	}
	held, err := t.p.cal.AddCards(ctx, pur.UserID, n, cfg.MaxCards)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s (you hold %d)", cardsWord(n), held), nil
}
