// The screens compare.mjs knows: the live address, the drawing's address,
// what to wait for, and pairs of elements to measure against each other
// ([what it is, the live selector, the drawing's selector]).

/**
 * The screens still keyed to the v6 drawing: their `v6` address and their
 * selector pairs name v6 pages and classes, so against redesign/v7 they find
 * nothing and "measure" nothing (#1508 item 7). compare.mjs refuses them under
 * --v7 until their selectors are rewritten for v7; when one is, take it off this
 * list. Every other screen is for v7 and needs --v7.
 */
export const V6_KEYED = [
	'overview',
	'add-app',
	'app-deployments',
	'app-environments',
	'app-metrics',
	'app-logs',
	'app-overview-2',
	'app-logs-2',
	'app-terminal',
	'app-variables',
	'app-variables-2',
	'app-domains',
	'app-settings',
	'app-way',
	'source-panel',
	'home',
	'apps',
	'deployments',
	'servers',
	'server',
	'add-server',
	'backups',
	'alerts',
	'addresses',
	'activity',
	'settings',
	'restore',
	'moves',
	'move',
	'gh-made',
	'gh-added',
	'gh-waiting',
	'gh-failed',
	'signin',
	'forgot',
	'app-deployments-2',
	'changes-waiting',
	'changes-review',
	'changes-running',
	'changes-never',
	'changes-deploying',
	'deploy',
]

/**
 * The screens valid under either drawing: the same page and the same selectors
 * in redesign/v6 and redesign/v7, so they run with or without --v7.
 */
export const BOTH_DRAWINGS = ['notfound']

/**
 * What is wrong with running screen `name` against the v6 or the v7 drawing,
 * in words, or '' when it is the right pairing.
 */
export function drawingProblem(name, v7) {
	if (BOTH_DRAWINGS.includes(name)) return ''
	const old = V6_KEYED.includes(name)
	if (v7 && old)
		return `${name} is still keyed to the v6 drawing: its selectors name v6 pages and find nothing in v7. Rewrite its pairs for v7, then take it off V6_KEYED in screens.mjs (#1508 item 7).`
	if (!v7 && !old) return `${name} is for the v7 drawing: run it with --v7.`
	return ''
}

export const SCREENS = {
	overview: {
		live: '/w1/apps/teme',
		v6: '#/app/teme',
		liveReady: 'h1',
		pairs: [
			['app name', 'main h1', '.app-head h1'],
			['meta line', 'main header h1 + div', '.app-meta'],
			['tab', 'nav[aria-label="App sections"] a[aria-current="page"]', '.tabs a.on'],
			['Deploy button', 'main header button:has(svg.lucide-rocket)', '.app-head .btn:not(.ghost):not(.icon)'],
			['section heading', 'main section h2', '.cols .h2'],
			['sizes link', 'main section a[href$="/settings"]', '.cols .more-link'],
			['side label', 'aside p.text-note', '.side-col .lbl'],
			['side value', 'aside p.font-medium', '.side-col .val'],
		],
	},
}

SCREENS['add-app'] = {
	live: '/w1/new/app',
	v6: '#/new/app',
	// Both pick SISE and wait for its reading.
	liveSteps: async (page) => {
		await page.getByLabel('Repository').fill('sise')
		await page.getByRole('button', { name: /SISE/ }).first().click()
		await page.waitForTimeout(1500)
	},
	v6Steps: async (page) => {
		await page.click('[data-act="pickRepo"][data-a="sise"]')
		await page.waitForTimeout(6000)
	},
	pairs: [
		['title', 'main h1', '.page h1'],
		['section heading', 'main h2', '.page .h2'],
		['deploy button', 'main button:has(svg.lucide-rocket)', '.btn.primary:has(.i)'],
	],
}

/** One of an app's tabs, as Teme: the live address and the drawing's. */
const tab = (t, pairs = []) => ({
	live: `/w1/apps/teme/${t}`,
	v6: `#/app/teme/${t}`,
	liveReady: 'h1',
	pairs: [['section heading', 'main section h2', '.tab-body .h2'], ...pairs],
})
SCREENS['app-deployments'] = tab('deployments')
SCREENS['app-environments'] = tab('environments')
SCREENS['app-metrics'] = tab('metrics')
SCREENS['app-logs'] = tab('logs')
// #906: the parts map in lanes; the drawing opens at overview-2.
SCREENS['app-overview-2'] = {
	live: '/w1/apps/teme',
	v6: '#/app/teme/overview-2',
	liveReady: 'h1',
	pairs: [
		['map group', 'main [role="group"][aria-label*="parts and what reaches"]', '.m2map'],
		[
			'lane title',
			'main [role="group"][aria-label*="parts and what reaches"] span.text-tag',
			'.m2lane > .lbl',
		],
		['node', 'main [role="group"][aria-label*="parts and what reaches"] button', '.m2map .node'],
	],
}
// #904: one layout for every view (Every part and each part); the drawing opens at logs-2.
SCREENS['app-logs-2'] = {
	live: '/w1/apps/teme/logs',
	v6: '#/app/teme/logs-2',
	liveReady: 'main h1',
	pairs: [
		['time choice', 'main select[aria-label="When"]', '.l2bar select'],
		['level chip', 'main fieldset button', '.l2chip'],
		['toolbar toggle', 'main button[aria-pressed]', '.l2tools .btn'],
		['stream line', 'main [role="log"] > div', '.l2line'],
	],
}
SCREENS['app-terminal'] = tab('terminal')
SCREENS['app-variables'] = tab('variables')
// #900: one Variables list, each variable once, with the part picker (vars2.js).
SCREENS['app-variables-2'] = { ...tab('variables'), v6: '#/app/teme/variables-2' }
SCREENS['app-domains'] = tab('domains')
SCREENS['app-settings'] = tab('settings')
SCREENS['app-way'] = tab('way')

/** The "Where app comes from" panel, opened from Settings, Code & build (#885). */
SCREENS['source-panel'] = {
	live: '/w1/apps/teme/settings?sec=code',
	v6: '#/app/teme/settings',
	liveReady: 'h1',
	liveSteps: async (page) => {
		await page.getByRole('button', { name: 'Change Comes from' }).click()
		await page.waitForTimeout(800)
	},
	pairs: [
		['section heading', 'main section h2', '.tab-body .h2'],
		['sheet title', '[role="dialog"] h2', '.tab-body .h2'],
	],
}

SCREENS.home = {
	live: '/w1',
	v6: '#/',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS.apps = {
	live: '/w1/apps',
	v6: '#/apps',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['first row', 'main li a, main a[href*="/apps/"]', '.line'],
	],
}

