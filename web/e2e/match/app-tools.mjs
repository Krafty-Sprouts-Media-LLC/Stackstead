// An app's tools, held to v10 since #2046 step 4b (redesign/v10 interiors.js and interiors.css, tools.js and
// tools.css, over v7's tables, with ?now=1): Deployments, Metrics, Logs, Terminal, Files, Variables and
// Addresses.
// The dev seed's Telema is its own: its parts, deploys, lines, variables and addresses are not the drawing's
// sample, so each box's words, icons and height follow them (`data`); its looks are compared.
import { opens } from './opened.mjs'

const SEED = "the dev seed's own Telema, not the drawing's sample"
/** Columns that share the page's width: the same columns, a few pixels apart on the shell's wider sides. */
const WIDTH = ['grid-template-columns']
const GROUND = "the dashboard's one quiet ground for table heads and feet (--side), shared by every table"
const GAP = 'the space between the boxes is the grid that holds them, not a margin on each'
const RULE = 'a line parts the panel heading from what is under it; the drawing parts them by ground alone'
const MIN = 'the same size: a box in a grid or flex column has its own least height'
const CLEAR = 'its panel shows through, which is the same white'
const MONO = "the dashboard's 13px text has a 19.5px line, half a pixel less than drawn"
const NO_TRAFFIC = 'the dev seed sends no traffic and has no server, so its figures and lines say so'

/** One page of an app: the tool's heading is Environments' to compare (environments.mjs). */
const tool = (name, path, first, elements, deliberate = {}, more = {}) => ({
	name,
	drawing: 'v10',
	draw: `#/app/telema/${path}`,
	live: `/apps/telema/${path}`,
	prepareLive: (p) => p.waitForSelector(`[data-match="${first}"]`, { timeout: 30000 }),
	elements: elements.map((e) => ({ data: SEED, ...e })),
	deliberate,
	...more,
})

/** Terminal, Variables and Addresses are drawn again in the refreshed v10 (redesign/v10-refresh refresh-tools.js). */
const REFRESH = { drawing: 'v10-refresh' }

/** What lays out a row, and what makes a panel. */
const ROW = [
	'display',
	'padding-top',
	'padding-right',
	'padding-bottom',
	'padding-left',
	'row-gap',
	'column-gap',
	'align-items',
	'justify-content',
	'flex-wrap',
]
const PANEL = [
	'background-color',
	'border-top-width',
	'border-right-width',
	'border-bottom-width',
	'border-left-width',
	'border-top-color',
	'border-bottom-color',
	'border-top-left-radius',
	'border-bottom-right-radius',
	'box-shadow',
	'min-height',
]

export const deployments = tool(
	'deployments',
	'deployments',
	'history',
	[
		// The panel, then its first row: the drawing's one box also holds what starts a deploy (#1794) here.
		{ name: 'livebuild', draw: '.livebuild82', skip: ROW },
		{ name: 'live-now', draw: '.livebuild82', skip: PANEL },
		{ name: 'history', draw: '.history82' },
		{ name: 'history-head', draw: '.history82 > header' },
		{ name: 'history-row', draw: '.history82 > a', skip: WIDTH },
		{ name: 'history-code', draw: '.history82 > a > code' },
		{ name: 'history-at', draw: '.history82 > a > time' },
	],
	{
		'history min-height': MIN,
		'history-row position': 'the title is the link and covers its row, so the row is what it is placed in',
		'history-row transition-duration': "the dashboard's rows fade under the pointer, as every list does",
		'history-row transition-property': "the dashboard's rows fade under the pointer, as every list does",
	},
)

/** Metrics and Logs are one page in two orders. */
const DIAGNOSTICS = {
	'logs min-height': MIN,
	'timeline display': 'a column here, so its link stays at the foot when the chart beside it is taller',
}

export const metrics7 = tool(
	'metrics',
	'metrics',
	'usage',
	[
		{ name: 'perf', data: NO_TRAFFIC, draw: '.perf8' },
		{ name: 'perf-head', draw: '.perf8 > header' },
		{ name: 'timeline', draw: '.incident81' },
		{ name: 'timeline-head', draw: '.incident81 > header' },
		// Its log is on Logs alone since #2463 (redesign/app-settings): Metrics has charts only.
		{ name: 'usage', data: NO_TRAFFIC, draw: '.usage81' },
		{ name: 'usage-head', draw: '.usage81 > header' },
	],
	DIAGNOSTICS,
)

export const logs = tool(
	'logs',
	'logs',
	'logs',
	[
		{ name: 'logs', data: NO_TRAFFIC, draw: '.logs81' },
		{ name: 'logs-head', draw: '.logs81 > header' },
		{ name: 'log-filters', draw: '.filters81' },
		{ name: 'perf', data: NO_TRAFFIC, draw: '.perf8' },
		{ name: 'timeline', draw: '.incident81' },
		{ name: 'usage', data: NO_TRAFFIC, draw: '.usage81' },
	],
	DIAGNOSTICS,
)

