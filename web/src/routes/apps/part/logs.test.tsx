// Phase 8 rest Task 5: Every part search on the Logs tab — matches over time,
// counts per part, missing servers, and address parameters for Find anything.
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LOCAL_TIMES_NOTE, localStamp } from '@/lib/format'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const WEB = {
	id: 'web1',
	name: 'Web',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/acme/web',
	tag: '1',
	groupId: null,
}
const WORKER = {
	id: 'worker1',
	name: 'Worker',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/acme/worker',
	tag: '1',
	groupId: null,
}

const projects = {
	body: {
		projects: [
			{
				id: 'p1',
				slug: 'telema',
				name: 'Telema',
				createdAt: '2026-11-01T10:00:00Z',
				environments: [
					{
						id: 'e1',
						name: 'production',
						serverId: 'sv1',
						serverName: 'apps-01',
						services: [WEB, WORKER],
					},
				],
			},
		],
	},
}

const serviceBody = (s: typeof WEB) => ({
	body: {
		...s,
		environmentId: 'e1',
		projectId: 'p1',
		settings: { replicas: 1, port: 3000 },
		liveSettings: null,
		createdAt: '2026-11-01T10:00:00Z',
	},
})

const buckets = [
	{ at: '2026-11-25T13:00:00.000Z', matches: 2, errors: 0 },
	{ at: '2026-11-25T13:02:00.000Z', matches: 4, errors: 1 },
	{ at: '2026-11-25T13:04:00.000Z', matches: 11, errors: 6 },
]

const projectPage = {
	lines: [
		{
			at: '2026-11-25T13:58:00.000Z',
			stream: 'stderr',
			text: 'Error: timeout waiting for Redis',
			container: 'c1',
			level: 'error',
			cursor: '2026-11-25.1',
			serviceId: 'worker1',
		},
	],
	buckets,
	counts: [
		{ serviceId: 'worker1', errors: 12, warnings: 1, matches: 13 },
		{ serviceId: 'web1', errors: 0, warnings: 0, matches: 0 },
	],
	missing: [{ serverId: 'sv2', name: 'apps-02' }],
	next: '',
}

