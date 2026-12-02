// An app's Addresses, version b (redesign/v7/views/domains7.js tabDomains7b,
// .dm7-* in redesign/v7/app.css). The dev seed has no own domain and no
// helper, so the app's map and its addresses answer here with the drawing's
// Telema: Web on www.telema.app (the main address) and its Stackstead address
// sending visitors there, Worker, PostgreSQL 18, Redis 8 and Files on
// Cloudflare R2, on apps-01.

const DAY = 86_400_000
const NOW = new Date('2026-11-28T15:00:00-05:00')
const later = (days) => new Date(NOW.getTime() + days * DAY + 3_600_000).toISOString()

const PARTS = [
	{
		id: 'p-web',
		name: 'Web',
		kind: 'app',
		role: 'web',
		port: 3000,
		public: true,
		reaches: ['p-pg', 'p-redis', 'p-files'],
	},
	{
		id: 'p-worker',
		name: 'Worker',
		kind: 'app',
		role: 'worker',
		port: 0,
		public: false,
		reaches: ['p-pg', 'p-redis', 'p-files'],
	},
	{
		id: 'p-pg',
		name: 'PostgreSQL 18',
		kind: 'database',
		role: 'database',
		port: 5432,
		public: false,
		reaches: [],
	},
	{ id: 'p-redis', name: 'Redis 8', kind: 'database', role: 'cache', port: 6379, public: false, reaches: [] },
	{
		id: 'p-files',
		name: 'Files',
		kind: 'outside',
		role: 'files',
		port: 0,
		public: false,
		reaches: [],
		outside: true,
		where: 'Cloudflare R2, off the server',
	},
].map((p) => ({
	replicas: 1,
	status: 'running',
	domains: [],
	memBytes: 0,
	limitBytes: 0,
	cpuPct: null,
	...p,
}))

const ADDRESSES = [
	{
		kind: 'own',
		id: 'd-www',
		host: 'www.telema.app',
		role: 'main',
		forceHttps: true,
		wwwRedirect: false,
		maxBodyBytes: 0,
		dns: { state: 'points-here', records: ['203.0.113.24'] },
		cert: { host: 'www.telema.app', notAfter: later(58) },
		password: 'none',
		noPassword: false,
		removable: true,
	},
	{
		kind: 'temporary',
		host: 'telema.kraftysprouts.app',
		note: 'for testing',
		role: 'redirect',
		redirectsTo: 'www.telema.app',
		removable: false,
	},
]

/** A domain added in the "checking" state: its DNS does not point here yet. */
let added = null
const ADDED = (host) => ({
	kind: 'own',
	id: 'd-new',
	host,
	role: 'redirect',
	forceHttps: true,
	wwwRedirect: false,
	dns: { state: 'missing', records: [], fix: `Add an A record for ${host} pointing to 203.0.113.24.` },
	password: 'none',
	noPassword: false,
	removable: true,
})

async function routes(p) {
	added = null
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/projects\/[^/]+\/map/, async (r) => {
		const res = await r.fetch()
		const body = await res.json()
		await r.fulfill({
			response: res,
			json: {
				...body,
				environment: { ...(body.environment ?? { id: 'e', name: 'production' }), serverName: 'apps-01' },
				parts: PARTS,
			},
		})
	})
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/services\/p-web\/addresses/, (r) =>
		r.fulfill({
			json: { addresses: added ? [...ADDRESSES, ADDED(added)] : ADDRESSES, appHasPassword: false },
		}),
	)
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/services\/p-web\/domains$/, (r) => {
		added = r.request().postDataJSON().host
		r.fulfill({ status: 201, json: { host: added } })
	})
}

/** The Stackstead address's HTTPS cell (the drawing's days left; the server keeps no date for it). */
const TEMP_HTTPS = '.dm7-row:not(.is-main):not(.dm7-in) > .dm7-c:nth-child(3)'
/**
 * Words compared on their own elements, not in the boxes around them: what a part is (the drawing
 * says its framework), its private address (the drawing's sample names) and the Stackstead
 * address's certificate days.
 */
