// The Files tab, rendered (#815, V7): an app's folders in the rail, one folder
// with its lines, what a viewer may do (look) and a developer (change), the
// question before deleting and before an upload replaces a file, a name that
// would leave the folder refused before anything is sent, a folder that
// cannot be opened, and an app that keeps no files on its server.
import { cleanup, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { goodName, inFolder } from '@/api/files'
import type { Role } from '@/api/types'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'
import { daysAgo, placesOf, sizeWords, storagePrefix } from './AppFiles'

const W = '/api/v1/workspaces/w1'

vi.mock('sonner', async (real) => {
	const m = await real<typeof import('sonner')>()
	return { ...m, toast: Object.assign(vi.fn(), m.toast, { custom: vi.fn() }) }
})

afterEach(() => {
	cleanup()
	vi.mocked(toast.custom).mockClear()
	vi.restoreAllMocks()
	vi.unstubAllGlobals()
})

const svc = (id: string, name: string, kind = 'app') => ({
	id,
	name,
	kind,
	status: 'running',
	image: 'x',
	tag: 'v1',
	groupId: null,
})
const project = {
	id: 'p1',
	name: 'Teme',
	createdAt: '2026-11-01T10:00:00Z',
	environments: [
		{
			id: 'e1',
			name: 'production',
			serverId: 'sv1',
			serverName: 'apps-01',
			services: [svc('cron', 'ofelia'), svc('web', 'Web'), svc('pg', 'PostgreSQL 18', 'database')],
		},
	],
}
const part = (id: string, name: string, over = {}) => ({
	id,
	name,
	kind: 'app',
	role: 'web',
	replicas: 1,
	status: 'running',
	port: 0,
	public: false,
	domains: [],
	memBytes: 0,
	limitBytes: 0,
	cpuPct: null,
	reaches: [],
	...over,
})
const MAP = {
	environment: { id: 'e1', name: 'production', serverId: 'sv1', serverName: 'apps-01' },
	environments: [{ id: 'e1', name: 'production' }],
	parts: [part('web', 'Web'), part('cron', 'ofelia', { role: 'job' })],
}
const now = Date.now()
const entry = (name: string, kind: string, size: number, days: number) => ({
	name,
	kind,
	size,
	changed: new Date(now - days * 86400000).toISOString(),
})
const ROOT = [
	entry('uploads', 'dir', 4096, 4),
	entry('robots.txt', 'file', 1024, 41),
	entry('favicon.ico', 'file', 21504, 30),
]
const folder = (path: string, entries: unknown[]) => ({
	body: { volume: 'media', path, readOnly: false, entries },
})
const MEDIA = { name: 'media', path: '/var/www/storage/app/public', readOnly: false }

function api(role: Role, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: { body: { projects: [project] } },
		[`GET ${W}/projects/p1/map?env=e1`]: { body: MAP },
		[`GET ${W}/projects/p1/notes`]: { body: { notes: [] } },
		[`GET ${W}/backups/coverage`]: { body: { services: [] } },
		[`GET ${W}/backups/policies`]: { body: { policies: [] } },
		[`GET ${W}/services/web/files`]: {
			body: { volumes: [MEDIA, { name: 'page-cache', path: '/var/cache', readOnly: false }] },
		},
		[`GET ${W}/services/cron/files`]: { body: { volumes: [MEDIA] } },
		[`GET ${W}/services/web/files?volume=media&path=`]: folder('', ROOT),
		[`GET ${W}/services/web/files?volume=media&path=uploads`]: folder('uploads', []),
		...extra,
	})
}

/** The bold line and the line under it of each toast shown. */
const toasts = () =>
	vi.mocked(toast.custom).mock.calls.map(([render]) => {
		const el = (render as (id: number) => { props: { text: string; sub?: string } })(0)
		return [el.props.text, el.props.sub]
	})

/** Answers each upload (an XHR PUT) by its URL, and gives the URLs sent. */
function fakeUploads(answer: (url: string) => [number, string]) {
	const sent: string[] = []
	class FakeXHR {
		status = 0
		responseText = ''
		withCredentials = false
		upload = { onprogress: null as ((e: { loaded: number }) => void) | null }
		onload: (() => void) | null = null
		onerror: (() => void) | null = null
		url = ''
		open(_m: string, url: string) {
			this.url = url
		}
		setRequestHeader() {}
		send() {
			sent.push(this.url)
			;[this.status, this.responseText] = answer(this.url)
			setTimeout(() => this.onload?.(), 0)
		}
	}
	vi.stubGlobal('XMLHttpRequest', FakeXHR)
	return sent
}