SCREENS.deployments = {
	live: '/w1/deployments',
	v6: '#/deployments',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS.servers = {
	live: '/w1/servers',
	v6: '#/servers',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS.server = {
	live: '/w1/servers/apps-01',
	v6: '#/server/apps-01',
	liveReady: 'h1',
	// Kept on purpose (each needs the owner's OK):
	//  - the header's text block is as wide as its content: the drawing's helper line lists five checks,
	//    the fixtures' server reports fewer, so the three header lines differ in width only;
	//  - the tile holds an icon and no text, so its font properties cannot show;
	//  - the facts strip has the cells the API can fill (no Provider, no System line without an OS),
	//    so its height and column widths differ.
	allow: [
		'name.width',
		'meta.width',
		'helper checks.width',
		'tile.fontSize',
		'tile.fontWeight',
		'tile.lineHeight',
		'tile.letterSpacing',
		'facts strip.height',
		'facts strip.gridTemplateColumns',
		'fact name.width',
	],
	_pairs: [
		['title', 'main h1', '.h1'],
		['tab', 'nav a[aria-current="page"]', '.tabs a.on'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS['add-server'] = {
	live: '/w1/new/server',
	v6: '#/new/server',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS.backups = {
	live: '/w1/backups',
	v6: '#/backups',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS.alerts = {
	live: '/w1/alerts',
	v6: '#/alerts',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS.addresses = {
	live: '/w1/addresses',
	v6: '#/addresses',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS.activity = {
	live: '/w1/activity',
	v6: '#/activity',
	liveReady: 'h1',
	pairs: [['title', 'main h1', '.h1']],
}

SCREENS.settings = {
	live: '/w1/settings',
	v6: '#/settings',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.sset .h2'],
	],
}

SCREENS.restore = {
	live: '/w1/backups/restores/r1',
	v6: '#/restore/teme',
	liveReady: 'h1',
	v6Steps: async (page) => {
		await page.waitForTimeout(6500)
	},
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.sec .h2'],
	],
}

SCREENS.moves = {
	live: '/w1/imports',
	v6: '#/moves',
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS.move = {
	live: '/w1/imports/mv1',
	v6: '#/move/happy',
	liveReady: 'h1',
	pairs: [['title', 'main h1', '.h1']],
}

// Back from GitHub, its four endings.
for (const [name, step, end] of [
	['gh-made', 'created', 'made'],
	['gh-added', 'installed', 'added'],
	['gh-waiting', 'requested', 'waiting'],
	['gh-failed', 'failed', 'failed'],
])
	SCREENS[name] = {
		live: `/github?step=${step}&ws=w1`,
		v6: `#/github/${end}`,
		liveReady: 'h1',
		pairs: [
			['title', 'main h1', '.page h1, main h1.h1, h1.h1'],
			['lead', 'main header p', 'header .lead'],
			['ending box', 'main [role="status"], main [role="alert"]', '.sugg'],
			[
				'ending title',
				'main [role="status"] p.font-semibold, main [role="alert"] p.font-semibold',
				'.sugg b',
			],
			['section heading', 'main h2', '.sec .h2'],
			['first button', 'main .grid a[class*="bg-"], main .grid button', '.btn.primary'],
		],
	}

// Getting in: signed out, with mail on (so Forgot is a link). The drawing's
// pages sit in an overlay over the dashboard; GI scopes to it.
const GI = 'div[style*="z-index: 60"] '
const signedOut = (method, path) => {
	if (path === '/api/v1/me') return { status: 401, body: { error: 'Sign in first.', code: 'unauthorized' } }
	if (path === '/api/v1/setup/status') return { body: { needed: false, forgot: true } }
}
SCREENS.signin = {
	live: '/signin',
	v6: '#/signin',
	answer: signedOut,
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', GI + 'h1.h1'],
		['lead', 'main h1 + p', GI + 'h1.h1 + p'],
		['email field', 'input#email', GI + 'input.input'],
		['field label', 'label[for="email"]', GI + 'p.lbl'],
		['Sign in button', 'button[type="submit"]', GI + 'button.btn.primary'],
		['forgot link', 'main a[href^="/forgot"]', GI + 'a.link[href="#/forgot"]'],
		['product name', 'main span.font-semibold', GI + 'b'],
	],
}
SCREENS.forgot = {
	live: '/forgot',
	v6: '#/forgot',
	answer: signedOut,
	liveReady: 'h1',
	pairs: [
		['title', 'main h1', GI + 'h1.h1'],
		['email field', 'input#email', GI + 'input.input'],
		['button', 'button[type="submit"]', GI + 'button.btn.primary'],
		['back link', 'main a[href="/signin"]', GI + 'a.link[href="#/signin"]'],
	],
}

// The second version of an app's Deployments (redesign/v6/views/deploys2.js, #901).
SCREENS['app-deployments-2'] = { ...tab('deployments'), v6: '#/app/telema/deployments-2' }

// #951: the changes-waiting bar and its Review; the drawing opens at changes-2 and steps
// through its states with the links on top (data-act="c2State").
/** Staged changes of Teme, as the live page's API gives them. */
const CHANGES = [
	{
		id: 's1',
		kind: 'settings',
		serviceId: 's-web',
		serviceName: 'web',
		target: 'Memory',
		change: 'changed',
		before: '512 MB',
		after: '768 MB',
	},
	{
		id: 'v1',
		kind: 'variable',
		serviceId: null,
		target: 'S3_BUCKET',
		change: 'changed',
		before: 'telema-local',
		after: 'telema-files',
	},
	{
		id: 'v2',
		kind: 'variable',
		serviceId: 's-cron',
		serviceName: 'ofelia',
		target: 'TELEMA_PROCESS',
		change: 'added',
		before: '',
		after: 'worker',
	},
]
const NEW_PARTS = ['s-web', 's-cron', 's-pg', 's-pg2', 's-cache'].map((id) => ({
	id: `service:${id}`,
	kind: 'service',
	serviceId: id,
	serviceName: id,
	target: id,
	change: 'added',
}))
/** The answers a state needs: the staged list, and optionally a deploy that runs. */
const changesAnswer =
	(changes, { running = false, follow = false } = {}) =>
	(method, path) => {
		if (method === 'GET' && /environments\/e-teme\/staged/.test(path)) return { body: { changes } }
		if (method === 'GET' && /deploy-check$/.test(path)) return { body: { problems: [] } }
		if (method === 'POST' && /environments\/e-teme\/deploy$/.test(path))
			return { body: { deployId: 'dep-new', deploymentIds: ['d-new'] } }
		if (method === 'GET' && /environments\/e-teme\/deploys/.test(path) && follow)
			return {
				body: [
					{
						id: 'dep-new',
						deploymentIds: ['d-new'],
						state: 'running',
						parts: [
							{ serviceId: 's-web', name: 'web', kind: 'app', deploymentId: 'd-new', state: 'starting' },
							{ serviceId: 's-cron', name: 'ofelia', kind: 'app', deploymentId: 'd-n2', state: 'waiting' },
						],
					},
				],
			}
		if (method === 'GET' && running && /workspaces\/w1\/deployments$/.test(path))
			return {
				body: {
					deployments: [
						{
							id: 'd-run',
							serviceIds: ['s-web'],
							serviceNames: ['web'],
							projectId: 'p-teme',
							environmentId: 'e-teme',
							status: 'running',
							tag: '91ab77e',
							trigger: 'dashboard',
							startedBy: 'you',
							createdAt: new Date().toISOString(),
						},
					],
				},
			}
	}
const changesScreen = (state, extra = {}) => ({
	live: '/w1/apps/teme',
	v6: '#/app/telema/changes-2',
	liveReady: 'h1',
	pairs: [
		['bar', '[role="status"][aria-label]', '.c2bar'],
		['bar words', '[role="status"][aria-label] b', '.c2bar .w b'],
	],
	v6Steps: async (page) => {
		await page.click(`[data-act="c2State"][data-a="${state}"]`)
		await page.waitForTimeout(500)
	},
	...extra,
})
SCREENS['changes-waiting'] = changesScreen('waiting', { answer: changesAnswer(CHANGES) })
SCREENS['changes-review'] = changesScreen('review', {
	answer: changesAnswer(CHANGES),
	pairs: [['sheet title', '[role="dialog"] h2', '.c2sheet .hd b']],
	liveSteps: async (page) => {
		await page.getByRole('button', { name: 'Review' }).click()
		await page.waitForTimeout(900)
	},
})
SCREENS['changes-running'] = changesScreen('running', { answer: changesAnswer(CHANGES, { running: true }) })
SCREENS['changes-never'] = changesScreen('never', { answer: changesAnswer(NEW_PARTS) })
SCREENS['changes-deploying'] = changesScreen('waiting', {
	answer: changesAnswer(CHANGES, { follow: true }),
	// On a phone Deploy is inside Review, in both.
	liveSteps: async (page) => {
		const narrow = page.viewportSize().width < 500
		if (narrow) await page.getByRole('button', { name: 'Review' }).click()
		const where = narrow ? page.getByRole('dialog') : page.getByRole('status')
		await where.getByRole('button', { name: 'Deploy', exact: true }).click()
		await page.waitForTimeout(1200)
	},
	v6Steps: async (page) => {
		if (page.viewportSize().width < 500) await page.click('[data-act="c2Review"]')
		await page.click('[data-act="c2Deploy"]')
		await page.waitForTimeout(800)
	},
})

// V7 (#1039): Home against redesign/v7 views/home7.js. Run with --v7 --strict.
// `allow` lists the differences kept on purpose, each as "element.property".
SCREENS.home7 = {
	live: '/w1',
	v6: '#/',
	liveReady: 'h1',
	pairs: [
		['sentence', 'main h1', '.h7-say'],
		['lead', 'main header p', '.h7 .lead'],
		['strip', 'main [data-tone]', '.h7-strips .v7c-alert'],
		['strip title', 'main [data-tone] h3', '.v7c-alert .prob .t'],
		['strip cause', 'main [data-tone] p', '.v7c-alert .prob .c'],
		['strip fix', 'main [data-tone] > div > div:last-child', '.v7c-alert .prob .acts'],
		// The fix in place (#850): "Give it", the sizes (the current one, the suggested one marked), Apply and restart.
		[
			'fix label',
			'main [data-tone] > div > div:last-child > span:first-child',
			'.v7c-alert .prob .acts > .small',
			{ text: true },
		],
		['fix sizes', 'main [data-tone] [role="radiogroup"]', '.v7c-alert .prob .acts .seg'],
		['fix size', 'main [data-tone] [role="radio"]', '.v7c-alert .prob .acts .seg button'],
		[
			'fix sizes words',
			'main [data-tone] [role="radio"]',
			'.v7c-alert .prob .acts .seg button',
			{ each: true },
		],
		[
			'fix suggested',
			'main [data-tone] [role="radio"] > span',
			'.v7c-alert .prob .acts .seg .tag',
			{ text: true },
		],
		[
			'fix apply',
			'main [data-tone] > div > div:last-child > button:not([role])',
			'.v7c-alert .prob .acts .btn.primary',
			{ text: true },
		],
		// The build fix, the second strip: its strip, its button with the refresh icon, and See the log.
		['build strip', 'main [data-tone] @1', '.h7-strips .v7c-alert:nth-child(2)'],
		[
			'build fix button',
			'main [data-tone] > div > div:last-child > button:not([role]) @2',
			'.h7-strips .v7c-alert:nth-child(2) .acts .btn.primary',
			{ text: true },
		],
		[
			'build fix icon',
			'main [data-tone] > div > div:last-child > button:not([role]) svg @1',
			'.h7-strips .v7c-alert:nth-child(2) .acts .btn.primary svg',
		],
		[
			'build fix log',
			'main [data-tone] > div > div:last-child > a @0',
			'.h7-strips .v7c-alert:nth-child(2) .acts a.btn',
			{ text: true },
		],
		['empty server note', 'main div.bg-side', '.e7o'],
		['empty server note text', 'main div.bg-side > p', '.e7o p'],
		['range switch', '[aria-label="Time range"]', '.v7c-how .seg'],
		['range choice', '[aria-label="Time range"] button', '.v7c-how .seg button'],
		['chart heading', 'main section[aria-label="How everything is doing"] h2', '.v7c-how .h2'],
		['chart card', 'figure', '.v7c-card'],
		['card name', 'figure > p:first-child', '.v7c-card .k'],
		['card number', 'figure > p:nth-child(2)', '.v7c-card .v'],
		['card comparison', 'figure > p:nth-child(3)', '.v7c-d'],
		['where heading', 'main section[aria-label="Where everything runs"] h2', '.v7c-grid .sec-h .h2'],
		[
			'where heading row',
			'main section[aria-label="Where everything runs"] > div > div',
			'.v7c-grid .sec-h .h2',
		],
		['server row', 'main section[aria-label="Where everything runs"] a[href*="/servers/"]', '.host-name'],
		['now heading', 'main section[aria-label="Now"] h2', '.v7-side .h2'],
		['moment', 'main section[aria-label="Now"] li', '.v7-time li'],
		['facts strip', 'dl[aria-label="And the rest"]', '.v7c-facts'],
		['fact name', 'dl[aria-label="And the rest"] dt', '.v7c-facts dt'],
		['fact value', 'dl[aria-label="And the rest"] dd', '.v7c-facts dd'],
	],
	// Kept on purpose, each needing the owner's OK:
	//  - the time column of Now follows the sample times the drawing and the fixtures each hold.
	allow: [
		// The drawing's sample problem is the memory fix with a size picker; the fixtures' is another
		// alert with one button. The strip's type, spacing and corners are identical.
		'strip.height',
		'strip title.width',
		'strip cause.width',
		'strip cause.height',
		'strip fix.width',
		'moment.gridTemplateColumns',
		// The drawing's h2 holds the count and the hint; the page's Section puts them beside the h2.
		// The row (next pair) matches it in size and layout, the h2 in type.
		'where heading.width',
		'where heading row.fontSize',
		'where heading row.fontWeight',
		'where heading row.lineHeight',
		'where heading row.letterSpacing',
	],
}

// V7 (#1039): one server's Overview against redesign/v7 views/servers7.js.
SCREENS.server7 = {
	live: '/w1/servers/apps-01',
	v6: '#/server/apps-01',
	liveReady: 'h1',
	pairs: [
		['name', 'main h1', '.app-id .h1', { text: true }],
		['state word', 'main h1 > span', '.app-id .h1 .st, .app-id .h1 .state', { text: true }],
		['tile', 'main header .hue-tile', '.app-id .mono-tile.lg'],
		['meta', 'main header h1 + p', '.app-meta', { text: true }],
		['helper checks', 'main header h1 + p + p', '.sv7-parts', { text: true }],
		// Logs is a tab the drawing lacks: the helper's own log (#880), placed by the V7 rules (#1039).
		[
			'tabs',
			'nav[aria-label="Server sections"]',
			'.tabs',
			{
				text: true,
				same: [
					{
						live: 'OverviewLogsTerminalSettings',
						drawing: 'OverviewTerminalSettings',
						why: 'Logs added by the V7 rules (#880, #1039)',
					},
				],
			},
		],
		['current tab', 'nav[aria-label="Server sections"] a[aria-current="page"]', '.tabs a.on', { text: true }],
		['chart heading', 'main section[aria-label="How it is doing"] h2', '.v7c-how .h2', { text: true }],
		['chart card', 'main figure', '.v7c-card'],
		['card name', 'main figure > p:nth-child(1)', '.v7c-card .k', { text: true }],
		['card number', 'main figure > p:nth-child(2)', '.v7c-card .v', { text: true }],
		['card words', 'main figure > p:nth-child(3)', '.v7c-card .v7c-d', { text: true }],
		['runs heading', 'main section[aria-label="What runs here"] h2', '.v7c-grid .sec-h .h2', { text: true }],
		[
			'add an app',
			'main section[aria-label="What runs here"] a[href$="/new/app"]',
			'.v7c-grid .sec-h .btn',
			{ text: true },
		],
		['table', 'main div.overflow-x-auto', '.tb7'],
		['table header', 'main thead tr', '.tb7-h', { text: true }],
		['table row', 'main tbody tr', '.tb7-r'],
		[
			'disk heading',
			'main section[aria-label="What fills the disk"] h2',
			'.v7-side .sec-h .h2',
			{ text: true },
		],
		[
			'clear',
			'main section[aria-label="What fills the disk"] button',
			'.v7-side .sec-h .btn',
			{ text: true },
		],
		// The memory sentence under the table: placed by the V7 rules (#1039), it adds what Stackstead
		// itself uses (#781), so its words differ from the drawing's on purpose (allowed below).
		[
			'memory sentence',
			'main section[aria-label="What runs here"] p.text-note',
			'.v7c-grid .small.muted',
			{ text: true },
		],
		['disk bar', '[data-v7="sv7-disk"]', '.sv7-disk'],
		['disk legend', '[data-v7="sv7-legend"]', '.sv7-legend'],
		['disk legend row', '[data-v7="sv7-legend"] li', '.sv7-legend li', { text: true }],
		['disk note', '[data-v7="sv7-legend"] + p', '.v7-side .sec-h ~ p.small', { text: true }],
		['facts strip', 'dl[aria-label^="What apps-01 is"]', '.v7c-facts'],
		['fact name', 'dl[aria-label^="What apps-01 is"] dt', '.v7c-facts dt', { text: true }],
		// Under System: when security updates install (#863), as servers7.js writes it.
		[
			'system note',
			'dl[aria-label^="What apps-01 is"] [data-v7="v7c-fact-n"] @1',
			'.v7c-facts dd.n @2',
			{ text: true },
		],
	],
	// Kept on purpose (each needs the owner's OK):
	//  - the tile holds an icon and no text, so its font properties cannot show;
	//  - the sample server differs from the drawing's (its apps, its numbers, its helper's checks, its
	//    version), so the words and the widths and heights that follow them differ;
	//  - the Move to menu and a provider and region are left out, not built: the header and facts strip
	//    have fewer parts than drawn. What fills the disk is built (#845) beside What runs here.
	//  - the memory sentence adds "N MB for Stackstead itself" (#781), placed by the V7 rules (#1039): its
	//    words differ, and at 1536 it runs to a second line.
	allow: [
		'memory sentence.text',
		'1536:memory sentence.height',
		'name.width',
		'meta.width',
		'meta.text',
		'helper checks.width',
		'helper checks.text',
		'tile.fontSize',
		'tile.fontWeight',
		'tile.lineHeight',
		'tile.letterSpacing',
		'runs heading.text',
		'card number.text',
		'card words.text',
		'table.width',
		'table.height',
		'table header.width',
		'table header.gridTemplateColumns',
		'table row.width',
		'table row.gridTemplateColumns',
		'table row.height',
		'facts strip.height',
		'facts strip.gridTemplateColumns',
		'fact name.width',
		'fact name.text',
		// The note's width and height follow its cell, whose width differs with the strip (above); the words are the same.
		'system note.width',
		'system note.height',
	],
}

// V7 (#1039): the control server's Overview against redesign/v7 views/servers7.js (ctl7Overview).
SCREENS.control7 = {
	live: '/w1/control',
	v6: '#/server/control-01',
	liveReady: 'h1',
	pairs: [
		['name', 'main h1', '.app-id .h1', { text: true }],
		['state word', 'main h1 > span', '.app-id .h1 .st, .app-id .h1 .state', { text: true }],
		['tile', 'main header > div > span', '.app-id .logo'],
		['meta', 'main header h1 + p', '.app-meta', { text: true }],
		['status line', 'main header h1 + p + p', '.sv7-parts', { text: true }],
		['update button', 'main header button:last-child', '.app-head .btn.primary', { text: true }],
		['tabs', 'nav[aria-label="Control server sections"]', '.tabs', { text: true }],
		['update strip', 'main section.bg-brand-soft', '.sv7-upd'],
		['update title', 'main section.bg-brand-soft p.font-semibold', '.sv7-upd .t', { text: true }],
		['update words', 'main section.bg-brand-soft p.font-semibold + p', '.sv7-upd .c', { text: true }],
		['what changes', 'main section.bg-brand-soft button:first-of-type', '.sv7-upd .btn.ai', { text: true }],
		['update now', 'main section.bg-brand-soft button:last-of-type', '.sv7-upd .btn.primary', { text: true }],
		[
			'servers heading',
			'main section[aria-label="Servers it looks after"] h2',
			'.v7c > section:not(.sv7-upd):not(.v7c-how):not(.v7c-made) .sec-h .h2',
			{ text: true },
		],
		['chart heading', 'main section[aria-label="How it is doing"] h2', '.v7c-how .h2', { text: true }],
		['range switch', 'main section[aria-label="How it is doing"] [role="radiogroup"]', '.v7c-how .seg'],
		['chart card', 'main figure', '.v7c-card'],
		['card name', 'main figure > p:nth-child(1)', '.v7c-card .k', { text: true }],
		['card number', 'main figure > p:nth-child(2)', '.v7c-card .v', { text: true }],
		['card words', 'main figure > p:nth-child(3)', '.v7c-card .v7c-d', { text: true }],
		['every card name', 'main figure > p:nth-child(1)', '.v7c-card .k', { each: true }],
		[
			'every card words',
			'main figure > p:nth-child(3)',
			'.v7c-card .v7c-d',
			{
				each: true,
				same: [
					{
						live: 'Not filling',
						drawing: 'Full in months',
						why: "the Disk card's words follow the sample's fill rate: the fixture's disk is not filling",
					},
				],
			},
		],
		['servers table', 'main div.overflow-x-auto', '.tb7'],
		['servers header', 'main thead tr', '.tb7-h', { text: true }],
		['servers row', 'main tbody tr', '.tb7-r'],
		['facts strip', 'dl[aria-label="What the control server is"]', '.v7c-facts'],
		['fact name', 'dl[aria-label="What the control server is"] dt', '.v7c-facts dt', { text: true }],
		['fact value', 'dl[aria-label="What the control server is"] dd', '.v7c-facts dd'],
	],
	// Kept on purpose (each needs the owner's OK):
	//  - the tile holds a mark, no text;
	//  - the sample data differs from the drawing's (its version, its five-part status line, its release
	//    note), so the words and the widths that follow them differ;
	//  - the control server reports no provider, region, address, Docker or firewall, and has no Terminal
	//    and no database size or machine: left out, not built, so the status line, tabs, rows and facts strip
	//    have fewer parts than drawn;
	//  - the drawing's CPU figure moves on a timer, so the first card's number differs at each look (#827).
	allow: [
		'card number.text',
		'tile.fontSize',
		'tile.fontWeight',
		'tile.lineHeight',
		'tile.letterSpacing',
		'name.width',
		'meta.width',
		'meta.text',
		'status line.width',
		'status line.text',
		'update button.width',
		'update button.text',
		'tabs.text',
		'update strip.height',
		'update title.width',
		'update title.text',
		'update words.height',
		'update words.text',
		'servers table.height',
		'servers row.height',
		'facts strip.height',
		'facts strip.gridTemplateColumns',
		'fact name.width',
		'fact value.width',
	],
}

// V7 (#1039): the control server while it updates (S.updating in the drawing, a step under way live).
SCREENS.control7updating = {
	live: '/w1/control',
	v6: '#/server/control-01',
	liveReady: 'h1',
	// The live update is at its first step; the drawing's Update now starts one.
	answer: (method, path) =>
		method === 'GET' && path === '/api/v1/admin/updates'
			? {
					body: {
						running: '1.3.3',
						channel: 'final',
						checkedAt: null,
						checkError: '',
						offer: null,
						newest: '',
						sourceSet: true,
						backupSet: true,
						days: [],
						hour: 3,
						timeZone: 'UTC',
						last: null,
						progress: { version: '1.3.4', step: 'downloading', error: '' },
					},
				}
			: undefined,
	// The drawing's update moves on a half-second timer, so the shot could land
	// past its first step (#1772): stop its timers and hold it there, as live is.
	v6Steps: async (page) => {
		await page.click('[data-act="updateNow"]')
		await page.evaluate(() => {
			const last = setTimeout(() => {}, 0)
			for (let id = 1; id <= last; id++) clearInterval(id)
			S.updating = 5
			render()
		})
		await page.waitForTimeout(400)
	},
	pairs: [
		['name', 'main h1', '.app-id .h1'],
		['state word', 'main h1 > span', '.app-id .h1 .st, .app-id .h1 .state', { text: true }],
		['update strip', 'main section.bg-brand-soft', '.sv7-upd'],
		['update title', 'main section.bg-brand-soft p.font-semibold', '.sv7-upd .t'],
		['update words', 'main section.bg-brand-soft p.font-semibold + p', '.sv7-upd .c', { text: true }],
		['steps', 'ol[aria-label="The update\'s steps"]', '.sv7-steps'],
		['step', 'ol[aria-label="The update\'s steps"] li', '.sv7-steps li'],
	],
	// Kept on purpose (each needs the owner's OK): the drawing's percentage runs on a timer, so the title's
	// width and the strip's height follow it, and its steps are those at its own moment.
	allow: ['name.width', 'update title.width', 'update title.height', 'update title.text'],
}

// ---- V7 lists (redesign/v7 views/lists7.js, servers7.js): one number line, one lined-up table.
/** The pairs every V7 list shares: its head, its number line and its table. */
const list7 = (sumLabel, extra = []) => [
	['title', 'main h1', '.page h1', { text: true }],
	['lead', 'main h1 + p', '.page .lead', { text: true }],
	['number line', `dl[aria-label="${sumLabel}"]`, '.d7-sum'],
	['number name', `dl[aria-label="${sumLabel}"] dt`, '.d7-sum dt', { text: true }],
	['number', `dl[aria-label="${sumLabel}"] dd`, '.d7-sum dd'],
	['table', 'main div.overflow-x-auto', '.tb7'],
	['table row', 'main tbody tr', '.tb7-r'],
	...extra,
]
const headed = [['table header', 'main thead tr', '.tb7-h', { text: true }]]
SCREENS.servers7 = {
	live: '/w1/servers',
	v6: '#/servers',
	liveReady: 'tbody tr',
	pairs: [
		...list7('The servers in numbers', headed),
		['add button', 'main header a', '.row-flex .btn.primary', { text: true }],
		['server name', 'main tbody tr b', '.tb7-n b'],
		['server line', 'main tbody tr small', '.tb7-n small'],
		['state word', 'main tbody tr:nth-child(2) td:nth-child(2) > div span', '.tb7-r:nth-child(3) .state'],
		['figure', 'main tbody tr:nth-child(2) td:nth-child(4) span span', '.tb7-r:nth-child(3) .tb7-bar .num'],
		['bar', 'main tbody tr:nth-child(2) [role="meter"]', '.tb7-r:nth-child(3) .tb7-bar .meter'],
		['arrow', 'main tbody tr:nth-child(2) td:last-child a', '.tb7-r:nth-child(3) .tb7-a'],
	],
	// Kept on purpose (each needs the owner's OK):
	//  - the line under a server's name says its size ("8 vCPU, 16 GB"): the API has no provider, plan or
	//    region, so it is not the drawing's "Hetzner CCX33, Helsinki" and its width differs.
	allow: ['server line.width'],
}
SCREENS.apps7 = {
	live: '/w1/apps',
	v6: '#/apps',
	liveReady: 'tbody tr',
	pairs: [
		...list7('The apps in numbers', headed),
		['add button', 'main header a', '.row-flex .btn.primary', { text: true }],
		['filter', 'main [role="radiogroup"][aria-label="Show"]', '.v7-bar .seg'],
		[
			'filter choice',
			'main [role="radiogroup"][aria-label="Show"] [aria-checked="true"]',
			'.v7-bar .seg button.on',
		],
		['find box', 'main input[type="search"]', '.v7-find .input'],
		['app tile', 'main tbody tr:first-child td:first-child span.hue-tile', '.tb7-r:nth-child(2) .mono-tile'],
		['app name', 'main tbody tr:first-child b', '.tb7-r:nth-child(2) .tb7-n b'],
		['parts line', 'main tbody tr:first-child small', '.tb7-r:nth-child(2) .tb7-n small'],
		[
			'state word',
			'main tbody tr:first-child td:nth-child(2) > div > span > span',
			'.tb7-r:nth-child(2) .state',
		],
		['figure', 'main tbody tr:first-child td:nth-child(5) span span', '.tb7-r:nth-child(2) .tb7-bar .num'],
		['bar', 'main tbody tr:first-child [role="meter"]', '.tb7-r:nth-child(2) .tb7-bar .meter'],
		['arrow', 'main tbody tr:first-child td:last-child a', '.tb7-r:nth-child(2) .tb7-a'],
	],
	// Kept on purpose (each needs the owner's OK):
	//  - the sample workspaces differ: the rows' count and order, an app's parts, its name and its state follow the data;
	//  - an app's tile hue is worked out from its name (the API keeps no hue), so its colours differ.
	allow: [
		'table.height',
		'table row.height',
		'app tile.color',
		'app tile.backgroundColor',
		'app name.width',
		'parts line.width',
		'parts line.height',
		'state word.color',
	],
}
SCREENS.deployments7 = {
	live: '/w1/deployments',
	v6: '#/deployments',
	liveReady: 'tbody tr',
	pairs: [
		...list7('The deployments in numbers', headed),
		['mark', 'main tbody tr:first-child td:first-child', '.tb7-r:nth-child(2) > span:first-child'],
		['app name', 'main tbody tr:first-child td:nth-child(2) b', '.tb7-r:nth-child(2) .tb7-n b'],
		['version', 'main tbody tr:first-child td:nth-child(3)', '.tb7-r:nth-child(2) > span:nth-child(3)'],
		// The sample has one deploy, a live one: compared with the drawing's first live row (its green word).
		['state word', 'main tbody tr:first-child td:nth-child(4) > div > span', '.tb7-r > span.ok-t'],
		['when', 'main tbody tr:first-child td:last-child', '.tb7-r:nth-child(2) > span:last-child'],
	],
	// Kept on purpose: the sample workspaces differ (how many deploys, which is running, an app's name),
	// so the table's height, the running count's colour and the first row's colours and width follow the data.
	allow: ['table.height', 'number.color', 'mark.color', 'mark.width', 'mark.height', 'app name.width'],
}
SCREENS.activity7 = {
	live: '/w1/activity',
	v6: '#/activity',
	liveReady: 'tbody tr',
	pairs: [
		['title', 'main h1', '.page h1', { text: true }],
		['lead', 'main h1 + p', '.page .lead'],
		['filter', 'main [role="radiogroup"][aria-label="Who"]', '.v7-bar .seg'],
		[
			'filter choice',
			'main [role="radiogroup"][aria-label="Who"] [aria-checked="true"]',
			'.v7-bar .seg button.on',
		],
		['table', 'main div.overflow-x-auto', '.tb7'],
		['table row', 'main tbody tr', '.tb7-r'],
		// The drawing logs new lines at its top as it runs, so its first row varies: the Stackstead mark is compared instead.
		['who', 'main tbody tr:nth-child(2) td:first-child > span > *', '.tb7-r .logo'],
		['what', 'main tbody tr:first-child td:nth-child(2) > span', '.tb7-r:first-child .ac7'],
		['when', 'main tbody tr:first-child td:last-child', '.tb7-r:first-child > span:last-child'],
		// The drawing logs new lines at its top as it runs, so which row is first varies: the rows
		// GitHub did are found by GitHub's mark, in both pages.
		// The person and the thing acted on, both in bold ("GitHub started a deploy of biobele").
		[
			'bold names',
			'main tbody tr:has(svg[data-glyph="github"]) td:nth-child(2) b',
			'.tb7-r:has(svg path[d^="M15 22v-4"]) .ac7 b',
			{ each: true },
		],
		// GitHub's mark, on the rows GitHub did.
		[
			'GitHub mark',
			'main tbody tr td:first-child svg[data-glyph="github"]',
			'.tb7-r svg:has(path[d^="M15 22v-4"])',
		],
	],
	// Kept on purpose: the sample workspaces differ (how many lines, who did the newest),
	// so the table's height and the first row's mark follow the data.
	allow: ['table.height'],
}
SCREENS.alerts7 = {
	live: '/w1/alerts',
	v6: '#/alerts',
	liveReady: 'h1',
	pairs: [
		...list7('The alerts in numbers').filter(([l]) => !String(l).startsWith('table')),
		['strip', 'main article', '.v7c-alert'],
		['strip title', 'main article h3', '.v7c-alert .t'],
		['ended heading', 'main section[aria-label="Ended"] h2', '.v7c-grid .sec-h .h2'],
		['ended table', 'main section[aria-label="Ended"] div.overflow-x-auto', '.tb7'],
		['ended header', 'main section[aria-label="Ended"] thead tr', '.tb7-h'],
		['ended row', 'main section[aria-label="Ended"] tbody tr', '.tb7-r'],
		['rules heading', 'main section[aria-label="What raises an alert"] h2', '.v7-side .h2'],
		['rule', 'main section[aria-label="What raises an alert"] li', '.al7-rules li'],
		['rule name', 'main section[aria-label="What raises an alert"] li b', '.al7-rules b'],
		['rule line', 'main section[aria-label="What raises an alert"] li span', '.al7-rules span'],
	],
	// Kept on purpose (each needs the owner's OK):
	//  - the strip's title is a heading beside its level tag (shrinks to its words), the drawing's a full-width line;
	//  - the rules list has the app's real words and numbers (two lines each), the drawing's one short line;
	//  - the ended table's height follows how many ended in the sample;
	//  - the first strip is taller by a line: each live strip has its facts line (since when) and Quiet for an
	//    hour and the menu beside the fix (the owner's default of 2026-11-23), so the cause wraps and the
	//    words take a third line. The fix itself (its sizes, its button) is compared on Home, the same piece.
	allow: ['strip title.width', 'strip.height', 'rule.height', 'rule line.height', 'ended table.height'],
}
SCREENS.backups7 = {
	live: '/w1/backups',
	v6: '#/backups',
	liveReady: 'tbody tr',
	pairs: [
		...list7('The backups in numbers', headed).filter(
			([l]) => l !== 'table' && l !== 'table row' && l !== 'table header',
		),
		['settings button', 'main header a', '.row-flex .btn', { text: true }],
		['nights card', 'main ol[aria-label="The last 14 nights"]', '.nights'],
		['night', 'main ol[aria-label="The last 14 nights"] li', '.nights i'],
		['restore test', 'main .bg-ok-soft', '.bk7-test'],
		['table heading', 'main section[aria-label="What is backed up"] h2', 'section .sec-h .h2'],
		['table', 'main section[aria-label="What is backed up"] div.overflow-x-auto', 'section .tb7'],
		['table header', 'main section[aria-label="What is backed up"] thead tr', 'section .tb7-h'],
		['table row', 'main section[aria-label="What is backed up"] tbody tr', 'section .tb7-r'],
	],
	// Kept on purpose (each needs the owner's OK):
	//  - the table's height follows how many apps the sample keeps data for;
	//  - the restore test's words differ, so they wrap to a different height.
	allow: ['table.height', 'restore test.height'],
}

// ---- V7 workspace Settings (redesign/v7 views/wsettings7.js, settings7.js): the Settings V7 shape.
/** People for the workspace Settings' check: two with two-step on, one without. */
const MEMBERS7 = [
	['kingsley@example.com', 'owner', true],
	['ada@temecms.com', 'admin', true],
	['tobi@temecms.com', 'developer', false],
].map(([email, role, totpEnabled], i) => ({
	userId: `u${i + 1}`,
	email,
	role,
	totpEnabled,
	lastLoginAt: new Date().toISOString(),
	joinedAt: new Date().toISOString(),
}))
// Line names that differ on purpose, one string each, with the reason (never a whole pair): the dashboard has
// lines the drawing has not (built features), the drawing has lines the dashboard does not (sample data or not built).
const only = (side, why, ...texts) => texts.map((text) => ({ side, text, why }))
const LINE_EXCEPTIONS7 = {
	general: {
		skip: [
			...only('live', 'a line the dashboard really has (Cloudflare is connected here)', 'Cloudflare'),
			...only('live', 'a line the dashboard really has (registry logins are built)', 'Registry logins'),
			...only('drawing', 'not built: no time zone setting in the API', 'Times are shown in'),
		],
	},
	github: {
		skip: only(
			'live',
			'a line the dashboard really has (the GitHub App and its accounts)',
			'The GitHub App and its accounts',
		),
	},
	alerts: {
		skip: [
			...only('live', 'a line the dashboard really has (the channels list)', 'Channels'),
			...only('drawing', 'sample alert route, not built here', 'Where an outage goes now'),
			...only('drawing', 'a sample channel (data)', 'Telegram: Krafty Ops', 'Slack'),
			...only(
				'drawing',
				'sample alert line, not built here',
				'Krafty Ops hears',
				'Other addresses',
				'Who gets email',
				'Quiet hours',
			),
		],
	},
	assistant: {
		skip: [
			...only('live', 'a line the dashboard really has (the assistant switch)', 'The assistant'),
			...only('live', 'a line the dashboard really has (the monthly limit)', 'Monthly limit, in US dollars'),
			...only('live', 'a line the dashboard really has (spend this month)', 'Spent this month'),
			...only('drawing', 'not built: what the assistant may do by itself', 'It may, by itself'),
			...only('drawing', 'not built: what the assistant reads', 'It reads logs'),
		],
	},
	backups: {
		skip: [
			...only('live', 'a line the dashboard really has (other policies)', 'Other policies'),
			...only('live', 'a line the dashboard really has (the recovery key)', 'The recovery key'),
		],
	},
	account: {
		skip: [
			...only('live', 'a line the dashboard really has (your tokens)', 'Your tokens'),
			...only('live', 'a line the dashboard really has (AI clients)', 'AI clients'),
			...only('drawing', 'not built: the user has no email-alert setting', 'Alerts by email'),
		],
	},
}

SCREENS.settings7 = {
	live: '/w1/settings',
	answer: (method, path) => {
		if (method !== 'GET') return undefined
		if (path === '/api/v1/workspaces/w1/members') return { body: { members: MEMBERS7 } }
		if (path === '/api/v1/workspaces/w1/invites') return { body: { invites: [] } }
		return undefined
	},
	v6: '#/settings',
	liveReady: 'section[data-sec]',
	pairs: [
		['title', 'main h1', '.page h1', { text: true }],
		['lead', 'main h1 + p', '.page .lead', { text: true }],
		['rail', 'aside[aria-label="Settings"]', '.s7-rail'],
		['only what I changed', '[data-v7="s7-only"]', '.s7-only'],
		['group', 'nav[aria-label="Groups"] button', '.s7-g'],
		['group name', 'nav[aria-label="Groups"] button span', '.s7-g span'],
		['section', 'section[data-sec="general"]', '#s7-general'],
		['section name', 'section[data-sec="general"] h2', '#s7-general .h2', { text: true }],
		['section words', 'section[data-sec="general"] h2 + p', '#s7-general .s7-head p'],
		['card', 'section[data-sec="general"] > div:last-child', '#s7-general .s7-card'],
		['people name', 'section[data-sec="people"] h2', '#s7-people .h2', { text: true }],
		['people words', 'section[data-sec="people"] h2 + p', '#s7-people .s7-head p', { text: true }],
		['invite row', 'section[data-sec="people"] form', '.ws7-invite'],
		['invite field', 'section[data-sec="people"] form input', '.ws7-invite .input:first-child'],
		['invite role', 'section[data-sec="people"] form button[role="combobox"]', '.ws7-invite select'],
		[
			'invite button',
			'section[data-sec="people"] form button[type="submit"]',
			'.ws7-invite .btn',
			{ text: true },
		],
		['person', 'ul[aria-label="People"] li:first-child', '.ws7-p'],
		['person avatar', 'ul[aria-label="People"] li:first-child > span:first-child', '.ws7-p .avatar'],
		['person name', 'ul[aria-label="People"] li:first-child b', '.ws7-pn b'],
		['person line', 'ul[aria-label="People"] li:first-child .min-w-0 > span', '.ws7-pn span'],
		['person role', 'ul[aria-label="People"] li:first-child > span:nth-child(4)', '.ws7-role'],
		['two-step tag', 'ul[aria-label="People"] li:first-child .bg-ok-soft', '.ws7-p .tag.ok', { text: true }],
		['roles sentence', 'section[data-sec="people"] ul + p', '#s7-people .s7-card > p.small', { text: true }],
		// The words, in every group: the rail, the headings and the one line under each, the lines' names.
		['group icon', 'nav[aria-label="Groups"] button svg', '.s7-g .i'],
		['find icon', 'aside[aria-label="Settings"] svg', '.s7-rail .searchbox .i'],
		['only label', '[data-v7="s7-only-label"]', '.s7-only', { each: true }],
		// The rail and the headings: the dashboard's Mail group is one more than the drawing has, and The
		// Stackstead way is left out until its settings are built (owner's decisions), so neither is compared.
		[
			'group names',
			'nav[aria-label="Groups"] button:not([data-sec="mail"])',
			'.s7-g:not([data-sec="way"])',
			{ each: true },
		],
		[
			'group headings',
			'section[data-sec]:not([data-sec="mail"]) > div:first-child > h2',
			'.s7-sec:not(#s7-way) .s7-head .h2',
			{ each: true },
		],
		[
			'group lines',
			'section[data-sec]:not([data-sec="mail"]) > div:first-child > p',
			'.s7-sec:not(#s7-way) .s7-head p',
			{ each: true },
		],
		...[
			['general', 'general'],
			['github', 'git'],
			['alerts', 'notify'],
			['assistant', 'ai'],
			['backups', 'backups'],
			['account', 'account'],
		].map(([live, drawing]) => [
			`${live} line names`,
			`section[data-sec="${live}"] [id^="set-"] > span:first-child`,
			`#s7-${drawing} .sline .sl`,
			{ each: true, ...LINE_EXCEPTIONS7[live] },
		]),
		[
			'invite placeholder',
			'section[data-sec="people"] form input',
			'.ws7-invite .input:first-child',
			{
				attr: 'placeholder',
				same: [
					{
						live: 'Invite: name@example.com',
						drawing: 'Invite: name@kraftysprouts.com',
						why: "the example is the viewer's own domain",
					},
				],
			},
		],
		[
			'person names',
			'ul[aria-label="People"] li b',
			'.ws7-pn b',
			{
				each: true,
				same: [
					{ live: 'kingsley@example.com (you)', drawing: 'Kingsley Felix', why: 'the first person, as data' },
					{ live: 'ada@temecms.com', drawing: 'Tamuno Briggs', why: 'the second person, as data' },
				],
				skip: [
					{
						side: 'live',
						text: 'tobi@temecms.com',
						why: 'a third person: the fixture has more people than the drawing',
					},
				],
			},
		],
		[
			'person roles',
			'ul[aria-label="People"] li > span:nth-child(4)',
			'.ws7-role',
			{
				each: true,
				skip: [
					{
						side: 'drawing',
						text: 'Developer',
						why: 'the dashboard shows every role but the owner as a select the viewer may change',
					},
				],
			},
		],
		[
			'two-step tip',
			'ul[aria-label="People"] li:last-child [role="note"]',
			'.ws7-p .tag.warn [data-tip]',
			{
				attr: 'aria-label',
			},
		],
	],
	// Kept on purpose (each needs the owner's OK): the rail is one group taller (Mail, which the drawing
	// has no group for); the General group and its card hold the lines the dashboard really has, so their
	// heights follow them.
	allow: [
		'rail.height',
		'section.height',
		'card.height',
		// The role field is the dashboard's own select, not a native one: its text line, gap, display and
		// width are the component's, and the invite field takes the room it leaves.
		'invite role.lineHeight',
		'invite role.gap',
		'invite role.width',
		'invite role.display',
		'invite role.rowGap',
		'invite role.columnGap',
		'invite field.width',
		// A person's row has a fifth column for Remove (the drawing has none), so its name is as wide as is left.
		'person.gridTemplateColumns',
		'person name.width',
		'person line.width',
		// Words that are the dashboard's data or its own, named for the owner (the PR lists them):
		//  - the lines each group really has: General adds Cloudflare and Registry logins, GitHub adds the
		//    App's accounts, Assistant and Backups add what is built (the limit and spend, other policies, the
		//    recovery key), Account adds Your tokens and AI clients; "Times are shown in" and the drawing's
		//    sample alert lines (an outage's route, Telegram, Slack, quiet hours) are data or not built here;
		//  - the invite example is the viewer's own domain, People shows the email where the drawing shows a
		//    name (no display name in the API), and the other roles are selects the viewer may change.
	],
}

// The same page after typing in Find a setting, and after Only what I changed: the drawing's empty words.
const settings7State = (live, drawing) => ({
	...SCREENS.settings7,
	liveSteps: live,
	v6Steps: drawing,
	liveReady: 'aside[aria-label="Settings"]',
	pairs: [
		['rail', 'aside[aria-label="Settings"]', '.s7-rail'],
		['only what I changed', '[data-v7="s7-only"]', '.s7-only'],
		[
			'empty words',
			'main p.py-9',
			'.s7-main p.empty',
			{
				text: true,
				same: [
					{
						live: 'Everything in Krafty Sprouts Media is st',
						drawing: 'Everything here is still on its default.',
						why: 'the words name the workspace where the drawing says "here" (owner asked)',
					},
				],
			},
		],
		['ask the assistant', 'main p.py-9 button', '.s7-main p.empty .link', { text: true }],
	],
	allow: ['rail.height'],
})
SCREENS.settings7find = settings7State(
	async (p) => {
		await p.fill('input[aria-label="Find a setting"]', 'zzzz nothing')
		await p.waitForTimeout(300)
	},
	async (p) => {
		await p.fill('.s7-rail input', 'zzzz nothing')
		await p.waitForTimeout(300)
	},
)
SCREENS.settings7only = settings7State(
	async (p) => {
		await p.click('[data-v7="s7-only"]')
		await p.waitForTimeout(300)
	},
	async (p) => {
		await p.click('.s7-only')
		await p.waitForTimeout(300)
	},
)
// With every line on its default (the backup policy at the product's own defaults), nothing is changed:
// the drawing's "Everything here is still on its default.".
const POLICY_DEFAULT = {
	body: {
		policies: [
			{
				id: 'pol',
				name: 'Daily',
				every: 'day',
				at: '03:00',
				keepHourly: 0,
				keepDaily: 7,
				keepWeekly: 4,
				keepMonthly: 6,
				storageIds: ['st1'],
				isDefault: true,
				services: 3,
			},
		],
	},
}
const settings7answer = SCREENS.settings7.answer
SCREENS.settings7only.answer = (method, path) =>
	method === 'GET' && path === '/api/v1/workspaces/w1/backups/policies'
		? POLICY_DEFAULT
		: settings7answer(method, path)

// A line changed from its default: the dot, Reset, the count on Only what I changed, the group's dot.
// The fixtures' policy (02:00, 14 nights) is not the product's default (03:00, 7); the drawing's sample
// default is the other way round, so the drawing is changed to the other two values.
const changeDrawing = async (p) => {
	await p.evaluate(() => {
		S.workspace.set = { at: '03:00', keep: 7 }
		render()
	})
	await p.waitForTimeout(300)
}
SCREENS.settings7changed = {
	...SCREENS.settings7,
	v6Steps: changeDrawing,
	pairs: [
		['only what I changed', '[data-v7="s7-only"]', '.s7-only'],
		['count', '[data-v7="s7-only"] > span:not([data-v7])', '.s7-only .tag', { text: true }],
		[
			'group dot',
			'nav[aria-label="Groups"] button[data-sec="backups"] [role="img"]',
			'.s7-g[data-sec="backups"] .chg',
		],
		['changed dot', 'section[data-sec="backups"] [title="Changed from the default"]', '#s7-backups .chgdot'],
		[
			'reset',
			'section[data-sec="backups"] [id^="set-"] > span:last-child > button:first-child',
			'#s7-backups .sv .ulink',
			{ text: true },
		],
	],
	allow: [],
}
SCREENS.settings7changedonly = {
	...SCREENS.settings7changed,
	liveSteps: async (p) => {
		await p.click('[data-v7="s7-only"]')
		await p.waitForTimeout(300)
	},
	v6Steps: async (p) => {
		await changeDrawing(p)
		await p.click('.s7-only')
		await p.waitForTimeout(300)
	},
	pairs: [
		['group headings', 'section[data-sec] > div:first-child > h2', '.s7-sec .s7-head .h2', { each: true }],
		['line names', 'section[data-sec] [id^="set-"] > span:first-child', '.s7-sec .sline .sl', { each: true }],
		['changed dot', 'section[data-sec="backups"] [title="Changed from the default"]', '#s7-backups .chgdot'],
		[
			'reset',
			'section[data-sec="backups"] [id^="set-"] > span:last-child > button:first-child',
			'#s7-backups .sv .ulink',
			{ text: true },
		],
	],
}

// ---- V7 server and control server Settings (redesign/v7 views/servers7.js settingsPane7): the same shape.
const settingsTab7 = (live, drawing, group, lineGroups, ex = {}) => ({
	live,
	v6: drawing,
	liveReady: 'section[data-sec]',
	pairs: [
		['rail', 'aside[aria-label="Settings"]', '.s7-rail'],
		['only what I changed', '[data-v7="s7-only"]', '.s7-only'],
		['only label', '[data-v7="s7-only-label"]', '.s7-only', { each: true }],
		['group icon', 'nav[aria-label="Groups"] button:not([aria-current="true"]) svg', '.s7-g:not(.on) .i'],
		['group', 'nav[aria-label="Groups"] button:not([aria-current="true"])', '.s7-g:not(.on)'],
		['group names', 'nav[aria-label="Groups"] button', '.s7-g', { each: true, ...ex.groups }],
		[
			'group headings',
			'section[data-sec] > div:first-child > h2',
			'.s7-sec .s7-head .h2',
			{ each: true, ...ex.groups },
		],
		[
			'group lines',
			'section[data-sec] > div:first-child > p',
			'.s7-sec .s7-head p',
			{ each: true, ...ex.lines },
		],
		['section', `section[data-sec="${group}"]`, `#s7-${group}`],
		['section name', `section[data-sec="${group}"] h2`, `#s7-${group} .h2`, { text: true }],
		['card', `section[data-sec="${group}"] > div:last-child`, `#s7-${group} .s7-card`],
		['line', `section[data-sec="${group}"] [id^="set-"]`, `#s7-${group} .sline`],
		[
			'line name',
			`section[data-sec="${group}"] [id^="set-"] > span:first-child`,
			`#s7-${group} .sline .sl`,
			{ text: true },
		],
		...(lineGroups ?? []).map(([l, d]) => [
			`${l} line names`,
			`section[data-sec="${l}"] [id^="set-"] > span:first-child`,
			`#s7-${d} .sline .sl`,
			{ each: true, ...ex[l] },
		]),
	],
	// Kept on purpose: the groups hold the lines the dashboard really has (the drawing's sample has others),
	// so the rail, group and card heights follow them; the line's right side is the dashboard's own control.
	allow: ['rail.height', 'section.height', 'card.height', 'line.height', 'line name.width', 'line.display'],
})
SCREENS.server7settings = settingsTab7(
	'/w1/servers/apps-01/settings',
	'#/server/apps-01/settings',
	'proxy',
	[
		['proxy', 'proxy'],
		['security', 'security'],
		['builds', 'builds'],
		['danger', 'danger'],
	],
	{
		groups: {
			skip: only('drawing', 'not drawn here: none of its lines is built (owner)', 'Disk & clean-up'),
		},
		security: {
			skip: [
				...only('live', 'a line the dashboard really has (Redis saves)', 'Memory for Redis saves'),
				...only(
					'live',
					'a line the dashboard really has: the drawing puts it under Builds',
					'Terminals on this server',
				),
				...only('drawing', 'not built: no firewall setting', 'Firewall'),
				...only('drawing', 'not built: no security-updates setting', 'Security updates'),
				...only('drawing', 'not built: no SSH sign-in setting', 'SSH sign-in'),
			],
		},
		builds: {
			skip: [
				...only('live', 'a line the dashboard really has (CPUs per build)', 'CPUs for a build'),
				...only(
					'live',
					'a line the dashboard really has (the build cache)',
					'Build cache size',
					'Clear the build cache',
					'Building now',
				),
				...only('drawing', 'the dashboard shows it under Security', 'Terminals on this server'),
			],
		},
		danger: {
			skip: [
				...only('live', 'a line the dashboard really has (rename)', 'Rename the server'),
				...only('drawing', 'not built: no restart of a server from here', 'Restart the server'),
			],
		},
	},
)
// The danger section: the group in red, its heading, its card with a red ring, its Remove button.
SCREENS.server7settings.pairs.push(
	['danger group', 'nav[aria-label="Groups"] button[data-sec="danger"]', '.s7-g.danger'],
	['danger icon', 'nav[aria-label="Groups"] button[data-sec="danger"] svg', '.s7-g.danger .i'],
	['danger section', 'section[data-sec="danger"]', '#s7-danger'],
	['danger heading', 'section[data-sec="danger"] h2', '#s7-danger .h2', { text: true }],
	['danger card', 'section[data-sec="danger"] > div:last-child', '#s7-danger .s7-card'],
	['danger line', 'section[data-sec="danger"] [id^="set-"]:last-child', '#s7-danger .sline:last-child'],
	[
		'danger button',
		'section[data-sec="danger"] [id^="set-"]:last-child button',
		'#s7-danger .sline:last-child .btn',
		{ text: true },
	],
)
// Kept on purpose (named in the PR): "Disk & clean-up" is not drawn, none of its lines is built; the lines
// the drawing has and the dashboard cannot do yet (Firewall, Security updates, SSH sign-in, Restart the
// server, Memory for a build, Builds at the same time) are left out, and the lines it has that the drawing
// has not (Memory for Redis saves, Rename the server) stay.
SCREENS.server7settings.allow.push()
// The control server's groups: the shell, the words of the rail and the headings, and the rows of its
// Updates, Address and Its own backup groups (the drawing's lines: New versions, Which versions, Update now;
// Its address; the backup switch and time). People, Workspaces and AI are beyond the drawing (built, drawn
// in the same line shape) and What is kept is not drawn (its lines are not built).
SCREENS.control7settings = settingsTab7(
	'/w1/control/settings',
	'#/server/control-01/settings',
	'updates',
	[['updates', 'updates']],
	{
		groups: {
			skip: [
				...only(
					'live',
					"built, beyond the drawing: the installation's people",
					'People on this installation',
				),
				...only('live', "built, beyond the drawing: the installation's workspaces", 'Workspaces'),
				...only('live', "built, beyond the drawing: the installation's AI", 'AI for the installation'),
				...only('drawing', 'not drawn here: none of its lines is built (owner)', 'What is kept'),
			],
		},
		lines: {
			skip: [
				...only(
					'live',
					'built, beyond the drawing: People on this installation',
					'Every account on this installation. You see how many workspaces each person is in, never which ones.',
				),
				...only(
					'live',
					'built, beyond the drawing: Workspaces',
					'Each has its own servers, apps, members and settings.',
				),
			],
		},
		updates: {
			skip: only(
				'drawing',
				'shown only when a newer version is waiting; the dashboard shows it in the status above',
				'Update now',
			),
		},
	},
)
SCREENS.control7settings.pairs = SCREENS.control7settings.pairs.filter(
	([l]) => l !== 'line' && l !== 'line name',
)
const ROWS7 = { people: 2, workspaces: 2, ai: 2 }
// The names a row has that the drawing's line has not (data or beyond the drawing), one string each.
const ROWNAMES7 = {
	backup: ['State'],
	people: ['kingsley@example.comYouInstance admin', 'ada@temecms.com'],
	workspaces: ['Harbour & Pine', 'New workspace'],
	ai: ['AI clients may connect', 'The assistant for workspaces'],
}
const ROWDRAW7 = { backup: 'Back up Stackstead itself', other: ['New versions', 'Which versions'] }
SCREENS.control7settings.pairs.push(
	['updates card', 'section[data-sec="updates"] > div:last-child', '#s7-updates .s7-card'],
	// Every row of every group that holds rows, each held to the drawing's line (its box, its name's words).
	// The three groups beyond the drawing are drawn in the same shape and are held to its first line; their
	// names are their own words (named below, one string each).
	...[
		['updates', 'updates', 'section[data-sec="updates"] [id^="set-"]', 2, '#s7-updates'],
		['address', 'address', 'section[data-sec="address"] [data-line]', 1, '#s7-address'],
		['backup', 'backup', 'section[data-sec="backup"] [data-line]', 1, '#s7-own'],
		['people', 'people', 'section[data-sec="people"] [data-line]', ROWS7.people, '#s7-updates'],
		[
			'workspaces',
			'workspaces',
			'section[data-sec="workspaces"] [data-line]',
			ROWS7.workspaces,
			'#s7-updates',
		],
		['ai', 'ai', 'section[data-sec="ai"] [data-line]', ROWS7.ai, '#s7-updates'],
	].flatMap(([label, , liveRow, count, card]) =>
		Array.from({ length: count }, (_, i) => {
			const beyond = ['people', 'workspaces', 'ai'].includes(label)
			// A group beyond the drawing is held to its first line, and to its second from the second row on.
			// (People's rows each sit in a list item that draws the line between them.)
			const at = beyond && label !== 'people' ? Math.min(i, 1) : beyond ? 0 : i
			const nameSel = beyond
				? `${liveRow} > span:first-child > span:first-child`
				: `${liveRow} > span:first-child`
			const own = ROWNAMES7[label]?.[i]
			const drawn = label === 'backup' ? ROWDRAW7.backup : ROWDRAW7.other[at]
			return [
				[`${label} row ${i + 1}`, `${liveRow} @${i}`, `${card} .sline @${at}`],
				[
					`${label} row ${i + 1} name`,
					`${nameSel} @${i}`,
					`${card} .sline .sl${beyond ? ' > span' : ''} @${at}`,
					{
						text: true,
						same: own
							? [
									{
										live: own,
										drawing: drawn,
										why: beyond
											? 'its own words, beyond the drawing'
											: 'the line the drawing has is not built here; this one is',
									},
								]
							: [],
					},
				],
			]
		}).flat(),
	),
)
SCREENS.control7settings.allow = [
	'rail.height',
	'section.height',
	'card.height',
	// The Updates card holds what the drawing's does not: what is running and the last result, the source and
	// the status with its Update button.
	'updates card.height',
	// A row of these three groups carries a second line the drawing's lines have not (who it is: how many
	// workspaces, two-step, last sign-in; what it holds; the provider's state), so the row is taller by it.
	// A name's width is its own words' (a different name from the drawing's), and a row of these three groups
	// carries a second line the drawing's lines have not (who it is, what it holds, the provider's state), so
	// the row is taller by it.
	...['people', 'workspaces', 'ai'].flatMap((g) =>
		Array.from({ length: ROWS7[g] }, (_, i) => [
			`${g} row ${i + 1}.height`,
			`${g} row ${i + 1} name.width`,
		]).flat(),
	),
	// The name's room is what the right side leaves: the dashboard's own content is wider or narrower than the sample.
	'address row 1 name.width',
	'backup row 1 name.width',
]
// ---- V7 a server's Terminal (redesign/v7 views/servers7.js srv7Terminal): the rail and the panel.
SCREENS.terminal7 = {
	live: '/w1/servers/apps-01/terminal',
	v6: '#/server/apps-01/terminal',
	liveReady: 'section[aria-label="Terminal on apps-01"] [role="application"]',
	// The shell answers as it would: opened, nothing more.
	liveSetup: async (page) => {
		await page.routeWebSocket(/\/terminals\?/, (ws) => {
			ws.send(JSON.stringify({ type: 'opened', as: 'stackstead', closesAfter: 900 }))
		})
	},
	pairs: [
		['rail', 'main aside', '.l7-rail'],
		['warning', 'main aside [role="note"]', '.sv7-warn'],
		['warning words', 'main aside [role="note"] p', '.sv7-warn p', { text: true }],
		['try heading', 'main aside p.text-tag', '.l7-cap', { text: true }],
		['try', 'main aside button', '.t7-try'],
		['try command', 'main aside button code', '.t7-try code', { text: true }],
		['try words', 'main aside button span', '.t7-try span', { text: true }],
		['note', 'main aside > p', '.l7-note', { text: true }],
		['panel', 'section[aria-label="Terminal on apps-01"]', '.t7-panel'],
		['bar', 'section[aria-label="Terminal on apps-01"] > div:first-child', '.t7-top'],
		['name', 'section[aria-label="Terminal on apps-01"] b', '.t7-who b', { text: true }],
		[
			'buttons',
			'section[aria-label="Terminal on apps-01"] > div:first-child button',
			'.t7-b',
			{ text: true },
		],
	],
	allow: [],
}

// ---- V7 Addresses (redesign/v7 views/addr7.js): the numbers, the All / Needs you switch, the grouped table.
/** The addresses of V7's Addresses: the drawing's sample has one with a certificate ending and one off its DNS. */
const ADDR7_CHECKS = [
	{
		id: 'u1',
		address: 'shop.temecms.com',
		path: '/',
		word: '',
		serviceId: 's-web',
		serviceName: 'web',
		certExpiresAt: new Date(Date.now() + 9 * 86400000).toISOString(),
		state: 'up',
		lastAt: new Date().toISOString(),
		lastStatus: 200,
		lastMs: 120,
		lastError: null,
		days: Array.from({ length: 30 }, (_, i) => ({
			day: new Date(Date.now() - (30 - i) * 86400000).toISOString().slice(0, 10),
			upShare: 1,
			slowestMs: 300,
		})),
	},
	{
		id: 'u2',
		address: 'app.temecms.com',
		path: '/',
		word: '',
		serviceId: 's-web',
		serviceName: 'web',
		certExpiresAt: null,
		state: 'failing',
		lastAt: new Date().toISOString(),
		lastStatus: null,
		lastMs: null,
		lastError: 'its name does not resolve',
		days: [],
	},
]
SCREENS.addresses7 = {
	live: '/w1/addresses',
	answer: (method, path) => {
		if (method !== 'GET') return undefined
		if (path === '/api/v1/workspaces/w1/uptime') return { body: { checks: ADDR7_CHECKS } }
		if (path === '/api/v1/workspaces/w1/services/s-web/addresses')
			return {
				body: {
					addresses: [
						{
							kind: 'own',
							id: 'dm2',
							host: 'app.temecms.com',
							forceHttps: true,
							wwwRedirect: false,
							dns: {
								state: 'missing',
								records: ['76.76.21.21'],
								fix: 'Add a CNAME record for app.temecms.com pointing to control.temecms.com.',
							},
						},
					],
				},
			}
		return undefined
	},
	v6: '#/addresses',
	liveReady: 'tbody tr',
	pairs: [
		['title', 'main h1', '.page h1', { text: true }],
		['lead', 'main h1 + p', '.page .lead'],
		['number line', 'dl[aria-label="The addresses in numbers"]', '.d7-sum'],
		['number name', 'dl[aria-label="The addresses in numbers"] dt', '.d7-sum dt', { text: true }],
		['number', 'dl[aria-label="The addresses in numbers"] dd', '.d7-sum dd'],
		['switch', 'main [role="radiogroup"]', '.v7-bar .seg'],
		['switch note', 'main [role="radiogroup"] ~ span:last-child', '.v7-bar .small', { text: true }],
		['table', 'main div.overflow-x-auto', '.tb7'],
		['table header', 'main thead tr', '.tb7-h', { text: true }],
		['app line', 'main tbody tr:first-child', '.ad7-g'],
		['app name', 'main tbody tr:first-child a', '.ad7-g b'],
		['row', 'main tbody tr:nth-child(2)', '.ad7-g + .tb7-r'],
		['address', 'main tbody tr:nth-child(2) b', '.ad7-g + .tb7-r .tb7-n b'],
		['address kind', 'main tbody tr:nth-child(2) small', '.ad7-g + .tb7-r .tb7-n small'],
		['bars', 'main tbody tr:nth-child(2) [role="img"]', '.ad7-g + .tb7-r .ad7-bars'],
		['arrow', 'main tbody tr:nth-child(2) td:last-child svg', '.ad7-g + .tb7-r .tb7-a svg'],
		[
			'check-ins heading',
			'section[aria-label="Jobs that check in"] h2',
			'section.sec:last-child .h2',
			{ text: true },
		],
		[
			'add check-in',
			'section[aria-label="Jobs that check in"] button',
			'section.sec:last-child .sec-h .btn',
			{ text: true },
		],
		['check-in row', 'section[aria-label="Jobs that check in"] li', 'section.sec:last-child .line.envl'],
	],
	// The drawing's sample data differs from the fixtures' one address: its widths (the names, the
	// "Needs you" mark with its number, the table's height) follow what is shown. Nothing else is allowed.
	allow: [
		'switch.width',
		'switch note.width',
		'table.height',
		'app name.width',
		'address.width',
		'address kind.width',
		// The mark with the late count sits beside the heading, not inside it.
		'check-ins heading.width',
		'check-ins heading.text',
	],
}

// #828 sweep: the one deploy opened whole (#817 matched it; kept in the sweep), and the not-found page.
SCREENS.deploy = {
	live: '/w1/deployments/d-3099',
	v6: '#/deploy/d-3115',
	liveReady: 'h1',
	v6Steps: async (page) => {
		await page.waitForTimeout(1500)
	},
	pairs: [
		['title', 'main h1', '.h1'],
		['section heading', 'main h2', '.h2'],
	],
}

SCREENS.notfound = {
	live: '/w1/no-such-page',
	v6: '#/no-such-page',
	liveReady: 'main',
	pairs: [
		['title', 'main h1', '.empty p.h2', { text: true }],
		['message', 'main h1 + p', '.empty p:nth-of-type(2)', { text: true }],
	],
}

/** #837 Who reaches it: a database's parts, users and tunnel as lines (redesign/v7 reach837.js). */
SCREENS.reach837 = {
	live: '/w1/apps/teme/settings?part=postgres&sec=users',
	v6: '#/app/telema/settings/pg',
	liveReady: 'h1',
	pairs: [['group title', 'main h2', '.h2']],
}
