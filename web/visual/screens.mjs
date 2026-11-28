// The screens compare.mjs knows: the live address, the drawing's address,
// what to wait for, and pairs of elements to measure against each other
// ([what it is, the live selector, the drawing's selector]).

export const SCREENS = {
	overview: {
		live: '/w1/apps/teme',
		v6: '#/app/teme',
		liveReady: 'h1',
		pairs: [
			['app name', 'main h1', '.app-head h1'],
			['meta line', 'main header h1 + div', '.app-meta'],
			['tab', 'nav[aria-label="App sections"] a[aria-current="page"]', '.tabs a.on'],
			['Deploy button', 'main header button:has(svg.lucide-rocket)', '.app-head .btn:not(.ghost):not(.icon)'],
			['section heading', 'main section h2', '.cols .h2'],
			['sizes link', 'main section a[href$="/settings"]', '.cols .more-link'],
			['side label', 'aside p.text-note', '.side-col .lbl'],
			['side value', 'aside p.font-medium', '.side-col .val'],
		],
	},
}

SCREENS.control = {
	live: '/w1/control',
	v6: '#/server/control-01',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.page h1'],
		['meta line', 'main header h1 + *', '.app-meta, .page header p'],
		['tab', 'nav[aria-label="Control server sections"] a[aria-current="page"]', '.tabs a.on'],
		['section heading', 'main section h2', '.page .h2'],
	],
}
