// An app's Overview, version c (redesign/v7/views/apps.js tabOverview, .v7c-* and
// .prob in redesign/v7/app.css), merged in #1165 and corrected here.
const SEED = "the dev seed's own problem, numbers and parts, not the drawing's sample"

export const overview = {
	name: 'overview',
	draw: '#/app/telema',
	live: '/apps/telema',
	// The seed's problem comes from its first checks: wait for it rather than race it.
	prepareLive: (p) => p.waitForSelector('[data-v7="v7c-alert"]', { timeout: 30000 }).catch(() => {}),
	elements: [
		{ name: 'v7c', data: SEED, draw: '.v7c', place: true },
		{
			name: 'v7c-alert',
			optional: 'shows only while the dev seed has a problem; its first checks may not have raised one yet',
			data: SEED,
			draw: '.v7c-alert',
			// Its colour is its problem's: the seed's first is often its disk forecast, amber since
			// #1798 (weeks away is not an outage); the drawing's is a site that is down, red.
			skip: ['background-color'],
		},
		// Its columns follow how wide the fix's buttons are (the seed's fix is not the drawing's).
		{
			name: 'prob',
			optional: 'shows only while the dev seed has a problem; its first checks may not have raised one yet',
			data: SEED,
			draw: '.v7c-alert .prob',
			skip: ['grid-template-columns'],
		},
		{
			name: 'prob-t',
			optional: 'shows only while the dev seed has a problem; its first checks may not have raised one yet',
			data: SEED,
			draw: '.v7c-alert .prob .t',
		},
		{
			name: 'prob-c',
			optional: 'shows only while the dev seed has a problem; its first checks may not have raised one yet',
			data: SEED,
			draw: '.v7c-alert .prob .c',
		},
		{
			name: 'prob-acts',
			optional: 'shows only while the dev seed has a problem; its first checks may not have raised one yet',
			data: SEED,
			draw: '.v7c-alert .prob .acts',
		},
		{ name: 'v7c-how', data: SEED, draw: '.v7c-how' },
		{ name: 'sec-h', draw: '.v7c-how .sec-h' },
		{ name: 'h2', draw: '.v7c-how .h2' },
		{ name: 'v7c-charts', data: SEED, draw: '.v7c-charts' },
		{ name: 'v7c-card', data: SEED, draw: '.v7c-card:not(.is-bad)' },
		{ name: 'v7c-k', draw: '.v7c-card .k' },
		{ name: 'v7c-v', data: SEED, draw: '.v7c-card:not(.is-bad) .v' },
		{ name: 'v7c-d', data: SEED, draw: '.v7c-card .v7c-d:not(.is-bad)' },
		{ name: 'v7c-grid', data: SEED, draw: '.v7c-grid' },
		{ name: 'v7c-made-h', draw: '.v7c-made .h2' },
		{ name: 'v7c-facts', data: SEED, draw: '.v7c-facts' },
		{ name: 'v7c-fact', data: SEED, draw: '.v7c-facts > div' },
		{ name: 'v7c-fact-dt', draw: '.v7c-facts dt' },
		{ name: 'v7c-fact-dd', data: SEED, draw: '.v7c-facts dd:not(.n)' },
		{ name: 'v7c-fact-n', data: SEED, draw: '.v7c-facts dd.n' },
	],
	deliberate: {},
}