describe('Files, the pieces', () => {
	it('never takes a name that leaves the folder', () => {
		for (const bad of ['', ' ', '.', '..', '../x', 'a/b', 'a\\b', 'x\0']) expect(goodName(bad)).toBe(false)
		expect(goodName('press kit')).toBe(true)
		expect(inFolder('', 'a')).toBe('a')
		expect(inFolder('uploads/2026', 'a')).toBe('uploads/2026/a')
	})
	it('lists each volume once, with every part that mounts it, through one that may write it', () => {
		const out = placesOf(
			[
				{ id: 'web', name: 'Web' },
				{ id: 'cron', name: 'ofelia' },
			],
			[[{ ...MEDIA, readOnly: true }], [MEDIA]],
		)
		expect(out).toEqual([
			{ name: 'media', path: MEDIA.path, parts: ['Web', 'ofelia'], via: 'cron', readOnly: false },
		])
	})
	it('writes sizes and days as the drawing does', () => {
		expect(sizeWords(2.4 * 1024 ** 3)).toBe('2.4 GB')
		expect(sizeWords(180 * 1024 ** 2)).toBe('180 MB')
		expect(sizeWords(10)).toBe('1 KB')
		const today = new Date('2026-11-28T15:00:00')
		expect(daysAgo('2026-11-28T01:00:00', today)).toBe('today')
		expect(daysAgo('2026-11-27T23:00:00', today)).toBe('yesterday')
		expect(daysAgo('2026-11-16T12:00:00', today)).toBe('12 days ago')
	})
	it('names storage variables by their first word when they share one', () => {
		expect(storagePrefix(['S3_ENDPOINT', 'S3_BUCKET', 'LOG_LEVEL'])).toBe('S3_ variables')
		expect(storagePrefix(['R2_BUCKET_NAME', 'AWS_S3_BUCKET'])).toBe('storage variables')
		expect(storagePrefix([])).toBe('storage variables')
	})
})

