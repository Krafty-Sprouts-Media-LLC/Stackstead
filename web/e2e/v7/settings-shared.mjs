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

const page = (name, draw, live) => ({ name, draw, live, elements: [...rail, ...frame] })

export const wsSettings7 = page('ws-settings', '#/settings', '/settings')
export const serverSettings7 = page(
	'server-settings',
	'#/server/apps-01/settings',
	'/servers/apps-01/settings',
)
export const controlSettings7 = page('control-settings', '#/server/control-01/settings', '/control/settings')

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
