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

// ---- V7 lists (redesign/v7 views/lists7.js): one number line, one lined-up table.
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
