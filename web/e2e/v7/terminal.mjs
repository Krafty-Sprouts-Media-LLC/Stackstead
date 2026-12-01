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

/** The box: the shell's own lines are its own (a real shell's prompt, not the drawing's sample). */
const SHELL = "the shell's own output and prompt (xterm's rows), not the drawing's sample lines"

/** The rail: where, what to try, the note. */
const rail = [
	{ name: 'l7', data: SHELL, draw: '.l7.t7', place: true },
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

/** The panel and its bar. */
const panel = [
	{ name: 't7-panel', data: SHELL, draw: '.t7-panel' },
	{ name: 't7-top', draw: '.t7-top' },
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
		{ name: 't7-box', data: SHELL, draw: '.t7-box' },
	],
	states: [
		{
			name: 'connecting',
			routes: shell('connecting'),
			elements: [
				...rail,
				{ name: 't7-panel', data: SHELL, draw: '.t7-panel' },
				{ name: 't7-top-connecting', draw: '.t7-top', live: '[data-v7="t7-top"]' },
				{ name: 't7-st-connecting', draw: '.t7-st', live: '[data-v7="t7-st"]' },
				{ name: 't7-b', draw: '.t7-b' },
				{ name: 't7-b-end-connecting', draw: '.t7-b[data-act="termEnd"]', live: '[data-v7="t7-b-end"]' },
			],
		},
		{
			name: 'ended',
			routes: shell('end'),
			prepareDraw: endDraw,
			elements: [
				...rail,
				{ name: 't7-panel', data: SHELL, draw: '.t7-panel' },
				{ name: 't7-top-ended', draw: '.t7-top', live: '[data-v7="t7-top"]' },
				{ name: 't7-st', draw: '.t7-st' },
				{ name: 't7-b', draw: '.t7-b' },
				{ name: 't7-box', data: SHELL, draw: '.t7-box' },
			],
		},
		{
			name: 'not-allowed',
			routes: shell('refuse'),
			prepareDraw: endDraw,
			elements: [
				...rail,
				{ name: 't7-panel', data: SHELL, draw: '.t7-panel' },
				{ name: 't7-top', draw: '.t7-top' },
				{ name: 't7-st', draw: '.t7-st' },
				{ name: 't7-b', draw: '.t7-b' },
				{ name: 't7-box-refused', draw: '.t7-box', live: '[data-v7="t7-box"]' },
				{ name: 't7-t-refused', draw: '.t7-box .t', live: '[data-v7="t7-t"]' },
			],
		},
	],
	deliberate: {
		't7-top-connecting @text':
			'Before the shell answers, the bar says Connecting… (the drawing shows only an open or ended session).',
		't7-st-connecting @text': 'The same: Connecting… until the shell answers.',
		't7-b-end-connecting opacity':
			'End is greyed until there is a session to end (the drawing has no moment before it opens).',
		't7-top-ended @text':
			'An ended session keeps "Open a new one" in the bar, beside Clear: a mouse needs a way to open one (in the drawing, Enter at the prompt does it; Enter does it here too).',
		't7-box-refused @text':
			"Refused before it opened, the box holds only the control server's sentence: there is no shell, so no prompt.",
		't7-box-refused height': "The same: the drawing's box also holds its prompt line.",
		't7-t-refused @text':
			"The control server's own sentence for why (here, the person's role); the drawing's generic one is for a session that ended.",
	},
}
