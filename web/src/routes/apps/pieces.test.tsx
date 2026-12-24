import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
// v6's pieces for an app: the parts map, a part in place, the header.
import { render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { MapPart } from '@/api/app-map'
import { TooltipProvider } from '@/components/ui/tooltip'
import { AppTabs } from '@/routes/apps/app-header'
import { PartPanel } from '@/routes/apps/part-panel'
import { partState, partUse } from '@/routes/apps/parts-map'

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
