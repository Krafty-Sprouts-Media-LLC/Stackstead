// The pieces Settings pages share (redesign/v7/views/servers7.js settingsPane7,
// .s7-* in redesign/v7/app.css), checked on every page that uses them since
// the app's Settings changed them (owner's review of #1250, item 5): the rail's
// find box, "Only what I changed" and its switch, the groups' list, each
// group's frame and card, and a line's row. The groups and lines of each page
// are its own and were compared with their own pages; here only the shared
// frame is, so a line's words, icons and height are left to those pages.

const rail = [
	{
		name: 's7',
		draw: '.s7',
		live: '[data-v7="s7"]',
		hide: { draw: '.s7-main, .s7-rail', live: '[data-v7="s7-main"], [data-v7="s7-rail"]' },
	},
	{ name: 'find', draw: '.s7-rail .searchbox', live: '[data-v7="s7-rail"] > :first-child' },
	{ name: 'find-input', draw: '#sfind', live: '[data-v7="s7-rail"] input[aria-label="Find a setting"]' },
	// Its count is how many of the seed's own settings differ from their defaults (two in the workspace's).
	{
		name: 's7-only',
		draw: '.s7-only',
		live: '[data-v7="s7-only"]',
		without: { draw: '.tag', live: ':scope > span:not([data-v7])' },
	},
	{ name: 's7-sw', draw: '.s7-only .sw', live: '[data-v7="s7-sw"]' },
]
const LINE = 'the page’s own setting; its words were compared on its own page'
const frame = [
	{
		name: 's7-sec',
		draw: '.s7-sec',
		live: '[data-v7="s7-sec"]',
		hide: { draw: '.s7-card > *, .s7-head', live: '[data-v7="s7-card"] > *, [data-v7="s7-head"]' },
	},
	{
		name: 's7-card',
		draw: '.s7-card',
		live: '[data-v7="s7-card"]',
		hide: { draw: ':scope > *', live: ':scope > *' },
	},
	// The first line of a card that holds lines.
	{
		name: 'line',
		draw: '.s7-card > .sline:first-child',
		live: '[data-v7="s7-card"] > [data-line]:first-child',
		data: LINE,
	},
	{
		name: 'line-value',
		draw: '.s7-card > .sline:first-child .sv',
		live: '[data-v7="s7-card"] > [data-line]:first-child > span:nth-child(2)',
		data: LINE,
	},
]

/**
 * The groups' list, flat as drawn (.s7-gs.flat), and each group both have, paired by id:
 * [drawing id, live id]. `drawnOnly` and `liveOnly` are the groups one page has and the other
 * has not (each named with its reason); they are left out of the list's words and size.
 */
const groups = (pairs, drawnOnly = [], liveOnly = []) => {
	const gone = {
		draw: drawnOnly.map((x) => `.s7-g[data-sec="${x}"]`).join(', ') || undefined,
		live: liveOnly.map((x) => `[data-v7="s7-g"][data-sec="${x}"]`).join(', ') || undefined,
	}
	return [
		{ name: 's7-things', draw: '.s7-things', live: '[data-v7="s7-things"]', hide: gone },
		{ name: 's7-gs', draw: '.s7-gs', live: '[data-v7="s7-gs"]', hide: gone },
		...pairs.map(([d, l]) => ({
			name: `s7-g ${l}`,
			draw: `.s7-g[data-sec="${d}"]`,
			live: `[data-v7="s7-g"][data-sec="${l}"]`,
		})),
	]
}

const page = (name, draw, live, g, deliberate = {}) => ({
	name,
	draw,
	live,
	deliberate,
	// The frame hides the page's groups while it is measured, which moves the marked group,
	// so the rail's groups are measured first.
	elements: [...rail.slice(1), ...groups(...g), rail[0], ...frame],
})

// Groups one page has and the other has not, each already ruled on its own page.
const WS_GROUPS = [
	[
		['general', 'general'],
		['people', 'people'],
		['git', 'github'],
		['notify', 'alerts'],
		['ai', 'assistant'],
		['backups', 'backups'],
		['account', 'account'],
	],
	// The Stackstead way is not built; Mail (the workspace's own mail, Phase 10) is not drawn.
	['way'],
	['mail'],
]
const SERVER_GROUPS = [
	[
		['proxy', 'proxy'],
		['security', 'security'],
		['builds', 'builds'],
		['danger', 'danger'],
	],
	// Disk & clean-up shows only when it has a built line; the seed's apps-01 has none.
	['disk'],
	[],
]
const CONTROL_GROUPS = [
	[
		['updates', 'updates'],
		['address', 'address'],
		['own', 'backup'],
	],
	// What is kept has no built line on the seed; people, workspaces and the installation's AI
	// are the control server's own groups, built after the drawing.
	['kept'],
	['people', 'workspaces', 'ai'],
]

/** Which group is marked follows the scroll and each group's height, which is the page's own. */
const MARKED =
	'at 1920 the seed’s General is shorter than the drawing’s, so People’s heading is already past the mark and People is the one marked; the marked look itself is compared on the app’s Settings'
export const wsSettings7 = page(
	'ws-settings',
	'#/settings',
	'/settings',
	WS_GROUPS,
	Object.fromEntries(
		['general', 'people'].flatMap((g) =>
			['font-weight', 'color', 'background-color'].map((p) => [`s7-g ${g} ${p}`, MARKED]),
		),
	),
)
export const serverSettings7 = page(
	'server-settings',
	'#/server/apps-01/settings',
	'/servers/apps-01/settings',
	SERVER_GROUPS,
)
export const controlSettings7 = page(
	'control-settings',
	'#/server/control-01/settings',
	'/control/settings',
	CONTROL_GROUPS,
)

/** Apps' find box, the same FindBox the rail uses. */
export const appsFind7 = {
	name: 'apps-find',
	draw: '#/apps',
	live: '/apps',
	elements: [
		{
			name: 'find',
			draw: '.searchbox:has(#appq)',
			live: 'label:has(input[aria-label="Find an app or a part"])',
		},
		{ name: 'find-input', draw: '#appq', live: 'input[aria-label="Find an app or a part"]' },
	],
}