describe('Files, rendered', () => {
	it('shows the folders on the server and one folder, its parts in the map’s order', async () => {
		api('viewer')
		renderAt('/w1/apps/p1/files')
		const bar = within(await screen.findByRole('navigation', { name: 'Which files' }))
		expect(bar.getByRole('button', { name: /^page-cache On apps-01$/ })).toBeInTheDocument()
		expect(await screen.findByText('robots.txt')).toBeInTheDocument()
		expect(
			screen.getByText(/media is used by Web and ofelia: a change is seen by each at once\./),
		).toBeInTheDocument()
	})

	it('lets a viewer look, but not change or download', async () => {
		api('viewer')
		renderAt('/w1/apps/p1/files')
		await screen.findByText('robots.txt')
		expect(screen.queryByRole('button', { name: 'Upload' })).toBeNull()
		expect(screen.queryByRole('button', { name: 'New folder' })).toBeNull()
		const list = document.querySelector('[data-match="f7-table"]') as HTMLElement
		expect(within(list).queryByRole('button', { name: 'More' })).toBeNull()
		expect(within(list).queryByRole('button', { name: /^Download/ })).toBeNull()
	})

	it('opens a folder by its line, asking for that path inside the volume', async () => {
		const calls = api('developer')
		renderAt('/w1/apps/p1/files')
		await userEvent.click(await screen.findByRole('button', { name: 'uploads' }))
		expect(await screen.findByText('This folder is empty. Drop files here, or Upload.')).toBeInTheDocument()
		expect(calls.some((c) => c.path.endsWith('files?volume=media&path=uploads'))).toBe(true)
		expect(calls.every((c) => !c.path.includes('..'))).toBe(true)
	})

	it('asks before deleting, and deletes only on the answer', async () => {
		const calls = api('developer', {
			[`DELETE ${W}/services/web/files?volume=media&path=robots.txt`]: { body: {} },
		})
		renderAt('/w1/apps/p1/files')
		await screen.findByText('robots.txt')
		const line = screen.getByText('robots.txt').closest('[data-match^="f7-row"]') as HTMLElement
		await userEvent.click(within(line).getByRole('button', { name: 'More' }))
		await userEvent.click(screen.getByRole('menuitem', { name: 'Delete' }))
		let box = await screen.findByRole('alertdialog')
		expect(within(box).getByText('Delete robots.txt?')).toBeInTheDocument()
		// Focus starts on Cancel, and clicking the dimmed page is Cancel too.
		await waitFor(() => expect(within(box).getByRole('button', { name: 'Cancel' })).toHaveFocus())
		fireEvent.click(document.querySelector('[data-match="veil"]') as HTMLElement)
		await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
		expect(calls.some((c) => c.method === 'DELETE')).toBe(false)
		await userEvent.click(within(line).getByRole('button', { name: 'More' }))
		await userEvent.click(screen.getByRole('menuitem', { name: 'Delete' }))
		box = await screen.findByRole('alertdialog')
		await userEvent.click(within(box).getByRole('button', { name: 'Delete' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'DELETE')).toBe(true))
	})

	it('refuses a new folder named to leave the folder, sending nothing', async () => {
		const calls = api('developer')
		renderAt('/w1/apps/p1/files')
		await screen.findByText('robots.txt')
		await userEvent.click(screen.getByRole('button', { name: 'New folder' }))
		await userEvent.type(screen.getByRole('textbox', { name: 'New folder name' }), '../etc{Enter}')
		expect(calls.some((c) => c.method === 'POST')).toBe(false)
		expect(toast.custom).toHaveBeenCalled()
	})

	it('asks before an upload replaces a file, when the server finds the name there', async () => {
		const CHECK = `GET ${W}/services/web/files/upload-check?volume=media&path=robots.txt&size=1`
		// The check comes before any byte is sent; the server refuses the name (#1234).
		api('developer', {
			[CHECK]: apiError(409, 'files_exists', 'robots.txt is already there'),
			[`${CHECK}&replace=1`]: { body: { ok: true } },
		})
		const sent = fakeUploads(() => [200, '{}'])
		renderAt('/w1/apps/p1/files')
		await screen.findByText('robots.txt')
		const input = document.querySelector('input[type="file"]') as HTMLInputElement
		fireEvent.change(input, { target: { files: [new File(['x'], 'robots.txt')] } })
		const box = await screen.findByRole('alertdialog')
		expect(within(box).getByText('Replace robots.txt?')).toBeInTheDocument()
		expect(sent).toHaveLength(0)
		await userEvent.click(within(box).getByRole('button', { name: 'Replace' }))
		await waitFor(() => expect(sent).toHaveLength(1))
		expect(sent[0]).toContain('replace=1')
	})

	it('still asks when the upload itself finds the name there', async () => {
		api('developer', {
			[`GET ${W}/services/web/files/upload-check?volume=media&path=robots.txt&size=1`]: {
				body: { ok: true },
			},
			[`GET ${W}/services/web/files/upload-check?volume=media&path=robots.txt&size=1&replace=1`]: {
				body: { ok: true },
			},
		})
		// The name arrived between the check and the upload; the helper's refusal is the backstop.
		const sent = fakeUploads((url) =>
			url.includes('replace=1')
				? [200, '{}']
				: [409, JSON.stringify({ error: { code: 'files_exists', message: 'robots.txt is already there' } })],
		)
		renderAt('/w1/apps/p1/files')
		await screen.findByText('robots.txt')
		const input = document.querySelector('input[type="file"]') as HTMLInputElement
		fireEvent.change(input, { target: { files: [new File(['x'], 'robots.txt')] } })
		const box = await screen.findByRole('alertdialog')
		expect(sent).toHaveLength(1)
		await userEvent.click(within(box).getByRole('button', { name: 'Replace' }))
		await waitFor(() => expect(sent).toHaveLength(2))
		expect(sent[1]).toContain('replace=1')
	})

	it('sends no bytes of a file the disk has no room for, and says why', async () => {
		const why = "This upload is 6 GB and the volume's disk has 4 GB free."
		api('developer', {
			[`GET ${W}/services/web/files/upload-check?volume=media&path=big.bin&size=3`]: apiError(
				507,
				'files_space',
				why,
			),
		})
		const sent = fakeUploads(() => [200, '{}'])
		renderAt('/w1/apps/p1/files')
		await screen.findByText('robots.txt')
		const input = document.querySelector('input[type="file"]') as HTMLInputElement
		fireEvent.change(input, { target: { files: [new File(['abc'], 'big.bin')] } })
		await waitFor(() => expect(toasts()).toContainEqual(['big.bin was not all uploaded', why]))
		expect(sent).toHaveLength(0)
	})

	it('names the files that went through when an upload of several fails', async () => {
		const fits = Object.fromEntries(
			['a.txt', 'b.txt', 'c.txt'].map((n) => [
				`GET ${W}/services/web/files/upload-check?volume=media&path=${n}&size=1`,
				{ body: { ok: true } },
			]),
		)
		api('developer', fits)
		fakeUploads((url) =>
			url.includes('b.txt')
				? [500, JSON.stringify({ error: { code: 'internal', message: 'The disk stopped.' } })]
				: [200, '{}'],
		)
		renderAt('/w1/apps/p1/files')
		await screen.findByText('robots.txt')
		const input = document.querySelector('input[type="file"]') as HTMLInputElement
		fireEvent.change(input, {
			target: { files: [new File(['a'], 'a.txt'), new File(['b'], 'b.txt'), new File(['c'], 'c.txt')] },
		})
		await waitFor(() =>
			expect(toasts()).toContainEqual(['3 files were not all uploaded', expect.any(String)]),
		)
		const words = toasts().find((t) => t[0] === '3 files were not all uploaded')?.[1]
		expect(words).toBe('b.txt stopped: The disk stopped. a.txt was uploaded; the other 2 were not.')
	})

	it('saves the version it opened, keeps Windows line endings, and offers Reload when the file changed', async () => {
		const saves: unknown[] = []
		api('developer', {
			[`GET ${W}/services/web/files/content?volume=media&path=robots.txt`]: {
				body: { content: 'User-agent: *\r\nDisallow:\r\n', version: 'v1' },
			},
			[`PUT ${W}/services/web/files/content?volume=media`]: (b) => {
				saves.push(b)
				return apiError(409, 'files_changed', 'robots.txt changed since you opened it.')
			},
		})
		renderAt('/w1/apps/p1/files')
		await userEvent.click(await screen.findByText('robots.txt'))
		const edit = await screen.findByRole('textbox', { name: 'Contents of robots.txt' })
		fireEvent.change(edit, { target: { value: 'User-agent: *\nDisallow: /admin\n' } })
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(saves).toHaveLength(1))
		expect(saves[0]).toEqual({
			path: 'robots.txt',
			content: 'User-agent: *\r\nDisallow: /admin\r\n',
			version: 'v1',
		})
		expect(await screen.findByRole('button', { name: 'Reload' })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument()
	})

	// #2313: coming back to the window read the file again, and the save then passed for a newer version.
	it('saves the version the typing began on, though the file was read again since', async () => {
		const saves: { version?: string }[] = []
		let now = { content: 'one\n', version: 'v1' }
		const calls = api('developer', {
			[`GET ${W}/services/web/files/content?volume=media&path=robots.txt`]: () => ({ body: now }),
			[`PUT ${W}/services/web/files/content?volume=media`]: (b) => {
				saves.push(b as { version?: string })
				return apiError(409, 'files_changed', 'robots.txt changed since you opened it.')
			},
		})
		renderAt('/w1/apps/p1/files')
		await userEvent.click(await screen.findByText('robots.txt'))
		const edit = await screen.findByRole('textbox', { name: 'Contents of robots.txt' })
		fireEvent.change(edit, { target: { value: 'mine\n' } })
		now = { content: 'theirs\n', version: 'v2' }
		const reads = () => calls.filter((c) => c.method === 'GET' && c.path.includes('/files/content')).length
		const before = reads()
		window.dispatchEvent(new Event('visibilitychange'))
		await waitFor(() => expect(reads()).toBeGreaterThan(before))
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(saves[0]?.version).toBe('v1'))
	})

	it('says plainly when a folder cannot be opened', async () => {
		api('developer', {
			[`GET ${W}/services/web/files?volume=media&path=`]: apiError(
				502,
				'helper',
				'The helper did not answer.',
			),
		})
		renderAt('/w1/apps/p1/files')
		expect(await screen.findByRole('alert')).toHaveTextContent(
			'Could not open media. The helper did not answer. Nothing was changed.',
		)
	})

	it('says when an app keeps no files on its server', async () => {
		api('developer', {
			[`GET ${W}/services/web/files`]: { body: { volumes: [] } },
			[`GET ${W}/services/cron/files`]: { body: { volumes: [] } },
		})
		renderAt('/w1/apps/p1/files')
		expect(await screen.findByText('Teme keeps no files on apps-01')).toBeInTheDocument()
		expect(screen.getByText('Its data is in its databases, which Backups keep.')).toBeInTheDocument()
	})
})

