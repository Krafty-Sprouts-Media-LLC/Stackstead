// #2003: a scheduled part shows its runs, the failed one's output open, instead of Failing and no numbers.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type { MapPart } from '@/api/app-map'
import { LastRuns } from '@/routes/apps/part/LastRuns'
import { mockApi } from '@/test/app'

vi.mock('@/components/link', () => ({
	Go: ({ href, children }: { href: string; children: React.ReactNode }) => <a href={href}>{children}</a>,
}))

const run = (id: string, outcome: string, exitCode: number, output: string) => ({
	id,
	startedAt: '2026-12-23T11:20:00Z',
	finishedAt: '2026-12-23T11:20:04Z',
	exitCode,
	outcome,
	output,
})

const show = (runs: object[]) => {
	mockApi({ 'GET /api/v1/workspaces/w1/services/v2/runs': { body: { runs } } })
	const part = {
		id: 'v2',
		name: 'worker',
		role: 'job',
		status: 'failed',
		lastRun: { at: '2026-12-23T11:20:00Z', exitCode: 1, outcome: 'failed' },
	} as MapPart
	render(
		<QueryClientProvider client={new QueryClient()}>
			<LastRuns ws="w1" part={part} href="/w1/apps/press/deployments?part=worker" />
		</QueryClientProvider>,
	)
}

describe('the last runs of a scheduled part', () => {
	it('opens the output of a last run that failed, and leads to all of them', async () => {
		show([run('r2', 'failed', 1, 'Error: table wp_jobs is missing'), run('r1', 'succeeded', 0, 'done')])
		const list = await screen.findByRole('list', { name: 'worker’s last runs' })
		expect(within(list).getByText('Failed (exit 1)')).toBeInTheDocument()
		expect(within(list).getByText('Error: table wp_jobs is missing')).toBeInTheDocument()
		expect(within(list).queryByText('done')).not.toBeInTheDocument()
		await userEvent.click(within(list).getAllByRole('button')[1])
		expect(within(list).getByText('done')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'All its runs' })).toHaveAttribute(
			'href',
			'/w1/apps/press/deployments?part=worker',
		)
	})

	it('opens nothing when the last run went well', async () => {
		show([run('r2', 'succeeded', 0, 'done'), run('r1', 'failed', 1, 'boom')])
		const list = await screen.findByRole('list', { name: 'worker’s last runs' })
		expect(within(list).queryByText('boom')).not.toBeInTheDocument()
	})
})
