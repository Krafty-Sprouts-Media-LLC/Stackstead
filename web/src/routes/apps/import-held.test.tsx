// A database held because its import failed says why on the app's Overview, and an admin imports again
// (#2327).
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'
import type { MapPart } from '@/api/app-map'
import { ImportHeld } from '@/routes/apps/import-held'
import { mockApi } from '@/test/app'

afterEach(() => vi.unstubAllGlobals())

const D = '/api/v1/workspaces/w1/services/db/import'
const part = (over: Partial<MapPart>) =>
	({ id: 'db', name: 'shop-db', kind: 'database', engine: 'mariadb', status: 'stopped', ...over }) as MapPart
const show = (parts: MapPart[], admin: boolean) =>
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<ImportHeld ws="w1" parts={parts} admin={admin} />
		</QueryClientProvider>,
	)

it('says why it is held and imports again', async () => {
	let state = 'failed'
	const calls = mockApi({
		[`GET ${D}`]: () => ({ body: { run: { state, reason: 'The old stack still runs.' } } }),
		[`POST ${D}/again`]: () => {
			state = 'running'
			return { status: 202, body: {} }
		},
	})
	show([part({}), part({ id: 'pg', engine: 'postgres' }), part({ id: 'up', status: 'running' })], true)
	expect(await screen.findByText(/The old stack still runs\./)).toBeInTheDocument()
	expect(calls).toHaveLength(1)
	await userEvent.click(screen.getByRole('button', { name: 'Import again' }))
	await waitFor(() => expect(screen.queryByText(/The old stack still runs\./)).not.toBeInTheDocument())
})

it('offers it to an admin only', async () => {
	mockApi({ [`GET ${D}`]: { body: { run: { state: 'failed', reason: 'No room.' } } } })
	show([part({})], false)
	expect(await screen.findByText(/an admin can/)).toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Import again' })).not.toBeInTheDocument()
})
