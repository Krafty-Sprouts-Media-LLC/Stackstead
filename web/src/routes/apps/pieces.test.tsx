import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
// v6's pieces for an app: the parts map, a part in place, the header.
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type { MapPart } from '@/api/app-map'
import { TooltipProvider } from '@/components/ui/tooltip'
import { AppTabs } from '@/routes/apps/app-header'
import { PartPanel } from '@/routes/apps/part-panel'
import { PartsMap, partState, partUse } from '@/routes/apps/parts-map'

vi.mock('@tanstack/react-router', async (orig) => ({
	...(await orig<typeof import('@tanstack/react-router')>()),
	useNavigate: () => () => {},
}))

const part = (over: Partial<MapPart>): MapPart => ({
	id: 'web',
	name: 'web',
	kind: 'app',
	role: 'web',
	replicas: 1,
	status: 'running',
	port: 3000,
	public: false,
	domains: [],
	memBytes: 412 * 1024 ** 2,
	limitBytes: 512 * 1024 ** 2,
	cpuPct: 7,
	reaches: [],
	...over,
})
const wrap = (ui: React.ReactNode) =>
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>{ui}</TooltipProvider>
		</QueryClientProvider>,
	)

describe('PartsMap', () => {
	it('draws a wire for a real link and from visitors to a public part, and no other', () => {
		const { container } = wrap(
			<PartsMap
				parts={[
					part({ public: true, reaches: ['pg'] }),
					part({ id: 'pg', name: 'pg', kind: 'database' }),
					part({ id: 'worker', name: 'worker' }),
				]}
				selected={null}
				onSelect={() => {}}
			/>,
		)
		const wires = [...container.querySelectorAll('[data-wire]')].map((w) => w.getAttribute('data-wire'))
		expect(wires.sort()).toEqual(['visitors>web', 'web>pg'])
	})

	it('says a part was never deployed, and gives no numbers for it', () => {
		wrap(
			<PartsMap
				parts={[part({ status: 'new', memBytes: 0, cpuPct: null })]}
				selected={null}
				onSelect={() => {}}
			/>,
		)
		expect(screen.getAllByText('Not deployed yet').length).toBeGreaterThan(0)
	})

	// #1712: a failing part with an exception note, and an amber part, say why.
	it('says why a failing part with an exception fails, and why an amber part needs a look', () => {
		wrap(
			<PartsMap
				parts={[
					{ ...part({ status: 'failed', exception: 'Runs its own nginx.' }), why: 'Ran out of memory' },
					{ ...part({ id: 'worker', name: 'worker', status: 'warning' }), why: 'Uses most of its disk' },
				]}
				selected={null}
				onSelect={() => {}}
			/>,
		)
		expect(screen.getAllByText('Ran out of memory').length).toBeGreaterThan(0)
		expect(screen.getAllByText('Uses most of its disk').length).toBeGreaterThan(0)
	})

	// #1712: memory adds up every copy, so the card says how many.
	it('says how many copies its memory adds up', () => {
		expect(partUse(part({ copies: 3, memBytes: 900 * 1024 ** 2, limitBytes: 1536 * 1024 ** 2 }))).toBe(
			'900 MB of 1.5 GB across 3 copies, 7% CPU',
		)
		expect(partUse(part({ copies: 1 }))).toBe('412 MB of 512 MB, 7% CPU')
	})

	it('shows copies for a worker as well as for web', () => {
		wrap(<PartsMap parts={[part({ role: 'worker', replicas: 2 })]} selected={null} onSelect={() => {}} />)
		expect(screen.getAllByRole('img', { name: '2 copies' }).length).toBeGreaterThan(0)
	})

	// #1712: a scheduled job between runs waits; its card says its last run and its next.
	it('a job between runs waits, and says how its last run went and when the next is', () => {
		const job = (over: Partial<MapPart>) => part({ role: 'job', port: 0, cpuPct: null, ...over })
		const ran = new Date(Date.now() - 40 * 60_000).toISOString()
		const next = '2026-12-11T03:00:00Z'
		expect(partState(job({}))).toEqual({ word: 'Waits', tone: 'ok' })
		expect(
			partUse(job({ lastRun: { at: ran, exitCode: null, outcome: 'timed out' }, nextRun: next })),
		).toMatch(/^Last run timed out 40 min ago; next .+/)
		expect(partUse(job({ lastRun: { at: ran, exitCode: 0 }, nextRun: next }))).toMatch(
			/^Last run OK 40 min ago; next .+ UTC$/,
		)
		expect(partUse(job({ lastRun: { at: ran, exitCode: 2 }, nextRun: next }))).toMatch(
			/^Last run failed \(exit 2\) 40 min ago; next .+/,
		)
		expect(partUse(job({ nextRun: next }))).toMatch(/^Not run yet; next .+/)
		// A run that could not start has no exit code of its own (review).
		expect(partUse(job({ lastRun: { at: ran, exitCode: -1, outcome: 'failed' }, nextRun: next }))).toMatch(
			/^Last run failed 40 min ago; next .+/,
		)
		expect(partState(job({ status: 'failed' })).tone).toBe('err')
	})

	// #1716: a failed last run makes the card amber, and a skipped run says a run is still going.
	it('a job whose last run failed is amber; a skipped run is said', () => {
		const job = (over: Partial<MapPart>) => part({ role: 'job', port: 0, cpuPct: null, ...over })
		const ran = new Date(Date.now() - 3 * 3600_000).toISOString()
		const skip = new Date(Date.now() - 2 * 60_000).toISOString()
		const next = '2026-12-11T03:00:00Z'
		expect(partState(job({ lastRun: { at: ran, exitCode: 1, outcome: 'failed' } }))).toEqual({
			word: 'Last run failed',
			tone: 'warn',
		})
		// Its alert does not make it a part that keeps failing (#2003); a failed deploy does.
		for (const status of ['failed', 'warning'])
			expect(partState(job({ status, lastRun: { at: ran, exitCode: 1, outcome: 'failed' } })).word).toBe(
				'Last run failed',
			)
		expect(
			partState(job({ status: 'failed', lastRun: { at: ran, exitCode: 0, outcome: 'succeeded' } })).word,
		).toBe('Failing')
		expect(partState(job({ lastRun: { at: ran, exitCode: null, outcome: 'timed out' } })).tone).toBe('warn')
		expect(partState(job({ lastRun: { at: ran, exitCode: 0, outcome: 'succeeded' } })).tone).toBe('ok')
		expect(
			partUse(
				job({ lastRun: { at: ran, exitCode: 0, outcome: 'succeeded' }, lastSkip: skip, nextRun: next }),
			),
		).toMatch(/^Run skipped 2 min ago; last run OK 3 h ago; next .+ UTC$/)
		// Stuck past the runs kept: only skips are left.
		expect(partUse(job({ lastSkip: skip, nextRun: next }))).toMatch(/^Run skipped 2 min ago; next .+ UTC$/)
	})

	it('a node is a button that says whether it is open', async () => {
		const pick = vi.fn()
		wrap(<PartsMap parts={[part({})]} selected="web" onSelect={pick} />)
		const node = screen.getAllByRole('button', { name: /^web/ })[0]
		expect(node).toHaveAttribute('aria-pressed', 'true')
		await userEvent.click(node)
		expect(pick).toHaveBeenCalledWith('web')
	})

	it('states', () => {
		expect(partState(part({ status: 'running' })).word).toBe('Running')
		expect(partState(part({ status: 'failed' })).tone).toBe('err')
		expect(partState(part({ status: 'new' })).word).toBe('Not deployed yet')
		// #1712: held stopped by Stackstead (an upgrade, a conversion's kept part, an import, a switch)
		expect(partState(part({ status: 'paused' }))).toEqual({ word: 'Paused', tone: 'off' })
		expect(partUse(part({ status: 'paused', cpuPct: undefined }))).toBe('Held stopped by Stackstead')
	})
})

