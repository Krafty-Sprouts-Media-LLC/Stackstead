// Servers, one server, the control server and Add a server, held to v10 since #2046 step 5 (redesign/v10
// views.js VIEWS.servers, operations.js serverOverview81 and ownLog10, core/views/servers7.js
// ctl7Overview and joinServer, welcome.css .ctl11 and .join11, with ?now=1; built in routes/servers/ and
// routes/settings/ws/ControlPage.tsx). Their v7 screens in visual/screens.mjs are retired with it.
// The dev seed's servers have no helper, so they fall silent: they are answered as reporting here.
import { opens } from './opened.mjs'

const SEED = "the dev seed's own servers, apps and figures, not the drawing's sample"
/** Columns that share the page's width: the same columns, a few pixels apart on the shell's wider sides. */
const WIDTH = ['grid-template-columns']

const MIN = 'the same size: a box in a grid or flex column has its own least height'
const CLIP = "the panel clips its rows, so a row's colour under the pointer keeps the panel's round corners"
const HEADING = "the dashboard's one panel heading (components/panel.tsx), shared by every panel"
const PANEL =
	"the dashboard's one panel (components/panel.tsx): its heading and its body hold the sides, on its hairline"
const each = (n, props, why) => Object.fromEntries(props.map((k) => [`${n} ${k}`, why]))
const SIDES = ['padding-top', 'padding-right', 'padding-bottom', 'padding-left']
/** The differences of a panel that clips its rows, and of a heading. */
const clips = (n) => each(n, ['overflow-x', 'overflow-y'], CLIP)
const heading = (n) => each(n, ['padding-top', 'padding-bottom', 'row-gap', 'column-gap'], HEADING)

/** Every server reports, with a share of its size in use; apps-01's disk is as full as the drawing's. */
export const reporting = async (p) => {
	const up = (s) => {
		if (!s?.memTotalBytes) return
		const at = new Date().toISOString()
		Object.assign(s, {
			status: 'online',
			statusSentence: 'Online.',
			lastSeenAt: at,
			roomBytes: Math.round(s.memTotalBytes * 0.46),
			latest: {
				at,
				cpuPct: 23,
				memUsedBytes: s.memTotalBytes * 0.42,
				diskUsedBytes: s.diskTotalBytes * (s.name === 'apps-01' ? 0.81 : 0.45),
				load1: 0.4,
			},
		})
	}
	const answer = async (r, change) => {
		if (r.request().method() !== 'GET') return r.continue()
		const res = await r.fetch()
		const body = await res.json()
		change(body)
		await r.fulfill({ response: res, json: body })
	}
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/servers(\/[^/?]+)?(\?.*)?$/, (r) =>
		answer(r, (b) => (b.servers ? b.servers.forEach(up) : up(b))),
	)
	const GB = 1024 ** 3
	await p.route(/\/servers\/[^/]+\/disk$/, (r) =>
		r.fulfill({
			json: {
				at: new Date().toISOString(),
				appsData: 61 * GB,
				kept: 22 * GB,
				logs: 6 * GB,
				unused: 9.4 * GB,
				other: 11.6 * GB,
				otherName: 'Dokploy',
				buildCache: 0,
				backups: 0,
				canClear: true,
				clearable: [{ id: 'a', name: 'old', bytes: 9.4 * GB }],
			},
		}),
	)
	await p.route(/\/servers\/[^/]+\/volumes$/, (r) =>
		r.fulfill({ json: { at: new Date().toISOString(), unused: [], held: [], kept: [] } }),
	)
	await p.route(/\/overview\?/, (r) =>
		answer(r, (b) => {
			for (const s of b.servers ?? [])
				for (const a of s.apps)
					for (const q of a.parts)
						Object.assign(q, { memBytes: 180 * 1024 ** 2, limitBytes: 768 * 1024 ** 2, cpuPct: 2 })
		}),
	)
}

const page = (name, drawn, live, first, elements, deliberate = {}, more = {}) => ({
	name,
	drawing: 'v10',
	draw: `#/${drawn}`,
	live,
	routes: reporting,
	prepareLive: (p) => p.waitForSelector(`[data-v7="${first}"]`, { timeout: 30000 }),
	elements: elements.map((e) => ({ data: SEED, ...e })),
	deliberate,
	...more,
})

