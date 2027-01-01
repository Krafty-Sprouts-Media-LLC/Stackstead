// What an app has on its server (#2493), held to the drawing approved for it (redesign/ids): the panel
// Settings opens, with the names the server uses. No helper runs on the dev seed, so its list is answered here.
const SEED = "the dev seed's own app and names, not the drawing's sample"

const MIN = 'the same size: a box in a grid or flex column has its own least height'

const ID = '7c41e09ab352'
const onServer = async (p) => {
	await p.route(/\/environments\/[^/]+\/on-server$/, (r) =>
		r.fulfill({
			json: {
				id: ID,
				parts: [{ id: 'p1', name: 'web', code: '3f1c9d2b' }],
				copies: [
					{ part: 'web', name: 'ss-3f1c9d2b-8be1c0aa-1', state: 'running' },
					{ part: 'worker', name: 'ss-91be77d0-8be1c0aa-1', state: 'running' },
				],
				copiesKnown: true,
				volumes: [
					{ part: 'web', what: 'uploads', name: `ss-vol-${ID}-uploads` },
					{ part: 'postgres', what: 'its data', name: `ss-vol-${ID}-postgres` },
				],
				network: `ss-env-${ID}`,
			},
		}),
	)
	await p.route(/\/servers\/[^/]+\/disk$/, (r) => r.fulfill({ json: { measuring: true } }))
}

export const ids = {
	name: 'ids',
	drawing: 'ids',
	draw: '#/app/telema/settings',
	live: '/apps/telema/settings',
	routes: onServer,
	prepareLive: async (p) => {
		await p.getByRole('button', { name: 'See it all' }).click({ timeout: 30000 })
		await p.waitForSelector('[data-match="has"]')
	},
	prepareDraw: async (p) => {
		await p.evaluate(() => document.querySelector('[data-act=has52]').click())
		await p.waitForSelector('.list52 li')
	},
	elements: [
		{ name: 'has-head', draw: '.h52', data: SEED },
		{ name: 'has', draw: '.list52 li', data: SEED },
		{ name: 'has-how', draw: '.how52', data: 'says that the name comes with the next deploy' },
	],
	deliberate: {
		'has-head min-height': MIN,
		'has-how min-height': MIN,
		'has-head margin-bottom':
			"the list follows at the same distance: the drawing's panel has a gap its margin takes back",
	},
}
