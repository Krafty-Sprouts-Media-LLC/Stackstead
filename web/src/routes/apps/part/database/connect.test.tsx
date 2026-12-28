// How to connect, when another database is picked (#2410): a password
// revealed for one is never shown as another's.
import { QueryClientProvider } from '@tanstack/react-query'
import { createMemoryHistory, createRootRoute, createRouter, RouterProvider } from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { expect, it, vi } from 'vitest'
import { serviceQuery } from '@/api/apps'
import { TooltipProvider } from '@/components/ui/tooltip'
import { makeQueryClient } from '@/query-client'
import { DatabaseConnect } from '@/routes/apps/part/database/Connect'
import { mockApi } from '@/test/app'

vi.mock('@/workspace', async (orig) => ({
	...(await orig<typeof import('@/workspace')>()),
	useCurrentWorkspace: () => ({ id: 'w1', name: 'W', role: 'owner' }),
}))

const W = '/api/v1/workspaces/w1'
const db = (id: string) => ({
	id,
	name: `db-${id}`,
	kind: 'database',
	status: 'running',
	environmentId: 'e1',
	projectId: 'p1',
	settings: { port: 5432, database: { engine: 'postgres', version: '17' } },
})
const password = (id: string) => ({
	id: `v-${id}`,
	name: 'POSTGRES_PASSWORD',
	serviceId: id,
	secret: true,
	set: true,
})

it('hides a revealed password when another database is picked', async () => {
	mockApi({
		[`GET ${W}/projects`]: { body: { projects: [] } },
		[`GET ${W}/services/a`]: { body: db('a') },
		[`GET ${W}/services/b`]: { body: db('b') },
		[`GET ${W}/environments/e1/variables`]: { body: { variables: [password('a'), password('b')] } },
		[`POST ${W}/variables/v-a/reveal`]: { body: { value: 'SECRET-OF-A' } },
	})
	const qc = makeQueryClient(() => {}, { retry: false })
	await qc.prefetchQuery(serviceQuery('w1', 'b'))
	// Links need a router: its one page holds the panel, and a button picks the other database.
	const root = createRootRoute({
		component: function Page() {
			const [id, setId] = useState('a')
			return (
				<>
					<button type="button" onClick={() => setId('b')}>
						Pick b
					</button>
					<DatabaseConnect id={id} />
				</>
			)
		},
	})
	render(
		<QueryClientProvider client={qc}>
			<TooltipProvider>
				<RouterProvider router={createRouter({ routeTree: root, history: createMemoryHistory() }) as never} />
			</TooltipProvider>
		</QueryClientProvider>,
	)
	await userEvent.click((await screen.findAllByRole('button', { name: 'Reveal password' }))[0])
	expect((await screen.findAllByText(/SECRET-OF-A/)).length).toBeGreaterThan(0)
	await userEvent.click(screen.getByRole('button', { name: 'Pick b' }))
	expect(screen.getAllByRole('button', { name: 'Reveal password' }).length).toBeGreaterThan(0)
	expect(screen.queryAllByText(/SECRET-OF-A/)).toHaveLength(0)
})