describe('PartPanel', () => {
	it("shows its address to copy and links to the app's tabs, with the part chosen", () => {
		wrap(<PartPanel ws="w1" app="p1" part={part({})} onClose={() => {}} />)
		expect(screen.getByRole('button', { name: /web:3000/ })).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Logs' })).toHaveAttribute('href', '/w1/apps/p1/logs?part=web')
	})

	it('says when a running part has no health check (#905)', () => {
		wrap(<PartPanel ws="w1" app="p1" part={part({ healthKind: 'stays-up' })} onClose={() => {}} />)
		expect(screen.getByText(/No health check: only running is known/)).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Add a check' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings?part=web&sec=health',
		)
	})

	it('says nothing of health checks for a part that has one', () => {
		wrap(<PartPanel ws="w1" app="p1" part={part({ healthKind: 'http' })} onClose={() => {}} />)
		expect(screen.queryByText(/No health check/)).not.toBeInTheDocument()
	})

	it("a database's links are its app's tabs, with the part chosen", () => {
		wrap(
			<PartPanel
				ws="w1"
				app="p1"
				part={part({ id: 'pg', name: 'pg', kind: 'database', port: 5432 })}
				onClose={() => {}}
			/>,
		)
		expect(screen.getByRole('link', { name: 'Settings' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings?part=pg',
		)
	})
})

describe('AppTabs', () => {
	it("every tab is at the app's own address", () => {
		wrap(<AppTabs ws="w1" app="p1" current="overview" memberRole="owner" />)
		const tabs = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(tabs).getByRole('link', { name: 'Overview' })).toHaveAttribute('aria-current', 'page')
		expect(within(tabs).getByRole('link', { name: 'Deployments' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments',
		)
		expect(within(tabs).getByRole('link', { name: 'Settings' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings',
		)
	})

	it('a viewer gets no Logs or Variables tab', () => {
		wrap(<AppTabs ws="w1" app="p1" current="overview" memberRole="viewer" />)
		const tabs = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(tabs).queryByRole('link', { name: 'Logs' })).not.toBeInTheDocument()
		expect(within(tabs).queryByRole('link', { name: 'Variables' })).not.toBeInTheDocument()
	})
})
