// An app's Terminal (redesign/v7/views/tools7.js tabTerminal7; .l7-*, .t7-* in
// redesign/v7/app.css). The live page is given the drawing's parts (their
// names, the worker failing, the web part's health check) and a shell that
// answers as the helper would, so every word of the rail and the bar is
// compared, in each state: open, connecting, ended, and not allowed.

/** The drawing's names for the seed's parts (redesign/v7 data.js, telema). */
const NAMES = { web: 'Web', worker: 'Worker', pg: 'PostgreSQL 18', redis: 'Redis 8' }

/** A shell that answers as told: `open` starts and shows a prompt; `end` starts, then ends; `refuse` never starts. */
function shell(how) {
	return async (page) => {
		await page.routeWebSocket(/\/terminals\?/, (ws) => {
			if (how === 'connecting') return
			if (how === 'refuse') {
				ws.send(
					JSON.stringify({
						type: 'closed',
						reason: 'access',
						words: 'Opening a terminal in an app needs the developer role or higher. Your role is viewer.',
					}),
				)
				return
			}
			ws.send(JSON.stringify({ type: 'opened', copy: 1, of: 2, as: 'root', closesAfter: 900 }))
			// The drawing's prompt (redesign/v7 apps.js termPrompt), as the helper's shell sends it.
			ws.send(JSON.stringify({ type: 'output', data: 'root@telema-web-1:/app# ' }))
			if (how === 'end')
				setTimeout(
					() =>
						ws.send(
							JSON.stringify({
								type: 'closed',
								reason: 'end',
								words: 'You ended the session. Open a new one to keep going.',
							}),
						),
					300,
				)
		})
	}
}

/** Gives the live page the drawing's parts: names, the worker failing, Web's health check. */
async function routes(page) {
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/projects\/[^/]+\/map/, async (r) => {
		const res = await r.fetch()
		const body = await res.json()
		for (const p of body.parts ?? []) {
			if (p.name === 'worker') p.status = 'crashed'
			if (NAMES[p.name]) p.name = NAMES[p.name]
		}
		r.fulfill({ response: res, json: body })
	})
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/services\/[^/?]+$/, async (r) => {
		const res = await r.fetch()
		const body = await res.json()
		if (body.name === 'web')
			for (const s of [body.settings, body.liveSettings].filter(Boolean))
				s.health = { ...s.health, kind: 'http', path: '/healthz', port: 3000 }
		r.fulfill({ response: res, json: body })
	})
	await shell('open')(page)
}

/** The bar's words without its state, which each state compares on its own (t7-st). */
const TOP = { name: 't7-top', draw: '.t7-top', except: { draw: '.t7-st', live: '[data-v7="t7-st"]' } }

/** The rail: where, what to try, the note. */
const rail = [
	{ name: 'l7', draw: '.l7.t7', place: true },
	{ name: 'l7-rail', draw: '.t7 .l7-rail' },
	{ name: 'l7-fs', draw: '.t7 .l7-fs:first-child' },
	{ name: 'l7-cap', draw: '.t7 .l7-fs:first-child .l7-cap' },
	{ name: 'l7-f-on', draw: '.t7 .l7-f.on' },
	{ name: 'l7-dot-on', draw: '.t7 .l7-f.on .dot', live: '[data-v7="l7-f-on"] > span:first-child' },
	{ name: 'l7-nm', draw: '.t7 .l7-f.on .nm', live: '[data-v7="l7-f-on"] [data-v7="l7-nm"]' },
	{ name: 'l7-n', draw: '.t7 .l7-f.on .n', live: '[data-v7="l7-f-on"] [data-v7="l7-n"]' },
	{ name: 'l7-f', draw: '.t7 .l7-f:not(.on)' },
	{ name: 'l7-dot-bad', draw: '.t7 .l7-f .dot.bad', live: '[data-v7="l7-f"] > span:first-child' },
	{ name: 'l7-try', draw: '.t7 .l7-fs + .l7-fs' },
	{ name: 't7-try', draw: '.t7-try' },
	{ name: 't7-try-c', draw: '.t7-try code' },
	{ name: 't7-try-w', draw: '.t7-try span' },
	{ name: 'l7-note', draw: '.t7 .l7-note' },
]

/** The box, and the sentence it says to a screen reader (the box's words again), on the live page. */
const BOX = '[data-v7="t7-box"], [data-v7="t7-sr"]'

/** The rail, with the page's words but the box's and the bar's state (each state compares those on their own). */
const railBut = [
	{ ...rail[0], except: { draw: '.t7-box, .t7-st', live: `${BOX}, [data-v7="t7-st"]` } },
	...rail.slice(1),
]

/** Below 1100px the rail's caption and note are hidden in both (redesign/v7 app.css). */
const railNarrow = rail.map((x) =>
	['l7-cap', 'l7-note'].includes(x.name) ? { ...x, optional: 'hidden below 1100px, as drawn' } : x,
)

/** The box clips the screen, which scrolls on its own (#1799); the drawing's plain lines scroll in the box itself. */
const CLIPS = ['overflow-x', 'overflow-y']

