// Tests for database updates within the major version (#710;
// redesign/compare-db-minor-updates-v1.html): the part panel's line only
// while a newer version is out, Update… with the steps in order, Not now,
// and the engine label after an update pins the tag to an image.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { engineOf } from '@/routes/apps/part/database/queries'
import { UpdateLine, updateSteps, VersionLine } from '@/routes/apps/part/database/Update'
import { mockApi } from '@/test/app'

const V = '/api/v1/workspaces/w1/databases/d1'

function show(version: object, admin = true) {
	const calls = mockApi({
		[`GET ${V}/version`]: { body: version },
		[`POST ${V}/update`]: { body: { deploymentId: 'dep1' } },
		[`POST ${V}/update/dismiss`]: { body: { ok: true } },
	})
	const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
	render(
		<QueryClientProvider client={qc}>
			<UpdateLine ws="w1" id="d1" name="telema-pg" redis={false} admin={admin} />
		</QueryClientProvider>,
	)
	return calls
}

const NEWER = { running: '18.1', newest: '18.2', checkedAt: '2026-11-27T06:00:00Z', suggest: true }

describe('the update line', () => {
	it('says a newer version is out and updates after the steps', async () => {
		const calls = show(NEWER)
		expect(await screen.findByText(/is out\. This runs 18\.1\./)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Update…' }))
		expect(await screen.findByText('Update telema-pg’s PostgreSQL to 18.2')).toBeInTheDocument()
		expect(screen.getByText(/1\. A snapshot of the database is taken first/)).toBeInTheDocument()
		expect(screen.getByText(/4\. If 18\.2 does not start, it goes back to 18\.1/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Update now' }))
		await screen.findByText(/is out/) // still there until the version is read again
		expect(calls.some((c) => c.method === 'POST' && c.path === `${V}/update`)).toBe(true)
	})

	it('Not now puts it off', async () => {
		const calls = show(NEWER)
		await userEvent.click(await screen.findByRole('button', { name: 'Not now' }))
		expect(calls.some((c) => c.method === 'POST' && c.path === `${V}/update/dismiss`)).toBe(true)
	})

	it('says nothing when there is nothing newer', async () => {
		const calls = show({ running: '18.2', newest: '18.2', checkedAt: null, suggest: false })
		await new Promise((r) => setTimeout(r, 50))
		expect(calls.some((c) => c.path === `${V}/version`)).toBe(true)
		expect(screen.queryByText(/is out/)).not.toBeInTheDocument()
	})

	it('names a Valkey as Valkey (#864)', async () => {
		mockApi({
			[`GET ${V}/version`]: { body: { ...NEWER, running: '9.0.0', newest: '9.0.2', engine: 'Valkey' } },
		})
		const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
		render(
			<QueryClientProvider client={qc}>
				<UpdateLine ws="w1" id="d1" name="cache" redis admin />
			</QueryClientProvider>,
		)
		await userEvent.click(await screen.findByRole('button', { name: 'Update…' }))
		expect(await screen.findByText('Update cache’s Valkey to 9.0.2')).toBeInTheDocument()
		expect(screen.getByText(/Valkey restarts on 9\.0\.2/)).toBeInTheDocument()
	})

	it('shows the line without buttons to a developer', async () => {
		show(NEWER, false)
		expect(await screen.findByText(/is out/)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Update…' })).not.toBeInTheDocument()
	})
})

describe('the version line', () => {
	it('names the MariaDB line it looks within', async () => {
		mockApi({
			[`GET ${V}/version`]: {
				body: {
					running: '12.3.1',
					newest: '12.3.1',
					checkedAt: '2026-12-06T06:00:00Z',
					suggest: false,
					engine: 'MariaDB',
				},
			},
		})
		const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
		render(
			<QueryClientProvider client={qc}>
				<VersionLine ws="w1" id="d1" redis={false} />
			</QueryClientProvider>,
		)
		expect(
			await screen.findByText(/MariaDB 12\.3\.1 exactly\. Looked for a newer 12\.3 /),
		).toBeInTheDocument()
	})
})

describe('update steps and labels', () => {
	it('Redis takes no snapshot step', () => {
		expect(updateSteps('cache', true, '8.2.1', '8.2.3')[0]).toBe(
			'8.2.3 is downloaded while 8.2.1 keeps running.',
		)
	})

	it('MariaDB and MySQL are backed up first, not snapshotted, and name their engine', () => {
		const steps = updateSteps('shopdb', false, '12.3.1', '12.3.2', 'MariaDB')
		expect(steps[0]).toBe(
			'The database is backed up first, as its backup policy keeps it, and the update waits for it.',
		)
		expect(steps[1]).toBe('12.3.2 is downloaded while 12.3.1 keeps running.')
		expect(steps[2]).toMatch(/^MariaDB restarts on 12\.3\.2/)
		expect(updateSteps('oradb', false, '8.4.6', '8.4.7', 'MySQL')[0]).toMatch(/backed up first/)
		expect(updateSteps('db', false, '18.1', '18.2', 'PostgreSQL')[0]).toMatch(/snapshot/)
	})

	it('a tag pinned to an image still reads as its version', () => {
		expect(engineOf({ image: 'postgres', tag: '18@sha256:abc' }).label).toBe('PostgreSQL 18')
		expect(engineOf({ image: 'pgvector/pgvector', tag: 'pg18@sha256:abc' }).label).toBe(
			'PostgreSQL 18 with pgvector',
		)
		expect(engineOf({ image: 'pgvector/pgvector', tag: 'pg17-trixie@sha256:abc' }).label).toBe(
			'PostgreSQL 17 with pgvector',
		)
		expect(engineOf({ image: 'redis', tag: '8@sha256:abc' }).label).toBe('Redis 8')
	})
})
