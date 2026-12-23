// An app's Environments, held to the refreshed v10 (redesign/v10-refresh refresh-tools.js copiesDesk10,
// the drawing's #/app/telema/environments; #2046; built in routes/apps/AppEnvironments.tsx,
// previews-list.tsx and AppTop.tsx's tool heading). The dev seed's Telema has one copy and its
// previews are off; the drawing's has staging and a pull request waiting.

const SIDES = "the page's sides and top are the shell's (v7's gutter), shared with the pages not rebuilt yet"
const SEED = "the dev seed's own copies and previews (one copy, previews off), not the drawing's sample"

export const environments = {
	name: 'environments',
	drawing: 'v10-refresh',
	draw: '#/app/telema/environments',
	live: '/apps/telema/environments',
	prepareLive: (p) => p.waitForSelector('[data-v7="copies"]', { timeout: 30000 }),
	elements: [
		{ name: 'tool-head', data: SEED, draw: '.toolhead82', place: true },
		{ name: 'copies', data: SEED, draw: '.e7b-sec:nth-of-type(1)' },
		{ name: 'copy', data: SEED, draw: '.envItem10' },
		{ name: 'copy-top', data: SEED, draw: '.envTop10' },
		{ name: 'cells', data: SEED, draw: '.envData10', skip: ['grid-template-columns'] },
		{ name: 'cell', data: SEED, draw: '.envData10 > div' },
		{ name: 'previews', data: SEED, draw: '.e7b-sec:nth-of-type(2)' },
	],
	deliberate: {
		'tool-head @top': SIDES,
		'tool-head @left': SIDES,
	},
}