function api(extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'developer' }] },
		},
		[`GET ${W}/projects`]: projects,
		[`GET ${W}/services/web1`]: serviceBody(WEB),
		[`GET ${W}/services/worker1`]: serviceBody(WORKER),
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/services/web1/logs/counts?range=24h`]: {
			body: { range: '24h', stepSeconds: 900, times: [], errors: [], warns: [] },
		},
		[`GET ${W}/services/worker1/logs/counts?range=24h`]: {
			body: { range: '24h', stepSeconds: 900, times: [], errors: [], warns: [] },
		},
		...extra,
	})
}

/** Answers project log searches (path includes ?). */
function mockProjectSearch(calls: { method: string; path: string }[], body = projectPage) {
	const real = globalThis.fetch
	globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
		const path = typeof input === 'string' ? input : input.toString()
		if (path.startsWith(`${W}/projects/p1/logs?`)) {
			calls.push({ method: init?.method ?? 'GET', path })
			return new Response(JSON.stringify(body), { status: 200 })
		}
		return real(input, init)
	}) as typeof fetch
}

describe('Logs: Every part', () => {
	it('shows the errors per part, names the part with errors, and the chart has one bar per bucket', async () => {
		const calls = api()
		mockProjectSearch(calls)
		renderAt('/w1/apps/telema/logs?part=all')
		expect(await screen.findByRole('option', { name: 'Worker (13, 12 errors)' })).toBeTruthy()
		expect(calls.some((c) => c.path.startsWith(`${W}/projects/p1/logs?`))).toBe(true)
		await screen.findByRole('button', { name: '11 lines' })
		const bars = document.querySelectorAll<HTMLElement>('[data-match="l7-bar"]')
		expect(bars).toHaveLength(3)
		// Each bar's red share is its errors.
		expect(bars[2].style.getPropertyValue('--e')).toBe('55%')
		expect(bars[0].style.getPropertyValue('--e')).toBe('0%')
	})

	it('choosing a part shows only that part', async () => {
		mockProjectSearch(api())
		renderAt('/w1/apps/telema/logs?part=all')
		await screen.findByRole('option', { name: 'Worker (13, 12 errors)' })
		fireEvent.change(screen.getByLabelText('Part'), { target: { value: 'worker1' } })
		await waitFor(() => expect(screen.getByLabelText('Part')).toHaveValue('worker1'))
	})

	it('clicking a bar searches only its minutes', async () => {
		const calls = api()
		mockProjectSearch(calls)
		renderAt('/w1/apps/telema/logs?part=all')
		fireEvent.click(await screen.findByRole('button', { name: '11 lines' }))
		const from = encodeURIComponent('2026-11-25T13:04:00.000Z')
		await waitFor(() => expect(calls.some((c) => c.path.includes(`from=${from}`))).toBe(true))
	})

	it('a missing server shows it is not connected', async () => {
		mockProjectSearch(api())
		renderAt('/w1/apps/telema/logs?part=all')
		expect(await screen.findByText(/apps-02 is not connected; its lines are not here/)).toBeTruthy()
	})

	it('the level choice counts the lines shown and filter them', async () => {
		mockProjectSearch(api())
		renderAt('/w1/apps/telema/logs?part=all')
		expect(await screen.findByRole('option', { name: 'Errors (1)' })).toBeTruthy()
		expect(screen.getByRole('option', { name: 'Warnings (0)' })).toBeTruthy()
		fireEvent.change(screen.getByLabelText('Level'), { target: { value: 'warn' } })
		await waitFor(() => expect(screen.queryByText(/timeout waiting for Redis/)).toBeNull())
	})

	it('Search logs searches as it is written when Enter is pressed', async () => {
		const calls = api()
		mockProjectSearch(calls)
		renderAt('/w1/apps/telema/logs?part=all')
		fireEvent.change(await screen.findByLabelText('Search logs'), { target: { value: 'timeout' } })
		fireEvent.submit(screen.getByLabelText('Search logs').closest('form') as HTMLFormElement)
		await waitFor(() => expect(calls.some((c) => c.path.includes('q=timeout'))).toBe(true))
	})

	it('Newest first toggles to Oldest first', async () => {
		mockProjectSearch(api())
		renderAt('/w1/apps/telema/logs?part=all')
		fireEvent.click(await screen.findByRole('button', { name: 'Newest first' }))
		expect(screen.getByRole('button', { name: 'Oldest first' })).toBeTruthy()
	})
})

describe('Logs tab: a part that never ran (#896)', () => {
	it('shows what the failed copy wrote, kept with its failed deploy', async () => {
		const NEW = { ...WEB, status: 'new' }
		api({
			[`GET ${W}/services/web1`]: serviceBody(NEW),
			[`GET ${W}/services/web1/deployments`]: {
				body: {
					deployments: [
						{
							id: 'd1',
							trigger: 'dashboard',
							tag: '1',
							status: 'failed',
							failedStep: 'health',
							reason: 'Web stopped',
							startedBy: 'you',
							createdAt: '2026-11-28T19:11:00Z',
							startedAt: null,
							finishedAt: null,
						},
					],
				},
			},
			[`GET ${W}/deployments/d1`]: {
				body: {
					id: 'd1',
					status: 'failed',
					log: '19:11:27  Checking Web is healthy (http)\n19:11:29  The last lines Web wrote:\nError: DATABASE_URL is not set\nconnect ECONNREFUSED 127.0.0.1:6379\n19:11:31  Failed at health: Web stopped\n',
					serviceIds: ['web1'],
				},
			},
		})
		renderAt('/w1/apps/telema/logs?part=Web')
		expect(await screen.findByText(/From the failed deploy/)).toBeInTheDocument()
		expect(await screen.findByText(/DATABASE_URL is not set/)).toBeInTheDocument()
		expect(screen.queryByText(/Failed at health/)).not.toBeInTheDocument()
	})
})

/** Answers log searches of the app (every part) and of one part, by their addresses. */
function mockSearches(byPrefix: Record<string, unknown>) {
	const real = globalThis.fetch
	globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
		const path = typeof input === 'string' ? input : input.toString()
		for (const [prefix, body] of Object.entries(byPrefix))
			if (path.startsWith(prefix)) return new Response(JSON.stringify(body), { status: 200 })
		return real(input, init)
	}) as typeof fetch
}

const webOnly = {
	lines: [
		{
			at: '2026-11-25T13:59:00.000Z',
			stream: 'stdout',
			text: 'GET /health 200',
			container: 'c2',
			level: '',
			cursor: '2026-11-25.9',
		},
	],
	buckets: [],
	next: '',
}

describe('Logs: Pause, line context and saved searches (#974)', () => {
	it('Pause on Every part is dropped when another part is picked', async () => {
		api()
		mockSearches({ [`${W}/projects/p1/logs?`]: projectPage, [`${W}/services/web1/logs?`]: webOnly })
		renderAt('/w1/apps/telema/logs?part=all')
		fireEvent.change(await screen.findByLabelText('When'), { target: { value: 'live' } })
		fireEvent.click(await screen.findByRole('button', { name: 'Pause' }))
		expect(screen.getByRole('button', { name: /Resume/ })).toBeTruthy()
		expect(await screen.findByText(/timeout waiting for Redis/)).toBeTruthy()
		fireEvent.change(screen.getByLabelText('Part'), { target: { value: 'web1' } })
		expect(await screen.findByText('GET /health 200')).toBeTruthy()
		expect(screen.queryByText(/timeout waiting for Redis/)).toBeNull()
		expect(screen.getByRole('button', { name: 'Pause' })).toBeTruthy()
	})

	it('a line opens its context: the lines around it, a link to it, and Ask', async () => {
		api()
		mockSearches({
			[`${W}/projects/p1/logs?`]: projectPage,
			[`${W}/services/worker1/logs/around`]: {
				lines: [
					{ ...projectPage.lines[0] },
					{ ...projectPage.lines[0], at: '2026-11-25T13:57:59.000Z', text: 'queue: retry 3', cursor: 'x' },
				],
			},
		})
		renderAt('/w1/apps/telema/logs?part=all')
		fireEvent.click(await screen.findByRole('button', { name: /^Lines around .* in Worker$/ }))
		const sheet = await screen.findByRole('dialog', { name: 'Log context' })
		expect(await within(sheet).findByText('queue: retry 3')).toBeTruthy()
		expect(
			within(sheet)
				.getByText(/timeout waiting/)
				.closest('li'),
		).toHaveAttribute('aria-current', 'true')
		const writeText = vi.fn(async (_: string) => {})
		Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
		fireEvent.click(within(sheet).getByRole('button', { name: 'Copy link' }))
		await waitFor(() => expect(writeText).toHaveBeenCalled())
		expect(writeText.mock.calls[0][0]).toContain('/w1/apps/telema/logs?part=all&at=2026-11-25T13%3A58')
	})

	it('keeps a saved search in this browser, uses it again, and forgets it', async () => {
		api()
		mockSearches({ [`${W}/projects/p1/logs?`]: projectPage })
		renderAt('/w1/apps/telema/logs?part=all')
		expect(await screen.findByRole('button', { name: 'Save search' })).toBeDisabled()
		fireEvent.change(screen.getByLabelText('Level'), { target: { value: 'error' } })
		fireEvent.click(screen.getByRole('button', { name: 'Save search' }))
		const list = screen.getByRole('list', { name: 'Saved searches' })
		fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
		expect(screen.getByLabelText('Level')).toHaveValue('all')
		fireEvent.click(within(list).getByRole('button', { name: 'Errors' }))
		expect(screen.getByLabelText('Level')).toHaveValue('error')
		expect(localStorage.getItem('stackstead.log-searches.p1')).toContain('error')
		fireEvent.click(within(list).getByRole('button', { name: 'Remove the saved search Errors' }))
		expect(screen.queryByRole('list', { name: 'Saved searches' })).toBeNull()
	})

	it("shows each part's error count in the part choice, and keeps every part there when one is picked", async () => {
		api()
		mockSearches({ [`${W}/projects/p1/logs?`]: projectPage, [`${W}/services/worker1/logs?`]: webOnly })
		renderAt('/w1/apps/telema/logs?part=Worker')
		expect(await screen.findByRole('option', { name: 'Worker (13, 12 errors)' })).toBeTruthy()
		expect(screen.getByLabelText('Part')).toHaveValue('worker1')
		expect(screen.getByRole('option', { name: 'Web (0)' })).toBeTruthy()
	})

	it('shows the part and the level on every line', async () => {
		api()
		mockSearches({ [`${W}/projects/p1/logs?`]: projectPage })
		renderAt('/w1/apps/telema/logs?part=all')
		const line = (await screen.findByText(/timeout waiting for Redis/)).closest('div') as HTMLElement
		expect(within(line).getByText('Worker')).toBeTruthy()
		expect(within(line).getByText('error')).toBeTruthy()
	})

	it('says no date on one day of lines, and never on a line', async () => {
		api()
		mockSearches({ [`${W}/projects/p1/logs?`]: projectPage })
		renderAt('/w1/apps/telema/logs?part=all')
		const line = (await screen.findByText(/timeout waiting for Redis/)).closest('div') as HTMLElement
		expect(line.textContent).not.toMatch(/Nov/)
		// The day is said once where it changes, only when the lines span more than one day.
		expect(screen.queryByText(/^(Nov 25|25 Nov)$/)).toBeNull()
	})

	it('says so when the part in the address is not one of the app', async () => {
		api()
		mockSearches({ [`${W}/projects/p1/logs?`]: projectPage })
		renderAt('/w1/apps/telema/logs?part=Nope')
		expect(await screen.findByText(/has no part called Nope/)).toBeTruthy()
	})
})

describe('Logs: copies that stopped (#960)', () => {
	// One instant for the whole file: the server keeps a line once, so the stopped copy's
	// copy of it and the search's carry the same time. Reading the clock at each call made
	// them differ by a millisecond or more on a slow runner, and the page, which joins them
	// by time and text, then rightly showed both (#1670, #1437).
	const now = Date.now()
	const minutesAgo = (m: number) => new Date(now - m * 60_000).toISOString()
	const stopped = (over: Record<string, unknown> = {}) => ({
		copies: [
			{
				serviceId: 'worker1',
				part: 'Worker',
				container: 'ss-1-aaaaaaaa-2',
				copy: 2,
				stoppedAt: minutesAgo(10),
				exitCode: 3,
				replaced: false,
				lines: [
					{ at: minutesAgo(11), stream: 'stdout', text: 'starting', container: 'ss-1-aaaaaaaa-2', level: '' },
					{
						at: minutesAgo(10),
						stream: 'stderr',
						text: 'migrate failed, exiting',
						container: 'ss-1-aaaaaaaa-2',
						level: 'error',
					},
				],
				...over,
			},
		],
	})

	it("shows a stopped copy's last lines under a banner that names it, with a red edge", async () => {
		api()
		mockSearches({
			[`${W}/projects/p1/logs/stopped`]: stopped(),
			[`${W}/projects/p1/logs?`]: { ...projectPage, lines: [] },
		})
		renderAt('/w1/apps/telema/logs?part=all')
		expect(await screen.findByText('migrate failed, exiting')).toBeTruthy()
		expect(
			screen.getByText(/^From Worker's copy 2, which stopped on its own at .* \(exit code 3\)$/),
		).toBeTruthy()
		const line = screen.getByText('starting').closest('[data-match^="log-line"]') as HTMLElement
		expect(line.className).toContain('shadow-log-old')
	})

	it('says where a copy died silently, killed for memory, on screen and in what is copied (#1785)', async () => {
		api()
		const at = minutesAgo(10)
		mockSearches({
			[`${W}/projects/p1/logs/stopped`]: {
				copies: [],
				deaths: [
					{
						serviceId: 'web1',
						part: 'Web',
						container: 'ss-1-bbbbbbbb-1',
						copy: 1,
						at,
						exitCode: 137,
						oomKilled: true,
					},
				],
			},
			[`${W}/projects/p1/logs?`]: { ...projectPage, lines: [] },
		})
		const writeText = vi.fn(async () => {})
		Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
		renderAt('/w1/apps/telema/logs?part=all')
		const said =
			"Stackstead: Web's copy 1 stopped on its own: killed for using all of its memory (exit code 137)."
		expect(await screen.findByText(said)).toBeTruthy()
		await userEvent.click(screen.getByRole('button', { name: 'Copy or download' }))
		await userEvent.click(await screen.findByRole('menuitem', { name: 'Copy the lines shown' }))
		await waitFor(() => expect(writeText).toHaveBeenCalled())
		const copied = String((writeText.mock.calls[0] as unknown[])[0])
		expect(copied.startsWith(`${LOCAL_TIMES_NOTE()}\n`)).toBe(true)
		expect(copied).toContain(`${localStamp(at)} Web error ${said}`)
	})

	it('says a replaced copy was replaced, with no exit code', async () => {
		api()
		mockSearches({
			[`${W}/projects/p1/logs/stopped`]: stopped({ replaced: true, exitCode: null }),
			[`${W}/projects/p1/logs?`]: { ...projectPage, lines: [] },
		})
		renderAt('/w1/apps/telema/logs?part=all')
		expect(await screen.findByText(/^From Worker's copy 2, which was replaced at [^(]*$/)).toBeTruthy()
	})

	it('shows a line once when the server also kept it', async () => {
		api()
		mockSearches({
			[`${W}/projects/p1/logs/stopped`]: stopped(),
			[`${W}/projects/p1/logs?`]: {
				...projectPage,
				lines: [
					{
						at: minutesAgo(10),
						stream: 'stderr',
						text: 'migrate failed, exiting',
						container: 'ss-1-aaaaaaaa-2',
						level: 'error',
						cursor: '2026-11-29.4',
						serviceId: 'worker1',
					},
				],
			},
		})
		renderAt('/w1/apps/telema/logs?part=all')
		expect(await screen.findByText('starting')).toBeTruthy()
		expect(screen.getAllByText('migrate failed, exiting')).toHaveLength(1)
	})

	// #1909: two identical lines a copy kept, of which the search found one: the list shows
	// both, and the rail counts the one only the control server kept.
	it('counts a second identical kept line on the rail', async () => {
		const twice = {
			at: minutesAgo(10),
			stream: 'stdout',
			text: 'retrying',
			container: 'ss-1-aaaaaaaa-2',
			level: '',
		}
		api()
		mockSearches({
			[`${W}/projects/p1/logs/stopped`]: stopped({ lines: [twice, twice] }),
			[`${W}/projects/p1/logs?`]: {
				...projectPage,
				lines: [{ ...twice, cursor: '2026-11-29.7', serviceId: 'worker1' }],
			},
		})
		renderAt('/w1/apps/telema/logs?part=all')
		await waitFor(() => expect(screen.getAllByText('retrying')).toHaveLength(2))
		// 13 the server counted, the second 'retrying', and the line saying where the copy stopped.
		expect(await screen.findByRole('option', { name: 'Worker (15, 13 errors)' })).toBeTruthy()
	})

	it("shows only the chosen part's stopped copies", async () => {
		api()
		mockSearches({
			[`${W}/projects/p1/logs/stopped`]: stopped(),
			[`${W}/projects/p1/logs?`]: { ...projectPage, lines: [] },
			[`${W}/services/web1/logs?`]: { lines: [], buckets: [], next: '' },
		})
		renderAt('/w1/apps/telema/logs?part=Web')
		expect(await screen.findByText('Nothing was written in this time.')).toBeTruthy()
		expect(screen.queryByText('migrate failed, exiting')).toBeNull()
	})
	// #1786: the rail counts what a search found; a stop line that does not hold the text is not one.
	it("leaves a stop line out of the rail's counts when the text searched is not in it", async () => {
		api()
		mockSearches({
			[`${W}/projects/p1/logs/stopped`]: {
				copies: [],
				deaths: [
					{
						serviceId: 'web1',
						part: 'Web',
						container: 'ss-1-bbbbbbbb-1',
						copy: 1,
						at: new Date(Date.now() - 600_000).toISOString(),
						exitCode: 1,
						oomKilled: false,
					},
				],
			},
			[`${W}/projects/p1/logs?`]: projectPage,
		})
		renderAt('/w1/apps/telema/logs?part=all')
		expect(await screen.findByRole('option', { name: 'Web (1, 1 error)' })).toBeTruthy()
		await userEvent.type(screen.getByLabelText('Search logs'), 'timeout{Enter}')
		expect(await screen.findByRole('option', { name: 'Web (0)' })).toBeTruthy()
	})
})

describe('Logs: long lines wrap (#1050)', () => {
	it('wraps long lines by default, with a way to turn wrapping off', async () => {
		mockProjectSearch(api())
		renderAt('/w1/apps/telema/logs?part=all')
		const text = await screen.findByText('Error: timeout waiting for Redis')
		const row = text.closest('[data-match="log-words"]') as HTMLElement
		expect(screen.getByRole('button', { name: 'Wrap long lines' })).toHaveAttribute('aria-pressed', 'true')
		expect(row.classList.contains('whitespace-pre-wrap')).toBe(true)

		fireEvent.click(screen.getByRole('button', { name: 'Wrap long lines' }))
		expect(screen.getByRole('button', { name: 'Wrap long lines' })).toHaveAttribute('aria-pressed', 'false')
		expect(row.classList.contains('whitespace-pre')).toBe(true)
		expect(row.classList.contains('whitespace-pre-wrap')).toBe(false)
	})
})

/** A stand-in EventSource: each opened stream, and a way to send it a line. */
class FakeSource {
	static open: FakeSource[] = []
	url: string
	closed = false
	readyState = 1
	onopen: (() => void) | null = null
	onerror: (() => void) | null = null
	private fns: ((e: MessageEvent) => void)[] = []
	constructor(url: string) {
		this.url = url
		FakeSource.open.push(this)
	}
	addEventListener(_: string, fn: (e: MessageEvent) => void) {
		this.fns.push(fn)
	}
	removeEventListener() {}
	close() {
		this.closed = true
	}
	send(line: Record<string, unknown>) {
		for (const fn of this.fns) fn(new MessageEvent('line', { data: JSON.stringify(line) }))
	}
}
const live = (url: string) => FakeSource.open.filter((s) => !s.closed && s.url.endsWith(url))

describe('Logs: Live follows the output as a stream (#962)', () => {
	afterEach(() => {
		FakeSource.open = []
		Reflect.deleteProperty(globalThis, 'EventSource')
	})

	it('one part: its stream adds lines as they come, with no reading again; Pause holds them and Resume shows them', async () => {
		Object.assign(globalThis, { EventSource: FakeSource })
		api()
		const calls: string[] = []
		const real = globalThis.fetch
		globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
			const path = typeof input === 'string' ? input : input.toString()
			if (path.startsWith(`${W}/services/web1/logs?`)) {
				calls.push(path)
				return new Response(JSON.stringify(webOnly), { status: 200 })
			}
			if (path.startsWith(`${W}/projects/p1/logs?`))
				return new Response(JSON.stringify(projectPage), { status: 200 })
			return real(input, init)
		}) as typeof fetch
		renderAt('/w1/apps/telema/logs?part=Web')
		fireEvent.change(await screen.findByLabelText('When'), { target: { value: 'live' } })
		expect(await screen.findByText('GET /health 200')).toBeTruthy()
		await waitFor(() => expect(live('/services/web1/logs/stream')).toHaveLength(1))
		expect(live('/services/worker1/logs/stream')).toHaveLength(0)
		const reads = calls.length
		const at = new Date().toISOString()
		live('/services/web1/logs/stream')[0].send({
			at,
			stream: 'stdout',
			text: 'POST /orders 201',
			container: 'c2',
		})
		expect(await screen.findByText('POST /orders 201')).toBeTruthy()
		// The stream's own first lines repeat what was read: shown once.
		live('/services/web1/logs/stream')[0].send({ ...webOnly.lines[0] })
		expect(screen.getAllByText('GET /health 200')).toHaveLength(1)
		fireEvent.click(screen.getByRole('button', { name: 'Pause' }))
		live('/services/web1/logs/stream')[0].send({ at, stream: 'stderr', text: 'late line', container: 'c2' })
		expect(await screen.findByText('1 new')).toBeTruthy()
		expect(screen.queryByText('late line')).toBeNull()
		fireEvent.click(screen.getByRole('button', { name: /Resume/ }))
		expect(await screen.findByText('late line')).toBeTruthy()
		expect(calls.length).toBe(reads)
	})

	it('Every part follows every part, each line naming its part; leaving Live closes the streams', async () => {
		Object.assign(globalThis, { EventSource: FakeSource })
		api()
		mockProjectSearch([])
		renderAt('/w1/apps/telema/logs?part=all')
		fireEvent.change(await screen.findByLabelText('When'), { target: { value: 'live' } })
		await waitFor(() => expect(live('/logs/stream')).toHaveLength(2))
		const at = new Date().toISOString()
		live('/services/web1/logs/stream')[0].send({
			at,
			stream: 'stdout',
			text: 'from the web part',
			container: 'c2',
		})
		live('/services/worker1/logs/stream')[0].send({
			at,
			stream: 'stdout',
			text: 'from the worker part',
			container: 'c1',
		})
		expect(await screen.findByText('from the web part')).toBeTruthy()
		expect(await screen.findByText('from the worker part')).toBeTruthy()
		fireEvent.change(screen.getByLabelText('When'), { target: { value: '1h' } })
		await waitFor(() => expect(live('/logs/stream')).toHaveLength(0))
	})

	// #1786: a crash while someone watches Live shows without leaving it: the stopped answer is
	// read again, not often (it is not a cheap read), and its stops are not cut at the first read's end.
	// #1786 review: without streams Live reads the page again every 4 s and its window moves; the
	// stop lines must not follow it (that would drop older stops and read the answer anew each time).
	it('asks for the same time of stops in Live while the page is read again', async () => {
		api()
		const froms: string[] = []
		const real = globalThis.fetch
		globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
			const path = typeof input === 'string' ? input : input.toString()
			if (path.startsWith(`${W}/projects/p1/logs/stopped`)) {
				froms.push(new URL(path, 'http://x').searchParams.get('from') ?? '')
				return new Response(JSON.stringify({ copies: [], deaths: [] }), { status: 200 })
			}
			if (path.startsWith(`${W}/projects/p1/logs?`))
				return new Response(JSON.stringify({ ...projectPage, lines: [] }), { status: 200 })
			return real(input, init)
		}) as typeof fetch
		renderAt('/w1/apps/telema/logs?part=all')
		await screen.findByLabelText('When')
		vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
		try {
			fireEvent.change(screen.getByLabelText('When'), { target: { value: 'live' } })
			await waitFor(() => expect(froms.length).toBeGreaterThan(0))
			await new Promise((r) => setTimeout(r, 100))
			const seen = froms.length
			// Three page reads; the stopped answer is read once more, at 20 s.
			await act(async () => {
				await vi.advanceTimersByTimeAsync(20_000)
			})
			await waitFor(() => expect(froms.length).toBeGreaterThan(seen))
			expect(new Set(froms.slice(seen - 1)).size).toBe(1)
		} finally {
			vi.useRealTimers()
		}
	})

	it('reads the stopped answer again every 20 s in Live and shows a stop that happens meanwhile', async () => {
		Object.assign(globalThis, { EventSource: FakeSource })
		api()
		let reads = 0
		let crashed = false
		const stop = new Date(Date.now() + 60_000).toISOString()
		const real = globalThis.fetch
		globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
			const path = typeof input === 'string' ? input : input.toString()
			if (path.startsWith(`${W}/projects/p1/logs/stopped`)) {
				reads++
				const deaths = crashed
					? [
							{
								serviceId: 'web1',
								part: 'Web',
								container: 'ss-1-bbbbbbbb-1',
								copy: 1,
								at: stop,
								exitCode: 1,
								oomKilled: false,
							},
						]
					: []
				return new Response(JSON.stringify({ copies: [], deaths }), { status: 200 })
			}
			if (path.startsWith(`${W}/projects/p1/logs?`))
				return new Response(JSON.stringify({ ...projectPage, lines: [] }), { status: 200 })
			return real(input, init)
		}) as typeof fetch
		renderAt('/w1/apps/telema/logs?part=all')
		await screen.findByLabelText('When')
		// Only intervals are faked, so the page's own waiting still works.
		vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
		try {
			fireEvent.change(screen.getByLabelText('When'), { target: { value: 'live' } })
			await waitFor(() => expect(live('/logs/stream')).toHaveLength(2))
			await waitFor(() => expect(reads).toBeGreaterThan(0))
			await new Promise((r) => setTimeout(r, 100))
			const settled = reads
			crashed = true
			await act(async () => {
				await vi.advanceTimersByTimeAsync(16_000)
			})
			expect(reads).toBe(settled)
			await act(async () => {
				await vi.advanceTimersByTimeAsync(4_000)
			})
			await waitFor(() => expect(reads).toBe(settled + 1))
			expect(
				await screen.findByText("Stackstead: Web's copy 1 stopped on its own (exit code 1)."),
			).toBeTruthy()
		} finally {
			vi.useRealTimers()
		}
	})
})

describe('Logs: Live pins the start of its stops (#1861)', () => {
	it('pins a new start each time Live goes on, and keeps it while Live stays on', async () => {
		api()
		const froms: { from: string; to: string | null }[] = []
		const real = globalThis.fetch
		globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
			const path = typeof input === 'string' ? input : input.toString()
			if (path.startsWith(`${W}/projects/p1/logs/stopped`)) {
				const q = new URL(path, 'http://x').searchParams
				froms.push({ from: q.get('from') ?? '', to: q.get('to') })
				return new Response(JSON.stringify({ copies: [], deaths: [] }), { status: 200 })
			}
			if (path.startsWith(`${W}/projects/p1/logs?`))
				return new Response(JSON.stringify({ ...projectPage, lines: [] }), { status: 200 })
			return real(input, init)
		}) as typeof fetch
		renderAt('/w1/apps/telema/logs?part=all')
		await screen.findByLabelText('When')
		const liveFroms = () => [...new Set(froms.filter((f) => f.to === null).map((f) => f.from))]
		vi.useFakeTimers({ toFake: ['Date'] })
		try {
			vi.setSystemTime(new Date('2026-12-11T10:00:00Z'))
			fireEvent.change(screen.getByLabelText('When'), { target: { value: 'live' } })
			await waitFor(() => expect(liveFroms().length).toBeGreaterThan(0))
			const first = liveFroms().at(-1) as string
			// Live stays on and the page is read again: the start does not move.
			vi.setSystemTime(new Date('2026-12-11T10:01:00Z'))
			await new Promise((r) => setTimeout(r, 300))
			expect(liveFroms()).toEqual([first])
			// Off, then on again later: the start is pinned anew, to the new time.
			fireEvent.change(screen.getByLabelText('When'), { target: { value: '1h' } })
			await waitFor(() => expect(froms.some((f) => f.to !== null)).toBe(true))
			vi.setSystemTime(new Date('2026-12-11T10:30:00Z'))
			fireEvent.change(screen.getByLabelText('When'), { target: { value: 'live' } })
			await waitFor(() => expect(liveFroms().length).toBe(2))
			const second = liveFroms().at(-1) as string
			expect(Date.parse(second) - Date.parse(first)).toBeGreaterThanOrEqual(29 * 60_000)
		} finally {
			vi.useRealTimers()
		}
	})
})
