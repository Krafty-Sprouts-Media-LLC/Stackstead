// Settings of an app, the workspace, a server and the control server: one page (redesign/v10
// preferences.js, interiors.css .pref82, with ?now=1; built in routes/settings/settings-pane.tsx,
// engine.tsx, settings-aside.tsx and components/settings-menu.tsx), held to v10 since #2046 step 6.
// The groups' own lines are the product's, not the drawing's sample, so a line is compared by its
// shape; the words the page itself says (its heading, the search, Changed only) are compared too.
//
// Kept on purpose, with the words on screen: "Deploy behaviour" (the drawing's "Deployment") is what
// the server's messages and the guides send people to; the workspace's groups are in the frame's
// column like every other page's, where the drawing lists them again beside the card.

const SEED = "the dev seed's own app, parts and figures, not the drawing's sample"
const LINE = "the product's own setting; the drawing's lines are its sample"
const WIDTH = ['grid-template-columns']
/** Columns and gaps v7's rules leave on a box v10 draws as a plain block: they do nothing. */
const UNUSED = ['row-gap', 'column-gap', 'grid-template-columns']
const BLEED =
	"the card holds the sides, and a row reaches back over them, so its lines still meet the card's edges"
const MOVE = "the dashboard's shared hover movement; the drawing's changes at once, or by another list"
/** The first line here is a switch, which stays beside its name on a phone, as drawn (.field82:has(.sw)). */
const SWITCH = 'the first line is a switch, kept beside its name on a phone; the drawing’s is not'
const each = (n, props, why) => Object.fromEntries(props.map((k) => [`${n} ${k}`, why]))
const bleeds = (n) => each(n, ['margin-left', 'margin-right'], BLEED)
const moves = (n) => each(n, ['transition-duration', 'transition-property'], MOVE)
/** The differences every Settings page has. */
const SHARED = {
	...moves('query-box'),
	...moves('context-link'),
	...moves('paths-row'),
	...moves('item-on'),
	...bleeds('field'),
	...bleeds('edit'),
	'field-value max-width': 'a share of the same card (46%), measured inside its hairline',
	'query-box box-shadow': "the dashboard's one panel shadow (--lift), as faint as the drawing's",
	...each('field', ['display', 'align-items'], 'stacked the same on a phone, as one grid column'),
	'query-box min-height': "the same height, 38px; the drawing's least height is v7's box's own",
}

const HEAD = [
	{ name: 'prefhead', draw: '.prefhead82', data: SEED },
	{ name: 'h1', draw: '.prefhead82 h1' },
	{ name: 'query', draw: '.query82', data: 'Changed only counts the settings that differ' },
	{ name: 'query-box', draw: '.query82 label' },
	{ name: 'query-only', draw: '.query82 .btn', data: 'it counts the settings that differ' },
]
const CARD = [
	{ name: 'groupcard', draw: '.groupcard82', data: LINE, skip: UNUSED },
	{ name: 'groupcard-head', draw: '.groupcard82 > header' },
]
const FIELD = [
	{ name: 'field', draw: '.field82', data: LINE, skip: WIDTH },
	{ name: 'field-help', draw: '.field82 p', data: LINE },
	{ name: 'field-value', draw: '.field82 .value82', data: LINE },
]

const page = (name, drawn, live, elements, states = [], deliberate = {}) => ({
	name,
	drawing: 'v10',
	draw: `#/${drawn}`,
	live,
	prepareLive: (p) => p.waitForSelector('[data-match="groupcard"]', { timeout: 30000 }),
	elements,
	states,
	deliberate: { ...SHARED, ...deliberate },
})

/** An app's settings: one page, held to the drawing approved for it (redesign/app-settings, #2463). */
export const appSettings = {
	name: 'settings',
	drawing: 'app-settings',
	draw: '#/app/telema/settings',
	live: '/apps/telema/settings',
	prepareLive: (p) => p.waitForSelector('[data-match="group"]', { timeout: 30000 }),
	elements: [
		// The choice of a part, which Logs, Metrics, Terminal, Variables and Database have too.
		{ name: 'part-bar', draw: '.bar47', data: SEED, skip: WIDTH },
		{ name: 'part-choice-on', draw: '.bar47 [aria-pressed=true]', data: SEED },
		{ name: 'part-choice', draw: '.bar47 [aria-pressed=false]', data: SEED },
		{ name: 'tasks', draw: '.do47', data: 'what can be done follows the app and the person', skip: WIDTH },
		{ name: 'task', draw: '.do47 button', data: 'its words follow the app' },
		{ name: 'group', draw: '.group47', data: LINE },
		{ name: 'group-head', draw: '.group47 > header', data: LINE },
	],
	deliberate: {
		...moves('part-choice-on'),
		...moves('part-choice'),
		...moves('task'),
		'part-bar margin-top':
			"the page's heading holds the space over it, the same on every page with the choice",
		'part-choice-on box-shadow': 'the ring is an outline here, so it also shows with forced colours',
		...each(
			'group-head',
			['border-bottom-width', 'min-height'],
			'its line is under the heading, where the drawing puts it over the first setting',
		),
	},
}

export const wsSettings = page('ws-settings', 'settings', '/settings', [...HEAD, ...CARD])

export const serverSettings = page(
	'server-settings',
	'server/apps-01/settings/builds',
	'/servers/apps-01/settings?sec=builds',
	[...HEAD, ...CARD, ...FIELD, { name: 'context', draw: '.context82', data: SEED }],
	[],
	{
		...each('field', ['row-gap', 'column-gap'], SWITCH),
		'field-value justify-content': SWITCH,
	},
)

export const controlSettings = page(
	'control-settings',
	'server/control-01/settings/address',
	'/control/settings?sec=address',
	[...HEAD, ...CARD],
)

/** People, drawn again in the refreshed v10 (redesign/v10-refresh refresh-access.js people7). */
export const people = {
	...page(
		'people',
		'settings/people',
		'/settings/people',
		[
			{ name: 'invite-box', draw: '.memberInvite10', data: SEED },
			{ name: 'invite-form', draw: '.memberForm10', data: SEED, skip: WIDTH },
			{ name: 'member', draw: '.memberLine10', data: SEED, skip: WIDTH },
		],
		[],
		{ 'invite-form align-items': 'the end, written another way' },
	),
	drawing: 'v10-refresh',
}
