// An app's Files (redesign/v7/views/tools7.js tabFiles7, views/files.js; .l7-*,
// .f7-* in redesign/v7/app.css). The dev seed's helpers do not run, so the
// Files API answers here with the drawing's own folders (Teme's media and
// page-cache, its sizes and days) and its backup (each night at 02:00, kept
// 14 days), so every word is compared, in each state: a volume list and a
// folder, a folder inside it, a text file open, an empty folder, an upload
// in progress, the question before deleting, an error, and an app that keeps
// no files on the server (Telema, whose files are on Cloudflare R2).

const DAY = 86_400_000
/** "Now" on the live page: the afternoon after the night's backup that the drawing's words name. */
const NOW = new Date('2026-11-28T15:00:00-05:00')
const LAST_BACKUP = '2026-11-28T07:00:00Z' // 02:00 in New York
const ago = (days) => new Date(NOW.getTime() - days * DAY).toISOString()
const GB = 1024 ** 3

/** A route that passes the page's request on and changes the answer; a page closed meanwhile is let be. */
const edit = (change) => async (r) => {
	try {
		const res = await r.fetch()
		const body = await res.json()
		change(body)
		await r.fulfill({ response: res, json: body })
	} catch {
		// the page closed while the answer was on its way
	}
}

/** The drawing's FILES.teme, as the Files API gives it (a folder's own size is not its contents'). */
const TREE = {
	media: {
		'': [
			['uploads', 'dir', 2.31, 4],
			['avatars', 'dir', 0.08, 12],
			['favicon.ico', 'file', 0.00002, 30],
			['robots.txt', 'file', 0.000001, 41],
		],
		uploads: [
			['2026', 'dir', 1.9, 1],
			['2025', 'dir', 0.41, 120],
			['press-kit.zip', 'file', 0.024, 60],
		],
		'uploads/2026': [
			['11', 'dir', 0.32, 1],
			['10', 'dir', 0.58, 29],
			['hero-winter.jpg', 'file', 0.0018, 3],
			['menu.pdf', 'file', 0.0009, 11],
		],
	},
	'page-cache': {
		'': [
			['data', 'dir', 0.18, 0],
			['.gitignore', 'file', 0.0000001, 200],
		],
	},
}
const entries = (volume, path) =>
	(TREE[volume]?.[path] ?? []).map(([name, kind, gb, days]) => ({
		name,
		kind,
		size: kind === 'dir' ? 4096 : Math.round(gb * GB),
		changed: ago(days),
	}))
const ROBOTS = 'User-agent: *\nDisallow: /admin\nSitemap: https://temecms.com/sitemap.xml'

/** The drawing's names for Teme's parts. */
const NAMES = { web: 'Web' }

/** What each part mounts: Teme's web part both folders, ofelia only media. */
const VOLUMES = {
	web: [
		{ name: 'media', path: '/var/www/storage/app/public', readOnly: false },
		{ name: 'page-cache', path: '/var/www/storage/framework/cache', readOnly: false },
	],
	ofelia: [{ name: 'media', path: '/var/www/storage/app/public', readOnly: false }],
}

/**
 * Answers the Files API as a helper would; `how` is 'ok', 'none' (no volumes),
 * 'fail' (the folder errs), 'hang' (an upload never ends) or 'exists' (the
 * check before an upload finds the name there). Each upload's bytes are counted
 * in `sentBytes`, so a check can prove none went before a refusal.
 */
/** The SFTP card (#815): off as the drawing starts, and on once turned on. */
const sftpOn = { on: false }
const SFTP_OFF = {
	on: false,
	canTurn: true,
	helper: true,
	host: 'apps-01.kraftysprouts.app',
	readOnly: false,
	lasts: '7 days',
	runsAs: 'the owner of the volume’s top folder, with no other rights',
	firewall:
		'Docker opens the port only while SFTP is on. A firewall in front of the server, such as a cloud security group, must allow it too.',
}
const SFTP_ON = {
	...SFTP_OFF,
	on: true,
	port: 2222,
	user: 'teme-media',
	auth: 'key',
	until: '2026-12-05T20:00:00Z',
	hostKey: 'SHA256:3tT9oB2n0q0bQ8yQZbNnX3Cw0vSgk7XwqB5r9cV1aZo',
	running: true,
}