export const servers = page(
	'servers',
	'servers',
	'/servers',
	'fleet',
	[
		{ name: 'title', draw: '.title8' },
		{ name: 'fleet', draw: '.fleet8' },
		{ name: 'fleet-head', draw: '.fleet8 > header' },
		{ name: 'server', draw: '.fleet8 article' },
		{ name: 'load', draw: '.fleet8 .load8', skip: WIDTH },
		{ name: 'where', draw: '.dash8 > .panel8:not(.fleet8)' },
		{ name: 'map-host', draw: '.map8 a' },
	],
	{ ...clips('fleet'), 'title position': 'nothing inside it is placed from it' },
)

/** The refreshed drawing gives these pages a slightly smaller panel heading than every other page has. */
const oneHeading = (n) => each(n, [...SIDES, 'row-gap', 'column-gap', 'min-height'], HEADING)
const MACHINE = {
	'app-head margin-bottom': 'the page spaces what is under it, tabs on a phone included',
	...each(
		'app-meta',
		['display', 'row-gap', 'column-gap', 'flex-wrap'],
		'a line of facts that wraps between them, as on every tab',
	),
	...oneHeading('use-head'),
	...oneHeading('disk-head'),
	...oneHeading('details-head'),
}
const HOST = [
	{ name: 'app-head', draw: '.hostTitle10' },
	{ name: 'h1', draw: '.hostTitle10 h1' },
	{ name: 'app-meta', draw: '.hostTitle10 p' },
	{ name: 'use', draw: '.hostGraph10' },
	{ name: 'use-head', draw: '.hostGraph10 > header' },
	{ name: 'meters', draw: '.hostMeters10', skip: WIDTH },
	{ name: 'meter-on', draw: '.hostMeters10 [aria-pressed=true]' },
	{ name: 'meter', draw: '.hostMeters10 [aria-pressed=false]' },
	{ name: 'disk', draw: '.hostDisk10' },
	{ name: 'disk-head', draw: '.hostDisk10 > header' },
	{ name: 'disk-in', draw: '.hostDiskInner10' },
	{ name: 'disk-ring', draw: '.diskArc10' },
	{ name: 'disk-legend', draw: '.hostDiskInner10 dl', skip: WIDTH },
	{ name: 'details', draw: '.hostInfo10' },
	{ name: 'details-head', draw: '.hostInfo10 > header' },
	{ name: 'detail', draw: '.hostInfo10 dl > div' },
]

export const server = page(
	'server',
	'server/apps-01',
	'/servers/apps-01',
	'disk-ring',
	[
		...HOST,
		{ name: 'usage', draw: '.hostApps10' },
		{ name: 'usage-head', draw: '.hostApps10 > header' },
		{ name: 'usage-labels', draw: '.hostHead10', skip: WIDTH, optional: 'a phone has no headings, in both' },
		{ name: 'usage-row', draw: '.hostRow10:not(.hostHead10)', skip: WIDTH },
		{ name: 'allocation', draw: '.allocation81' },
		{ name: 'allocation-head', draw: '.allocation81 > header' },
		{ name: 'planner', draw: '.projection81' },
		{ name: 'estimate', draw: '#estimate81', skip: WIDTH },
	],
	{
		...MACHINE,
		...each('estimate', ['margin-right', 'margin-left'], PANEL),
		...clips('usage'),
		...oneHeading('usage-head'),
		'usage-head justify-content': 'the find box is at the right in both',
		...oneHeading('allocation-head'),
	},
	{ drawing: 'v10-refresh' },
)

export const serverLogs = page(
	'server-logs',
	'server/control-01/logs',
	'/control/logs',
	'own-log',
	[
		// Its heading is the one the Overview compares.
		{ name: 'own-log', draw: '.console81' },
		{ name: 'own-log-head', draw: '.console81 > header' },
		{ name: 'own-stream', draw: '.stream81' },
	],
	heading('own-log-head'),
)

export const serverTerminal = page(
	'server-terminal',
	'server/apps-01/terminal',
	'/servers/apps-01/terminal',
	'term-desk',
	[
		{ name: 'term-desk', draw: '.termdesk10', skip: WIDTH },
		{ name: 't7-panel', draw: '.t7-panel' },
		{ name: 'commands', draw: '.termShelf10' },
		{ name: 'command', draw: '.termShelf10 .t7-try' },
	],
	{
		't7-panel min-height': MIN,
		'command grid-template-columns':
			'the shelf is two pixels wider in the drawing, which draws its hairline inside',
	},
	{ drawing: 'v10-refresh' },
)