/** The panel and its bar. */
const panel = [
	{ name: 't7-panel', draw: '.t7-panel' },
	TOP,
	{ name: 't7-who', draw: '.t7-who' },
	{ name: 't7-who-b', draw: '.t7-who b', live: '[data-v7="t7-who"] b' },
	{ name: 'seg', draw: '.t7-who .seg', live: '[data-v7="t7-who"] [data-v7="seg"]' },
	{ name: 'seg-on', draw: '.t7-who .seg button.on', live: '[data-v7="t7-who"] [data-v7="seg-on"]' },
	{ name: 'seg-btn', draw: '.t7-who .seg button:not(.on)', live: '[data-v7="t7-who"] [data-v7="seg-btn"]' },
	{ name: 't7-st', draw: '.t7-st' },
	{ name: 't7-b', draw: '.t7-b' },
]

/** Ends the drawing's session, as End does. */
const endDraw = async (p) => {
	await p.click('.t7-top [data-act="termEnd"]')
	// The pointer leaves the bar: Clear moves under it once End is gone.
	await p.mouse.move(0, 0)
}

export const terminal7 = {
	name: 'terminal',
	draw: '#/app/telema/terminal',
	live: '/apps/telema/terminal',
	routes,
	elements: [
		...rail,
		...panel,
		{ name: 't7-b-end', draw: '.t7-b[data-act="termEnd"]' },
		{ name: 't7-box', draw: '.t7-box', skip: CLIPS },
	],
	states: [
		{
			name: 'connecting',
			routes: shell('connecting'),
			elements: [
				...railBut,
				{
					name: 't7-panel',
					draw: '.t7-panel',
					except: { draw: '.t7-st, .t7-box', live: `[data-v7="t7-st"], ${BOX}` },
				},
				TOP,
				{ name: 't7-st-connecting', draw: '.t7-st', live: '[data-v7="t7-st"]' },
				{ name: 't7-b', draw: '.t7-b' },
				{ name: 't7-b-end-connecting', draw: '.t7-b[data-act="termEnd"]', live: '[data-v7="t7-b-end"]' },
				{ name: 't7-box-connecting', draw: '.t7-box', live: '[data-v7="t7-box"]', skip: CLIPS },
			],
		},
		{
			name: 'ended',
			routes: shell('end'),
			prepareDraw: endDraw,
			elements: [
				...railBut,
				{ name: 't7-panel', draw: '.t7-panel', except: { draw: '.t7-box', live: BOX } },
				TOP,
				{ name: 't7-st', draw: '.t7-st' },
				{ name: 't7-b', draw: '.t7-b' },
				{ name: 't7-box-ended', draw: '.t7-box', live: '[data-v7="t7-box"]', skip: CLIPS },
			],
		},
		{
			// A viewer: the helper refuses before a shell opens, so the box holds only why.
			// The drawing has no refusal; its ended session is the nearest drawn, compared piece by piece.
			name: 'not-allowed',
			routes: shell('refuse'),
			prepareDraw: endDraw,
			elements: [
				...railBut,
				{ name: 't7-panel', draw: '.t7-panel', except: { draw: '.t7-box', live: BOX } },
				TOP,
				{ name: 't7-st', draw: '.t7-st' },
				{ name: 't7-b', draw: '.t7-b' },
				{
					name: 't7-box-refused',
					draw: '.t7-box',
					live: '[data-v7="t7-box"]',
					except: { draw: '.t7-box > *', live: '[data-v7="t7-t"]' },
					skip: CLIPS,
				},
				{ name: 't7-t-refused', draw: '.t7-box > .t', live: '[data-v7="t7-t"]' },
			],
		},
		{
			// Below 1100px the rail goes over the terminal (redesign/v7 app.css @media (max-width: 1100px)),
			// and below 720px its choices stack.
			name: 'narrow',
			widths: [1024, 700],
			elements: [...railNarrow, ...panel, { name: 't7-box', draw: '.t7-box', skip: CLIPS }],
		},
	],
	deliberate: {
		'l7 @top':
			"Data, not this page: at 700px the app's header above wraps its name beside the drawing's copy switch, 1.4px taller than the name; the dev seed's Telema has one copy, so it has no switch (redesign/v7 envSwitch draws none for one copy either).",
		't7-st-connecting @text':
			'Before the shell answers, the state says Connecting… (the drawing shows only an open or ended session).',
		't7-b-end-connecting opacity':
			'End is greyed until there is a session to end (the drawing has no moment before it opens).',
		't7-box-connecting @text':
			'Before the shell answers, the box is empty (the drawing has no moment before it opens).',
		't7-box-ended @text':
			"What was on screen stays after the end, with the control server's sentence under it, so it can still be copied (the drawing clears it and writes its own sentence).",
		't7-t-refused @text':
			"The control server's own sentence for why (here, the person's role); the drawing's generic one is for a session that ended.",
		't7-t-refused color':
			"The sentence is quiet, as the drawing's ended line (.t) is, in the terminal's quiet colour.",
	},
}
