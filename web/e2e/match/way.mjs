// An app's Setup checklist, held to the refreshed v10 (redesign/v10-refresh refresh-tools.js tabWay2,
// .setupView10; built in routes/apps/ProjectStandard.tsx).

const SEED = "the dev seed's own notes, not the drawing's sample"

export const way = {
	name: 'way',
	drawing: 'v10-refresh',
	draw: '#/app/telema/way-2',
	live: '/apps/telema/way',
	prepareLive: (p) => p.waitForSelector('[data-match="way-block"]', { timeout: 30000 }),
	elements: [
		{ name: 'way-title', draw: '.setupView10 > h1' },
		{ name: 'way-score', draw: '.setupScore10', data: SEED },
		{ name: 'way-block', draw: '.setupBlock10', data: SEED },
	],
	deliberate: Object.fromEntries(
		['padding-top', 'padding-right', 'padding-bottom', 'padding-left'].map((k) => [
			`way-block ${k}`,
			"the dashboard's one panel: its heading and body hold the sides",
		]),
	),
}
