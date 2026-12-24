// The workspace's own lists held to v10 since #2046 step 7 (redesign/v10 views.js VIEWS.apps,
// interiors.js VIEWS.deployments, events.js VIEWS.alerts and VIEWS.activity, management.js
// VIEWS.addresses and VIEWS.backups, with ?now=1). Their v7 screens in visual/screens.mjs and the
// find box's own spec are retired with it.
import { opens } from './opened.mjs'

const SEED = "the dev seed's own apps, deployments and alerts, not the drawing's sample"
/** Columns that share the page's width: the same columns, a few pixels apart on the shell's wider sides. */
const WIDTH = ['grid-template-columns']

const each = (n, props, why) => Object.fromEntries(props.map((k) => [`${n} ${k}`, why]))
const PLACED = { 'title position': 'nothing inside it is placed from it' }
/** A panel's bar or heading: the same height, its room given as sides or as a least height. */
const bar = (n) =>
	each(
		n,
		['padding-top', 'padding-bottom', 'row-gap', 'column-gap'],
		"the dashboard's one panel heading (components/panel.tsx, page-head.tsx), shared by every panel",
	)
const clips = (n) =>
	each(
		n,
		['overflow-x', 'overflow-y'],
		"the panel clips its rows, so a row's colour under the pointer keeps the panel's round corners",
	)
/** A row that is not itself the link: the link covers it, and its colour follows the pointer. */
const covered = (n) =>
	each(
		n,
		['position', 'transition-duration', 'transition-property'],
		'its one link or button covers the whole row, and its colour eases like every row',
	)
/** A line above a row and what opens under it, drawn on the box that holds both. */
const LINE = 'the line above it is on the box that holds the row and what opens under it'

const page = (name, drawn, first, elements, deliberate = {}) => ({
	name,
	drawing: 'v10',
	draw: `#/${drawn}`,
	live: `/${drawn}`,
	prepareLive: (p) => p.waitForSelector(`[data-match="${first}"]`, { timeout: 30000 }),
	elements: elements.map((e) => ({ data: SEED, ...e })),
	deliberate: { ...PLACED, ...deliberate },
})

const TITLE = { name: 'title', draw: '.title8' }

export const appList = page(
	'apps',
	'apps',
	'row',
	[
		TITLE,
		{ name: 'inventory', draw: '.inventory8' },
		{ name: 'inventory-head', draw: '.inventory8 > header' },
		{ name: 'row-labels', draw: '.row8.labels8', skip: WIDTH },
		{ name: 'row', draw: '.inventory8 a.row8', skip: WIDTH },
	],
	bar('inventory-head'),
)

export const deploymentList = page(
	'deployment-list',
	'deployments',
	'history-row',
	[
		TITLE,
		{ name: 'history', draw: '.history82' },
		{ name: 'history-head', draw: '.history82 > header' },
		{ name: 'history-row', draw: '.history82 > a', skip: WIDTH },
		{ name: 'history-title', draw: '.history82 > a b' },
		{ name: 'history-code', draw: '.history82 > a code' },
		{ name: 'history-at', draw: '.history82 > a time' },
	],
	{
		...bar('history-head'),
		...covered('history-row'),
		'history-title font-weight': "every name in a list has the dashboard's one weight for names",
	},
)

export const alertList = page(
	'alerts',
	'alerts',
	'case',
	[
		TITLE,
		{ name: 'notify', draw: '.title8 .btn' },
		{ name: 'cases', draw: '.cases8' },
		{ name: 'cases-head', draw: '.cases8 > header' },
		{ name: 'case', draw: '.cases8 article' },
		{ name: 'severity', draw: '.cases8 .severity8' },
		{ name: 'case-p', draw: '.cases8 article > p' },
		{ name: 'case-foot', draw: '.cases8 article > footer' },
	],
	{
		...bar('cases-head'),
		...each(
			'severity',
			['row-gap', 'column-gap'],
			'room between the level and the time when a phone brings them close',
		),
		'case-p max-width': 'a cause can be several sentences: its lines stay short enough to read',
		'case-foot flex-wrap': 'an alert has more buttons than the drawing, and they wrap',
	},
)

export const activityList = page(
	'activity',
	'activity',
	'journal-row',
	[
		TITLE,
		{ name: 'journal', draw: '.journal8' },
		{ name: 'journal-head', draw: '.journal8 > header' },
		{ name: 'journal-day', draw: '.journal8 > h3' },
		{ name: 'journal-row', draw: '.journal8 > article', skip: WIDTH },
	],
	{ ...clips('journal'), ...bar('journal-head') },
)

export const addressList = page(
	'address-list',
	'addresses',
	'host-row',
	[
		TITLE,
		{ name: 'hosts', draw: '.hosts81' },
		{ name: 'hosts-head', draw: '.hosts81 > header' },
		{ name: 'host', draw: '.hosts81 article' },
		{ name: 'host-row', draw: '.hosts81 .host81', skip: WIDTH },
	],
	{
		...clips('hosts'),
		...bar('hosts-head'),
		...covered('host-row'),
		'host border-top-width': LINE,
		'host-row border-top-width': LINE,
		'host-row border-top-color': LINE,
	},
)

export const backupList = page(
	'backups',
	'backups',
	'backup-row',
	[
		TITLE,
		{ name: 'schedule', draw: '.title8 .btn' },
		{ name: 'nightly', draw: '.nightly81' },
		{ name: 'nightly-head', draw: '.nightly81 > header' },
		{ name: 'backups', draw: '.backups81' },
		{ name: 'backups-head', draw: '.backups81 > header' },
		{ name: 'backups-bar', draw: '.backups81 .bar82' },
		{ name: 'backup-row', draw: '.backups81 .backup81', skip: WIDTH },
	],
	{
		...clips('backups'),
		...bar('nightly-head'),
		...bar('backups-head'),
		'backup-row border-top-width': LINE,
		'backup-row border-top-color': LINE,
		'backup-row align-items': 'on a phone a reason can be many lines long: its state stays beside the name',
	},
)

/** The seed has no check-in of its own to remove. */
const oneCheckin = (p) =>
	p.route(/\/checkins$/, (r) =>
		r.fulfill({
			json: {
				checkins: [
					{
						id: 'c1',
						serviceId: null,
						name: 'Weekly invoice export',
						everyMinutes: 1440,
						dailyAt: '',
						timeZone: 'UTC',
						graceMinutes: 10,
						graceUsedMinutes: 10,
						lastOkAt: new Date().toISOString(),
						lastFailAt: null,
						state: 'ok',
						url: 'https://example.com/checkin',
					},
				],
			},
		}),
	)

/** What it opens (#2178). */
addressList.states = [
	...(addressList.states ?? []),
	opens('dialog', 'remove a check-in', {
		draw: '[aria-label^="Remove "], button:has-text("Remove")',
		live: '[aria-label^="Remove "]',
		routes: oneCheckin,
		words: 'the seed’s own check-ins',
	}),
]
