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

SCREENS['add-app'] = {
	live: '/w1/new/app',
	v6: '#/new/app',
	// Both pick SISE and wait for its reading.
	liveSteps: async (page) => {
		await page.getByLabel('Repository').fill('sise')
		await page.getByRole('button', { name: /SISE/ }).first().click()
		await page.waitForTimeout(1500)
	},
	v6Steps: async (page) => {
		await page.click('[data-act="pickRepo"][data-a="sise"]')
		await page.waitForTimeout(6000)
	},
	pairs: [
		['title', 'main h1', '.page h1'],
		['section heading', 'main h2', '.page .h2'],
		['deploy button', 'main button:has(svg.lucide-rocket)', '.btn.primary:has(.i)'],
	],
}
