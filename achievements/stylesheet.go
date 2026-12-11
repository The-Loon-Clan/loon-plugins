package achievements

// achievementsCSS is the one rule this plugin's templates need beyond the
// host's shared components. Registered once at Provision; the host gives it
// a URL, a content hash and a year of caching. RegisterStylesheet no-ops on
// a host with no sink, where the create form falls back to its children's
// own margins -- tighter, not broken, which is the right failure for a
// missing seam.
//
// .stack (the create-achievement form) MIRRORS the demo host's own global
// utility (loon-demo-site web/static/css/layout.css .stack) byte for byte:
// that host already defines it, so a divergent rule here (a margin-top
// chain, a different gap) would combine with the demo's flex gap and change
// spacing there. Identical rules compute identically on both hosts.
//
// The member board (.ach-*) follows the store plugin's shop: host variables
// for surfaces and text, literal tier colours — the same four hexes as the
// store's rarity ladder, so a Mythic badge and a Mythic item match.
const achievementsCSS = `/* from achievements_admin.html */
        .stack { display: flex; flex-direction: column; gap: 1rem; }

.ach-board, .ach-track-card, .ach-sum { --ach-surface: var(--bg-surface, #141a23); --ach-raised: var(--bg-elevated, #1b2230);
             --ach-line: var(--border, #2a3342); --ach-muted: var(--text-muted, #8b96a8);
             --ach-text: var(--text-primary, #e6ebf2); --ach-accent: var(--primary, #4da3ff); --ach-tone: #a3acb9; }
.ach-card--common    { --ach-tone: #a3acb9; }
.ach-card--rare      { --ach-tone: #5aa9ff; }
.ach-card--legendary { --ach-tone: #f5b942; }
.ach-card--mythic    { --ach-tone: #d68cff; }
.ach-eyebrow { font-size: var(--fs-2xs, .75rem); font-weight: 700; letter-spacing: .12em; text-transform: uppercase; color: var(--ach-muted); }
.ach-tier { font-size: var(--fs-3xs, .7rem); font-weight: 800; letter-spacing: .08em; text-transform: uppercase; color: var(--ach-tone); }
.ach-bar { display: block; height: 6px; border-radius: 999px; background: var(--ach-raised); overflow: hidden; }
.ach-bar > span { display: block; height: 100%; border-radius: inherit; background: var(--ach-tone); }
.ach-bar--group > span { background: var(--ach-accent); }

/* ---- badges: a hexagon in the tier colour ---------------------------- */
.ach-hex { display: block; width: 100%; height: 100%; }
.ach-hex__shape { fill: color-mix(in srgb, var(--ach-tone) 30%, transparent); stroke: var(--ach-tone); stroke-width: 2.5; }
.ach-hex__mark, .ach-hex use { fill: var(--ach-tone); color: var(--ach-tone); }
.ach-hex__q { fill: var(--ach-muted); font: 700 20px/1 var(--font-sans, sans-serif); }
.is-earned .ach-hex { filter: drop-shadow(0 0 5px color-mix(in srgb, var(--ach-tone) 65%, transparent)); }
.is-locked .ach-hex__shape { fill: transparent; stroke: var(--ach-line); }
.is-locked .ach-hex__mark, .is-locked .ach-hex use { fill: var(--ach-muted); }
.is-locked .ach-hex { opacity: .45; }
/* Next up keeps its tier outline: it is the one you are working toward. */
.ach-next__medal.is-locked .ach-hex { opacity: 1; }
.ach-next__medal.is-locked .ach-hex__shape { stroke: var(--ach-tone); stroke-dasharray: 4 3; }

/* ---- the top: summary and next up ------------------------------------- */
.ach-top { display: grid; grid-template-columns: minmax(260px, 1fr) minmax(0, 2fr); margin-bottom: 1.5rem;
           border: 1px solid var(--ach-line); border-radius: 14px; background: var(--ach-surface); overflow: hidden; }
.ach-top__summary { display: flex; align-items: center; gap: 1.25rem; padding: 1.25rem 1.5rem; }
.ach-ring-wrap { position: relative; width: 104px; height: 104px; flex: none; }
.ach-ring { width: 100%; height: 100%; transform: rotate(-90deg); }
.ach-ring-wrap > span { position: absolute; inset: 0; display: grid; place-items: center; font-weight: 700; font-size: var(--fs-lg, 1.1rem); }
.ach-ring__track { fill: none; stroke: var(--ach-raised); stroke-width: 9; }
.ach-ring__fill { fill: none; stroke: var(--ach-accent); stroke-width: 9; stroke-linecap: round; }
.ach-top__count strong { font-size: 2.4rem; line-height: 1; }
.ach-top__count span { font-size: var(--fs-lg, 1.1rem); color: var(--ach-muted); }
.ach-top__meta { margin-top: .35rem; color: var(--ach-muted); font-size: var(--fs-sm, .9rem); }
.ach-top__next { display: grid; align-content: center; gap: .6rem; padding: 1.25rem 1.5rem; border-left: 1px solid var(--ach-line); }
.ach-next { display: flex; align-items: center; gap: 1rem; }
.ach-next__medal { width: 3.4rem; height: 3.4rem; flex: none; }
.ach-next__body { display: grid; gap: .45rem; flex: 1; min-width: 0; }
.ach-next__title { display: flex; flex-wrap: wrap; align-items: baseline; gap: .3rem .75rem; }
.ach-next__title strong { font-size: var(--fs-lg, 1.1rem); }
.ach-next__pays { font-size: var(--fs-xs, .85rem); color: var(--ach-muted); }
.ach-next__foot { display: flex; justify-content: space-between; gap: 1rem; color: var(--ach-muted); font-size: var(--fs-sm, .9rem); }

/* ---- tabs -------------------------------------------------------------- */
.ach-tabs { display: flex; gap: .25rem; margin-bottom: 1.25rem; padding: .35rem; overflow-x: auto;
            border: 1px solid var(--ach-line); border-radius: 999px; background: var(--ach-surface); }
.ach-tabs__tab { padding: .45rem 1rem; border-radius: 999px; color: var(--ach-text); text-decoration: none; white-space: nowrap; }
.ach-tabs__tab span { margin-left: .3rem; color: var(--ach-muted); font-variant-numeric: tabular-nums; }
.ach-tabs__tab:hover { background: var(--ach-raised); color: var(--ach-text); }
.ach-tabs__tab.is-active { background: color-mix(in srgb, var(--ach-accent) 18%, transparent); color: var(--ach-accent); font-weight: 600; }

/* ---- overview ---------------------------------------------------------- */
.ach-overview { display: grid; grid-template-columns: minmax(0, 1fr) minmax(280px, 360px); gap: 1.25rem; align-items: start; }
.ach-overview__groups { display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: 1.25rem; }
.ach-group { display: grid; gap: .8rem; align-content: start; padding: 1.1rem 1.25rem;
             border: 1px solid var(--ach-line); border-radius: 14px; background: var(--ach-surface); }
.ach-group__head { display: flex; justify-content: space-between; align-items: baseline; gap: .5rem; }
.ach-group__head h3 { margin: 0; font-size: var(--fs-lg, 1.1rem); font-weight: 700; }
.ach-group__head span { color: var(--ach-muted); font-size: var(--fs-sm, .9rem); }
.ach-group__medals { display: flex; flex-wrap: wrap; gap: .5rem; }
.ach-group__medal { width: 2.6rem; height: 2.6rem; }
.ach-group__open { font-size: var(--fs-sm, .9rem); }
.ach-latest { border: 1px solid var(--ach-line); border-radius: 14px; background: var(--ach-surface); overflow: hidden; }
.ach-latest__head { display: flex; align-items: center; gap: .6rem; padding: 1rem 1.25rem; border-bottom: 1px solid var(--ach-line); }
.ach-latest__head h3 { margin: 0; font-size: var(--fs-lg, 1.1rem); font-weight: 700; }
.ach-latest__head span { padding: 0 .55rem; border-radius: 999px; background: var(--ach-raised); color: var(--ach-muted); font-size: var(--fs-xs, .85rem); }
.ach-latest ul { list-style: none; margin: 0; padding: .4rem 0; }
.ach-latest li { display: grid; grid-template-columns: 2.4rem minmax(0, 1fr) auto; align-items: center; gap: .75rem; padding: .6rem 1.25rem; }
.ach-latest__medal { width: 2.4rem; height: 2.4rem; }
.ach-latest__what { display: grid; min-width: 0; }
.ach-latest__what strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ach-latest__what > span { font-size: var(--fs-xs, .85rem); color: var(--ach-muted); }
.ach-latest__when { display: grid; justify-items: end; font-size: var(--fs-xs, .85rem); white-space: nowrap; }
.ach-latest__when span { color: var(--ach-muted); }

/* ---- a category's full cards ----------------------------------------- */
.ach-board__grid { list-style: none; margin: 0; padding: 0; display: grid; gap: 1rem;
                   grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); }
.ach-card { position: relative; display: flex; flex-direction: column; gap: .35rem; height: 100%;
            padding: 1rem 1rem .9rem; border: 1px solid var(--ach-line); border-top: 3px solid var(--ach-tone);
            border-radius: 12px; background: var(--ach-surface); color: var(--ach-text); }
.ach-card.is-earned { background: radial-gradient(120% 70% at 50% 0%, color-mix(in srgb, var(--ach-tone) 14%, transparent), transparent 70%), var(--ach-surface); }
.ach-card.is-locked .ach-card__name { opacity: .7; }
.ach-card__medal { width: 2.8rem; height: 2.8rem; }
.ach-card__tier { position: absolute; top: .8rem; right: .9rem; }
.ach-card__name { font-size: var(--fs-md, 1rem); line-height: 1.25; }
.ach-card__how { font-size: var(--fs-xs, .85rem); color: var(--ach-muted); line-height: 1.35; }
.ach-card__status { display: grid; gap: .3rem; margin-top: auto; padding-top: .4rem; }
.ach-card__count { font-size: var(--fs-xs, .85rem); font-variant-numeric: tabular-nums; }
.ach-card__earned { font-size: var(--fs-xs, .85rem); font-weight: 700; color: var(--ach-tone); }
.ach-card__pays { font-size: var(--fs-2xs, .75rem); color: var(--ach-muted); }

.ach-board__privacy { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 1rem;
                      margin-top: 2rem; padding: 1rem 1.1rem; border: 1px solid var(--ach-line); border-radius: 12px;
                      background: var(--ach-surface); }
.ach-board__privacy-row { display: flex; gap: .7rem; align-items: flex-start; margin: 0; cursor: pointer; flex: 1 1 24rem; }
.ach-board__privacy-row .form-check-input { margin-top: .2rem; flex: none; }
.ach-board__privacy-help { display: block; margin-top: .15rem; font-size: var(--fs-xs, .85rem); color: var(--ach-muted); }

/* ---- the public profile summary (profile_achievements.html) ---------- */
.ach-sum__head .panel__heading .tab-count { margin-left: .35rem; }
.ach-sum__row { display: grid; grid-template-columns: repeat(auto-fill, minmax(120px, 1fr)); gap: 1rem .75rem;
                margin: 0; padding: .25rem 0 0; list-style: none; }
.ach-sum__badge { display: grid; justify-items: center; gap: .3rem; text-align: center; min-width: 0; }
.ach-sum__medal { width: 3.4rem; height: 3.4rem; }
.ach-sum__name { font-size: var(--fs-sm, .9rem); line-height: 1.2; overflow-wrap: anywhere; }
.ach-sum__date { font-size: var(--fs-2xs, .75rem); color: var(--ach-muted); }
.ach-sum__foot { display: flex; flex-wrap: wrap; justify-content: space-between; gap: .5rem 1rem; margin-top: 1.1rem;
                 padding-top: .75rem; border-top: 1px solid var(--ach-line); font-size: var(--fs-sm, .9rem); color: var(--ach-muted); }
.ach-sum__foot strong { color: var(--ach-text); }
.ach-sum__foot .ach-tier { margin-left: .25rem; }

/* ---- the home-page milestone track (track.go) ----------------------- */
.ach-track__head { display: flex; justify-content: space-between; align-items: baseline; gap: 1rem; }
.ach-track__now { color: var(--ach-muted); }
.ach-track__now strong { color: var(--ach-text); font-size: var(--fs-lg, 1.1rem); }
.ach-track { display: flex; align-items: center; margin: 1rem 0 1.6rem; padding: 0 .4rem 0 0; list-style: none; }
.ach-track__seg { display: flex; align-items: center; flex: 1 1 0; min-width: 3rem; }
.ach-track__bar { flex: 1 1 auto; height: 6px; margin: 0 -2px; border-radius: 999px; background: var(--ach-raised); overflow: hidden; }
.ach-track__bar > span { display: block; height: 100%; background: var(--ach-accent); }
.ach-track__stop { position: relative; flex: none; width: 2.4rem; height: 2.4rem; z-index: 1; }
.ach-track__medal { display: block; width: 100%; height: 100%; }
.ach-track__n { position: absolute; top: 100%; left: 50%; transform: translateX(-50%); margin-top: .2rem;
                font-size: var(--fs-xs, .85rem); font-weight: 700; font-variant-numeric: tabular-nums; color: var(--ach-muted); }
.ach-track__seg.is-earned .ach-track__n { color: var(--ach-tone); }
.ach-track__foot { display: flex; flex-wrap: wrap; justify-content: space-between; gap: .5rem 1rem;
                   font-size: var(--fs-sm, .9rem); color: var(--ach-muted); }

@media (max-width: 900px) {
    .ach-top { grid-template-columns: minmax(0, 1fr); }
    .ach-top__next { border-left: 0; border-top: 1px solid var(--ach-line); }
    .ach-overview { grid-template-columns: minmax(0, 1fr); }
}
`
