// An app's Addresses, version b (redesign/v7/views/domains7.js tabDomains7b,
// .dm7-* in redesign/v7/app.css). The dev seed has no own domain and no
// helper, so the app's map and its addresses answer here with the drawing's
// Telema: Web on www.telema.app (the main address) and its Stackstead address
// sending visitors there, Worker, postgresql-18, redis-8 and Files on
// Cloudflare R2, on apps-01. Parts carry real service names, as live (the
// drawing shows display names).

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
		name: 'postgresql-18',
		kind: 'database',
		role: 'database',
		port: 5432,
		public: false,
		reaches: [],
	},
	{ id: 'p-redis', name: 'redis-8', kind: 'database', role: 'cache', port: 6379, public: false, reaches: [] },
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
/** The role it was added with: "main" moves the main address to it, as the server does. */
let addedRole = 'redirect'
/** The record the server says a new domain needs (#858): an A record to apps-01 for a bare domain, else a CNAME to the Stackstead address. */
const RECORD = (host) =>
	/^[^.]+\.[^.]+$/.test(host)
		? { type: 'A', value: '203.0.113.24' }
		: { type: 'CNAME', value: 'telema.kraftysprouts.app' }
const ADDED = (host) => ({
	kind: 'own',
	id: 'd-new',
	host,
	record: RECORD(host),
	managed: false,
	role: addedRole,
	forceHttps: true,
	wwwRedirect: false,
	dns: { state: 'missing', records: [], fix: `Add an A record for ${host} pointing to 203.0.113.24.` },
	password: 'none',
	noPassword: false,
	removable: true,
	...opts.added,
})

/** A state's own answers: its addresses, whether the app has a password, and its parts. */
let opts = {}

async function routes(p) {
	added = null
	addedRole = 'redirect'
	opts = {}
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/projects\/[^/]+\/map/, async (r) => {
		const res = await r.fetch()
		const body = await res.json()
		await r.fulfill({
			response: res,
			json: {
				...body,
				environment: { ...(body.environment ?? { id: 'e', name: 'production' }), serverName: 'apps-01' },
				parts: opts.parts ?? PARTS,
			},
		})
	})
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/services\/p-web\/addresses/, (r) =>
		r.fulfill({
			json: {
				addresses: [
					...(opts.addresses ?? ADDRESSES).map((a) =>
						added && addedRole === 'main' && a.role === 'main'
							? { ...a, role: 'redirect', redirectsTo: added }
							: a,
					),
					...(added ? [ADDED(added)] : []),
				],
				appHasPassword: !!opts.appHasPassword,
			},
		}),
	)
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/services\/p-web\/domains$/, (r) => {
		const sent = r.request().postDataJSON()
		added = sent.host
		addedRole = sent.role ?? 'redirect'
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
	draw: `.dm7-in .dm7-a .kind, .dm7-pa, .dm7-in .dm7-a b, ${TEMP_HTTPS}`,
	live: '[data-v7="dm7-kind"], [data-v7="dm7-pa"], [data-v7="dm7-part"], [data-v7="dm7-https-temp"]',
}
/** The inside-the-server rows, in order (after the table's head), by part. */
const INSIDE = ['web', 'worker', 'pg', 'redis', 'files']
const inRow = (i) => ({
	draw: `.dm7-sec:last-child .dm7-table > .dm7-in:nth-child(${i + 2})`,
	live: `[data-v7="dm7-sec"]:last-of-type [data-v7="dm7-table"] > [data-v7="dm7-row"]:nth-child(${i + 2})`,
})
/** One element per inside row: what part it is, its name and its private address, each compared on its own. */
const perPart = INSIDE.flatMap((id, i) => {
	const r = inRow(i)
	return [
		{ name: `dm7-kind-${id}`, draw: `${r.draw} .kind`, live: `${r.live} [data-v7="dm7-kind"]` },
		{ name: `dm7-part-${id}`, draw: `${r.draw} .dm7-a b`, live: `${r.live} [data-v7="dm7-part"]` },
		...(id === 'worker' || id === 'files'
			? []
			: [{ name: `dm7-pa-${id}`, draw: `${r.draw} .dm7-pa`, live: `${r.live} [data-v7="dm7-pa"]` }]),
	]
})
const TECHED = 'a part says what it does; the drawing says its framework, which the server does not know'
const NAMED =
	"a part's private address is its service name on the server's network (web:3000); the drawing's sample names are made up (telema-web)"
