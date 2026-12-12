package cosmetics

// titleCSS styles the Appearance page ("Customize profile"): the preview, the
// category tabs and the store-like cards. The rarity colours themselves
// (.title-rarity-*, .bg-rarity-*) and every effect class are the HOST's.
const titleCSS = `
.cz-head { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: flex-start; gap: 1rem; margin-bottom: 1.25rem; }
.cz-head__title { margin: 0; font-size: var(--fs-2xl, 1.6rem); font-weight: 700; }
.cz-head__lede { margin: .25rem 0 0; color: var(--text-muted, #8b96a8); }
.cz-head .button .icon { margin-right: .4rem; }
.cz-preview__body { padding: 0; }
.cz-preview__ground { display: flex; align-items: center; gap: 1.5rem; padding: 1.5rem; min-height: 9rem; border-radius: 0; }
.cz-preview__avatar { flex: none; }
.cz-preview__avatar .avatar { width: 6rem; height: 6rem; font-size: 2.2rem; }
.cz-preview__who { display: grid; gap: .3rem; min-width: 0; }
.cz-preview__name { font-size: 1.6rem; line-height: 1.2; }
/* The name previews are the host's name widget, which owns their colour and
   effect; this page only keeps their sample's heavier weight. */
.cz-preview__name .user-tag .user-tag__link,
.cz-card__preview .fx-preview .user-tag .user-tag__link { font-weight: 700; }
.cz-preview__title { font-weight: 700; min-height: 1.2em; }
.cz-preview__foot { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: .75rem;
                    padding: .9rem 1.25rem; border-top: 1px solid var(--border, #2a3342); }
.cz-preview__buttons { display: flex; gap: .6rem; }
.cz-tabs { padding: .6rem 1rem 0; margin: 0; border-bottom: 1px solid var(--border, #2a3342); }
.cz-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 1rem; }
.cz-card { position: relative; display: flex; flex-direction: column; margin: 0; overflow: hidden; cursor: pointer;
           border: 1px solid var(--border, #2a3342); border-radius: 12px; background: var(--bg-surface, #141a23);
           color: inherit; text-decoration: none; }
.cz-card:hover { border-color: color-mix(in srgb, var(--primary, #4da3ff) 50%, var(--border, #2a3342)); }
.cz-card__pick { position: absolute; opacity: 0; pointer-events: none; }
.cz-card:has(.cz-card__pick:checked) { border-color: var(--primary, #4da3ff); box-shadow: 0 0 0 1px var(--primary, #4da3ff); }
.cz-card:has(.cz-card__pick:focus-visible) { outline: 2px solid var(--primary, #4da3ff); outline-offset: 2px; }
.cz-card__check { position: absolute; top: .55rem; right: .55rem; z-index: 2; display: none; place-items: center;
                  width: 1.6rem; height: 1.6rem; border-radius: 50%; background: var(--primary, #4da3ff); color: #fff; }
.cz-card__check .icon { width: .9rem; height: .9rem; }
.cz-card:has(.cz-card__pick:checked) .cz-card__check { display: grid; }
.cz-card__preview { display: grid; place-items: center; min-height: 7.5rem; padding: 1rem; overflow: visible;
                    background: repeating-conic-gradient(rgba(255,255,255,.025) 0 25%, transparent 0 50%) 0 0 / 16px 16px,
                                var(--bg-elevated, #1b2230);
                    border-bottom: 1px solid var(--border, #2a3342); }
.cz-card__preview .fx-preview { font-size: 1.15rem; font-weight: 700; }
.cz-card__titletext { font-size: 1.1rem; font-weight: 800; }
.cz-card__none { color: var(--text-muted, #8b96a8); font-size: 1.1rem; }
.cz-card--shop .cz-card__preview .icon { width: 2rem; height: 2rem; color: var(--text-muted, #8b96a8); }
.cz-card__body { display: grid; gap: .2rem; padding: .7rem .85rem .85rem; }
.cz-card__label { font-size: .95rem; }
.cz-card__rarity { justify-self: start; text-transform: capitalize; }
.cz-card__note { font-size: .8rem; color: var(--text-muted, #8b96a8); }
.cz-card__tags { display: flex; gap: .3rem; flex-wrap: wrap; }

                   border: 1px solid var(--border, #2a3342); border-radius: 999px; cursor: pointer; }
`
