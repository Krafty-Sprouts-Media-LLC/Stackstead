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

// Home's v7 compare (home7) is gone: the Overview is measured against v10 by e2e/v7/home.mjs (#2046 step 3).

// A server's, the control server's and the server list's v7 compares are gone: e2e/v7/servers.mjs measures them
// against v10 (#2046 step 5).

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