export const control = page(
	'control',
	'server/control-01',
	'/control',
	'disk-ring',
	[
		...HOST,
		{ name: 'up-link', draw: '.upLink10' },
		{ name: 'looks', draw: '.helperList10' },
		{ name: 'looks-head', draw: '.helperList10 > header' },
		{ name: 'looks-row', draw: '.helperList10 > a', skip: WIDTH },
	],
	{
		...MACHINE,
		...clips('looks'),
		...oneHeading('looks-head'),
		'up-link box-shadow': "every panel's own faint lift",
	},
	{ drawing: 'v10-refresh' },
)

export const addServer = page(
	'add-server',
	'new/server',
	'/new/server',
	'join-main',
	[
		{ name: 'join-title', draw: '.joinView10 > h1' },
		{ name: 'join-main', draw: '.joinMain10' },
		{ name: 'join-steps', draw: '.joinSteps10' },
		{ name: 'join-step', draw: '.joinSteps10 > div:nth-of-type(2)' },
		{ name: 'join-hint', draw: '.joinHint10' },
	],
	{},
	{ drawing: 'v10-refresh' },
)

/** The control server part way through an update, as the drawing opens. */
const updating = async (p) => {
	await reporting(p)
	await p.route(/\/api\/v1\/admin\/updates$/, async (r) => {
		const res = await r.fetch()
		await r.fulfill({
			json: {
				...(await res.json()),
				running: 'v0.6.0-rc.3',
				channel: 'rc',
				sourceSet: true,
				bucket: 'stackstead-releases',
				backupSet: true,
				offer: { version: 'v0.6.0-rc.4', channel: 'rc', date: '2026-12-23', changelog: 'Notes.' },
				progress: { version: 'v0.6.0-rc.4', step: 'updating', error: '' },
			},
		})
	})
}
const FLUID = "it follows the page's width, a few pixels apart on the shell's sides"
export const updates = page(
	'updates',
	'server/control-01/settings/updates',
	'/control/settings?sec=updates',
	'up-hero',
	[
		{ name: 'up-hero', draw: '.upHero10' },
		{ name: 'up-text', draw: '.upText10' },
		{ name: 'up-title', draw: '.upHero10 h2' },
		{ name: 'up-versions', draw: '.upVersions10' },
		{ name: 'up-say', draw: '.upHero10 p' },
		{ name: 'up-art', draw: '.upArt10' },
		{ name: 'up-steps', draw: '.upProgressPanel10' },
		{ name: 'up-timeline', draw: '#upTimeline10', skip: WIDTH },
		{ name: 'up-step', draw: '.upStep10' },
		{ name: 'up-servers', draw: '.upSide10 > .upPanel10:first-child' },
		{ name: 'up-host', draw: '.upHost10:nth-of-type(2)' },
		{ name: 'up-summary', draw: '.upSummary10' },
	],
	{
		...each('up-hero', ['padding-top', 'padding-right', 'padding-bottom', 'padding-left'], FLUID),
		...each('up-title', ['font-size', 'letter-spacing', 'line-height'], FLUID),
		'up-art top': 'half of the banner, which is as tall as its words',
		'up-hero min-height': MIN,
		'up-versions flex-wrap': 'a long version goes to the next line',
		'up-timeline border-top-width':
			"the line under the heading is the list's, so a last result can stand between",
		'up-step grid-template-columns':
			'the last column says Done, Now or Waiting: how long each took is not known',
		...clips('up-servers'),
		...Object.fromEntries(
			['up-hero', 'up-steps', 'up-servers', 'up-summary'].map((n) => [
				`${n} box-shadow`,
				"every panel's own faint lift",
			]),
		),
	},
	{ drawing: 'v10-refresh', routes: updating },
)

/** What it opens (#2178). */
updates.states = [
	...(updates.states ?? []),
	opens('side', 'notes', {
		draw: 'button:has-text("Release notes")',
		live: 'button:has-text("Release notes")',
		words: 'the notes of the release GitHub has, not the drawing’s',
		foot: false,
	}),
	opens('side', 'settings', {
		draw: 'button:has-text("Edit")',
		live: 'button:has-text("Edit")',
		words: 'this installation’s own settings',
		// Each of its forms has its own button.
		foot: false,
	}),
]