/** Bytes the live page sent as uploads, across the check. */
const sentBytes = { n: 0 }

function filesAPI(how) {
	return async (page) => {
		sftpOn.on = false
		const names = new Map()
		await page.route(/\/api\/v1\/workspaces\/[^/]+\/services\/[^/]+\/files(\/[a-z-]+)?(\?|$)/, async (r) => {
			const url = new URL(r.request().url())
			const [, ws, id, sub] = url.pathname.match(/workspaces\/([^/]+)\/services\/([^/]+)\/files\/?([a-z-]*)/)
			if (!names.has(id)) {
				const res = await r.fetch({
					url: `${url.origin}/api/v1/workspaces/${ws}/services/${id}`,
					method: 'GET',
				})
				names.set(id, (await res.json()).name)
			}
			const part = names.get(id)
			const volume = url.searchParams.get('volume')
			const path = url.searchParams.get('path') ?? ''
			if (sub === 'upload-check') {
				if (how === 'exists')
					return r.fulfill({
						status: 409,
						json: {
							error: {
								code: 'files_exists',
								message: `${path} is already there, and an upload replaces it only when you choose Replace.`,
							},
						},
					})
				return r.fulfill({ json: { ok: true } })
			}
			if (sub === 'upload') {
				sentBytes.n += r.request().postDataBuffer()?.length ?? 0
				if (how === 'hang') return // the bytes are still going
				return r.fulfill({ status: 204 })
			}
			if (sub === 'sftp') {
				// The drawing's card: off, then on until 5 December on apps-01 (#815).
				if (r.request().method() === 'POST') sftpOn.on = true
				if (r.request().method() === 'DELETE') sftpOn.on = false
				const card = sftpOn.on ? SFTP_ON : SFTP_OFF
				if (r.request().method() === 'POST')
					return r.fulfill({ status: 201, json: { sftp: card, privateKey: 'not a real key' } })
				return r.fulfill({ json: card })
			}
			if (sub === 'content')
				return r.fulfill({ json: { content: path === 'robots.txt' ? ROBOTS : '*\n!.gitignore' } })
			if (!volume) return r.fulfill({ json: { volumes: how === 'none' ? [] : (VOLUMES[part] ?? []) } })
			if (how === 'fail')
				return r.fulfill({
					status: 502,
					json: { error: { code: 'helper', message: 'The helper on apps-01 did not answer.' } },
				})
			r.fulfill({ json: { volume, path, readOnly: false, entries: entries(volume, path), truncated: false } })
		})
	}
}

/** Teme's parts by the drawing's names; its backup each night at 02:00, kept 14 days. */
async function routes(page) {
	await page.route(
		/\/api\/v1\/workspaces\/[^/]+\/projects$/,
		edit((body) => {
			for (const p of body.projects ?? [])
				for (const e of p.environments ?? [])
					for (const s of e.services ?? []) if (p.name === 'Teme' && NAMES[s.name]) s.name = NAMES[s.name]
		}),
	)
	await page.route(
		/\/api\/v1\/workspaces\/[^/]+\/backups\/coverage$/,
		edit((body) => {
			for (const s of body.services ?? []) {
				s.policyId = 'nightly'
				s.parts = [{ part: 'volumes', lastAt: LAST_BACKUP, held: 1, wanted: 1 }]
			}
		}),
	)
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/backups\/policies$/, (r) =>
		r.fulfill({
			json: {
				policies: [
					{
						id: 'nightly',
						name: 'Nightly',
						every: 'day',
						at: '02:00',
						keepHourly: 0,
						keepDaily: 14,
						keepWeekly: 0,
						keepMonthly: 0,
						storageIds: [],
						isDefault: true,
						services: 1,
					},
				],
			},
		}),
	)
	await filesAPI('ok')(page)
}

/** A volume's size in the rail, waived alone (l7-n). */
const SIZE = { draw: '.n', live: '[data-v7="l7-n"]' }
/** A folder's size in its line, waived alone (f7-row-dir-size). */
const DIR_SIZE = { draw: '.num', live: '[data-v7="f7-size"]' }