const SCROLLS = 'the real terminal scrolls its own lines inside the box; the drawing scrolls the box'
export const terminal7 = tool(
	'terminal',
	'terminal',
	'term-desk',
	[
		{ name: 'term-desk', draw: '.termdesk10', skip: WIDTH },
		// Its parts are the choice every page has at its top (#2463), held to its drawing on Settings.
		{ name: 't7-panel', draw: '.t7-panel' },
		{ name: 't7-box', draw: '.t7-box' },
		{ name: 'commands', draw: '.termShelf10' },
		{ name: 'command', draw: '.termShelf10 .t7-try' },
	],
	{
		't7-box overflow-x': SCROLLS,
		't7-box overflow-y': SCROLLS,
		't7-panel min-height': MIN,
		'command grid-template-columns':
			'the shelf is two pixels wider in the drawing, which draws its hairline inside',
	},
	REFRESH,
)

/** The drawing's Telema keeps its files off the server, so the app that keeps none is the one compared. */
export const files7 = tool(
	'files',
	'files',
	'f7-empty',
	[
		{ name: 'f7-empty', draw: '.f7-empty' },
		{ name: 'f7-empty-t', draw: '.f7-empty .t' },
		{ name: 'f7-empty-c', draw: '.f7-empty .c' },
		{ name: 'fileinfo', draw: '.fileinfo82' },
	],
	{},
	{
		routes: (p) => p.route(/\/services\/[^/]+\/files(\?|$)/, (r) => r.fulfill({ json: { volumes: [] } })),
	},
)

/** The drawing's two variables with no value: the seed has all of its own set. */
const unset = async (p) =>
	p.route(/\/environments\/[^/]+\/variables$/, async (r) => {
		if (r.request().method() !== 'GET') return r.continue()
		const res = await r.fetch()
		const body = await res.json()
		for (const v of body.variables)
			if (v.name.startsWith('GOOGLE_CLIENT_')) Object.assign(v, { set: false, value: undefined, weak: '' })
			else if (v.name === 'S3_BUCKET') v.pending = 'changed'
		await r.fulfill({ response: res, json: body })
	})

/** Two names set for every part that each part hides with an empty value, as the drawing has: the seed has none. */
const hidden = async (p) =>
	p.route(/\/environments\/[^/]+\/variables$/, async (r) => {
		if (r.request().method() !== 'GET') return r.continue()
		const res = await r.fetch()
		const body = await res.json()
		const url = r.request().url()
		const env = url.match(/environments\/([^/]+)/)[1]
		const { projects } = await (await r.fetch({ url: `${url.split('/environments/')[0]}/projects` })).json()
		const parts = projects
			.flatMap((x) => x.environments)
			.find((e) => e.id === env)
			.services.filter((s) => s.kind === 'app')
		const one = (name, over) => ({ name, secret: false, set: true, version: 1, ...over })
		for (const name of ['A_BUCKET', 'A_ENDPOINT'])
			body.variables.unshift(
				one(name, { id: name, serviceId: null, scope: 'all', value: 'files' }),
				...parts.map((s) =>
					one(name, { id: `${name}-${s.id}`, serviceId: s.id, scope: 'part', value: '', empty: true }),
				),
			)
		await r.fulfill({ response: res, json: body })
	})

const NOTE = 'its note goes under its name where the list is narrow'
const WARNS = 'a row can have more than one line under it, so the box that holds them keeps the space'
/** One row for each name, held to the drawing approved for it (redesign/variables, #2478, #2479). */
export const variables7 = tool(
	'variables',
	'variables',
	'var-table',
	[
		{ name: 'var-unused', draw: '.top48' },
		{ name: 'var-table', draw: '.list48' },
		{ name: 'var-bar82', draw: '.list48 > header' },
		{ name: 'var-addrow', draw: '.add48', skip: WIDTH },
		{ name: 'var-group', draw: '.head48' },
		{ name: 'var-row', draw: '.name48' },
		{ name: 'var-line', draw: '.line48', skip: WIDTH },
		{ name: 'var-nm', draw: '.n48 b' },
		{ name: 'var-w', draw: '.who48' },
		{ name: 'var-more', draw: '.more48' },
		{ name: 'var-warn', draw: '.fix48' },
	],
	{
		'var-unused margin-top': GAP,
		'var-unused min-height': MIN,
		'var-table margin-top': GAP,
		'var-table min-height': MIN,
		'var-bar82 min-height': 'the same height, made by its padding, so it can grow to two lines on a phone',
		'var-bar82 padding-top': 'the same height, made by its padding',
		'var-bar82 padding-bottom': 'the same height, made by its padding',
		'var-bar82 justify-content': 'the search box takes the space left, so nothing is spread out',
		'var-group display': NOTE,
		'var-group row-gap': NOTE,
		'var-group column-gap': NOTE,
		'var-group align-items': NOTE,
		'var-group flex-wrap': NOTE,
		'var-row display': 'a row of a list here, for a screen reader',
		'var-line transition-duration': "the dashboard's rows fade under the pointer, as every list does",
		'var-line transition-property': "the dashboard's rows fade under the pointer, as every list does",
		'var-nm display': 'a line of its own in both, with the note under it',
		'var-nm line-height': MONO,
		'var-w display': 'the same words; the box is the column here',
		'var-w line-height': MONO,
		'var-w min-height': MIN,
		'var-more font-weight': "the dashboard's one weight for a name, a hair heavier than drawn",
		'var-warn margin-right': WARNS,
		'var-warn margin-bottom': WARNS,
		'var-warn margin-left': WARNS,
		'var-warn min-height': MIN,
	},
	{ drawing: 'variables', draw: '#/app/plantnimals/variables', routes: hidden },
)

