# cosmetics plugin

Sells what a member **looks like**: name effects, avatar frames, profile
backgrounds, and the titles members collect and wear.

Every other reward on a loon site pays in NUMBERS — points, ratio, a rank you
climb — and a number is invisible to everybody except its owner. A cosmetic is
the other kind: it costs the site nothing, grants no advantage, and is the only
reward anybody else can see. That is the whole appeal, and why every tracker
with a shop sells one.

**Deliberately absent:** uploaded images. Nothing here lets a member supply a
file or a URL — the twenty-seven effects are a fixed list and cannot be made to say
or show anything. Titles are a catalogue too, written by staff, so nothing here
publishes words a member typed. (A make-your-own custom title with a staff
queue existed until 2026-12-10; the operator replaced it with collected titles.)

## The catalogue is a CONTRACT, not plugin-private

A cosmetic is two halves in two repositories: **this plugin sells and records
it, the HOST draws it**, and drawing it means CSS in the host's stylesheet and a
class on the host's own components. A slug they disagree about fails silently —
the sale settles, the class lands on the name, no rule matches, and the member's
name looks exactly as it did. They paid for that.

So the slug list lives in `pluginapi/cosmetics.go` where both sides import it,
and the reference host carries two tests that hold the seam:
`TestEveryEffectHasCSS` walks the catalogue against `components.css`, and
`TestAnimatedEffectsRespectReducedMotion` checks every moving effect is named
under `prefers-reduced-motion`.

## Four slots, and a slot is a PLACE

| Slot | What carries the class | Catalogue |
|---|---|---|
| `name` | the username, wherever it is drawn | 8 text effects |
| `title` | the catalogue title they wear | the same 8 |
| `avatar` | a ring around the picture | 4 frames |
| `profile` | the ground behind the profile card | 4 washes |

Name and title share a catalogue on purpose: an aura is an aura whether it sits
on a username or the line under it, and somebody who owns one should be able to
put it on either without buying it twice. You can wear a gold aura on your name
and a rainbow on your title.

Two flags travel with every entry, and both exist because of a way this could
have gone wrong quietly:

- **`Tinted`** — the effect brings its own colour and REPLACES whatever was
  there. The untinted ones work in `currentColor` and compose. On a username
  "whatever was there" is the name widget's call (`pluginapi/usertag.go`):
  wearing any effect switches the name from its role colour to the member
  colour, so an untinted effect draws in that. On a title it is the title's
  own colour, which an untinted effect keeps. Every name preview on this
  plugin's page is that widget, with the member's role, so it shows exactly
  this.
- **`Animated`** — it moves, and therefore does nothing under
  `prefers-reduced-motion`. Unsaid, a still preview on such a machine reads as a
  broken purchase.

## Surface

| Route / view | Access | Notes |
|---|---|---|
| `GET /p/cosmetics` | member | Every slot, its whole catalogue, each entry drawn as it will look with YOUR name in it. |
| `POST /p/cosmetics/equip` | member | Empty slug takes it off. Slot and slug are both checked against the contract here, and OWNERSHIP inside the statement. |
| `POST /p/cosmetics/wear-title` | member | Wear a held title, or none (empty slug). The database refuses a title the member does not hold. |
| `GET /admin/p/titles` | admin | The title catalogue: text, rarity (its colour), how to get it, active. |
| `POST /admin/p/titles/save` | admin | Create, or edit by slug. Retiring hides a title without taking it from anybody. |
| `POST /admin/p/titles/grant` | admin | Grant a title to a member by username. |

Store item types: `cosmetic` (an effect — pinned by `reward_ref`, or a chooser
of the **name** effects when blank) and `title` (a catalogue title; `reward_ref`
is its slug; kept for good).

In the shop, a pinned effect is **shelved and previewed by the slot it is worn
in** — frames under Avatar frames drawn round an avatar, grounds under Profile
backgrounds drawn behind a card, text effects under Name styles drawn on the
viewer's own name — and titles on a Titles shelf. Both types answer
`StoreItemOwnership`, so the shop marks what a member owns and will not sell a
permanent one twice.

**The animated frames need a wrapper.** Orbit, Sakura, Frost, Leaf, Rainbow
and Celestial draw their rings, petals, flakes and motes on pseudo-elements,
which an `<img>` cannot generate and a clipping `.avatar` hides. A host should
put the avatar-slot class on a wrapper round the picture (the reference host's
`.fx-frame-host`); every frame's ring is still a box-shadow on the class
itself, so a host that puts it on the bare picture keeps the ring and loses
only the motion. Both templates here (the shop card, the appearance page)
render the wrapper.

A first purchase is put on **in the effect's own slot**. It used to try the
name slot for everything, so a bought frame was refused there as not fitting
and sat unworn until the member found this page. The chooser used to offer the
whole catalogue under the heading "Name effect" for the same reason it now
offers only name effects.

No background jobs. A dated unlock lapses by being asked, which is why the
renderer's query joins back to `cosmetic_owned` rather than sweeping a table.

## Data

Owns `cosmetics.cosmetic_owned`, `cosmetics.cosmetic_equipped`,
`cosmetics.title_catalog`, `cosmetics.member_titles` and `cosmetics.worn_titles`
(and the retired `cosmetics.cosmetic_titles`, no longer read).