/** The rail: the volumes on the server, the note. */
const rail = [
	{ name: 'l7', draw: '.l7.f7', place: true, data: 'the whole tab; its parts are compared one by one below' },
	{ name: 'l7-rail', draw: '.f7 .l7-rail', data: 'the rail; its parts are compared one by one below' },
	// A volume's size is waived on l7-n alone (below), so the lines around it compare their words.
	{ name: 'l7-fs', draw: '.f7 .l7-fs:first-child', except: SIZE },
	{ name: 'l7-cap', draw: '.f7 .l7-fs:first-child .l7-cap' },
	{ name: 'l7-f-on', draw: '.f7 .l7-f.on', except: SIZE },
	{ name: 'l7-nm', draw: '.f7 .l7-f.on .nm', live: '[data-v7="l7-f-on"] [data-v7="l7-nm"]' },
	{ name: 'l7-n', draw: '.f7 .l7-f.on .n', live: '[data-v7="l7-f-on"] [data-v7="l7-n"]' },
	{ name: 'l7-f', draw: '.f7 .l7-f:not(.on)', except: SIZE },
	{ name: 'f7-sftp', draw: '.f7-sftp' },
	{ name: 'f7-sftp-h', draw: '.f7-sftp .h' },
	{ name: 'f7-sftp-tag', draw: '.f7-sftp .h .tag', live: '[data-v7="f7-sftp-h"] > span:last-child' },
	{ name: 'f7-sftp-p', draw: '.f7-sftp > p.small' },
	{ name: 'f7-sftp-btn', draw: '.f7-sftp > .btn' },
	{ name: 'l7-note', draw: '.f7 .l7-rail > .l7-note', live: '[data-v7="l7-rail"] > [data-v7="l7-note"]' },
]

/** The SFTP card once turned on (the drawing's sftpOn): how to connect, and Turn off. */
const sftpCardOn = [
	{ name: 'f7-sftp', draw: '.f7-sftp' },
	{ name: 'f7-sftp-h', draw: '.f7-sftp .h' },
	{ name: 'f7-sftp-tag', draw: '.f7-sftp .h .tag', live: '[data-v7="f7-sftp-h"] > span:last-child' },
	{ name: 'f7-sftp-dl', draw: '.f7-sftp dl' },
	{
		name: 'f7-sftp-row',
		draw: '.f7-sftp dl > div:first-child',
		live: '[data-v7="f7-sftp-dl"] > :first-child',
	},
	{ name: 'f7-sftp-dt', draw: '.f7-sftp dl dt', live: '[data-v7="f7-sftp-dl"] dt' },
	{ name: 'f7-sftp-dd', draw: '.f7-sftp dl dd', live: '[data-v7="f7-sftp-dl"] dd' },
	{ name: 'f7-sftp-btn', draw: '.f7-sftp > .btn' },
]
const turnSftpOn = {
	draw: async (p) => {
		await p.click('.f7-sftp [data-act="sftpOn"]')
		await p.waitForTimeout(300)
	},
	live: async (p) => {
		await p.getByRole('button', { name: 'Turn on for 7 days' }).click()
		await p.getByRole('button', { name: 'Done' }).click()
		await p.waitForTimeout(600)
	},
}

/** The bar over the folder. */
const bar = [
	{ name: 'f7-main', draw: '.f7-main', data: 'the folder; its parts are compared one by one below' },
	{ name: 'f7-bar', draw: '.f7-bar' },
	{ name: 'fl-crumbs', draw: '.f7-bar .fl-crumbs' },
	{ name: 'crumb', draw: '.fl-crumbs button:not(.ulink)' },
	{ name: 'f7-path', draw: '.f7-path' },
	{ name: 'f7-q', draw: '.f7-q' },
	{ name: 'f7-q-input', draw: '.f7-q input', live: '[data-v7="f7-q"] input', props: ['width'] },
	{ name: 'btn-folder', draw: '.f7-bar .btn:not(.primary)' },
	{ name: 'btn-upload', draw: '.f7-bar .btn.primary' },
]