const SERVICE =
	'live shows the service name (postgresql-18); the drawing shows a display name (PostgreSQL 18)'

const CNAMED =
	"a new domain's CNAME points at the app's Stackstead address, which always exists and follows the server (owner, 2026-12-03); the drawing points it at the main address of the moment"
/** Undrawn states of the block under a new domain (#858), placed in the drawn wait block by the V7 rules (#1039). */
const MANAGED =
	'the drawing has no domain in a Cloudflare zone Stackstead manages: the record line gives way to "Stackstead makes this record in Cloudflare."'
const ELSEWHERE =
	'the drawing has no domain pointing elsewhere: checking stops, the wait line turns to the warning tone and names where it points, and the record is the one to change'

const TEMPED =
	'the Stackstead address renews its certificate by itself and the server keeps no date for it, so it says "Renewed by itself", not days left'

/** The main address with some fields changed, then the Stackstead address. */
const mainWith = (over) => [{ ...ADDRESSES[0], ...over }, ADDRESSES[1]]
/** A third address that serves the app too, asking for the app's password (or not, on purpose). */
const SHOP = (noPassword) => ({
	...ADDRESSES[0],
	id: 'd-shop',
	host: 'shop.telema.app',
	role: 'serves',
	password: noPassword ? 'none' : 'app',
	noPassword,
	cert: { host: 'shop.telema.app', notAfter: later(58) },
})
/** An own address that sends visitors to the main one, public on purpose or not. */
const OLD = (noPassword) => ({
	...ADDRESSES[0],
	id: 'd-old',
	host: 'telema.app',
	role: 'redirect',
	redirectsTo: 'www.telema.app',
	password: 'none',
	noPassword,
	cert: { host: 'telema.app', notAfter: later(58) },
})
const MAIN = '.dm7-row.is-main'
const MAIN_LIVE = '[data-v7="dm7-row"][data-host="www.telema.app"]'
/** The drawing has no such state: its words differ from the nearest drawn one, by name. */
const UNDRAWN = (what) =>
	`the drawing has no ${what}; compared with the nearest drawn row, only its words differ`

