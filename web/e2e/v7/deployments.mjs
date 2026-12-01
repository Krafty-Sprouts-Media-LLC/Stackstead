// An app's Deployments (redesign/v7/views/deploys7.js, .d7-* in redesign/v7/app.css).
/** Heights and widths that follow the text in a cell, not the design. */
const FLOW = ['height']

export const deployments = {
	name: 'deployments',
	draw: '#/app/telema/deployments',
	live: '/apps/telema/deployments',
	elements: [
		{ name: 'd7', draw: '.d7', skip: FLOW, place: true },
		{ name: 'd7-top', draw: '.d7-top', skip: FLOW },
		{ name: 'd7-now', draw: '.d7-now', skip: FLOW },
		{ name: 'd7-now-k', draw: '.d7-now .k' },
		{ name: 'd7-now-v', draw: '.d7-now .v', skip: FLOW },
		{ name: 'd7-since', draw: '.d7-since' },
		{ name: 'd7-src', draw: '.d7-now .src', skip: FLOW },
		{ name: 'd7-sum', draw: '.d7-sum' },
		{ name: 'd7-sum-cell', draw: '.d7-sum > div' },
		{ name: 'd7-sum-dt', draw: '.d7-sum dt' },
		{ name: 'd7-sum-dd', draw: '.d7-sum dd' },
		{ name: 'd7-grid', draw: '.d7-grid', skip: FLOW },
		{ name: 'd7-bar', draw: '.d7-bar' },
		{ name: 'd7-table', draw: '.d7-table', skip: FLOW },
		{ name: 'd7-head', draw: '.d7-head' },
		{ name: 'd7-row', draw: '.d7-row.on', skip: FLOW },
		{ name: 'd7-ver', draw: '.d7-row .d7-ver' },
		// The state column of the live deploy (a "Live now" tag in both).
		{ name: 'd7-st', draw: '.d7-row .d7-st:has(.tag)', live: '[data-v7="d7-st"]:has(span)' },
		{ name: 'd7-ps', draw: '.d7-row .d7-ps', skip: FLOW },
		{ name: 'd7-p', draw: '.d7-row .d7-p' },
		{ name: 'd7-by', draw: '.d7-row .d7-by' },
		{ name: 'd7-at', draw: '.d7-row .d7-at' },
		{ name: 'd7-took', draw: '.d7-row .d7-took' },
		{ name: 'd7-inline', draw: '.d7-inline', skip: FLOW },
		{ name: 'd7-detail', draw: '.d7-detail', skip: FLOW },
		{ name: 'd7-dh', draw: '.d7-dh', skip: FLOW },
		{ name: 'd7-dt', draw: '.d7-dt', skip: FLOW },
		{ name: 'd7-dm', draw: '.d7-dm', skip: FLOW },
		{ name: 'd7-steps', draw: '.d7-steps', skip: FLOW },
		{ name: 'd7-step-done', draw: '.d7-steps li.is-ok' },
		{ name: 'd7-step-m-done', draw: '.d7-steps li.is-ok .m' },
		{ name: 'd7-acts', draw: '.d7-acts', skip: FLOW },
		// The drawing's Deploy is off while its sample deploy runs; the seed has none running.
		{ name: 'btn-primary', draw: '.d7-top .btn.primary', skip: ['opacity'] },
		// Pushed to the right by margin auto: the room left follows the buttons before it.
		{ name: 'btn-ghost-sm', draw: '.d7-acts a.btn.ghost.sm', skip: ['margin-left'] },
		{ name: 'd7-side', draw: '.d7-side', skip: FLOW },
		{ name: 'd7-trig', draw: '.d7-trig', skip: FLOW },
		{ name: 'd7-trig-h', draw: '.d7-trig .h2' },
		{ name: 'd7-trig-note', draw: '.d7-trig .sec-h .small' },
		{ name: 'd7-trig-table', draw: '.d7-trig .d2tl', skip: FLOW },
		{ name: 'd7-trig-th', draw: '.d7-trig .d2tl th' },
		{ name: 'd7-trig-td', draw: '.d7-trig .d2tl td', skip: FLOW, optional: 'the dev seed records no deploy requests, so its table has no rows' },
		{ name: 'seg', draw: '.d7-bar .seg' },
		{ name: 'seg-on', draw: '.d7-bar .seg button.on' },
		{ name: 'seg-btn', draw: '.d7-bar .seg button:not(.on)' },
		{ name: 'd7-state', draw: '#d2-state' },
	],
	deliberate: {
		'd7-by overflow-x':
			"A person's email is longer than the 76px column (the drawing's names are short: You, Registry); it ends in … instead of running into At.",
		'd7-by overflow-y': 'The same: the cut-off text is clipped.',
	},
}
