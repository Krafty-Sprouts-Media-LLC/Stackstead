// An app's Map, one of three views in its Architecture since #2046 step 4a, held to v10
// (redesign/v10 overview.js architecture81, design.css .map81 .lane81 .node81 .visitor81, with
// ?now=1; built in routes/apps/arch-map.tsx). Both pages are switched to Map first: the Overview
// opens on Orbit. Its v7 spec (.pmap, #1090) is retired with it; the lanes now flow as v10's grid.

const SEED = "the dev seed's own parts, figures and states (the drawing's Telema has other ones)"
/** Columns that share the panel's width: v10's lanes split it as they can. */
const WIDTH = ['grid-template-columns']
/** The lanes' gap is a share of the panel's width (3.5cqw, as drawn), and the panel sits in a shell a few pixels narrower. */
const GAP =
	"3.5% of the panel's width, as drawn; the live panel is a few pixels narrower in the app's own shell"

/** Switches the Architecture to Map, in the drawing or on the live page. */
const toMap = (draw) => async (p) => {
	await p.click(draw ? '[data-act=graph81][data-a=map]' : '[data-v7="architecture"] button:text-is("Map")')
	await p.waitForTimeout(600)
}

export const map7 = {
	name: 'map',
	drawing: 'v10',
	draw: '#/app/telema',
	live: '/apps/telema',
	prepareLive: async (p) => {
		await p.waitForSelector('[data-v7="architecture"]', { timeout: 30000 })
		await toMap(false)(p)
	},
	prepareDraw: toMap(true),
	elements: [
		{
			name: 'map',
			data: SEED,
			draw: '.map81',
			skip: WIDTH,
			hide: { draw: ':scope > *', live: ':scope > *' },
		},
		{
			name: 'lane',
			data: SEED,
			draw: '.map81 .lane81:nth-of-type(2)',
			live: '[data-v7="map"] [data-v7="lane"]:nth-of-type(2)',
		},
		{
			name: 'zone',
			draw: '.map81 .lane81:nth-of-type(2) > label',
			live: '[data-v7="map"] [data-v7="lane"]:nth-of-type(2) [data-v7="zone"]',
		},
		{
			name: 'visitors',
			data: 'the dev seed sends no traffic, so its req/min is not said',
			draw: '.visitor81',
		},
		{
			name: 'node',
			data: SEED,
			draw: '.map81 .node81',
			// The live page's first part is the one chosen, ringed in the brand's colour; the drawing's chosen part is its second.
			skip: ['border-top-color', 'border-bottom-color', 'box-shadow'],
		},
	],
	// Map is offered from 571px of the panel's width: on a phone both show Orbit and List only.
	widths: [1440, 1920],
	deliberate: {
		'map row-gap': GAP,
		'map column-gap': GAP,
	},
}

/**
 * An app with its own proxy and a database: four lanes (Traffic, Routing, Compute, Data & storage).
 * No drawn app has four, so the live map is given one: Searchtura (proxy and app, as drawn) with a
 * database added. Checked here by the map being shown, not the list (#1361).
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

export const mapProxy7 = {
	name: 'map-proxy',
	drawing: 'v10',
	draw: '#/app/searchtura',
	live: '/apps/searchtura',
	routes: withDatabase,
	prepareLive: async (page) => {
		await page.waitForSelector('[data-v7="architecture"]', { timeout: 30000 })
		await toMap(false)(page)
		// Four lanes still fit as a map, not a list, beside v10's frame (#1361).
		if (!(await page.locator('[data-v7="map"][role="group"]').count()))
			throw new Error('a four-lane map shows the list, not the map')
	},
	prepareDraw: toMap(true),
	elements: [
		{
			name: 'map',
			data: SEED,
			draw: '.map81',
			skip: WIDTH,
			hide: { draw: ':scope > *', live: ':scope > *' },
		},
		{
			name: 'zone',
			draw: '.map81 .lane81:nth-of-type(2) > label',
			live: '[data-v7="map"] [data-v7="lane"]:nth-of-type(2) [data-v7="zone"]',
		},
		{
			name: 'visitors',
			data: 'the dev seed sends no traffic, so its req/min is not said',
			draw: '.visitor81',
		},
	],
	widths: [1440, 1920],
	deliberate: {
		'map row-gap': GAP,
		'map column-gap': GAP,
	},
}
