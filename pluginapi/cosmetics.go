// cosmetics.go declares the cosmetic capability: the CATALOGUE of effects a
// site can sell, and the resolver a host asks "who is wearing what".
//
// WHY THE CATALOGUE IS A CONTRACT AND NOT PLUGIN-PRIVATE. A cosmetic is two
// halves that live in different repositories: the plugin sells and records it,
// the HOST draws it, because drawing it means CSS in the host's stylesheet and
// a class on the host's own components. Neither half is any use alone, and a
// slug they disagree about fails silently — the plugin happily sells
// "glow-gold" and the name renders plain. So the list of slugs is the seam, and
// it lives here where both sides import it and a host test can assert its
// stylesheet covers every one.
//
// See anidb.go for the package-level contract discipline this follows.
package pluginapi

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/the-loon-clan/loon/core"
)

// CosmeticsName is the Core extension-registry key under which the cosmetics
// plugin publishes its CosmeticResolver.
const CosmeticsName = "cosmetics.effects"

// The slots a cosmetic can occupy — the four places a member is drawn.
//
// A SLOT IS A PLACE, NOT A KIND OF EFFECT, which is why the text effects fit
// two of them: an aura is an aura whether it is on a username or on the title
// under it, and a member who owns one should be able to put it on either
// without buying it twice. What a slot really decides is what the class is
// attached to.
const (
	SlotName    = "name"    // the username, wherever it is drawn
	SlotTitle   = "title"   // the effect on the title the member wears, under the name
	SlotAvatar  = "avatar"  // a frame around the picture
	SlotProfile = "profile" // the ground behind their profile card
)

// Slots in the order a chooser lists them: the two text slots first, because
// they share a catalogue and reading them together is how somebody notices they
// can differ.
var Slots = []string{SlotName, SlotTitle, SlotAvatar, SlotProfile}

// SlotLabel names a slot for a page. Unknown slots come back as themselves
// rather than blank, so a stored value nobody recognises is still legible.
func SlotLabel(slot string) string {
	switch slot {
	case SlotName:
		return "Username"
	case SlotTitle:
		return "Title"
	case SlotAvatar:
		return "Avatar frame"
	case SlotProfile:
		return "Profile background"
	}
	return slot
}

// Effect is one thing a member can wear.
type Effect struct {
	// Slug is the stable key, stored in a purchase and written into the
	// rendered class as fx-<slug>. Never reuse one for a different look.
	Slug string
	// Label is what the shop and the member's own page call it.
	Label string
	// Description is one line saying what it looks like, for somebody choosing
	// between a dozen of them in a list.
	Description string

	// Slots are where this effect may be worn. More than one for the text
	// effects, which work identically on a username and on a title.
	Slots []string

	// Tinted says the effect carries its OWN colour and therefore overrides
	// whatever colour the thing already had.
	//
	// This distinction is the whole reason the catalogue has a field for it.
	// The untinted effects work in whatever colour is already there and
	// compose; the tinted ones are the deliberate exception, and the member
	// choosing one can see in the preview what it does.
	//
	// On a USERNAME, what is "already there" is the name widget's decision
	// (usertag.go): wearing any effect switches the name from its role colour
	// to the member colour, so an untinted effect draws in that and a tinted
	// one in its own. On a title the colour already there is the title's, and
	// an untinted effect keeps it.
	Tinted bool

	// Animated marks an effect that moves. The host must not run it under
	// prefers-reduced-motion — see the stylesheet — and a member's own page
	// says which ones move, because "it does nothing on my machine" otherwise
	// looks like a broken purchase.
	Animated bool
}

// FitsSlot reports whether this effect may be worn in a slot.
func (e Effect) FitsSlot(slot string) bool {
	for _, s := range e.Slots {
		if s == slot {
			return true
		}
	}
	return false
}

// textSlots is the pair every text effect fits.
var textSlots = []string{SlotName, SlotTitle}