export const addresses7 = {
	name: 'addresses',
	draw: '#/app/telema/domains',
	live: '/apps/telema/domains',
	now: () => NOW,
	routes,
	deliberate: {
		'dm7 @top':
			"the app's heading is v10's since #2046 step 4a (one pixel taller); this tab's own page follows v10 in step 4b",
		'dm7-kind-web @text': TECHED,
		'dm7-wait-cname @text': CNAMED,
		'dm7-rec-cname @text': CNAMED,
		'dm7-cmd-cname @text': CNAMED,
		'dm7-wait-managed @text': MANAGED,
		'dm7-wait-managed @icons': MANAGED,
		'dm7-wait-managed height': MANAGED,
		'dm7-wait-managed grid-template-columns': MANAGED,
		'dm7-rec-managed @text': MANAGED,
		'dm7-rec-managed height': MANAGED,
		'dm7-rec-managed grid-template-columns': MANAGED,
		'dm7-rec-managed @icons': MANAGED,
		'dm7-wait-elsewhere @text': ELSEWHERE,
		'dm7-wait-elsewhere @icons': ELSEWHERE,
		'dm7-a-elsewhere @icons': ELSEWHERE,
		'dm7-rec-elsewhere @text': ELSEWHERE,
		'dm7-line-elsewhere @text': ELSEWHERE,
		'dm7-line-elsewhere color': ELSEWHERE,
		'dm7-kind-worker @text': TECHED,
		'dm7-kind-pg @text': TECHED,
		'dm7-kind-redis @text': TECHED,
		'dm7-pa-web @text': NAMED,
		'dm7-pa-web width': NAMED,
		'dm7-pa-pg @text': NAMED,
		'dm7-pa-pg width': NAMED,
		'dm7-pa-redis @text': NAMED,
		'dm7-pa-redis width': NAMED,
		'dm7-part-pg @text': SERVICE,
		'dm7-part-pg width': SERVICE,
		'dm7-part-redis @text': SERVICE,
		'dm7-part-redis width': SERVICE,
		'dm7-https-temp @text': TEMPED,
		'menu @text': UNDRAWN('switch line in a menu'),
		'menu height': UNDRAWN('switch line in a menu'),
		'menu @icons': UNDRAWN('switch line in a menu (a globe and a switch)'),
		'menu width': UNDRAWN('switch line in a menu (the longer words)'),
		'menu-item @text': UNDRAWN('serving address with a password'),
		'menu-switch @text': UNDRAWN('switch line'),
		'menu-switch @icons': UNDRAWN('switch line (a globe and a switch)'),
		'menu-on @text': UNDRAWN(
			'menu for an own redirect address (the switch line and Remove under Serve the app here too)',
		),
		'menu-on height': UNDRAWN('menu for an own redirect address (three lines, the drawn one has one)'),
		'menu-on @icons': UNDRAWN('menu for an own redirect address (three lines, the drawn one has one)'),
		'menu-on-switch @text': UNDRAWN('switch line, already on, on a redirect address'),
		'menu-on-switch @icons': UNDRAWN('switch line, already on (a lock and a switch)'),
		'dm7-row-open @text': UNDRAWN('address public on purpose'),
		'dm7-row-open @icons': UNDRAWN('address public on purpose (a globe for the lock)'),
		'dm7-a-open @text': UNDRAWN('address public on purpose'),
		'dm7-a-open @icons': UNDRAWN('address public on purpose (a globe for the lock)'),
		'dm7-https-pending @text': UNDRAWN('certificate being issued'),
		'dm7-https-failed @text': UNDRAWN('failed certificate'),
		'dm7-https-failed height': UNDRAWN('failed certificate (its reason takes more lines)'),
		'dm7-https-failed color': UNDRAWN('failed certificate (the warning tone)'),
		'dm7-https-failed @icons': UNDRAWN('failed certificate (a warning mark)'),
		'dm7-dns-off @text': UNDRAWN('domain whose DNS points elsewhere'),
		'dm7-dns-off @icons': UNDRAWN('domain whose DNS points elsewhere'),
		'dm7-dns-off height': UNDRAWN('domain whose DNS points elsewhere (the server’s fix takes more lines)'),
		'dm7-dns-off color': UNDRAWN('domain whose DNS points elsewhere (the warning tone)'),
		'dm7-a-off @icons': UNDRAWN('domain whose DNS points elsewhere (the lock in the warning tone)'),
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
		{ name: 'dm7-acts', draw: '.dm7-acts', all: true },
		{ name: 'dm7-foot', draw: '.dm7-foot' },
		...perPart,
	],
	states: [
		{
			// The app has a password: the switch in a serving address's menu (off), and the row itself.
			name: 'password',
			routes: () => {
				opts = { appHasPassword: true, addresses: [...ADDRESSES, SHOP(false)] }
			},
			prepareDraw: (p) => p.click('.dm7-row:not(.is-main):not(.dm7-in) [data-act="menu"]'),
			prepareLive: (p) => p.click('[data-host="shop.telema.app"] button[aria-label="More"]'),
			elements: [
				{ name: 'menu', draw: '.dm7 .menu', numbers: UNDRAWN('switch line') },
				{ name: 'menu-item', draw: '.dm7 .menu button', live: '[data-v7="menu-item"][role="menuitem"]' },
				{
					name: 'menu-switch',
					draw: '.dm7 .menu button',
					live: '[data-v7="menu-item"][role="menuitemcheckbox"]',
				},
			],
		},
		{
			// A redirect address with the switch already on: its menu keeps the switch line (on), so it can be turned off.
			name: 'redirect-open',
			routes: () => {
				opts = { appHasPassword: true, addresses: [...ADDRESSES, OLD(true)] }
			},
			prepareDraw: (p) => p.click('.dm7-row:not(.is-main):not(.dm7-in) [data-act="menu"]'),
			prepareLive: (p) => p.click('[data-host="telema.app"] button[aria-label="More"]'),
			elements: [
				{ name: 'menu-on', draw: '.dm7 .menu', live: '[data-v7="menu"]', numbers: UNDRAWN('switch line') },
				{ name: 'menu-on-item', draw: '.dm7 .menu button', live: '[data-v7="menu-item"][role="menuitem"]' },
				{
					name: 'menu-on-switch',
					draw: '.dm7 .menu button',
					live: '[data-v7="menu-item"][role="menuitemcheckbox"]',
				},
			],
		},
		{
			// An address public on purpose: "No password, on purpose" and the globe, on its row.
			name: 'no-password',
			routes: () => {
				opts = { appHasPassword: true, addresses: [...ADDRESSES, SHOP(true)] }
			},
			elements: [
				{
					name: 'dm7-row-open',
					draw: '.dm7-row:not(.is-main):not(.dm7-in)',
					live: '[data-host="shop.telema.app"]',
				},
				{
					name: 'dm7-a-open',
					draw: '.dm7-row:not(.is-main):not(.dm7-in) .dm7-a',
					live: '[data-host="shop.telema.app"] [data-v7="dm7-a"]',
				},
			],
		},
		{
			// A certificate being issued: quiet words.
			name: 'cert-pending',
			routes: () => {
				opts = { addresses: mainWith({ cert: undefined }) }
			},
			elements: [
				{
					name: 'dm7-https-pending',
					draw: `${MAIN} > .dm7-c:nth-child(3)`,
					live: `${MAIN_LIVE} [data-v7="dm7-https"]`,
				},
			],
		},
		{
			// A certificate that failed: the warning tone and its reason.
			name: 'cert-failed',
			routes: () => {
				opts = {
					addresses: mainWith({
						cert: {
							host: 'www.telema.app',
							notAfter: later(3),
							lastError: 'too many certificates for this domain this week',
						},
					}),
				}
			},
			elements: [
				{
					name: 'dm7-https-failed',
					draw: `${MAIN} > .dm7-c:nth-child(3)`,
					live: `${MAIN_LIVE} [data-v7="dm7-https"]`,
				},
			],
		},
		{
			// An own domain whose DNS does not point here: the warning lock and the server's fix.
			name: 'dns-elsewhere',
			routes: () => {
				opts = {
					addresses: mainWith({
						cert: undefined,
						dns: {
							state: 'elsewhere',
							records: ['198.51.100.7'],
							fix: 'www.telema.app points to 198.51.100.7, not this server.',
						},
					}),
				}
			},
			elements: [
				{
					name: 'dm7-dns-off',
					draw: `${MAIN} > .dm7-c:nth-child(4)`,
					live: `${MAIN_LIVE} > [data-v7="dm7-c"]`,
				},
				{ name: 'dm7-a-off', draw: `${MAIN} .dm7-a`, live: `${MAIN_LIVE} [data-v7="dm7-a"]` },
			],
		},
		{
			// An app with no part on the internet.
			name: 'empty',
			routes: () => {
				opts = { parts: PARTS.map((x) => ({ ...x, public: false })), addresses: [] }
			},
			prepareDraw: (p) =>
				p.evaluate(() => {
					for (const x of appOf('telema').parts) x.public = false
					render()
				}),
			elements: [{ name: 'dm7-empty', draw: '.dm7-empty' }],
		},
		{
			// Another inside-the-server list: Worker listens on a port, and Web reaches it.
			name: 'inside',
			routes: () => {
				opts = {
					parts: PARTS.map((x) =>
						x.id === 'p-worker'
							? { ...x, port: 8080 }
							: x.id === 'p-web'
								? { ...x, reaches: [...x.reaches, 'p-worker'] }
								: x,
					),
				}
			},
			prepareDraw: (p) =>
				p.evaluate(() => {
					const a = appOf('telema')
					a.parts.find((x) => x.id === 'worker').port = 8080
					a.parts.find((x) => x.id === 'web').reaches.push('worker')
					render()
				}),
			elements: [
				{
					name: 'dm7-table',
					draw: '.dm7-sec:last-child .dm7-table',
					live: '[data-v7="dm7-sec"]:last-of-type [data-v7="dm7-table"]',
					without: TECH,
				},
				{
					name: 'dm7-row',
					draw: '.dm7-in.dm7-row',
					live: '[data-v7="dm7-sec"]:last-of-type [data-v7="dm7-row"]',
					all: true,
					without: TECH,
				},
			],
		},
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
				{ name: 'dm7-wait-cname', draw: '.dm7-wait', live: '[data-v7="dm7-wait"]' },
				{ name: 'dm7-rec-cname', draw: '.dm7-rec', live: '[data-v7="dm7-rec"]' },
				{ name: 'dm7-cmd-cname', draw: '.dm7-rec .cmd', live: '[data-v7="dm7-cmd"]' },
			],
		},
		{
			// #858: made the main address, its record still points at the address that reaches the app now.
			name: 'checking-main',
			prepareDraw: async (p) => {
				await p.fill('#newdom', 'shop.example.com')
				await p.check('#dom7-main')
				await p.click('[data-act="dom7Add"]')
				await p.waitForTimeout(300)
			},
			prepareLive: async (p) => {
				await p.getByRole('textbox', { name: 'Add a domain' }).fill('shop.example.com')
				await p.getByRole('checkbox', { name: 'Make it the main address' }).check()
				await p.getByRole('button', { name: 'Add', exact: true }).click()
				await p.waitForTimeout(800)
			},
			elements: [
				{ name: 'dm7-wait-cname', draw: '.dm7-wait', live: '[data-v7="dm7-wait"]' },
				{ name: 'dm7-cmd-cname', draw: '.dm7-rec .cmd', live: '[data-v7="dm7-cmd"]' },
			],
		},
		{
			// #858: a bare domain takes an A record to the server.
			name: 'checking-apex',
			prepareDraw: async (p) => {
				await p.fill('#newdom', 'telema.dev')
				await p.click('[data-act="dom7Add"]')
				await p.waitForTimeout(300)
			},
			prepareLive: async (p) => {
				await p.getByRole('textbox', { name: 'Add a domain' }).fill('telema.dev')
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
			// #858: in a Cloudflare zone Stackstead manages, no record to add.
			name: 'checking-managed',
			prepareDraw: async (p) => {
				await p.fill('#newdom', 'shop.example.com')
				await p.click('[data-act="dom7Add"]')
				await p.waitForTimeout(300)
			},
			prepareLive: async (p) => {
				opts.added = { managed: true }
				await p.getByRole('textbox', { name: 'Add a domain' }).fill('shop.example.com')
				await p.getByRole('button', { name: 'Add', exact: true }).click()
				await p.waitForTimeout(800)
			},
			elements: [
				{ name: 'dm7-wait-managed', draw: '.dm7-wait', live: '[data-v7="dm7-wait"]' },
				{ name: 'dm7-rec-managed', draw: '.dm7-rec', live: '[data-v7="dm7-rec"]' },
			],
		},
		{
			// #858: a domain pointing elsewhere stops the checking and says where it points.
			name: 'checking-elsewhere',
			prepareDraw: async (p) => {
				await p.fill('#newdom', 'telema.dev')
				await p.click('[data-act="dom7Add"]')
				await p.waitForTimeout(300)
			},
			prepareLive: async (p) => {
				opts.added = {
					dns: { state: 'elsewhere', records: ['198.51.100.4'], elsewhere: ['198.51.100.4'], fix: '' },
				}
				await p.getByRole('textbox', { name: 'Add a domain' }).fill('telema.dev')
				await p.getByRole('button', { name: 'Add', exact: true }).click()
				await p.waitForTimeout(800)
			},
			elements: [
				{ name: 'dm7-wait-elsewhere', draw: '.dm7-wait', live: '[data-v7="dm7-wait"]' },
				{ name: 'dm7-a-elsewhere', draw: '.dm7-wait .dm7-a', live: '[data-v7="dm7-wait"] [data-v7="dm7-a"]' },
				{ name: 'dm7-rec-elsewhere', draw: '.dm7-rec', live: '[data-v7="dm7-rec"]' },
				{ name: 'dm7-cmd', draw: '.dm7-rec .cmd' },
				{ name: 'dm7-line-elsewhere', draw: '.dm7-rec > p.small', live: '[data-v7="dm7-line"]' },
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