**Owning and wearing are separate tables**, because they are separate facts and
a site that conflates them has no answer to "I bought three, let me switch".
`cosmetic_equipped` is keyed on `(user_id, slot)`, so equipping is an upsert and
there is no way to end up wearing two.

**Titles are held, then worn.** `member_titles` is the collection (permanent;
source `reward`, `store` or `grant`), and `worn_titles` has a foreign key into
it, so the database itself refuses wearing a title you do not hold. A retired
title stops rendering and cannot be granted, but stays in every collection.

`slug` is not a foreign key to anything. The catalogue is code in both
repositories, because half of an effect is CSS, and a copy in the database would
be a third place to disagree.

**Not here:** points. The ledger is `core.Points` and the store debits before
`Grant` is called; this plugin never charges.

## Dependencies

| Needs | Why |
|---|---|
| `core.Storage.SchemaDB` | Its own schema. |
| `core.Auth` | A cosmetic belongs to an account. |
| `core.Users` (Start) | The renderer keys on USERNAME — the templates that draw a member have a name and nothing else — so ids have to become names. Absent: effects are recorded and nothing renders, logged at boot. |
| `pluginapi.CSRFTokenFunc` | Every form. |
| A host that draws the classes | See the contract section. Absent: every purchase succeeds and nothing changes. |

## Events

**Declares** `cosmetics.unlocked` and `cosmetics.equipped`, and the pair is the
clearest example in this repo of what the `Countable` flag is for.

**Unlocked is countable.** It costs points or an admin's decision, so the count
measures something that was spent and a member cannot manufacture more.

**Equipped is not.** Putting an effect on is free and unlimited — a member can
toggle it all afternoon, so a total measures fiddling with a dropdown. It is
still worth *announcing*, because a subscriber may want to react to what
somebody is wearing. That gap between "worth hearing" and "worth totalling" is
the whole distinction.

Both are the ON leg only; taking an effect off announces nothing, and what
somebody is wearing now is a question the store answers directly rather than
something to reconstruct from a stream.

## Hooks & callbacks

- **Publishes:** `cosmetics.effects` (`pluginapi.CosmeticResolver`) —
  username → what they wear, and username → the title they wear (text and rarity).
- **Publishes:** `cosmetics.titles.granter` (`pluginapi.TitleGranter`), on web
  and worker: how a reward hands over a title. The host delivers the rewards
  `title` payout through it.
- **Publishes:** `store.itemtype.cosmetic`, `store.itemtype.title`.
- **Consumes:** `csrf.token`.
- **Views:** `SlotSitePage` (`cosmetics`), `SlotAdminPage` (`titles`).

The cache in front of the resolver lives in `pluginapi`, not in the host, because
the host is not the only place a member is drawn — the comments plugin renders
its own authors. One staleness window and one query load rather than one per
caller. Five seconds; a member sees their own page immediately because it renders
from the database.

## Lifecycle

`Provision` registers the title granter first; on the worker that is all it
does, because achievement rewards are paid by the scoring job there. On web it
also registers the resolver and both store types, and mounts the member page and
the title catalogue. `Start` resolves `core.Users` — in Start rather than Provision
because every Provision runs before any Start, and asking earlier is how a
lookup comes back absent for a service that is perfectly present.

## Titles

A member has a username, a role, a rank, a community and a title. The title is
one line under the name, picked from the titles they hold, in its rarity colour
(`title-rarity-*`, host CSS). Most are earned: an achievement's reward carries a
`title` payout line. Some are sold. An admin can grant one.

`cleanTitle` still guards the text, though staff write it now: control
characters, bidirectional overrides that would reorder the username drawn beside
it, combining marks stacked deep enough to paint over the row above, and
whitespace runs.

## Files

```
plugin.go     metadata, registration, the resolver
store.go      owned/equipped, the extend-never-truncate unlock
titles.go       the title catalogue, collections, wearing, and cleanTitle
titles_admin.go the catalogue's admin page and hand grants
itemtype.go     the effect store type
titleitem.go    the title store type and the TitleGranter
views.go        the member page, equip, wear a title
stylesheet.go   the title picker's CSS
templates/      cosmetics_page.html, cosmetics_titles_admin.html
```

## Testing

**Verified by hand against a running site, and by screenshot** — which for this
plugin is not a shortcut but the only method that works: three separate CSS
faults shipped with every class applied, every rule matching, and the
catalogue-vs-stylesheet test passing.

Covered: an effect bought and worn in each of the four slots; a frame refused on
a username and an aura on an avatar; buying the same 30-day item twice giving 60
days rather than 30; auto-equip on the first purchase only; a title pending and
(the custom-title queue, before 2026-12-10). Titles now have Go tests:
`cleanTitle`/`cleanTitleDef` table tests, the page's title picker, and
integration tests (`titles_integration_test.go`) for granting, wearing only what
you hold, retiring, the store item and the granter.

**Known gaps.** The CSS half of every effect is the host's, so the tests that
check an effect actually draws live in the reference host; Go tests here cover
the store (owning, equipping, extend-never-truncate) and titles.