// Which pages the match check (web/e2e/match.mjs) compares in a CI run,
// and which share of them each shard takes (#1818). Pure functions: the entry
// point that reads files and the environment is select-cli.mjs.
//
// A full run (every page) is the default. Only an ordinary pull request into
// main may narrow it, and only when every changed file that can reach a page
// is claimed by that page; any file nobody claims means every page, because
// being safe matters more than being quick.
//
// What a page owns:
// - its spec file and every file that spec imports (derived from the imports,
//   so a fixture shared by several specs counts for each of them, and a new
//   import cannot drift out of the list);
// A drawing's views share one script namespace and one stylesheet, so any change under
// redesign/v10 or redesign/v10-refresh means every page held to that drawing.
// - the dashboard files listed in OWNS below (leaf route files only: a file
//   several tabs go through, like AppSection.tsx, is nobody's and means all).

import { posix } from 'node:path'

/** Dashboard files (relative to the repository root) that only these pages show. A trailing `/**` is a folder. */
const DEPLOYMENTS = ['web/src/routes/apps/AppDeployments.tsx', 'web/src/routes/apps/deploy-words.ts']
const OVERVIEW = [
	'web/src/routes/apps/overview-blocks.tsx',
	'web/src/routes/apps/overview-how.tsx',
	'web/src/routes/apps/app-architecture.tsx',
	'web/src/routes/apps/app-performance.tsx',
	'web/src/routes/apps/arch-map.tsx',
	'web/src/routes/apps/copies-fold.tsx',
	'web/src/routes/apps/orbit.tsx',
	'web/src/routes/apps/orbit-shape.ts',
	'web/src/routes/apps/part-inspector.tsx',
]
const DIAGNOSTICS = [
	'web/src/routes/apps/AppDiagnostics.tsx',
	'web/src/routes/apps/timeline.tsx',
	'web/src/routes/apps/resource-use.tsx',
	'web/src/routes/apps/part/AppLogs.tsx',
	'web/src/components/logs7.tsx',
]
const VARIABLES = [
	'web/src/routes/apps/AppVariables.tsx',
	'web/src/routes/apps/variable-rows.tsx',
	'web/src/routes/apps/variable-names.ts',
]
export const OWNS = {
	// The frame is compared on the Deployments tab (placement included), so it shares its claims.
	frame: DEPLOYMENTS,
	// Overview, map and map-proxy are one URL and one grid (the map checks on-screen position).
	overview: OVERVIEW,
	deployments: DEPLOYMENTS,
	// An app's alerts and the workspace's share the open problem and the rows that ended.
	'app-alerts': [
		'web/src/routes/apps/AppAlerts.tsx',
		'web/src/routes/alerts/AlertsPage.tsx',
		'web/src/routes/alerts/ended.tsx',
	],
	ids: ['web/src/routes/apps/on-server.tsx', 'web/src/components/code-copy.tsx'],
	// Metrics and Logs are one page in two orders.
	logs: DIAGNOSTICS,
	metrics: DIAGNOSTICS,
	terminal: ['web/src/routes/apps/part/Terminal.tsx', 'web/src/components/terminal/**'],
	files: ['web/src/routes/apps/AppFiles.tsx', 'web/src/routes/apps/SftpCard.tsx'],
	variables: VARIABLES,
	'variable-needs': VARIABLES,
	addresses: ['web/src/routes/apps/AppDomains.tsx'],
	settings: [
		'web/src/routes/apps/AppSettings.tsx',
		'web/src/routes/apps/settings-board.tsx',
		'web/src/routes/apps/settings-words.ts',
		'web/src/routes/apps/part-bar.tsx',
	],
	'ws-settings': ['web/src/routes/settings/ws/WorkspaceSettings.tsx'],
	'server-settings': ['web/src/routes/servers/ServerSettings.tsx'],
	'control-settings': [
		'web/src/routes/settings/ws/ControlServerSettings.tsx',
		'web/src/routes/settings/ControlSettings.tsx',
	],
	map: OVERVIEW,
	'map-proxy': OVERVIEW,
	restore: ['web/src/routes/backups/RestorePage.tsx', 'web/src/routes/backups/restore-settings.ts'],
	moves: ['web/src/routes/imports/ImportsPage.tsx'],
	move: ['web/src/routes/imports/ImportPage.tsx', 'web/src/routes/imports/steps/**'],
	'add-app': [
		'web/src/routes/apps/AddAppPage.tsx',
		'web/src/routes/apps/AddAppDeploy.tsx',
		'web/src/routes/apps/AddAppParts.tsx',
		'web/src/routes/apps/add-app-queries.ts',
	],
	// The workspace Overview's own panels; HomePage.tsx draws the first run too, so it is nobody's.
	home: [
		'web/src/routes/home/overview-panels.tsx',
		'web/src/routes/home/overview-performance.tsx',
		'web/src/routes/home/overview-layout.ts',
	],
	'home-empty': ['web/src/routes/home/FirstRun.tsx'],
	servers: ['web/src/routes/servers/ServersPage.tsx'],
	server: [
		'web/src/routes/servers/ServerPage.tsx',
		'web/src/routes/servers/memory.tsx',
		'web/src/routes/servers/volumes.tsx',
	],
	'server-logs': ['web/src/routes/servers/OwnLogs.tsx'],
	'server-terminal': [],
	control: ['web/src/routes/settings/ws/ControlPage.tsx'],
	updates: ['web/src/routes/settings/ControlUpdates.tsx', 'web/src/routes/settings/update-art.tsx'],
	'add-server': ['web/src/routes/servers/AddServerPage.tsx'],
	// app-list.tsx draws Home's panel too, so it is nobody's.
	apps: ['web/src/routes/apps/AppsPage.tsx'],
	'deployment-list': ['web/src/routes/deployments/DeploymentsPage.tsx'],
	alerts: ['web/src/routes/alerts/AlertsPage.tsx', 'web/src/routes/alerts/ended.tsx'],
	activity: ['web/src/routes/activity/ActivityPage.tsx'],
	'address-list': ['web/src/routes/addresses/AddressesPage.tsx', 'web/src/routes/addresses/Checkins.tsx'],
	backups: [
		'web/src/routes/backups/BackupsPage.tsx',
		'web/src/routes/backups/RestoreTestBox.tsx',
		'web/src/routes/backups/DeletedApps.tsx',
	],
	// auth/layout.tsx also holds FormError, which every form shows, so it is nobody's.
	signin: [
		'web/src/auth/door-art.tsx',
		'web/src/routes/auth/SignInPage.tsx',
		'web/src/routes/auth/CodePage.tsx',
		'web/src/routes/auth/ForgotPage.tsx',
		'web/src/routes/auth/ResetPage.tsx',
		'web/src/routes/auth/SetupPage.tsx',
	],
	invite: ['web/src/auth/door-art.tsx', 'web/src/routes/auth/InvitePage.tsx'],
	'github-return': ['web/src/routes/settings/GitHubLanding.tsx'],
	lost: ['web/src/routes/misc/NotFoundPage.tsx'],
	way: ['web/src/routes/apps/ProjectStandard.tsx', 'web/src/routes/apps/MailOffers.tsx'],
	people: ['web/src/routes/settings/ws/People.tsx'],
	environments: ['web/src/routes/apps/AppEnvironments.tsx', 'web/src/routes/apps/previews-list.tsx'],
}

