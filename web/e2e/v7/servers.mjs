// Servers, one server, the control server and Add a server, held to v10 since #2046 step 5 (redesign/v10
// views.js VIEWS.servers, operations.js serverOverview81 and ownLog10, core/views/servers7.js
// ctl7Overview and joinServer, welcome.css .ctl11 and .join11, with ?now=1; built in routes/servers/ and
// routes/settings/ws/ControlPage.tsx). Their v7 screens in visual/screens.mjs are retired with it.
// The dev seed's servers have no helper, so they fall silent: they are answered as reporting here.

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
/** The differences of a panel that clips its rows, of a heading, and of a whole panel drawn with its own sides. */
const clips = (n) => each(n, ['overflow-x', 'overflow-y'], CLIP)
const heading = (n) => each(n, ['padding-top', 'padding-bottom', 'row-gap', 'column-gap'], HEADING)
const surface = (n) => each(n, [...SIDES, 'border-top-color', 'border-bottom-color'], PANEL)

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

const HEAD = [
	{ name: 'app-head', draw: '.app-head' },
	{ name: 'h1', draw: '.app-head .h1' },
	{ name: 'app-meta', draw: '.app-meta' },
	{ name: 'checks', draw: '.sv7-parts' },
]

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

export const server = page(
	'server',
	'server/apps-01',
	'/servers/apps-01',
	'allocation',
	[
		...HEAD,
		{ name: 'allocation', draw: '.allocation81' },
		{ name: 'allocation-head', draw: '.allocation81 > header' },
		{ name: 'planner', draw: '.projection81' },
		{ name: 'estimate', draw: '#estimate81', skip: WIDTH },
		{ name: 'usage', draw: '.usage81' },
		{ name: 'usage-head', draw: '.usage81 > header' },
		{ name: 'usage-row', draw: '.usage81 article', skip: WIDTH },
		{ name: 'fold', draw: '.fold81' },
	],
	each('estimate', ['margin-right', 'margin-left'], PANEL),
)

export const serverLogs = page(
	'server-logs',
	'server/control-01/logs',
	'/control/logs',
	'own-log',
	[
		...HEAD,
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
	't7-panel',
	[
		{ name: 't7-panel', draw: '.t7-panel' },
		{ name: 't7-top', draw: '.t7-top' },
		{ name: 'commands', draw: '.commands82' },
		{ name: 'command', draw: '.commands82 .t7-try' },
	],
	{ 't7-panel min-height': MIN },
)

export const control = page(
	'control',
	'server/control-01',
	'/control',
	'looks',
	[
		...HEAD,
		{ name: 'looks', draw: '.looks11' },
		{ name: 'looks-head', draw: '.looks11 > header' },
		{ name: 'looks-row', draw: '.looks11 > a', skip: WIDTH },
		{ name: 'what', draw: '.is11' },
		{ name: 'what-head', draw: '.is11 > header' },
		{ name: 'what-row', draw: '.is11 .flex10' },
	],
	{ ...clips('looks'), ...clips('what'), ...heading('looks-head'), ...heading('what-head') },
)

export const addServer = page(
	'add-server',
	'new/server',
	'/new/server',
	'join-run',
	[
		{ name: 'title', draw: '.head10', skip: WIDTH },
		{ name: 'steps', draw: '.steps10' },
		{ name: 'join-name', draw: '.sections10 > .surface10' },
		{ name: 'join-need', draw: '.need11' },
	],
	{ ...surface('join-name'), ...surface('join-need') },
)