// Effects is the whole catalogue, grouped by slot and within a slot listed
// still-before-moving, because somebody scanning it is deciding how loud they
// want to be.
//
// Twenty-seven: thirteen text effects, ten frames, four grounds. A cosmetic system's
// failure mode is a hundred near-identical glows nobody can tell apart in a
// list, and every one of these is distinguishable at a glance at the size it is
// actually seen — a table row, a 30px avatar — which is the only test that
// matters.
var Effects = []Effect{
	// ---- text: a username, or the title under it -------------------------
	{
		Slug:        "aura",
		Label:       "Aura",
		Description: "A soft halo around the letters. On a name it shows in the member colour, in place of a role colour.",
		Slots:       textSlots,
	},
	{
		Slug:        "glow-gold",
		Label:       "Gold aura",
		Description: "A warm gold halo. Replaces the colour.",
		Slots:       textSlots,
		Tinted:      true,
	},
	{
		Slug:        "glow-ice",
		Label:       "Ice aura",
		Description: "A cold blue halo. Replaces the colour.",
		Slots:       textSlots,
		Tinted:      true,
	},
	{
		Slug:        "glow-ember",
		Label:       "Ember aura",
		Description: "A red halo with heat in it. Replaces the colour.",
		Slots:       textSlots,
		Tinted:      true,
	},
	{
		Slug:        "pulse",
		Label:       "Pulse",
		Description: "The halo breathes, slowly.",
		Slots:       textSlots,
		Animated:    true,
	},
	{
		Slug:        "shimmer",
		Label:       "Shimmer",
		Description: "A band of light sweeps across the letters.",
		Slots:       textSlots,
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "rainbow",
		Label:       "Rainbow",
		Description: "Cycles through the spectrum, trailing rainbow motes. As subtle as it sounds.",
		Slots:       textSlots,
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "sparkle",
		Label:       "Sparkle",
		Description: "Motes drift up off the letters.",
		Slots:       textSlots,
		Animated:    true,
	},
	{
		Slug:        "embers",
		Label:       "Embers",
		Description: "Glowing orange letters shedding sparks that rise and sway.",
		Slots:       textSlots,
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "frost",
		Label:       "Frost",
		Description: "Ice-pale letters with snowflakes drifting down past them.",
		Slots:       textSlots,
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "sakura",
		Label:       "Sakura",
		Description: "Blossom-pink letters with petals falling across them.",
		Slots:       textSlots,
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "leaves",
		Label:       "Leaves",
		Description: "Leaf-green letters with leaves drifting down past them.",
		Slots:       textSlots,
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "celestial",
		Label:       "Celestial",
		Description: "Starlight gold sweeping through the letters, with stars twinkling around them.",
		Slots:       textSlots,
		Tinted:      true,
		Animated:    true,
	},

	// ---- avatar frames ---------------------------------------------------
	{
		Slug:        "frame-gold",
		Label:       "Gold frame",
		Description: "A gold ring around your picture.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
	},
	{
		Slug:        "frame-ice",
		Label:       "Ice frame",
		Description: "A pale blue ring around your picture.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
	},
	{
		Slug:        "frame-ember",
		Label:       "Ember frame",
		Description: "A hot ring, brighter at the bottom.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
	},
	{
		Slug:        "frame-prism",
		Label:       "Prism frame",
		Description: "The ring turns through gold, ice and violet.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
		Animated:    true,
	},
	// The frames below draw their motion on pseudo-elements, which an <img> and
	// a clipping .avatar cannot carry, so the class belongs on a WRAPPER round
	// the picture (the reference host's .fx-frame-host). On the bare picture
	// they still draw their ring, without the motion around it.
	{
		Slug:        "frame-orbit",
		Label:       "Orbit frame",
		Description: "A pale ring with a bright spark circling it.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "frame-sakura",
		Label:       "Sakura frame",
		Description: "A blossom-pink ring with petals drifting past.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "frame-frost",
		Label:       "Frost frame",
		Description: "An icy ring with snowflakes drifting past.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "frame-leaves",
		Label:       "Leaf frame",
		Description: "A green ring with leaves drifting past.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "frame-rainbow",
		Label:       "Rainbow frame",
		Description: "A spinning spectrum ring throwing off rainbow motes.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
		Animated:    true,
	},
	{
		Slug:        "frame-celestial",
		Label:       "Celestial frame",
		Description: "A gold ring inside a turning constellation, with stars twinkling around it.",
		Slots:       []string{SlotAvatar},
		Tinted:      true,
		Animated:    true,
	},

	// ---- profile grounds -------------------------------------------------
	{
		Slug:        "bg-aurora",
		Label:       "Aurora",
		Description: "Green and violet light behind your profile card.",
		Slots:       []string{SlotProfile},
		Tinted:      true,
	},
	{
		Slug:        "bg-ember",
		Label:       "Embers",
		Description: "A warm glow rising from the bottom of the card.",
		Slots:       []string{SlotProfile},
		Tinted:      true,
	},
	{
		Slug:        "bg-deep",
		Label:       "Deep",
		Description: "A cold gradient, darkest at the top.",
		Slots:       []string{SlotProfile},
		Tinted:      true,
	},
	{
		Slug:        "bg-drift",
		Label:       "Drift",
		Description: "Soft colour moving slowly behind the card.",
		Slots:       []string{SlotProfile},
		Tinted:      true,
		Animated:    true,
	},
}