const SPEC_DIR = 'web/e2e/match/'

/**
 * The drawings a page can be compared with, and the widths each is reviewed at. v10 draws phones too.
 * v10-refresh is the owner's later drawing of some of v10's pages (2026-12-23), packed into one file;
 * app-settings is that file with an app's settings drawn again (2026-12-26, #2463), and variables is
 * app-settings with an app's Variables drawn again (2026-12-26, #2478). app-alerts is app-settings with
 * an app's own alerts (2027-01-01, #2530), and ids is app-settings with IDs (2026-12-27, #2493).
 */
const WIDTHS = {
	'app-alerts': [1440, 1920, 390],
	ids: [1440, 390],
	variables: [1440, 1920, 390],
	v10: [1440, 1920, 390],
	'v10-refresh': [1440, 1920, 390],
	'app-settings': [1440, 1920, 390],
}

/** The drawing a page is held to, as its spec names it. None, or an unknown one, stops the run. */
export function drawingOf(page) {
	const drawing = page.drawing
	if (!drawing || !Object.hasOwn(WIDTHS, drawing))
		throw new Error(`${page.name}: there is no drawing ${drawing}`)
	return drawing
}

/** The file a page is compared with. v10 also draws what is planned (#2091); `?now=1` leaves that out. */
// v10 takes its theme from the address, not the browser's (workspace.js: ?theme=dark), so a dark run asks for it.
export const drawingPage = (page) =>
	({
		v10: `v10/index.html?now=1${process.env.THEME === 'dark' ? '&theme=dark' : ''}`,
		'v10-refresh': `v10-refresh/stackstead-v10-refresh.html${process.env.THEME === 'dark' ? '?theme=dark' : ''}`,
		'app-settings': `app-settings/index.html${process.env.THEME === 'dark' ? '?theme=dark' : ''}`,
		'app-alerts': `app-alerts/index.html${process.env.THEME === 'dark' ? '?theme=dark' : ''}`,
		ids: `ids/index.html${process.env.THEME === 'dark' ? '?theme=dark' : ''}`,
		variables: `variables/index.html${process.env.THEME === 'dark' ? '?theme=dark' : ''}`,
	})[drawingOf(page)]

