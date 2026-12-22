// An app's Deployments, plainer (redesign/v7/views/deploys7.js, .d7-* in redesign/v7/app.css; #1794).
// The live page is given the drawing's own deploys (./deploys-data.mjs), so
// every word, height and column is compared, in each drawn state.
import { DEPLOY_NAMES, filtered, NOW, TRIGGERS } from './deploys-data.mjs'

/** Serves the drawing's deploys to the live page, under the seed's own part ids, with the drawing's part names. */
async function routes(page) {
	// The page is still blank here: open the dashboard first so the fetch has an origin.
	await page.goto(`${process.env.LIVE ?? 'http://localhost:5173'}/signin`)
	const me = await page.evaluate(() => fetch('/api/v1/me').then((r) => r.json()))
	const myId = me.user?.id ?? me.id
	const ids = {}
	const rename = (body) => {
		const walk = (o) => {
			if (Array.isArray(o)) return o.forEach(walk)
			if (!o || typeof o !== 'object') return
			if (typeof o.name === 'string' && DEPLOY_NAMES[o.name] && typeof o.id === 'string') {
				ids[o.name] = o.id
				o.name = DEPLOY_NAMES[o.name]
			}
			// The drawing's web and worker are built from Git, on main: a service's detail says so, an environment names its branch.
			if (o.settings && (o.name === 'web' || o.name === 'worker'))
				o.source = { active: 'git', git: { waitForChecks: null } }
			if (Array.isArray(o.services) && o.serverName) o.gitBranch = 'main'
			for (const v of Object.values(o)) walk(v)
		}
		walk(body)
		return body
	}
	const withIds = (body) => {
		let s = JSON.stringify(body)
		for (const [k, id] of Object.entries(ids)) s = s.replaceAll(`"draw-${k}"`, JSON.stringify(id))
		return JSON.parse(s)
	}
	// Playwright tries the last route first: the general one goes first.
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/(projects|services)(\/|\?|$)/, async (r) => {
		if (r.request().method() !== 'GET') return r.continue()
		const res = await r.fetch()
		const ct = res.headers()['content-type'] ?? ''
		if (!ct.includes('json')) return r.fulfill({ response: res })
		r.fulfill({ response: res, json: rename(await res.json()) })
	})
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/environments\/[^/]+\/deploys/, (r) =>
		r.fulfill({
			json: withIds({
				deploys: filtered(
					r
						.request()
						.url()
						.replace(
							/part=([^&]+)/,
							(_, id) => `part=${Object.entries(ids).find(([, v]) => v === id)?.[0] ?? id}`,
						),
					myId,
				),
			}),
		}),
	)
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/environments\/[^/]+\/triggers/, (r) =>
		r.fulfill({ json: withIds(TRIGGERS) }),
	)
}

/** The filter's choice: the drawing by its data-a, the live page by its radio. */
const FILTER = (id, label) => ({
	prepareDraw: (p) => p.click(`.d7-hh .seg button[data-a="${id}"]`),
	prepareLive: (p) => p.getByRole('radio', { name: label, exact: true }).click(),
})

/**
 * The drawing's times are typed by hand ("today at 04:27", "05:02"); the live page writes them from the
 * deploy's own times, in the check's zone, which gives the same words. Digits are compared as #.
 */
const top = [
	{ name: 'd7', draw: '.d7', place: true },
	{ name: 'd7-live', draw: '.d7-live' },
	{ name: 'd7-lh', draw: '.d7-lh' },
	{ name: 'd7-lk', draw: '.d7-lk' },
	{ name: 'd7-lt', draw: '.d7-lt' },
	{ name: 'd7-lm', draw: '.d7-lm' },
	{ name: 'd7-la', draw: '.d7-la' },
	// Deploy now waits while a deploy runs (#1794): the live page dims it then, the drawing does not.
	{ name: 'btn-primary', draw: '.d7-la .btn.primary', skip: ['opacity'] },
	{ name: 'd7-runs', draw: '.d7-runs' },
	{ name: 'd7-runs-dt', draw: '.d7-runs dt' },
	{ name: 'd7-runs-dd', draw: '.d7-runs dd' },
	{ name: 'd7-going', draw: '.d7-going' },
	{ name: 'd7-gt', draw: '.d7-gt' },
	{ name: 'd7-gm', draw: '.d7-gm' },
	{ name: 'd7-prog', draw: '.d7-prog' },
	{ name: 'd7-gn', draw: '.d7-gn' },
	{ name: 'd7-hh', draw: '.d7-hh:not(.d7-req-h)' },
	{ name: 'seg', draw: '.d7-hh .seg' },
	{ name: 'seg-on', draw: '.d7-hh .seg button.on' },
	{ name: 'seg-btn', draw: '.d7-hh .seg button:not(.on)' },
	{ name: 'd7-list', draw: '.d7-list' },
	{ name: 'd7-day', draw: '.d7-day' },
	{ name: 'd7-row', draw: '.d7-row' },
	{ name: 'd7-rt', draw: '.d7-rt' },
	{ name: 'd7-title', draw: '.d7-title' },
	{ name: 'd7-sub', draw: '.d7-sub' },
	{ name: 'd7-chips', draw: '.d7-chips' },
	{ name: 'd7-chip', draw: '.d7-chip' },
	{ name: 'd7-at', draw: '.d7-at' },
	{ name: 'd7-state', draw: '.d7-row .tag:not(.ok)' },
	{ name: 'd7-state-live', draw: '.d7-row .tag.ok', noOrder: true },
	{ name: 'd7-foot', draw: '.d7-foot' },
	{ name: 'd7-req', draw: '[aria-label="Deploy requests"]' },
	{ name: 'd7-req-h', draw: '.d7-req-h' },
]

export const deployments = {
	name: 'deployments',
	draw: '#/app/telema/deployments',
	live: '/apps/telema/deployments',
	now: NOW,
	routes,
	// The drawing's clock is its own: 9:25 PM in its sample, as the live page's is.
	prepareDraw: (p) => p.evaluate(() => {}),
	elements: top,
	deliberate: {
		'd7 @top':
			"the app's heading is v10's since #2046 step 4a (one pixel taller); this tab's own page follows v10 in step 4b",
	},
	states: [
		{
			name: 'settings',
			...FILTER('settings', 'Settings'),
			elements: [
				{ name: 'd7-hh', draw: '.d7-hh:not(.d7-req-h)' },
				{ name: 'seg-on', draw: '.d7-hh .seg button.on' },
				{ name: 'd7-list', draw: '.d7-list' },
				{ name: 'd7-day', draw: '.d7-day' },
				{ name: 'd7-row', draw: '.d7-row' },
				{ name: 'd7-title', draw: '.d7-title' },
				{ name: 'd7-sub', draw: '.d7-sub' },
			],
		},
		{
			name: 'code',
			...FILTER('code', 'Code'),
			elements: [
				{ name: 'seg-on', draw: '.d7-hh .seg button.on' },
				{ name: 'd7-list', draw: '.d7-list' },
				{ name: 'd7-day', draw: '.d7-day' },
				{ name: 'd7-row', draw: '.d7-row' },
				{ name: 'd7-title', draw: '.d7-title' },
				{ name: 'd7-sub', draw: '.d7-sub' },
				{ name: 'd7-state-live', draw: '.d7-row .tag.ok' },
			],
		},
	],
}
