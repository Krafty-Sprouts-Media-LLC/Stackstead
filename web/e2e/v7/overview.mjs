// An app's Overview, version c (redesign/v7/views/apps.js tabOverview, .v7c-* and
// .prob in redesign/v7/app.css), merged in #1165 and corrected here.
const FLOW = ['height']

export const overview = {
	name: 'overview',
	draw: '#/app/telema',
	live: '/apps/telema',
	elements: [
		{ name: 'v7c', draw: '.v7c', skip: FLOW, place: true },
		{ name: 'v7c-alert', draw: '.v7c-alert', skip: FLOW },
		// Its columns follow how wide the fix's buttons are (the seed's fix is not the drawing's).
		{ name: 'prob', draw: '.v7c-alert .prob', skip: [...FLOW, 'grid-template-columns'] },
		{ name: 'prob-t', draw: '.v7c-alert .prob .t', skip: FLOW },
		{ name: 'prob-c', draw: '.v7c-alert .prob .c', skip: FLOW },
		{ name: 'prob-acts', draw: '.v7c-alert .prob .acts', skip: FLOW },
		{ name: 'v7c-how', draw: '.v7c-how', skip: FLOW },
		{ name: 'sec-h', draw: '.v7c-how .sec-h', skip: FLOW },
		{ name: 'h2', draw: '.v7c-how .h2' },
		{ name: 'v7c-charts', draw: '.v7c-charts', skip: FLOW },
		{ name: 'v7c-card', draw: '.v7c-card:not(.is-bad)', skip: FLOW },
		{ name: 'v7c-k', draw: '.v7c-card .k' },
		{ name: 'v7c-v', draw: '.v7c-card:not(.is-bad) .v' },
		{ name: 'v7c-d', draw: '.v7c-card .v7c-d:not(.is-bad)' },
		{ name: 'v7c-grid', draw: '.v7c-grid', skip: FLOW },
		{ name: 'v7c-made-h', draw: '.v7c-made .h2' },
		{ name: 'v7c-facts', draw: '.v7c-facts', skip: FLOW },
		{ name: 'v7c-fact', draw: '.v7c-facts > div', skip: FLOW },
		{ name: 'v7c-fact-dt', draw: '.v7c-facts dt' },
		{ name: 'v7c-fact-dd', draw: '.v7c-facts dd:not(.n)', skip: FLOW },
		{ name: 'v7c-fact-n', draw: '.v7c-facts dd.n', skip: FLOW },
	],
	deliberate: {},
}