/** The widths a page is compared at: its own, else its drawing's. */
export const widthsOf = (page) => page.widths ?? WIDTHS[drawingOf(page)]

/** What one comparison costs: a screen per state and width (match.mjs: the page itself, then each of its states). */
export function pageCost(page) {
	const defaultWidths = widthsOf(page).length
	const screens = [defaultWidths]
	for (const s of page.states ?? []) screens.push(s.widths?.length ?? defaultWidths)
	return screens.reduce((a, b) => a + b, 0)
}

const matches = (pattern, file) =>
	pattern.endsWith('/**') ? file.startsWith(pattern.slice(0, -2)) : pattern === file

const isTest = (f) => /\.test\.[cm]?[jt]sx?$/.test(f)

/**
 * The relative files a spec's text imports: `from '...'`, `import '...'` and `import('...')`, in single,
 * double or backtick quotes. `readable` is false when an import cannot be followed (a computed
 * `import(expr)`, or a template with a placeholder), and the caller then treats the spec as touching everything.
 */
export function importsOf(text) {
	const files = []
	let readable = true
	const quoted = /(?:\bfrom\s*|\bimport\s*\(?\s*)(['"`])([^'"`]*)\1/g
	for (const m of text.matchAll(quoted)) {
		if (m[2].includes('${')) readable = false
		else if (m[2].startsWith('.')) files.push(m[2])
	}
	// import( followed by anything but a plain string.
	if (/\bimport\s*\(\s*(?!['"`])/.test(text)) readable = false
	return { files, readable }
}

/** `rel` as imported from `from` (both from the repository root), with `./` and `../` folded away. */
export const resolveImport = (from, rel) => posix.normalize(posix.join(posix.dirname(from), rel))

/**
 * The spec files each page owns under web/e2e/match. `pages` is PAGES; `specs` is
 * { 'web/e2e/match/x.mjs': { text, exports: [values] } } for every spec file, so the page a file defines is found
 * by identity, not by name. `unreadable` is set when a file in the page's closure has an import that cannot
 * be followed or a file that is not among `specs`.
 */
export function specOwnership(pages, specs) {
	const closure = (file, seen, state) => {
		if (seen.has(file)) return
		seen.add(file)
		if (!specs[file]) {
			state.unreadable = true
			return
		}
		const { files, readable } = importsOf(specs[file].text)
		if (!readable) state.unreadable = true
		for (const rel of files) closure(resolveImport(file, rel), seen, state)
	}
	const out = {}
	for (const page of pages) {
		const home = Object.keys(specs).filter((f) => specs[f].exports.includes(page))
		const files = new Set()
		const state = { unreadable: home.length === 0 }
		for (const f of home) closure(f, files, state)
		out[page.name] = { files: [...files], unreadable: state.unreadable }
	}
	return out
}

/** Every page's claims: spec files from `specOwnership`, dashboard files from OWNS. */
export function ownersOf(pages, specs, owns = OWNS) {
	const spec = specOwnership(pages, specs)
	const out = {}
	for (const p of pages) out[p.name] = { ...spec[p.name], src: owns[p.name] ?? [], drawing: drawingOf(p) }
	return out
}

/** Whether a file can affect what any page looks like, for files outside the places the claims cover. */
function touchesEverything(f) {
	if (f.startsWith('web/src/') || f.startsWith('web/e2e/')) return null
	if (f.startsWith('.github/')) return 'a workflow file'
	// The dev database and the command that starts the dev stack: every page runs on them.
	if (f.startsWith('deploy/dev/') || f.startsWith('tools/task'))
		return 'the dev stack (deploy/dev, tools/task)'
	if (f.startsWith('web/')) return 'a shared dashboard file (package files, build config, index.html, public)'
	// The dev seed and the API it answers with are Go code.
	if (/\.go$|^go\.(mod|sum)$|^(internal|cmd|tools)\//.test(f)) return 'Go code (the dev seed and the API)'
	return false // docs, notes, the other drawings, ...: no page shows them
}

/**
 * Chooses the pages. `event` is the GitHub event name, `headRef` the pull request's branch,
 * `files` the changed files from the repository root. Returns { all, reason, pages (names, in order), lines }.
 */
export function choose({ event, headRef = '', files = [] }, pageNames, owners) {
	if (event !== 'pull_request')
		return full(pageNames, `a ${event || 'non-pull-request'} run always compares every page`)
	if (headRef.startsWith('release/'))
		return full(pageNames, `a release pull request (${headRef}) always compares every page`)
	const chosen = new Set()
	const lines = []
	let everything = null
	for (const f of [...files].sort()) {
		const why = classify(f, pageNames, owners)
		if (why.skip) continue
		if (why.all) {
			everything ??= `${f}: ${why.all}`
			lines.push(`${f} -> every page (${why.all})`)
		} else {
			for (const n of why.pages) chosen.add(n)
			lines.push(`${f} -> ${why.pages.join(', ')}`)
		}
	}
	if (everything) return { ...full(pageNames, `a changed file can affect every page: ${everything}`), lines }
	const pages = pageNames.filter((n) => chosen.has(n))
	const reason = lines.length
		? 'the changed files chose these pages'
		: 'no changed file can affect a page, so none is compared'
	return { all: false, reason, pages, lines }
}

function full(pageNames, reason) {
	return { all: true, reason, pages: [...pageNames], lines: [] }
}

function classify(f, pageNames, owners) {
	// v10's views share one script namespace: a change there means every page rebuilt to it, and no other.
	const drawn = f.match(/^redesign\/(v10|v10-refresh|app-settings|app-alerts|ids|variables)\//)?.[1]
	if (drawn) {
		const pages = pageNames.filter((n) => owners[n].drawing === drawn)
		return pages.length ? { pages } : { skip: true }
	}
	const own = touchesEverything(f)
	if (own) return { all: own }
	if (own === false) return { skip: true }
	if (isTest(f) && f.startsWith('web/src/')) return { skip: true } // a test changes no page
	let hit = null
	if (f.startsWith('web/src/')) hit = pageNames.filter((n) => owners[n].src.some((p) => matches(p, f)))
	else if (f.startsWith(SPEC_DIR)) hit = pageNames.filter((n) => owners[n].files.includes(f))
	if (hit?.some((n) => owners[n].unreadable)) return { all: 'a spec that imports it cannot be read in full' }
	if (hit?.length) return { pages: hit }
	return { all: 'no page claims it, and it can affect pages' }
}

/**
 * Splits `names` over `total` shards by cost (largest first, each to the lightest shard; ties go to the
 * lower shard, equal costs to the earlier name), and returns shard `index` (1-based) with every shard's total.
 */
export function shardOf(names, costOf, index, total) {
	const shards = Array.from({ length: total }, () => ({ names: [], cost: 0 }))
	const order = [...names].sort((a, b) => costOf(b) - costOf(a) || (a < b ? -1 : a > b ? 1 : 0))
	for (const n of order) {
		const s = shards.reduce((best, x) => (x.cost < best.cost ? x : best))
		s.names.push(n)
		s.cost += costOf(n)
	}
	const mine = shards[index - 1]
	return {
		names: names.filter((n) => mine.names.includes(n)),
		cost: mine.cost,
		costs: shards.map((s) => s.cost),
	}
}