// EffectsFor returns the catalogue entries a slot can wear, in catalogue order.
func EffectsFor(slot string) []Effect {
	out := make([]Effect, 0, len(Effects))
	for _, e := range Effects {
		if e.FitsSlot(slot) {
			out = append(out, e)
		}
	}
	return out
}

// EffectBySlug resolves one entry. The second return is what a caller checks
// before rendering a class: a slug that is not in the catalogue must draw
// NOTHING, because the alternative is a stored typo becoming a class name on
// every page the member appears on.
func EffectBySlug(slug string) (Effect, bool) {
	for _, e := range Effects {
		if e.Slug == slug {
			return e, true
		}
	}
	return Effect{}, false
}

// EffectClass is the class the host puts on a rendered element.
//
// Built HERE rather than in a host template so the plugin selling an effect and
// the stylesheet drawing it cannot disagree about the spelling. Returns empty
// for anything not in the catalogue.
func EffectClass(slug string) string {
	if _, ok := EffectBySlug(slug); !ok {
		return ""
	}
	return "fx-" + slug
}

// Worn is what one member has on: slot -> effect slug.
type Worn map[string]string

// Title is the title a member chose to wear: one of the site's catalogue
// titles, earned from an achievement, bought, or granted (operator,
// 2026-12-10: no more make-your-own; titles are collected and picked).
//
// Its own type rather than a string on Worn because it carries its words and
// its colour, not just an effect slug.
type Title struct {
	Text string
	// Rarity is the title's colour, on the store's ladder: common, rare,
	// legendary or mythic. A renderer draws it as the class
	// "title-rarity-<rarity>".
	Rarity string
	// FX is the effect worn in the title slot, resolved alongside so a caller
	// rendering the title has everything in one place.
	FX string
}

// CosmeticResolver answers who is wearing what.
type CosmeticResolver interface {
	// Equipped returns username -> Worn for every member wearing anything.
	//
	// THE WHOLE MAP, not a per-name lookup, and that is the design rather than
	// laziness. A listing page renders forty names and a forum page a hundred;
	// a lookup per name would be a hundred round trips for a feature that is
	// decoration. The map is also naturally tiny — it holds only members who
	// have EQUIPPED something, which on any real site is a fraction of a
	// percent — so the common case is a handful of rows and a miss is free.
	//
	// Keyed by USERNAME because the rendering site has a name and nothing else:
	// the user-tag and avatar templates are called with a display name from
	// forty different view models, most of which never carried an id.
	Equipped(ctx context.Context) (map[string]Worn, error)

	// WornTitles returns username -> the catalogue title they wear (Text and
	// Rarity; FX is filled by MemberTitle). Only members wearing one.
	WornTitles(ctx context.Context) (map[string]Title, error)
}

// Cosmetics resolves the registered implementation. Absent is normal — a site
// without the plugin draws everything plain, which is exactly right.
func Cosmetics(c *core.Core) (CosmeticResolver, bool) {
	if c == nil {
		return nil, false
	}
	v, ok := c.Lookup(CosmeticsName)
	if !ok {
		return nil, false
	}
	r, ok := v.(CosmeticResolver)
	return r, ok
}

// ---------------------------------------------------------------------------
// Drawing a member
//
// The cache lives HERE, beside the contract, rather than in the host that first
// needed it — because the host is not the only place a member is drawn. The
// host's user-tag and avatar cover listings, profiles and the forum's activity
// panels; the comments plugin draws its own authors; the next plugin with a
// member list will draw its own too. Every one of them wants the same answer to
// the same question, and a second copy of this cache is a second staleness
// window and a second query load.
//
// WHY A CACHE AT ALL, which is not this codebase's usual instinct. The lookup
// happens once per SLOT per member per page — forty names on a listing, plus
// their avatars — and the call sites are templates and template helpers, which
// get no request context to memoise against. So: one small map on a short
// timer.
//
// The map is naturally tiny. It holds only members currently wearing something,
// which on any real site is a fraction of a percent of the user table, and a
// site without the plugin caches an empty map where every lookup is a miss
// against nothing.