describe('the SFTP card (#815)', () => {
	const SFTP = `${W}/services/web/files/sftp?volume=media`
	const off = {
		on: false,
		canTurn: true,
		helper: true,
		host: '203.0.113.9',
		readOnly: false,
		lasts: '7 days',
		runsAs: 'the owner of the volume’s top folder, with no other rights',
		firewall: 'Docker opens the port only while SFTP is on.',
	}
	const on = {
		...off,
		on: true,
		port: 2222,
		user: 'web-media',
		auth: 'key',
		until: '2026-12-13T12:00:00Z',
		hostKey: 'SHA256:abc',
		running: true,
	}

	it('is off, as drawn, and an admin turns it on and gets the key once', async () => {
		const calls = api('admin', {
			[`GET ${SFTP}`]: { body: off },
			[`POST ${SFTP}`]: {
				status: 201,
				body: { sftp: on, privateKey: '-----BEGIN OPENSSH PRIVATE KEY-----\nx\n' },
			},
		})
		renderAt('/w1/apps/p1/files')
		const card = (await screen.findByText(/For FileZilla or a script/)).closest(
			'[data-match="f7-sftp"]',
		) as HTMLElement
		expect(within(card).getByText('Off')).toBeInTheDocument()
		expect(card.textContent).toContain('SFTP for media')
		await userEvent.click(within(card).getByRole('button', { name: 'Turn on for 7 days' }))
		expect(calls.find((c) => c.method === 'POST' && c.path === SFTP)?.body).toEqual({ auth: 'key' })
		expect(await screen.findByRole('button', { name: 'Download the key' })).toBeInTheDocument()
		expect(screen.getByText(/keeps only its public half/)).toBeInTheDocument()
		// The page names the year of another year's day (#2532).
		expect(within(card).getByText(/^On until Dec 13( 2026)?$/)).toBeInTheDocument()
		for (const t of ['203.0.113.9', '2222', 'web-media', 'Your SSH key', 'SHA256:abc'])
			expect(within(card).getByText(t)).toBeInTheDocument()
		expect(toasts()).toContainEqual([
			'SFTP on for media',
			expect.stringMatching(/^Until Dec 13( 2026)?\. Every login and change is in Activity\.$/),
		])
	})

	it('shows a password once when asked for one', async () => {
		api('owner', {
			[`GET ${SFTP}`]: { body: off },
			[`POST ${SFTP}`]: {
				status: 201,
				body: { sftp: { ...on, auth: 'password' }, password: 'Pw24charactersAreHere234' },
			},
		})
		renderAt('/w1/apps/p1/files')
		await userEvent.click(await screen.findByRole('button', { name: 'or with a password' }))
		expect(await screen.findByText('Pw24charactersAreHere234')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Copy the password' })).toBeInTheDocument()
	})

	it('turns off at once, saying who was disconnected', async () => {
		let state: unknown = on
		const calls = api('admin', {
			[`GET ${SFTP}`]: () => ({ body: state }),
			[`DELETE ${SFTP}`]: () => {
				state = off
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/apps/p1/files')
		await userEvent.click(await screen.findByRole('button', { name: 'Turn off' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'DELETE' && c.path === SFTP)).toBe(true))
		expect(await screen.findByRole('button', { name: 'Turn on for 7 days' })).toBeInTheDocument()
		expect(toasts()).toContainEqual(['SFTP off for media', 'Anyone connected was disconnected.'])
	})

	it('says plainly when the server may still answer after turning off', async () => {
		const closing =
			"The server's helper is not connected, so SFTP may still answer there until it connects again. It ends by itself at 13 Dec 12:00 UTC."
		api('admin', {
			[`GET ${SFTP}`]: { body: on },
			[`DELETE ${SFTP}`]: { body: { ok: true, sftp: { ...off, closing } } },
		})
		renderAt('/w1/apps/p1/files')
		await userEvent.click(await screen.findByRole('button', { name: 'Turn off' }))
		const card = (await screen.findByText(/For FileZilla or a script/)).closest(
			'[data-match="f7-sftp"]',
		) as HTMLElement
		expect(within(card).getByRole('alert')).toHaveTextContent(closing)
		expect(toasts()).toContainEqual(['SFTP off for media', closing])
	})

	it('gives a developer no buttons, and says when the server has not started it', async () => {
		api('developer', {
			[`GET ${SFTP}`]: { body: { ...on, canTurn: false, running: false, problem: 'port 2222 is taken' } },
		})
		renderAt('/w1/apps/p1/files')
		expect(await screen.findByText(/Not running on the server yet: port 2222 is taken/)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Turn off' })).toBeNull()
	})
})
