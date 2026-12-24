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
/** The column, on a wide screen: on a phone it is the menu that slides in. */
const COLUMN = [
	{ name: 'own', draw: '.own83', data: 'whose settings, and which groups the app has' },
	{ name: 'local-h', draw: '.prefnav82 h3', data: 'whose parts they are' },
	{ name: 'item-on', draw: '.prefnav82 [aria-current="page"]', live: 'aside [data-match="item-on"]' },
]
const PHONE = { name: 'mobileprefs', draw: '.mobileprefs82' }

const at = (live) => async (p) => {
	const ws = new URL(p.url()).pathname.split('/')[1]
	await p.goto(`${new URL(p.url()).origin}/${ws}${live}`)
	await p.waitForSelector('[data-match="groupcard"]', { timeout: 30000 })
	await p.waitForTimeout(800)
}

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

export const appSettings = page(
	'settings',
	'app/telema/settings',
	'/apps/telema/settings',
	[
		...HEAD,
		...CARD,
		{ name: 'edit', draw: '.edit82', data: LINE, skip: WIDTH },
		{ name: 'edit-foot', draw: '.edit82 footer' },
		{ name: 'context', draw: '.context82', data: SEED },
		{ name: 'context-link', draw: '.context82 a', data: SEED },
		{ name: 'paths', draw: '.paths82', data: SEED },
		{ name: 'paths-row', draw: '.paths82 > a', data: SEED, skip: WIDTH },
	],
	[
		{ name: 'column', widths: [1440], elements: COLUMN },
		{ name: 'menu', widths: [390], elements: [PHONE] },
		{
			name: 'code',
			draw: '#/app/telema/settings/code',
			prepareLive: at('/apps/telema/settings?sec=code'),
			elements: [...CARD, ...FIELD],
		},
		{
			name: 'danger',
			draw: '#/app/telema/settings/danger',
			prepareLive: at('/apps/telema/settings?sec=danger'),
			elements: [...CARD, { name: 'caution', draw: '.caution82', data: 'it names the app’s parts' }],
		},
	],
)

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