/** The list: its head, a file's line and its parts, a folder's line. */
const table = [
	{ name: 'f7-grid', draw: '.f7-grid', data: 'the list and what opens beside it; compared one by one below' },
	{ name: 'f7-table', draw: '.f7-table', data: 'the list; its lines are compared one by one below' },
	{ name: 'f7-head', draw: '.f7-head' },
	{ name: 'f7-row-dir', draw: '.f7-row:not(.f7-head)', live: '[data-v7="f7-row"]', except: DIR_SIZE },
	{
		name: 'f7-row-dir-size',
		draw: '.f7-row:not(.f7-head) .num',
		live: '[data-v7="f7-row"] [data-v7="f7-size"]',
	},
	{
		name: 'f7-row',
		draw: '.f7-table > .f7-row:nth-child(4)',
		live: '[data-v7="f7-table"] > [data-v7="f7-row"]:nth-child(4)',
	},
	{
		name: 'f7-name',
		draw: '.f7-table > .f7-row:nth-child(4) .f7-name',
		live: '[data-v7="f7-table"] > :nth-child(4) [data-v7="f7-name"]',
	},
	{
		name: 'f7-size',
		draw: '.f7-table > .f7-row:nth-child(4) .num',
		live: '[data-v7="f7-table"] > :nth-child(4) [data-v7="f7-size"]',
	},
	{
		name: 'f7-changed',
		draw: '.f7-table > .f7-row:nth-child(4) > span:nth-child(3)',
		live: '[data-v7="f7-table"] > :nth-child(4) [data-v7="f7-changed"]',
	},
	{
		name: 'f7-acts',
		draw: '.f7-table > .f7-row:nth-child(4) .f7-acts',
		live: '[data-v7="f7-table"] > :nth-child(4) [data-v7="f7-acts"]',
	},
	{
		name: 'f7-dl',
		draw: '.f7-table > .f7-row:nth-child(4) .f7-acts > .btn',
		live: '[data-v7="f7-table"] > :nth-child(4) [data-v7="f7-dl"]',
	},
	{
		name: 'f7-more',
		draw: '.f7-table > .f7-row:nth-child(4) .f7-acts .rel .btn',
		live: '[data-v7="f7-table"] > :nth-child(4) [data-v7="f7-more"]',
	},
	{ name: 'f7-foot', draw: '.f7-main > p.small' },
]

const all = [...rail, ...bar, ...table]

/** Opens a folder by its line in both pages. */
const into = (name) => ({
	draw: async (p) => {
		await p.click(`.f7-name[data-a$="${name}"]`)
		await p.waitForTimeout(200)
	},
	live: async (p) => {
		await p.locator('[data-v7="f7-name"]', { hasText: new RegExp(`^${name}$`) }).click()
		await p.waitForTimeout(600)
	},
})
const steps = (...names) => ({
	draw: async (p) => {
		for (const n of names) await into(n).draw(p)
	},
	live: async (p) => {
		for (const n of names) await into(n).live(p)
	},
})

/** A file opened beside the list. */
const openFile = [
	{
		name: 'f7-grid-open',
		draw: '.f7-grid',
		live: '[data-v7="f7-grid"]',
		data: 'the list and the open file; compared one by one',
	},
	{ name: 'f7-row-on', draw: '.f7-row.on' },
	{ name: 'f7-open', draw: '.f7-open', data: 'the open file; compared one by one below' },
	{ name: 'f7-oh', draw: '.f7-oh' },
	{ name: 'f7-close', draw: '.f7-oh .btn', live: '[data-v7="f7-close"]' },
	{ name: 'f7-edit', draw: '.f7-edit' },
	{ name: 'btn-save', draw: '.f7-open .btn.primary' },
	{ name: 'btn-dl-text', draw: '.f7-open .btn.ghost:not(.icon)' },
	{
		name: 'f7-save-note',
		draw: '.f7-open .row-flex .small',
		live: '[data-v7="f7-open"] [data-v7="f7-save-note"]',
	},
]