const TECH = {
	draw: `.dm7-in .dm7-a .kind, .dm7-pa, ${TEMP_HTTPS}`,
	live: '[data-v7="dm7-kind"], [data-v7="dm7-pa"], [data-v7="dm7-https-temp"]',
}
const TECHED = 'a part says what it does; the drawing says its framework, which the server does not know'
const NAMED =
	"a part's private address is its own name on the server's network; the drawing's sample names are made up (telema-web), and the seed's names here are the drawing's display names"
const TEMPED =
	'the Stackstead address renews its certificate by itself and the server keeps no date for it, so it says "Renewed by itself", not days left'

export const addresses7 = {
	name: 'addresses',
	draw: '#/app/telema/domains',
	live: '/apps/telema/domains',
	now: () => NOW,
	routes,
	deliberate: {
		'dm7-kind @text': TECHED,
		'dm7-pa @text': NAMED,
		'dm7-pa width': NAMED,
		'dm7-https-temp @text': TEMPED,
	},
	elements: [
		{ name: 'dm7', draw: '.dm7', place: true, without: TECH },
		{ name: 'dm7-sec', draw: '.dm7-sec', all: true, without: TECH },
		{ name: 'sec-h', draw: '.dm7-sec .sec-h', all: true },
		{ name: 'dm7-table', draw: '.dm7-table', all: true, without: TECH },
		{ name: 'dm7-head', draw: '.dm7-head', all: true },
		{ name: 'dm7-add', draw: '.dm7-add' },
		{ name: 'dm7-chk', draw: '.dm7-chk' },
		{ name: 'dm7-row', draw: '.dm7-row', all: true, without: TECH },
		{ name: 'dm7-a', draw: '.dm7-a', all: true, without: TECH },
		{ name: 'dm7-do', draw: '.dm7-do', all: true },
		{
			name: 'dm7-c',
			draw: `.dm7-c:not(:has(.dm7-pa)):not(${TEMP_HTTPS}):not(.dm7-row.is-main > .dm7-c:nth-child(3))`,
			all: true,
		},
		{ name: 'dm7-https', draw: '.dm7-row.is-main > .dm7-c:nth-child(3)' },
		{ name: 'dm7-https-temp', draw: TEMP_HTTPS },
		{ name: 'dm7-priv', draw: '.dm7-c:has(.dm7-pa)', all: true, without: TECH },
		{ name: 'dm7-kind', draw: '.dm7-in .dm7-a .kind', all: true },
		{ name: 'dm7-acts', draw: '.dm7-acts', all: true },
		{ name: 'dm7-foot', draw: '.dm7-foot' },
		{ name: 'dm7-pa', draw: '.dm7-pa', all: true },
	],
	states: [
		{
			name: 'checking',
			prepareDraw: async (p) => {
				await p.fill('#newdom', 'shop.example.com')
				await p.click('[data-act="dom7Add"]')
				await p.waitForTimeout(300)
			},
			prepareLive: async (p) => {
				await p.getByRole('textbox', { name: 'Add a domain' }).fill('shop.example.com')
				await p.getByRole('button', { name: 'Add', exact: true }).click()
				await p.waitForTimeout(800)
			},
			elements: [
				{ name: 'dm7-wait', draw: '.dm7-wait' },
				{ name: 'dm7-rec', draw: '.dm7-rec' },
				{ name: 'dm7-cmd', draw: '.dm7-rec .cmd' },
			],
		},
		{
			name: 'menu',
			prepareDraw: (p) => p.click('.dm7-row:not(.is-main):not(.dm7-in) [data-act="menu"]'),
			prepareLive: (p) => p.click('[data-v7="dm7-acts"] button[aria-label="More"]'),
			elements: [
				{ name: 'menu', draw: '.dm7 .menu' },
				{ name: 'menu-item', draw: '.dm7 .menu button', all: true },
			],
		},
		{
			name: 'narrow',
			widths: [800],
			elements: [
				{ name: 'dm7-table', draw: '.dm7-table', all: true, without: TECH },
				{ name: 'dm7-row', draw: '.dm7-row', all: true, without: TECH },
				{ name: 'dm7-add', draw: '.dm7-add' },
			],
		},
	],
}
