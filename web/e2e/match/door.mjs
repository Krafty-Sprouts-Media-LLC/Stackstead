// The signed-out pages, back from GitHub and the page that is not there, held to the refreshed v10
// (redesign/v10-refresh refresh-access.js, refresh-tools.js; #2046 step 7). The drawing's own parts
// (its screen picker and the lines saying it is a preview) are taken out before comparing.

const WORDS =
	"the dashboard's own words, said by the server or true of this installation; the drawing's are samples"
const json = (json, status = 200) => ({ status, json })
const answer = (page, re, body, status) => page.route(re, (r) => r.fulfill(json(body, status)))

/** The drawing without what is only the drawing's. */
async function plainDrawing(page) {
	await page.addStyleTag({
		content: '.gallery10,.gateRight10 footer,.gitScreen10>small{display:none!important}',
	})
	await page.evaluate(() => document.activeElement?.blur())
	await page.waitForTimeout(400)
}
const ready = (first) => async (page) => {
	await page.waitForSelector(`[data-match="${first}"]`, { timeout: 30000 })
	// The first field is focused on the live page; the drawing focuses none.
	await page.evaluate(() => document.activeElement?.blur())
	await page.waitForTimeout(300)
}

/** Signed out, whatever the session says. */
const signedOut = async (page) => {
	await answer(page, /\/api\/v1\/me$/, { error: { code: 'unauthorized', message: 'Sign in first.' } }, 401)
	await answer(page, /\/setup\/status/, { needed: false, forgot: true })
}
const SIDE = [
	{ name: 'door-side', draw: '.gate10 > aside', data: WORDS },
	{ name: 'door-say', draw: '.gateCenter10 h2' },
	{ name: 'door-say-2', draw: '.gateCenter10 p' },
	{ name: 'door-host', draw: '.gateBase10', data: WORDS },
].map((e) => ({ ...e, optional: 'a phone has no side, in both' }))
const FORM = [
	{ name: 'door-form', draw: '.gateForm10', data: WORDS },
	{ name: 'door-icon', draw: '.gateMark10', data: "each page's own icon: the drawing gives most a lock" },
	{ name: 'door-title', draw: '.gateForm10 h1', data: WORDS },
	{ name: 'door-lead', draw: '.gateForm10 h1 + p', data: WORDS },
]
const FIELD = [
	{ name: 'door-label', draw: '.gateLabel10', data: WORDS },
	{ name: 'door-input', draw: '.gateLabel10 input' },
	{ name: 'door-go', draw: '.gateForm10 .btn.primary', data: WORDS },
]
const page = (name, drawn, live, first, elements, routes, deliberate) => ({
	name,
	drawing: 'v10-refresh',
	draw: `#/${drawn}`,
	// Outside a workspace: up from the one the check opens pages in.
	live: `/../${live}`,
	routes,
	prepareLive: ready(first),
	prepareDraw: plainDrawing,
	elements,
	deliberate,
})

const each = (n, props, why) => Object.fromEntries(props.map((k) => [`${n} ${k}`, why]))
/** The form is centred in what is left of the screen, so its margins follow what it holds. */
const CENTRED = each(
	'door-form',
	['margin-top', 'margin-bottom'],
	'centred, so it follows its own height: the words differ',
)
const FIELDS = {
	...each(
		'door-label',
		['display', 'row-gap', 'column-gap', 'grid-template-columns', 'align-items'],
		'the label is beside its box in the page, not around it, so a hint and an error are read with the box',
	),
	...each(
		'door-input',
		['transition-duration', 'transition-property'],
		"the dashboard's one input eases its colours",
	),
	'door-input padding-right': 'only a password has the eye, so only it keeps room for one',
	'door-input min-height': 'its height is set, so its least height does nothing',
	...each('door-input', ['font-size', 'line-height'], 'a phone would zoom in on a box with smaller letters'),
	...each(
		'door-go',
		['white-space', 'padding-top', 'padding-bottom', 'min-height'],
		"a long workspace's name wraps in it, and it grows",
	),
}

export const signIn = page(
	'signin',
	'signin',
	'signin',
	'door-form',
	[...SIDE, ...FORM, ...FIELD],
	signedOut,
	{ ...CENTRED, ...FIELDS },
)
export const invite = page(
	'invite',
	'invite/m3x',
	'invite/k7q',
	'door-form',
	[...SIDE, ...FORM, { name: 'facts', draw: '.gateForm10 dl', data: WORDS }],
	async (p) => {
		await signedOut(p)
		await answer(p, /\/invites\/[^/]+$/, {
			email: 'ada@example.com',
			role: 'developer',
			workspace: 'Krafty Sprouts Media',
			hasAccount: false,
		})
	},
	CENTRED,
)
export const gitReturn = page(
	'github-return',
	'github/added',
	'github?step=installed',
	'git-repo',
	[
		{ name: 'git-title', draw: '.gitScreen10 > h1' },
		{ name: 'git-text', draw: '.gitScreen10 > p', data: WORDS },
		{ name: 'git-panel', draw: '.gitScreen10 .panel8', data: WORDS },
		{ name: 'git-repo', draw: '.gitRepo10', data: WORDS },
	],
	(p) =>
		p.route(/\/repositories$/, (r) =>
			r.fulfill(
				json({
					repositories: ['Happy', 'SISE', 'ImagePressor'].map((n, i) => ({
						repoId: i + 1,
						fullName: `iamkingsleyf/${n}`,
						defaultBranch: 'main',
						private: true,
					})),
				}),
			),
		),
	{},
)
export const lost = page(
	'lost',
	'notfound',
	'nowhere/at/all',
	'lost',
	[
		{ name: 'lost', draw: '.lostLink10', data: WORDS },
		{ name: 'lost-code', draw: '.lostLink10 > small', data: WORDS },
		{ name: 'lost-title', draw: '.lostLink10 h1' },
		{ name: 'lost-text', draw: '.lostLink10 p', data: WORDS },
	],
	undefined,
	{
		'lost-code display': 'a line of its own, in both',
		...each(
			'lost',
			['margin-left', 'margin-right'],
			"centred in the page, which is wider in the drawing's frame",
		),
	},
)
