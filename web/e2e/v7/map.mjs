// An app's parts map (redesign/v7/views/apps.js partsMap; .pmap, .zone, .node
// in redesign/v7/app.css), on the app's Overview: its lanes, Visitors, a part's
// box, and the line from Visitors to the part the internet reaches (#1090).

const SEED = 'the seed’s own parts, numbers and states (the drawing’s Telema has other ones)'

/**
 * #1090: the line from Visitors starts at Visitors' box and ends at the part it
 * reaches, and Visitors sits where the drawing puts it, not a whole column away.
 */
async function visitorsLine(page, at = 0.09) {
	await page.waitForSelector('[data-v7="pmap"] path[data-wire^="visitors>"]', { state: 'attached' })
	const got = await page.evaluate(() => {
		const map = document.querySelector('[data-v7="pmap"]').getBoundingClientRect()
		const v = document.querySelector('[data-part="visitors"]').getBoundingClientRect()
		const wire = document.querySelector('[data-v7="pmap"] path[data-wire^="visitors>"]')
		const to = document
			.querySelector(`[data-part="${wire.dataset.wire.split('>')[1]}"]`)
			.getBoundingClientRect()
		const [x1, , , , , , x2] = wire
			.getAttribute('d')
			.match(/-?[\d.]+/g)
			.map(Number)
		const zones = [...document.querySelectorAll('[data-v7="zone"]')].map(
			(z) => z.getBoundingClientRect().top - map.top,
		)
		return {
			start: x1 - (v.right - map.left),
			end: x2 - (to.left - map.left),
			mid: (v.left + v.width / 2 - map.left) / map.width,
			zones,
		}
	})
	if (got.zones.some((y) => Math.abs(y - 12) > 1))
		throw new Error(`the lanes' names sit ${got.zones.join(', ')}px into the map, the drawing's 12px`)
	if (Math.abs(got.start) > 1 || Math.abs(got.end) > 1)
		throw new Error(`the Visitors line runs ${got.start}px from Visitors and ${got.end}px from its part`)
	if (Math.abs(got.mid - at) > 0.01)
		throw new Error(`Visitors' middle is at ${(got.mid * 100).toFixed(1)}%, not ${at * 100}%`)
}

/** How the map places its boxes: the drawing places each one absolutely, the live map in its lanes. */
const PLACED = 'placed in its lane (a grid), not absolutely: where it sits is checked by visitorsLine'
const LANE = ['position', 'top']

export const map7 = {
	name: 'map',
	draw: '#/app/telema',
	live: '/apps/telema',
	prepareLive: visitorsLine,
	deliberate: {
		'pmap padding-top':
			'the lanes’ names sit in this padding, 12px from the top as drawn (checked by visitorsLine)',
		'pmap padding-bottom': PLACED,
		'pmap display': PLACED,
		'pmap overflow-x': 'a line’s tooltip may reach past the map',
		'pmap overflow-y': 'a line’s tooltip may reach past the map',
		...Object.fromEntries(
			['zone Internet', 'zone code', 'zone data'].flatMap((z) => [
				[`${z} top`, PLACED],
				[
					`${z} @top`,
					'the page above the map is the seed’s own (its alerts), so the map starts lower; its place in the map is checked by visitorsLine',
				],
			]),
		),
		'node box-shadow': 'the seed’s first part is failing, so its ring is red; the drawing’s is not',
	},
	elements: [
		{
			name: 'pmap',
			draw: '.pmap',
			live: '[data-v7="pmap"]',
			data: SEED,
			hide: { draw: ':scope > *', live: ':scope > *' },
		},
		{
			name: 'zone Internet',
			draw: '.pmap .zone:nth-of-type(1)',
			live: '[data-v7="lane"]:nth-of-type(1) [data-v7="zone"]',
			place: true,
			// Each lane's name is drawn inside its lane, so it comes after the lane before it.
			noOrder: true,
		},
		{
			name: 'zone code',
			draw: '.pmap .zone:nth-of-type(2)',
			live: '[data-v7="lane"]:nth-of-type(2) [data-v7="zone"]',
			place: true,
			// Each lane's name is drawn inside its lane, so it comes after the lane before it.
			noOrder: true,
		},
		{
			name: 'zone data',
			draw: '.pmap .zone:nth-of-type(3)',
			live: '[data-v7="lane"]:nth-of-type(3) [data-v7="zone"]',
			place: true,
			// Each lane's name is drawn inside its lane, so it comes after the lane before it.
			noOrder: true,
		},
		{ name: 'visitors', draw: '.pmap .node.ghost .nt', live: '[data-v7="visitors"]' },
		{ name: 'node', draw: '.pmap button.node', live: '[data-v7="node"]', data: SEED, skip: LANE },
	],
}

/**
 * An app with its own proxy and a database: four lanes. No drawn app has four, so the live map
 * is given one: Searchtura (proxy and app, as drawn) with a database added. The owner ruled the
 * four lanes sit closer than drawn so the map fits at 1536 (2026-12-04, #1361): checked here
 * by the map being shown, not the list, with Visitors at 8.5%. The drawing's Searchtura has
 * three lanes, so only Visitors and the first two lanes' names are compared.
 */
async function withDatabase(page) {
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/projects\/[^/]+\/map/, async (r) => {
		const res = await r.fetch()
		const body = await res.json()
		const app = body.parts.find((p) => p.role !== 'proxy')
		body.parts.push({
			...app,
			id: 'draw-db',
			name: 'pg',
			kind: 'database',
			role: 'database',
			public: false,
			domains: [],
			reaches: [],
			exception: undefined,
		})
		app.reaches = [...app.reaches, 'draw-db']
		await r.fulfill({ response: res, json: body })
	})
}

const CLOSER =
	'four lanes sit closer than drawn so the map fits at 1536 (owner, 2026-12-04, #1361), beside v10’s frame too (#2046 step 2)'
export const mapProxy7 = {
	name: 'map-proxy',
	draw: '#/app/searchtura',
	live: '/apps/searchtura',
	routes: withDatabase,
	prepareLive: async (page) => {
		if (!(await page.locator('[data-v7="pmap"]').count()))
			throw new Error('a four-lane map shows the list, not the map')
		await visitorsLine(page, 0.087)
	},
	deliberate: {
		'zone Internet @left': CLOSER,
		'zone proxy @left': CLOSER,
		'zone Internet @top': 'the page above the map is the seed’s own, so the map starts lower',
		'zone proxy @top': 'the page above the map is the seed’s own, so the map starts lower',
		'zone Internet top': PLACED,
		'zone proxy top': PLACED,
	},
	elements: [
		{
			name: 'zone Internet',
			draw: '.pmap .zone:nth-of-type(1)',
			live: '[data-v7="lane"]:nth-of-type(1) [data-v7="zone"]',
			place: true,
			noOrder: true,
		},
		{
			name: 'zone proxy',
			draw: '.pmap .zone:nth-of-type(2)',
			live: '[data-v7="lane"]:nth-of-type(2) [data-v7="zone"]',
			place: true,
			noOrder: true,
		},
		{ name: 'visitors', draw: '.pmap .node.ghost .nt', live: '[data-v7="visitors"]' },
	],
}
