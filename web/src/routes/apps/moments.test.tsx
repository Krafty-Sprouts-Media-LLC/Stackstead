// A PostgreSQL part's Going back block (Phase 9 point-in-time, task 6;
// design 4): the window line, Name this moment for developers and up with
// "Waiting until it is safely sent…" until the moment is stored, the
// moments with "by Stackstead" and "reachable until", and Turn on for
// admins with its restart sentence.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { dayOf, dayTime, type PITRWindow } from '@/api/pitr'
import { GoingBack, TURN_ON_WORDS } from '@/routes/apps/part/database/GoingBack'

const W = '/api/v1/workspaces/w1'
const NOW = Date.now()
const iso = (ms: number) => new Date(ms).toISOString()
const DAY = 86_400_000
const FROM = iso(NOW - 5 * DAY)
const WINDOW: PITRWindow = {
	on: true,
	from: FROM,
	to: iso(NOW - 40_000),
	sending: true,
	lastSentAt: iso(NOW - 40_000),
	stoppedAt: null,
	waitingFiles: 0,
	waitingBytes: 0,
	copying: false,
	pgWalBytes: 0,
	droppedAt: null,
	generations: [
		{ id: 'g1', startReason: 'on', startedAt: FROM, endedAt: null, from: FROM, to: iso(NOW - 40_000) },
	],
}
const AUTO = {
	id: 'm1',
	name: 'Before deploy a41c9e2',
	at: iso(NOW - DAY),
	by: 'Stackstead',
	automatic: true,
	reachableUntil: iso(NOW + 6 * DAY),
	reachable: true,
}
const OLD = {
	id: 'm2',
	name: 'Before the import',
	at: iso(NOW - 7.5 * DAY),
	by: 'dana',
	automatic: false,
	reachableUntil: iso(NOW - 0.5 * DAY),
	reachable: false,
}

type Call = { method: string; path: string; body: unknown }

/** fetch answered from routes; a POST to moments waits until released. */
function stubFetch(win: PITRWindow, release?: Promise<void>) {
	const calls: Call[] = []
	vi.stubGlobal(
		'fetch',
		vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
			const path = String(input)
			const method = init?.method ?? 'GET'
			const body = init?.body ? JSON.parse(String(init.body)) : undefined
			calls.push({ method, path, body })
			const json = (b: unknown, status = 200) => new Response(JSON.stringify(b), { status })
			if (method === 'GET' && path === `${W}/services/d1/pitr`) return json(win)
			if (method === 'GET' && path === `${W}/services/d1/moments`) return json({ moments: [AUTO, OLD] })
			if (method === 'POST' && path === `${W}/databases/d1/moments`) {
				await release
				return json({ id: 'm3', name: body.name }, 201)
			}
			if (method === 'POST' && path === `${W}/databases/d1/pitr/on`) return json({ deploymentId: 'dep1' })
			return json({ error: { code: 'unmocked', message: `No mock for ${method} ${path}` } }, 599)
		}),
	)
	return calls
}

function show(props: { developer?: boolean; admin?: boolean } = {}) {
	const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
	render(
		<QueryClientProvider client={qc}>
			<GoingBack ws="w1" id="d1" developer={props.developer ?? true} admin={props.admin ?? false} />
		</QueryClientProvider>,
	)
}

afterEach(() => vi.unstubAllGlobals())

describe('Going back on the part panel', () => {
	it('shows the window and the moments, who named them and how long they stay reachable', async () => {
		stubFetch(WINDOW)
		show()
		const block = await screen.findByRole('region', { name: 'Going back' })
		expect(
			await within(block).findByText(/^Any second since .* · last sent \d+ seconds ago$/),
		).toBeInTheDocument()
		expect(await within(block).findByText('Before deploy a41c9e2')).toBeInTheDocument()
		expect(within(block).getByText('by Stackstead')).toBeInTheDocument()
		expect(within(block).getByText(dayTime(AUTO.at))).toBeInTheDocument()
		expect(within(block).getByText(`reachable until ${dayOf(AUTO.reachableUntil)}`)).toBeInTheDocument()
		expect(within(block).getByText('No longer reachable')).toBeInTheDocument()
	})

	it('names a moment, waiting until it is safely sent', async () => {
		let go = () => {}
		const release = new Promise<void>((r) => {
			go = r
		})
		const calls = stubFetch(WINDOW, release)
		show()
		await userEvent.click(await screen.findByRole('button', { name: 'Name this moment' }))
		await userEvent.type(screen.getByLabelText("The moment's name"), 'Before the import')
		await userEvent.click(screen.getByRole('button', { name: 'Name it' }))
		expect(await screen.findByText('Waiting until it is safely sent…')).toBeInTheDocument()
		go()
		await waitFor(() =>
			expect(screen.queryByText('Waiting until it is safely sent…')).not.toBeInTheDocument(),
		)
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ name: 'Before the import' })
	})

	it('offers no naming to viewers', async () => {
		stubFetch(WINDOW)
		show({ developer: false })
		await screen.findByText('Before deploy a41c9e2')
		expect(screen.queryByRole('button', { name: 'Name this moment' })).not.toBeInTheDocument()
	})

	it('offers Turn on to admins, saying it restarts once', async () => {
		const calls = stubFetch({ ...WINDOW, on: false, generations: [] })
		show({ admin: true })
		await userEvent.click(await screen.findByRole('button', { name: 'Turn on' }))
		const confirm = await screen.findByRole('alertdialog')
		expect(within(confirm).getByText(TURN_ON_WORDS)).toBeInTheDocument()
		await userEvent.click(within(confirm).getByRole('button', { name: 'Turn on' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/databases/d1/pitr/on`)).toBe(true),
		)
	})
})