// fxTTL is how stale a rendered member may be.
//
// Five seconds, which is the honest trade rather than a tuned number: a member
// who has just equipped something sees their own page immediately (it renders
// from the database, not from here), and everybody else seeing it within five
// seconds is indistinguishable from instant. Longer starts to read as "it did
// not work" to the person watching their own name in the header.
const fxTTL = 5 * time.Second

// Both maps are keyed on the lowercased name, and lookups lowercase too.
// Member names are unique ignoring case, but rows keep the name they were
// written under, and an admin may rename "alice" to "Alice". Those rows keep
// the old spelling. The role lookup behind the name widget already ignores
// case, so an exact-spelling effect lookup would draw the same member with
// their effect on one page and without it, in the role colour, on the next.
var fxCache struct {
	mu       sync.RWMutex
	worn     map[string]Worn
	titles   map[string]Title
	loadedAt time.Time
}

// foldNames re-keys a by-member map on the lowercased name.
func foldNames[V any](m map[string]V) map[string]V {
	if m == nil {
		return nil
	}
	out := make(map[string]V, len(m))
	for name, v := range m {
		out[strings.ToLower(name)] = v
	}
	return out
}

// SlotClass returns the effect class for one member's one slot, or "".
//
// The hot path is a read lock, a time comparison and a map miss.
func SlotClass(c *core.Core, slot, name string) string {
	if name == "" || slot == "" {
		return ""
	}
	key := strings.ToLower(name)
	fxCache.mu.RLock()
	fresh := time.Since(fxCache.loadedAt) < fxTTL
	slug := fxCache.worn[key][slot]
	fxCache.mu.RUnlock()
	if !fresh {
		refreshCosmeticCache(c)
		fxCache.mu.RLock()
		slug = fxCache.worn[key][slot]
		fxCache.mu.RUnlock()
	}
	e, ok := EffectBySlug(slug)
	// The slot is checked at render as well as at equip. A row written when an
	// effect fitted a slot it no longer fits would otherwise keep drawing in
	// the wrong place forever, and the catalogue is the thing that moved.
	if !ok || !e.FitsSlot(slot) {
		return ""
	}
	return EffectClass(slug)
}

// NameClass is the common case: the effect on a username.
func NameClass(c *core.Core, name string) string { return SlotClass(c, SlotName, name) }

// MemberTitle returns the title a member wears and the effect worn on it.
// Empty text means they wear none, which is almost everybody.
func MemberTitle(c *core.Core, name string) Title {
	if name == "" {
		return Title{}
	}
	key := strings.ToLower(name)
	fxCache.mu.RLock()
	fresh := time.Since(fxCache.loadedAt) < fxTTL
	t := fxCache.titles[key]
	fxCache.mu.RUnlock()
	if !fresh {
		refreshCosmeticCache(c)
		fxCache.mu.RLock()
		t = fxCache.titles[key]
		fxCache.mu.RUnlock()
	}
	if t.Text == "" {
		return Title{}
	}
	t.FX = SlotClass(c, SlotTitle, name)
	return t
}

// refreshCosmeticCache reloads both maps.
//
// The double-check under the write lock is what stops a burst of names on one
// page each triggering a reload: the first through does the work, the rest find
// it already fresh and read the maps they were going to read anyway.
func refreshCosmeticCache(c *core.Core) {
	fxCache.mu.Lock()
	defer fxCache.mu.Unlock()
	if time.Since(fxCache.loadedAt) < fxTTL {
		return
	}
	res, ok := Cosmetics(c)
	if !ok {
		// No plugin. Stamp the clock anyway so a site without cosmetics does a
		// registry lookup every five seconds rather than once per name on
		// every page.
		fxCache.loadedAt = time.Now()
		fxCache.worn, fxCache.titles = nil, nil
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	worn, wErr := res.Equipped(ctx)
	titles, tErr := res.WornTitles(ctx)
	// The clock moves either way. A failed read must not make every subsequent
	// render retry the same failing query for every name on the page — being
	// wrong here costs decoration, and hammering a struggling database costs
	// the site. Each half is kept independently, so one failing does not
	// discard the other's good copy.
	fxCache.loadedAt = time.Now()
	if wErr == nil {
		fxCache.worn = foldNames(worn)
	}
	if tErr == nil {
		fxCache.titles = foldNames(titles)
	}
}
