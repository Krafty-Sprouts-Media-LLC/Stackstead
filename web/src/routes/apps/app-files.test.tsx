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
		expect(await screen.findByText('On apps-01')).toBeInTheDocument()
		expect(await screen.findByRole('button', { name: 'page-cache' })).toBeInTheDocument()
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
		const list = document.querySelector('[data-v7="f7-table"]') as HTMLElement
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
		const line = screen.getByText('robots.txt').closest('[data-v7^="f7-row"]') as HTMLElement
		await userEvent.click(within(line).getByRole('button', { name: 'More' }))
		await userEvent.click(screen.getByRole('menuitem', { name: 'Delete' }))
		const box = await screen.findByRole('alertdialog')
		expect(within(box).getByText('Delete robots.txt?')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'DELETE')).toBe(false)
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

	it('asks before an upload replaces a file of the same name', async () => {
		api('developer')
		const open = vi.spyOn(XMLHttpRequest.prototype, 'open')
		renderAt('/w1/apps/p1/files')
		await screen.findByText('robots.txt')
		const input = document.querySelector('input[type="file"]') as HTMLInputElement
		fireEvent.change(input, { target: { files: [new File(['x'], 'robots.txt')] } })
		const box = await screen.findByRole('alertdialog')
		expect(within(box).getByText('Replace robots.txt?')).toBeInTheDocument()
		expect(open).not.toHaveBeenCalled()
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
		expect(screen.getByText('Nothing: Teme keeps no files on the server.')).toBeInTheDocument()
	})
})