const openRobots = {
	draw: async (p) => {
		await p.click('.f7-name[data-a="robots.txt"]')
		await p.waitForTimeout(200)
	},
	live: async (p) => {
		await p.locator('[data-v7="f7-name"]', { hasText: /^robots\.txt$/ }).click()
		await p.waitForTimeout(800)
	},
}

/** The question before deleting robots.txt. */
const askDelete = {
	draw: async (p) => {
		await p.click('.f7-table > .f7-row:nth-child(5) [data-act="menu"]')
		await p.click('.menu [data-act="fileDelete"]')
		await p.waitForTimeout(300)
	},
	live: async (p) => {
		await p.locator('[data-v7="f7-table"] > :nth-child(5) [data-v7="f7-more"]').click()
		await p.getByRole('menuitem', { name: 'Delete' }).click()
		await p.waitForTimeout(500)
	},
}
const dialog = [
	{ name: 'dlg', draw: '.dlg', props: ['width'], skip: ['position'] },
	{ name: 'dlg-h', draw: '.dlg h2' },
	{ name: 'dlg-p', draw: '.dlg p' },
	{ name: 'dlg-acts', draw: '.dlg .acts' },
	{ name: 'dlg-cancel', draw: '.dlg .acts .btn.ghost', live: '[data-v7="dlg-acts"] > :first-child' },
	{ name: 'dlg-go', draw: '#confirm-go', live: '[data-v7="dlg-acts"] > :last-child' },
]

/** The Rename and Delete menu of robots.txt. */
const openMenu = {
	draw: async (p) => {
		await p.click('.f7-table > .f7-row:nth-child(5) [data-act="menu"]')
		await p.waitForTimeout(300)
	},
	live: async (p) => {
		await p.locator('[data-v7="f7-table"] > :nth-child(5) [data-v7="f7-more"]').click()
		await p.waitForTimeout(500)
	},
}
const menu = [
	{ name: 'menu', draw: '.f7-row .menu', props: ['width'], skip: ['position'] },
	{ name: 'menu-rename', draw: '.f7-row .menu button:first-child', live: '[data-v7="menu"] > :first-child' },
	{ name: 'menu-sep', draw: '.f7-row .menu .sep', live: '[data-v7="menu"] > :nth-child(2)' },
	{ name: 'menu-delete', draw: '.f7-row .menu .bad-t', live: '[data-v7="menu"] > :last-child' },
]

/** A file that is not text, open beside the list (favicon.ico). */
const openFavicon = {
	draw: async (p) => {
		await p.click('.f7-name[data-a="favicon.ico"]')
		await p.waitForTimeout(200)
	},
	live: async (p) => {
		await p.locator('[data-v7="f7-name"]', { hasText: /^favicon\.ico$/ }).click()
		await p.waitForTimeout(800)
	},
}
const notText = [
	{ name: 'f7-row-on', draw: '.f7-row.on' },
	{ name: 'f7-open', draw: '.f7-open' },
	{ name: 'f7-oh', draw: '.f7-oh' },
	{ name: 'f7-not-text', draw: '.f7-open > p.small' },
	{ name: 'btn-dl-file', draw: '.f7-open > div:last-child .btn' },
]

/** A find that matches nothing in the folder. */
const findNothing = {
	draw: async (p) => {
		await p.fill('#file-q', 'zzz')
		await p.waitForTimeout(300)
	},
	live: async (p) => {
		await p.locator('[data-v7="f7-q"] input').fill('zzz')
		await p.waitForTimeout(500)
	},
}

/** Three files picked for Upload; the drawing's Upload shows its toast at once. */
const upload = {
	draw: async (p) => {
		await p.click('.f7-bar .btn.primary')
		// The pointer leaves Upload, as it does once the files are picked.
		await p.mouse.move(0, 0)
		await p.waitForTimeout(300)
	},
	live: async (p) => {
		await p.locator('[data-v7="f7-main"] input[type="file"]').setInputFiles([
			// Files of several MB, as the review of #1228 asked: the check before
			// each one answers first, then its bytes go.
			{ name: 'hero-spring.jpg', mimeType: 'image/jpeg', buffer: Buffer.alloc(6 << 20) },
			{ name: 'menu-winter.pdf', mimeType: 'application/pdf', buffer: Buffer.alloc(6 << 20) },
			{ name: 'press.zip', mimeType: 'application/zip', buffer: Buffer.alloc(6 << 20) },
		])
		await p.waitForTimeout(500)
	},
}
/**
 * A 6 MB file whose name is there: the check refuses it before a byte is sent,
 * and the tab asks Replace (#1234, review of #1228). The live side fails the
 * check if any byte went or the question is not asked.
 */
