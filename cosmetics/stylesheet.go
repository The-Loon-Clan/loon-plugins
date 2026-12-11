package cosmetics

// titleCSS styles the title picker on the Appearance page. The rarity colours
// themselves (.title-rarity-*) are the HOST's, because the host draws worn
// titles on profiles and forum posts too.
const titleCSS = `
.title-pick { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem .6rem; }
.title-pick__opt { display: inline-flex; align-items: center; gap: .45rem; margin: 0; padding: .4rem .75rem;
                   border: 1px solid var(--border, #2a3342); border-radius: 999px; cursor: pointer; }
.title-pick__opt:has(input:checked) { border-color: var(--primary, #4da3ff); background: color-mix(in srgb, var(--primary, #4da3ff) 12%, transparent); }
.title-pick__opt input { margin: 0; }
.title-pick__text { font-weight: 700; }
.title-pick__rarity { font-size: .7rem; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; color: var(--text-muted, #8b96a8); }
.title-pick .form__button { margin-left: auto; }
.title-pick__sub { margin: 1.25rem 0 .5rem; font-size: var(--fs-sm, .9rem); font-weight: 700; color: var(--text-muted, #8b96a8); }
.title-locked { margin: 0; padding-left: 1.1rem; }
.title-locked li { margin: .2rem 0; }
.title-locked li > span:first-child { font-weight: 700; opacity: .75; }
`
