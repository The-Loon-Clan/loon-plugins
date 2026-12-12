package store

// storeCSS is the shop page's layout: the section sidebar, the shelf of
// cards, the rarity tiers and the buy panel. Registered at Provision; the host
// serves it with a content hash. On a host with no stylesheet sink the page
// still works — it is links, a form and a list — it just reads as a list.
//
// Every surface and text colour is the HOST's variable, with a fallback, so
// the shop sits in whatever theme it is dropped into. The rarity tones are the
// exception and are literals on purpose: a tier is identified by its colour,
// and a tier that changed colour with the theme would stop being recognisable
// as the same tier on another site.
//
// The previews draw with the host's own cosmetics classes (.fx-*, .avatar,
// .fx-ground); this sheet only sizes them for a card.
const storeCSS = `
.shop { --shop-surface: var(--bg-surface, #141a23); --shop-raised: var(--bg-elevated, #1b2230);
        --shop-line: var(--border, #2a3342); --shop-muted: var(--text-muted, #8b96a8);
        --shop-text: var(--text-primary, #e6ebf2); --shop-accent: var(--primary, #4da3ff);
        /* A card's tier colour. Defaulted HERE, on the page, and set by the
           rarity classes below — a default on .shop-card or the panel would
           sit later in the sheet at the same specificity and win. */
        --shop-tone: var(--shop-muted); }

.shop__head { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: flex-end;
              gap: 1rem; margin-bottom: 1.25rem; }
.shop__title { margin: 0; font-size: var(--fs-2xl, 1.6rem); font-weight: 700; }
.shop__lede { margin: .25rem 0 0; color: var(--shop-muted); }
.shop__balance { display: flex; align-items: center; gap: 1.5rem; padding: .75rem 1.1rem;
                 border: 1px solid var(--shop-line); border-radius: 12px; background: var(--shop-surface); }
.shop__balance-label { display: block; font-size: var(--fs-2xs, .75rem); color: var(--shop-muted); }
.shop__balance-value { font-size: var(--fs-xl, 1.3rem); font-variant-numeric: tabular-nums; }
.shop__earn { white-space: nowrap; }

.shop__layout { display: grid; grid-template-columns: 230px minmax(0, 1fr); gap: 1.5rem; align-items: start; }

.shop__nav { position: sticky; top: 1rem; padding: .5rem; border: 1px solid var(--shop-line);
             border-radius: 12px; background: var(--shop-surface); }
.shop__nav-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 2px; }
.shop__nav-list--links { margin-top: .5rem; padding-top: .5rem; border-top: 1px solid var(--shop-line); }
.shop__nav-link { display: flex; justify-content: space-between; align-items: center; gap: .5rem;
                  padding: .55rem .75rem; border-radius: 8px; color: var(--shop-text); text-decoration: none; }
.shop__nav-link:hover { background: var(--shop-raised); color: var(--shop-text); }
.shop__nav-link.is-active { background: color-mix(in srgb, var(--shop-accent) 18%, transparent); color: var(--shop-accent); font-weight: 600; }
.shop__count { min-width: 1.9rem; padding: 0 .45rem; border-radius: 999px; background: var(--shop-raised);
               color: var(--shop-muted); font-size: var(--fs-2xs, .75rem); text-align: center; font-variant-numeric: tabular-nums; }
.shop__nav-link.is-active .shop__count { background: color-mix(in srgb, var(--shop-accent) 25%, transparent); color: inherit; }

.shop__filters { display: flex; flex-wrap: wrap; align-items: center; gap: .75rem 1.25rem; margin-bottom: 1.25rem; }
/* Two classes, because the host's .form__select is width: 100%. */
.shop__filters .shop__sort { width: auto; min-width: 12rem; flex: 0 0 auto; }
.shop__hide { display: inline-flex; align-items: center; gap: .5rem; margin: 0; cursor: pointer; }

.shop__section + .shop__section { margin-top: 2rem; }
.shop__section-title { margin: 0 0 .75rem; font-size: var(--fs-lg, 1.1rem); font-weight: 700; }
.shop__section-title span { margin-left: .4rem; font-size: var(--fs-xs, .85rem); font-weight: 400; color: var(--shop-muted); }

.shop__grid { list-style: none; margin: 0; padding: 0; display: grid; gap: 1rem;
              grid-template-columns: repeat(auto-fill, minmax(185px, 1fr)); }

/* ---- a card ----------------------------------------------------------- */
.shop-card { display: flex; flex-direction: column; height: 100%;
             border: 1px solid var(--shop-line); border-radius: 12px; overflow: hidden;
             background: var(--shop-surface); color: var(--shop-text); text-decoration: none;
             transition: transform .15s ease, border-color .15s ease, box-shadow .15s ease; }
.shop-card:hover, .shop-card:focus-visible { color: var(--shop-text); transform: translateY(-2px);
             border-color: color-mix(in srgb, var(--shop-tone) 60%, var(--shop-line));
             box-shadow: 0 8px 22px -12px color-mix(in srgb, var(--shop-tone) 70%, transparent); }
.shop-card__art { position: relative; display: grid; place-items: center; height: 150px; padding: 1rem;
                  border-bottom: 3px solid var(--shop-tone);
                  background: radial-gradient(90% 80% at 50% 100%, color-mix(in srgb, var(--shop-tone) 26%, transparent), transparent 70%),
                              var(--shop-raised); }
.shop-card__badge { position: absolute; top: .6rem; left: .6rem; padding: .1rem .55rem; border-radius: 999px;
                    background: rgba(0, 0, 0, .55); border: 1px solid #e8b84a; color: #f6cf72;
                    font-size: var(--fs-2xs, .75rem); font-weight: 700; }
/* Hidden (inactive) items, which only admins are shown: top right, so it never
   collides with the stock/date badge, and grey rather than gold. */
.shop-card__badge--hidden { left: auto; right: .6rem; border-color: var(--shop-line); color: var(--shop-muted); }
.shop-card__body { display: flex; flex-direction: column; gap: .35rem; flex: 1; padding: .75rem .9rem .85rem; }
.shop-card__name { font-weight: 700; line-height: 1.25; }
.shop-card__foot { display: flex; justify-content: space-between; align-items: baseline; gap: .5rem; margin-top: auto; }
.shop-card__price { font-weight: 700; font-variant-numeric: tabular-nums; white-space: nowrap; }
.shop-card__owned { font-weight: 700; color: var(--green, #4cc38a); }
.shop-card--owned .shop-card__art { filter: saturate(.75); }

/* ---- previews: the host's cosmetics classes, sized for a card ---------- */
.shop-art { max-width: 100%; }
.shop-art--icon { width: 3rem; height: 3rem; color: var(--shop-tone); opacity: .9; }
.shop-art--avatar .avatar { width: 76px; height: 76px; font-size: var(--fs-2xl, 1.6rem); }
/* Not clipped: the weather and mote effects draw up to ~1.2em above and below
   the letters while they move, and a box that hid its overflow cut them off.
   The card itself clips at its own border, so a very long name stops there. */
.shop-art--name .fx-preview { font-size: 1.65rem; display: block; max-width: 100%; white-space: nowrap; overflow: visible; }
/* The name in a preview is the host's name widget, which owns its colour and
   effect; the card only keeps the sample's heavier weight. */
.shop-art--name .fx-preview .user-tag .user-tag__link { font-weight: 700; }
.shop-art--ground { width: 100%; }
.shop-art--ground .fx-ground { padding: 1.4rem .75rem; text-align: center; }

/* ---- rarity ------------------------------------------------------------ */
.shop-rarity { font-size: var(--fs-2xs, .75rem); font-weight: 800; letter-spacing: .08em; text-transform: uppercase;
               color: var(--shop-tone); }
.shop-card--common,    .shop-rarity--common    { --shop-tone: #a3acb9; }
.shop-card--rare,      .shop-rarity--rare      { --shop-tone: #5aa9ff; }
.shop-card--legendary, .shop-rarity--legendary { --shop-tone: #f5b942; }
.shop-card--mythic,    .shop-rarity--mythic    { --shop-tone: #d68cff; }
/* Mythic is painted rather than coloured: a gradient word is what makes the
   top tier read as above the ladder rather than as one more hue on it. */
.shop-rarity--mythic { background: linear-gradient(90deg, #ff7eb6, #d68cff, #7fd8ff); -webkit-background-clip: text;
                       background-clip: text; color: transparent; }
.shop-card--legendary .shop-card__art, .shop-card--mythic .shop-card__art { border-bottom-width: 4px; }
.shop-card--mythic { border-color: color-mix(in srgb, #d68cff 35%, var(--shop-line)); }

/* ---- perks on the card, while it is hovered or focused ----------------- */
.shop-card__perks { position: absolute; inset: 0; z-index: 2; display: flex; flex-direction: column; justify-content: center;
                    gap: .3rem; padding: .75rem .9rem; background: rgba(10, 14, 20, .92); text-align: left;
                    opacity: 0; transition: opacity .15s ease; pointer-events: none; }
.shop-card:hover .shop-card__perks, .shop-card:focus-visible .shop-card__perks { opacity: 1; }
.shop-card__perk { position: relative; padding-left: 1rem; font-size: var(--fs-2xs, .75rem); line-height: 1.3; color: var(--shop-text); }
.shop-card__perk::before { content: ""; position: absolute; left: 0; top: .35em; width: .5rem; height: .28rem;
                           border-left: 2px solid var(--shop-tone); border-bottom: 2px solid var(--shop-tone); transform: rotate(-45deg); }
.shop-card__perk-more { font-size: var(--fs-3xs, .7rem); color: var(--shop-muted); padding-left: 1rem; }

/* ---- compare all -------------------------------------------------------- */
.shop__section-head { display: flex; align-items: baseline; justify-content: space-between; gap: 1rem; }
.shop__compare { font-size: var(--fs-xs, .85rem); white-space: nowrap; }
.shop-compare { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(210px, 1fr); gap: 1rem;
                overflow-x: auto; padding-bottom: .5rem; }
.shop-compare__col { display: flex; flex-direction: column; gap: .75rem; padding: 0 0 .9rem;
                     border: 1px solid var(--shop-line); border-top: 3px solid var(--shop-tone); border-radius: 12px;
                     background: var(--shop-surface); overflow: hidden; }
.shop-compare__head { display: grid; justify-items: center; gap: .3rem; padding-bottom: .25rem; color: var(--shop-text);
                      text-decoration: none; text-align: center; }
.shop-compare__head:hover { color: var(--shop-text); }
.shop-compare__art { width: 100%; height: 110px; border-bottom: 0; }
.shop-compare__name { font-weight: 700; font-size: var(--fs-lg, 1.1rem); }
.shop-compare__prices { display: grid; gap: .25rem; padding: 0 .9rem; font-size: var(--fs-xs, .85rem); }
.shop-compare__prices > span { display: flex; justify-content: space-between; gap: .5rem; }
.shop-compare__prices strong { font-variant-numeric: tabular-nums; }
.shop-compare__col .shop-perks { padding: 0 .9rem; margin: 0; flex: 1; align-content: start; }
.shop-compare__go { margin: 0 .9rem; width: auto; }

@media (prefers-reduced-motion: reduce) {
    .shop-card__perks { transition: none; }
}

/* ---- the buy panel ----------------------------------------------------- */
.shop-panel { position: fixed; inset: 0; z-index: 1050; display: grid; place-items: center; padding: 1rem; }
.shop-panel__scrim { position: absolute; inset: 0; background: rgba(4, 8, 14, .72); }
.shop-panel__box { position: relative; width: min(440px, 100%); max-height: calc(100vh - 2rem);
                   overflow: auto; border: 1px solid var(--shop-line); border-radius: 14px; background: var(--shop-surface);
                   box-shadow: 0 24px 60px -20px rgba(0, 0, 0, .8); }
.shop-panel__art { height: 190px; }
.shop-panel__close { position: absolute; top: .5rem; right: .6rem; z-index: 1; width: 2rem; height: 2rem;
                     display: grid; place-items: center; border-radius: 50%; background: rgba(0, 0, 0, .5);
                     color: #fff; font-size: 1.3rem; line-height: 1; text-decoration: none; }
.shop-panel__close:hover { color: #fff; background: rgba(0, 0, 0, .75); }
.shop-panel__body { padding: 1rem 1.2rem 1.2rem; }
.shop-panel__title { margin: 0 0 .35rem; font-size: var(--fs-xl, 1.3rem); font-weight: 700; }
.shop-panel__meta { display: flex; flex-wrap: wrap; gap: .35rem .9rem; margin-bottom: .75rem;
                    color: var(--shop-muted); font-size: var(--fs-xs, .85rem); }
.shop-panel__desc { margin: 0 0 .5rem; }
/* The perk list: a tick per live perk, and "soon" ones set apart, muted and
   labelled — listed so members see where a rank is going, never drawn as
   something they get today. */
.shop-perks { list-style: none; margin: 0 0 .75rem; padding: 0; display: grid; gap: .35rem; }
.shop-perk { position: relative; padding-left: 1.4rem; line-height: 1.35; }
.shop-perk::before { content: ""; position: absolute; left: .1rem; top: .3em; width: .8rem; height: .45rem;
                     border-left: 2px solid var(--shop-tone); border-bottom: 2px solid var(--shop-tone); transform: rotate(-45deg); }
.shop-perk--soon { color: var(--shop-muted); }
.shop-perk--soon::before { width: .45rem; height: .45rem; top: .45em; left: .25rem; border: 1px solid var(--shop-muted);
                           border-radius: 50%; transform: none; }
.shop-perk__soon { margin-left: .35rem; padding: 0 .4rem; border: 1px solid var(--shop-line); border-radius: 999px;
                   font-size: var(--fs-3xs, .7rem); white-space: nowrap; }
.shop-panel__note { margin: 0 0 .5rem; color: var(--shop-muted); font-size: var(--fs-xs, .85rem); }
.shop-panel__form { margin-top: 1rem; }
.shop-panel__options { display: grid; gap: .5rem; margin-top: 1rem; }
.shop-option { display: flex; justify-content: space-between; align-items: center; gap: .75rem; margin: 0;
               padding: .6rem .75rem; border: 1px solid var(--shop-line); border-radius: 10px; background: var(--shop-raised); }
.shop-option__what { display: flex; flex-wrap: wrap; align-items: baseline; gap: .25rem .6rem; }
.shop-option__save { color: var(--green, #4cc38a); font-size: var(--fs-xs, .85rem); font-weight: 700; }
.shop-option__hidden { color: var(--shop-muted); font-size: var(--fs-2xs, .75rem); }
.shop-option .button { white-space: nowrap; font-variant-numeric: tabular-nums; }
.shop-panel__short { margin: 0 0 .5rem; color: var(--warn, #f0b44c); font-size: var(--fs-xs, .85rem); }

/* ---- narrow screens: the sidebar becomes a row of chips ---------------- */
@media (max-width: 760px) {
    .shop__layout { grid-template-columns: minmax(0, 1fr); }
    .shop__nav { position: static; display: flex; padding: .35rem; overflow-x: auto; }
    .shop__nav-list { display: flex; flex: none; gap: .35rem; }
    .shop__nav-list--links { margin: 0 0 0 .35rem; padding: 0 0 0 .35rem; border-top: 0; border-left: 1px solid var(--shop-line); }
    .shop__nav-link { white-space: nowrap; padding: .45rem .7rem; }
    .shop__grid { grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: .75rem; }
    .shop-card__art { height: 120px; }
}

@media (prefers-reduced-motion: reduce) {
    .shop-card { transition: none; }
    .shop-card:hover, .shop-card:focus-visible { transform: none; }
}
`