const uploadThere = {
	draw: async () => {},
	live: async (p) => {
		sentBytes.n = 0
		await p
			.locator('[data-v7="f7-main"] input[type="file"]')
			.setInputFiles([{ name: 'robots.txt', mimeType: 'text/plain', buffer: Buffer.alloc(6 << 20) }])
		await p.getByRole('alertdialog').getByText('Replace robots.txt?').waitFor({ timeout: 5000 })
		if (sentBytes.n !== 0) throw new Error(`${sentBytes.n} bytes were sent before the refusal`)
		await p.keyboard.press('Escape')
		await p.waitForTimeout(300)
	},
}
/** The pointer rests on a row's Download; the page's one tooltip shows its words (#tip). */
const hoverDownload = {
	draw: async (p) => {
		await p.hover('.f7-table > .f7-row:nth-child(4) .f7-acts > .btn')
		await p.waitForTimeout(400)
	},
	live: async (p) => {
		await p.hover('[data-v7="f7-table"] > :nth-child(4) [data-v7="f7-dl"]')
		await p.waitForTimeout(400)
	},
}
const toast = [
	// The line under the title is compared on its own (toast-s).
	{ name: 'toast', draw: '.toast', props: ['width'], except: { draw: 'span', live: '[data-v7="toast-s"]' } },
	{ name: 'toast-b', draw: '.toast b' },
	// How far the upload is (its percentage) is the one number waived.
	{
		name: 'toast-s',
		draw: '.toast span',
		live: '[data-v7="toast-s"]',
		except: { draw: '.none', live: '[data-v7="toast-pct"]' },
	},
]

