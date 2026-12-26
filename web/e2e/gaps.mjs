// What the drawing has and the live page lacks: every heading, button, link and tab on a drawn page
// whose words are nowhere on ours (#2159). match.mjs compares the pieces its specs name, so a piece
// never built is not reported there. This is a list to read, not a pass or a fail: sample data is left
// out by its names and numbers, and a renamed control shows as missing.
//   node e2e/gaps.mjs            every page
//   node e2e/gaps.mjs app server the ones named
// Needs the dev stack on :5173, the drawings served on :5320, and CHROME (as match.mjs).
import { chromium } from 'playwright-core'

const b = await chromium.launch({ executablePath: process.env.CHROME })
const P = {
	home: ['', ''],
	apps: ['apps', '/apps'],
	deps: ['deployments', '/deployments'],
	servers: ['servers', '/servers'],
	addresses: ['addresses', '/addresses'],
	backups: ['backups', '/backups'],
	alerts: ['alerts', '/alerts'],
	activity: ['activity', '/activity'],
	settings: ['settings', '/settings'],
	app: ['app/telema', '/apps/telema'],
	'app-deps': ['app/telema/deployments', '/apps/telema/deployments'],
	'app-metrics': ['app/telema/metrics', '/apps/telema/metrics'],
	'app-logs': ['app/telema/logs', '/apps/telema/logs'],
	'app-term': ['app/telema/terminal', '/apps/telema/terminal'],
	'app-files': ['app/telema/files', '/apps/telema/files'],
	'app-env': ['app/telema/environments', '/apps/telema/environments'],
	'app-way': ['app/telema/way-2', '/apps/telema/way'],
	'app-vars': ['app/telema/variables', '/apps/telema/variables'],
	'app-addr': ['app/telema/domains', '/apps/telema/domains'],
	'app-set': ['app/telema/settings', '/apps/telema/settings'],
	server: ['server/apps-01', '/servers/apps-01'],
	'server-logs': ['server/apps-01/logs', '/servers/apps-01/logs'],
	'server-set': ['server/apps-01/settings', '/servers/apps-01/settings'],
	control: ['server/control-01', '/control'],
	moves: ['moves', '/imports'],
}
const only = process.argv.slice(2)
const c = await b.newContext({ viewport: { width: 1440, height: 1400 } })
// The words on every button, link and tab on screen, and every panel's heading.
const words = () => {
	const t = (e) =>
			(e.getAttribute('aria-label') || e.innerText || '').replace(/\s+/g, ' ').trim().slice(0, 60),
		on = (e) => e.getClientRects().length > 0
	const g = (s) => [...new Set([...document.querySelectorAll(s)].filter(on).map(t).filter(Boolean))]
	return { h: g('h1,h2,h3'), act: g('button,a,[role=tab],[role=radio],summary') }
}
const out = {}
// Almost all the time is waiting for a page to settle, so four are read at once.
const TOGETHER = 4
const names = Object.keys(P).filter((n) => !only.length || n === 'home' || only.includes(n))
for (const n of names) out[n] = {}
for (const side of ['d', 'l']) {
	if (side === 'l') {
		const p = await c.newPage()
		await p.goto('http://localhost:5173/')
		await p
			.getByRole('button', { name: /^Sign in as/ })
			.first()
			.click({ timeout: 15000 })
			.catch(() => {})
		await p.waitForTimeout(2000)
		await p.close()
	}
	const queue = [...names]
	const read = async () => {
		const p = await c.newPage()
		for (let n = queue.shift(); n; n = queue.shift()) {
			const [d, l] = P[n]
			await p.goto(
				side === 'd'
					? `http://localhost:5320/v10-refresh/stackstead-v10-refresh.html#/${d}`
					: `http://localhost:5173/krafty-sprouts-media${l}`,
			)
			// Its first heading, then the usual wait: four pages loading together may take longer than one.
			await p
				.locator('h1,h2,h3')
				.first()
				.waitFor({ timeout: 10000 })
				.catch(() => {})
			await p.waitForTimeout(side === 'd' ? 900 : 2000)
			out[n][side] = await p.evaluate(words)
		}
		await p.close()
	}
	await Promise.all(Array.from({ length: TOGETHER }, read))
}
const norm = (s) =>
	s
		.toLowerCase()
		.replace(/[\d.,%·:]+/g, '')
		.replace(/\s+/g, ' ')
		.trim()
// The drawing's sample apps, servers and rows, which our own sample data does not have.
const sample =
	/\d|telema|teme|bingegy|beleteye|almanica|biribo|searchtura|pinney|countlytics|biobele|uptime kuma|worker|postgresql|redis|preview screens|design system/i
let txt = ''
const frame = new Set()
for (const w of out.home.d.act) frame.add(norm(w))
for (const [n, v] of Object.entries(out)) {
	const has = new Set([...v.l.h, ...v.l.act].map(norm))
	const miss = (k) =>
		v.d[k].filter((w) => !has.has(norm(w)) && !sample.test(w) && (n === 'home' || !frame.has(norm(w))))
	txt += `\n## ${n}\nheadings: ${miss('h').join(' | ')}\nactions: ${miss('act').join(' | ')}\n`
}
console.log(txt)
await b.close()
