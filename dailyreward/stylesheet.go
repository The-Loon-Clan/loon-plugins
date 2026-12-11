package dailyreward

// streakCSS styles the streak calendar (streak_page.html), registered through
// the host's css.stylesheet seam. Colours come from the host tokens, with
// fallbacks for a host that has none.
const streakCSS = `
.streak { --sk-surface: var(--bg-surface, #141a23); --sk-raised: var(--bg-elevated, #1b2230);
          --sk-line: var(--border, #2a3342); --sk-muted: var(--text-muted, #8b96a8);
          --sk-claim: var(--accent, #4da3ff); --sk-card: var(--warning, #eaa640); }
.streak-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 1rem; margin-bottom: 1.25rem; }
.streak-stat { display: grid; gap: .2rem; padding: 1rem 1.15rem; border: 1px solid var(--sk-line); border-radius: 12px; background: var(--sk-surface); }
.streak-stat__label { font-size: var(--fs-2xs, .75rem); font-weight: 700; letter-spacing: .1em; text-transform: uppercase; color: var(--sk-muted); }
.streak-stat__value { font-size: 2rem; line-height: 1.1; }
.streak-stat__note { font-size: var(--fs-xs, .85rem); color: var(--sk-muted); }
.streak-stat--cards .streak-stat__value { color: var(--sk-card); }
a.streak-stat__note { color: var(--sk-claim); }

.streak-cal__head { display: flex; align-items: center; gap: .75rem; }
.streak-cal__head .panel__heading { margin: 0; min-width: 9.5rem; text-align: center; }
.streak-cal__nav { display: inline-grid; place-items: center; width: 2rem; height: 2rem; border-radius: 8px;
                   font-size: 1.4rem; line-height: 1; text-decoration: none; color: inherit; background: var(--sk-raised); }
.streak-cal__nav.is-off { opacity: .3; }
.streak-cal__kept { margin-left: auto; color: var(--sk-muted); font-size: var(--fs-sm, .9rem); }

.streak-grid { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: .45rem; }
.streak-grid__wd { padding-bottom: .2rem; text-align: center; font-size: var(--fs-2xs, .75rem); font-weight: 700;
                   letter-spacing: .08em; text-transform: uppercase; color: var(--sk-muted); }
.streak-day__form { display: contents; }
.streak-day { position: relative; display: flex; flex-direction: column; justify-content: space-between; min-height: 4.2rem;
              padding: .45rem .55rem; border: 1px solid var(--sk-line); border-radius: 10px; background: var(--sk-surface);
              color: inherit; text-align: left; text-decoration: none; font: inherit; }
.streak-day__n { font-weight: 700; font-variant-numeric: tabular-nums; }
.streak-day__tag { font-size: var(--fs-3xs, .7rem); font-weight: 700; letter-spacing: .04em; text-transform: uppercase; }
.streak-day.is-pad { border: 0; background: none; }
.streak-day.is-claim { border-color: var(--sk-claim); background: color-mix(in srgb, var(--sk-claim) 22%, var(--sk-surface)); }
.streak-day.is-claim .streak-day__tag { color: var(--sk-claim); }
.streak-day.is-card { border-color: var(--sk-card); background: color-mix(in srgb, var(--sk-card) 20%, var(--sk-surface)); }
.streak-day.is-card .streak-day__tag { color: var(--sk-card); }
.streak-day.is-fill { border-style: dashed; border-color: var(--sk-card); cursor: pointer; }
.streak-day.is-fill .streak-day__tag { color: var(--sk-card); }
.streak-day.is-fill:hover, .streak-day.is-fill:focus-visible { background: color-mix(in srgb, var(--sk-card) 12%, var(--sk-surface)); }
.streak-day.is-missed { opacity: .55; }
.streak-day.is-open { border-color: var(--sk-claim); border-style: dashed; }
.streak-day.is-open .streak-day__tag { color: var(--sk-claim); }
.streak-day.is-today { box-shadow: 0 0 0 2px color-mix(in srgb, var(--sk-claim) 45%, transparent); }
.streak-day.is-future, .streak-day.is-before { opacity: .35; }

.streak-legend { display: flex; flex-wrap: wrap; gap: .4rem 1.25rem; margin: 1rem 0 0; padding: 0; list-style: none;
                 font-size: var(--fs-xs, .85rem); color: var(--sk-muted); }
.streak-legend li { display: flex; align-items: center; gap: .45rem; }
.streak-swatch { display: inline-block; width: .9rem; height: .9rem; border-radius: 3px; border: 1px solid var(--sk-line); }
.streak-swatch.is-claim { border-color: var(--sk-claim); background: color-mix(in srgb, var(--sk-claim) 45%, transparent); }
.streak-swatch.is-card { border-color: var(--sk-card); background: color-mix(in srgb, var(--sk-card) 45%, transparent); }
.streak-swatch.is-fill { border: 1px dashed var(--sk-card); }
.streak-swatch.is-missed { opacity: .55; }
.streak-help { margin-top: 1rem; color: var(--sk-muted); font-size: var(--fs-sm, .9rem); }

/* The home card (widget.html): claim, streak and the milestone track. */
.dr-card { display: flex; flex-direction: column; }
/* Spread over whatever height the host gives the card (the home page
   matches it to the Discord card beside it). */
.dr-card__body { flex: 1; display: grid; gap: 1rem; align-content: space-between; padding: 1.25rem 1.5rem; }
.dr-card__head { display: flex; justify-content: space-between; align-items: baseline; gap: 1rem; }
.dr-card__title { margin: 0; font-size: var(--fs-lg, 1.1rem); font-weight: 700; }
.dr-card__title a { color: inherit; text-decoration: none; }
.dr-card__link { font-size: var(--fs-sm, .9rem); }
.dr-card__main { display: flex; flex-wrap: wrap; align-items: center; gap: .75rem 2rem; }
.dr-card__streak { display: flex; align-items: baseline; gap: .45rem; }
.dr-card__streak strong { font-size: 2rem; line-height: 1; font-variant-numeric: tabular-nums; }
.dr-card__streak span { color: var(--text-muted, #8b96a8); }
.dr-card__stats { display: flex; gap: 1.25rem; color: var(--text-muted, #8b96a8); font-size: var(--fs-sm, .9rem); }
.dr-card__stats strong { color: var(--text-primary, #e6ebf2); }
.dr-card__claim { display: grid; gap: .35rem; justify-items: start; margin-left: auto; }
.dr-card__claim form { margin: 0; }
.dr-card__msg { margin: 0; font-size: var(--fs-xs, .85rem); color: var(--text-muted, #8b96a8); }
.dr-card__track { padding-top: 1rem; border-top: 1px solid var(--border, #2a3342); }
.dr-card__track .ach-track { margin: .25rem 0 1.6rem; }

@media (max-width: 560px) {
    .dr-card__claim { margin-left: 0; }
    .streak-grid { gap: .25rem; }
    .streak-day { min-height: 3rem; padding: .3rem; }
    .streak-day__tag { display: none; }
}
`