export const files7 = {
	name: 'files',
	draw: '#/app/teme/files',
	live: '/apps/teme/files',
	timezone: 'America/New_York',
	now: () => NOW,
	routes,
	elements: all,
	states: [
		{
			name: 'folder',
			prepareDraw: into('uploads').draw,
			prepareLive: into('uploads').live,
			elements: [
				...rail,
				...bar.filter((x) => x.name !== 'crumb'),
				{ name: 'crumb-link', draw: '.fl-crumbs button.ulink' },
				{ name: 'crumb', draw: '.fl-crumbs button:not(.ulink)' },
				...table.filter((x) => !x.name.startsWith('f7-row') && x.draw.includes(':nth-child(4)') === false),
				{ name: 'f7-row-dir', draw: '.f7-row:not(.f7-head)', live: '[data-v7="f7-row"]', except: DIR_SIZE },
				{
					name: 'f7-row-dir-size',
					draw: '.f7-row:not(.f7-head) .num',
					live: '[data-v7="f7-row"] [data-v7="f7-size"]',
				},
				{
					name: 'f7-row-zip',
					draw: '.f7-table > .f7-row:nth-child(4)',
					live: '[data-v7="f7-table"] > [data-v7="f7-row"]:nth-child(4)',
				},
			],
		},
		{
			name: 'sftp-on',
			prepareDraw: turnSftpOn.draw,
			prepareLive: turnSftpOn.live,
			elements: [...sftpCardOn, ...toast],
		},
		{
			name: 'text-open',
			prepareDraw: openRobots.draw,
			prepareLive: openRobots.live,
			elements: [...rail, ...bar, ...openFile, { name: 'f7-foot', draw: '.f7-main > p.small' }],
		},
		{
			name: 'empty',
			prepareDraw: steps('uploads', '2026', '11').draw,
			prepareLive: steps('uploads', '2026', '11').live,
			elements: [
				...rail,
				{ name: 'crumb', draw: '.fl-crumbs button:not(.ulink)' },
				{ name: 'f7-path', draw: '.f7-path' },
				{ name: 'f7-table', draw: '.f7-table', data: 'the list; its lines are compared one by one below' },
				{ name: 'f7-head', draw: '.f7-head' },
				{ name: 'f7-none', draw: '.f7-table > .empty' },
				{ name: 'f7-foot', draw: '.f7-main > p.small' },
			],
		},
		{
			name: 'uploading',
			routes: filesAPI('hang'),
			prepareDraw: upload.draw,
			prepareLive: upload.live,
			elements: [...rail, ...bar, ...toast],
		},
		{
			// Not in the drawing: proves a refusal comes before the bytes. Only
			// what the drawing also shows is compared.
			name: 'upload-there',
			routes: filesAPI('exists'),
			prepareDraw: uploadThere.draw,
			prepareLive: uploadThere.live,
			elements: [...rail, ...bar],
		},
		{
			// Download's hint: the drawing's #tip, drawn by the page's TipLayer.
			name: 'download-tip',
			prepareDraw: hoverDownload.draw,
			prepareLive: hoverDownload.live,
			elements: [
				{ name: 'tip', draw: '#tip.show', live: '[data-v7="tip"]' },
				{ name: 'tip-p', draw: '#tip.show p', live: '[data-v7="tip"] p' },
			],
		},
		{
			name: 'confirm-delete',
			prepareDraw: askDelete.draw,
			prepareLive: askDelete.live,
			elements: [...rail, ...dialog],
		},
		{
			name: 'menu',
			prepareDraw: openMenu.draw,
			prepareLive: openMenu.live,
			elements: [...rail, ...menu],
		},
		{
			name: 'file-open',
			prepareDraw: openFavicon.draw,
			prepareLive: openFavicon.live,
			elements: [...rail, ...bar, ...notText, { name: 'f7-foot', draw: '.f7-main > p.small' }],
		},
		{
			name: 'no-match',
			prepareDraw: findNothing.draw,
			prepareLive: findNothing.live,
			elements: [
				...rail,
				...bar,
				{ name: 'f7-table', draw: '.f7-table', data: 'the list; its line is compared below' },
				{ name: 'f7-head', draw: '.f7-head' },
				{ name: 'f7-none', draw: '.f7-table > .empty' },
			],
		},
		{
			name: 'error',
			routes: filesAPI('fail'),
			// The drawing has no folder that fails to open; its empty folder's line is the place one is said.
			prepareDraw: steps('uploads', '2026', '11').draw,
			elements: [
				...rail,
				{ name: 'f7-table', draw: '.f7-table', data: 'the list; its line is compared below' },
				{ name: 'f7-head', draw: '.f7-head' },
				{ name: 'f7-error', draw: '.f7-table > .empty' },
			],
		},
	],
	deliberate: {
		'l7 @top':
			"the app's heading is v10's since #2046 step 4a (one pixel taller); this tab's own page follows v10 in step 4b",
		'tip top':
			"the app's heading is v10's since #2046 step 4a (one pixel taller); this tab's own page follows v10 in step 4b",
		'f7-sftp @text':
			'Off: "or with a password" after Turn on, for a client that cannot use a key (the owner asked for a key or a password). On: the host key, so the first connection can be checked, and a line on what it runs as and what the firewall does (the brief asks the card to say both). Noted in docs/notes/v6-match/55-v7-files.md, kept different 13 to 15.',
		'f7-sftp-tag @text':
			'The day is written as every date in the dashboard is (lib/format day(), #842): "Dec 5", where the drawing\'s card has a fixed "5 Dec".',
		'f7-sftp-h @text': 'The same: the day in its tag.',
		'f7-sftp height':
			'The same: the password link wraps under Turn on in the rail, and the on card has the host key and the line under it.',
		'f7-sftp-dl @text': 'The same: the host key row.',
		'f7-sftp-dl height': 'The same: the host key row.',
		'l7-n @text':
			"A folder's size is not shown: the helper lists names, not what a folder holds, and adding up a whole volume on each look would read every file in it.",
		'l7-n height': 'The same: the place for the size is empty.',
		'toast height': 'The same: one line of words under the title, not two.',
		'toast-s height': 'The same.',
		'toast min-height':
			"The toast sits in sonner's list item (a block), not in the drawing's grid of toasts, so its minimum height computes to 0 rather than auto; no height is set in either.",
		'f7-row-dir-size height': 'The same: the place for the size is empty.',
		'f7-row-dir-size @text':
			"A folder's line has no size: the Files API gives a folder's own entry size (4 KB), not what is in it.",
		'toast-s @text':
			'The drawing says big files carry on if the connection drops and the page can be left. Neither is built: an upload is one request from this page, so a dropped connection or a closed page stops it (and replaces nothing). The words say so instead of promising what does not happen; the percentage before them is waived as a number.',
		'f7-error @text':
			"A folder that cannot be opened says so in the list, in the control server's words, and that nothing was changed (the drawing has no such state).",
		'f7-error color': 'The same, in the error colour, as the drawing writes a failure.',
	},
}