/** What stands beside the list when a variable has no value, and what a secret's panel says of previews. */
export const variableNeeds = tool(
	'variable-needs',
	'variables',
	'var-needs',
	[
		{ name: 'var-bar', draw: '.variableTools10' },
		{ name: 'var-needs', draw: '.v7-needs', skip: ['overflow-x', 'overflow-y'] },
		{ name: 'var-need', draw: '.v7-need', skip: WIDTH },
	],
	{
		'var-bar margin-bottom': GAP,
		'var-needs margin-bottom': GAP,
		'var-needs min-height': MIN,
		'var-need padding-left': 'in the shelf a name starts where the words over it do',
		'var-need display': 'a name over its box, in both',
		'var-need flex-wrap': 'a name over its box, in both',
	},
	{ ...REFRESH, routes: unset },
)

export const addresses7 = tool(
	'addresses',
	'domains',
	'dm7-table',
	[
		{ name: 'dm7-bar', draw: '.network82 > .bar82' },
		{ name: 'dm7-sec', draw: '.dm7-sec' },
		{ name: 'sec-h', draw: '.dm7-sec > .sec-h' },
		{ name: 'dm7-add', draw: '.dm7-add' },
		{ name: 'dm7-row', draw: '.domainLine10' },
		{ name: 'dm7-row-top', draw: '.domainTitle10' },
		{ name: 'cells', draw: '.domainData10', skip: WIDTH },
		{ name: 'cell', draw: '.domainData10 > div' },
		{ name: 'dm7-foot', draw: '.dm7-foot' },
	],
	{
		'dm7-bar margin-bottom': GAP,
		'dm7-bar min-height': MIN,
		'dm7-add background-color': CLEAR,
		'dm7-add border-top-width': RULE,
		'dm7-add border-bottom-width': RULE,
		'dm7-add border-bottom-color': RULE,
		'dm7-foot background-color': GROUND,
	},
	REFRESH,
)

/** Changing a secret says whether previews may use it (#2199); production's never may. */
variableNeeds.states = [
	...(variableNeeds.states ?? []),
	{
		name: 'a secret',
		widths: [1440, 390],
		prepareLive: async (p) => {
			await p
				.locator('[data-match="var-row"]:has([data-match="var-secret"]) [aria-label^="Change "]')
				.first()
				.click()
			await p.waitForSelector('[data-match="var-previews"]')
		},
		prepareDraw: async (p) => {
			await p.locator('[data-act=v2Edit][data-a*="S3_SECRET_ACCESS_KEY"]').first().click()
			await p.waitForSelector('.letPreviews10')
		},
		elements: [{ name: 'var-previews', draw: '.letPreviews10', skip: ['max-width', 'min-height'] }],
	},
]

/** The seed's parts write no lines, so the search answers with one. */
const LINE_ONE = {
	at: new Date().toISOString(),
	stream: 'stdout',
	text: 'GET /healthz 200 1ms',
	container: 'web',
	serviceId: 'web',
	service: 'Web',
	level: 'info',
}
const oneLine = (p) =>
	p.route(/\/logs\?/, (r) => r.fulfill({ json: { lines: [LINE_ONE], buckets: [], counts: [], missing: [] } }))

/** What it opens (#2178). */
logs.states = [
	...(logs.states ?? []),
	opens('side', 'a line', {
		draw: '[data-act="inspect81"]',
		live: '[data-match="log-words"]',
		routes: oneLine,
		deliberate: { 'side-title @text': 'it says what it holds: the lines around this one' },
		words: 'the seed’s own apps and servers, not the drawing’s',
		foot: false,
	}),
]