/** Where an app's files are kept off the server, compared alone (f7-ext-where). */
const WHERE = { draw: 'x-where', live: '[data-v7="f7-ext-where"]' }

/** An app that keeps no files on its server: Telema, whose uploads go to Cloudflare R2. */
export const filesNone7 = {
	name: 'files-none',
	draw: '#/app/telema/files',
	live: '/apps/telema/files',
	// Where the files are leads the line under its name; the drawing writes it as bare text, so it is put in
	// a span here (in the browser only) to compare the rest of the line word by word.
	prepareDraw: async (p) => {
		await p.evaluate(() => {
			const line = document.querySelector('.f7-ext > span > span')
			const t = line?.firstChild
			if (!t || t.nodeType !== Node.TEXT_NODE) return
			const at = t.textContent.indexOf('. ')
			// Its own tag, so the drawing's styles for nested spans do not reach it.
			const where = document.createElement('x-where')
			where.textContent = t.textContent.slice(0, at)
			t.textContent = t.textContent.slice(at)
			line.insertBefore(where, t)
		})
	},
	routes: async (page) => {
		await routes(page)
		await filesAPI('none')(page)
	},
	elements: [
		{
			name: 'l7',
			draw: '.l7.f7',
			place: true,
			data: 'the whole tab; its parts are compared one by one below',
		},
		{ name: 'l7-rail', draw: '.f7 .l7-rail', data: 'the rail; its parts are compared one by one below' },
		{ name: 'l7-fs', draw: '.f7 .l7-fs:first-child' },
		{ name: 'l7-cap', draw: '.f7 .l7-fs:first-child .l7-cap' },
		{
			name: 'l7-none',
			draw: '.f7 .l7-fs:first-child .l7-note',
			live: '[data-v7="l7-rail"] > :first-child [data-v7="l7-note"]',
		},
		{ name: 'l7-fs-ext', draw: '.f7 .l7-fs + .l7-fs', except: WHERE },
		{ name: 'f7-ext', draw: '.f7-ext', except: WHERE },
		{ name: 'f7-ext-where', draw: '.f7-ext x-where' },
		{ name: 'f7-ext-b', draw: '.f7-ext b', live: '[data-v7="f7-ext"] b' },
		{ name: 'f7-ext-a', draw: '.f7-ext a', live: '[data-v7="f7-ext"] a' },
		{ name: 'l7-note', draw: '.f7 .l7-rail > .l7-note', live: '[data-v7="l7-rail"] > [data-v7="l7-note"]' },
		{ name: 'f7-empty', draw: '.f7-empty' },
		{ name: 'f7-empty-t', draw: '.f7-empty .t' },
		{ name: 'f7-empty-c', draw: '.f7-empty .c' },
	],
	deliberate: {
		'l7 @top':
			"the app's heading is v10's since #2046 step 4a (one pixel taller); this tab's own page follows v10 in step 4b",
		'f7-ext-where @text':
			"Where the files are is the app map's (internal/api app_map_handlers.go storageVar): from the variables' names only, since their values are sealed. Telema's are S3_ENDPOINT and S3_BUCKET, which do not say Cloudflare R2 (the drawing's sample knows it).",
	},
}
