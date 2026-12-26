// Compose import: the plan's report grouped by level, values never shown,
// database choices, extra files, and importing (or importing again) staged.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
	createMemoryHistory,
	createRootRoute,
	createRoute,
	createRouter,
	RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { TooltipProvider } from '@/components/ui/tooltip'
import { ComposeImportDialog } from '@/routes/apps/ComposeImport'
import { ME, mockApi, type Reply } from '@/test/app'

afterEach(() => localStorage.clear())

const E = '/api/v1/workspaces/w1/environments/e1/compose'
const FILE = `services:
  web:
    image: nginx:1.27
    environment:
      DB_PASSWORD: hunter2
  db:
    image: postgres:17
`
const PLAN = {
	services: [
		{
			name: 'web',
			image: 'nginx',
			tag: '1.27',
			settings: {},
			variables: [{ name: 'DB_PASSWORD', secret: true }],
			dependsOn: ['db'],
		},
		{ name: 'db', image: 'postgres', tag: '17', settings: {}, variables: [] },
	],
	databases: [{ name: 'db', engine: 'postgres', version: '17' }],
	report: [
		{
			level: 'unsupported',
			text: 'builder: builds its image from source. Build it in CI and use the image, or wait for Git builds (Phase 3).',
		},
		{ level: 'warn', text: 'web: publishes port 8080. This port is open to the internet.' },
		{ level: 'info', text: 'web: 1 variable imported. Values are not shown here; check them in Variables.' },
	],
}

function open(role: string, again: boolean, extra: Record<string, Reply | ((b: unknown) => Reply)>) {
	const me = { ...ME, workspaces: [{ ...ME.workspaces[0], role }] }
	const calls = mockApi({
		'GET /api/v1/me': { body: me },
		[`POST ${E}/plan`]: { body: PLAN },
		...extra,
	})
	const root = createRootRoute()
	const page = createRoute({
		getParentRoute: () => root,
		path: '/$ws',
		component: () => <ComposeImportDialog envId="e1" open onOpenChange={() => {}} again={again} />,
	})
	const router = createRouter({
		routeTree: root.addChildren([page]),
		history: createMemoryHistory({ initialEntries: ['/w1'] }),
	})
	// The dialog opens inside a workspace page, where the person is known.
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
	client.setQueryData(['me'], me)
	render(
		<QueryClientProvider client={client}>
			<TooltipProvider>
				<RouterProvider router={router} />
			</TooltipProvider>
		</QueryClientProvider>,
	)
	return calls
}

async function pasteAndCheck() {
	const dialog = await screen.findByRole('dialog')
	await userEvent.click(within(dialog).getByLabelText('Compose file'))
	await userEvent.paste(FILE)
	await userEvent.click(within(dialog).getByRole('button', { name: 'Check the file' }))
	return dialog
}

describe('Compose import', () => {
	it('compose import lists unsupported lines and never shows values', async () => {
		const calls = open('owner', false, {
			[`POST ${E}/import`]: { body: { created: ['web', 'db (managed postgres)'], report: PLAN.report } },
		})
		const dialog = await pasteAndCheck()
		const unsupported = await within(dialog).findByRole('group', { name: 'Not supported' })
		expect(within(unsupported).getByText(/builder: builds its image from source/)).toBeInTheDocument()
		expect(within(dialog).getByRole('group', { name: 'Warning' })).toHaveTextContent('publishes port 8080')
		expect(within(dialog).getByRole('group', { name: 'Info' })).toHaveTextContent('1 variable imported')
		expect(within(dialog).getByText('DB_PASSWORD')).toBeInTheDocument()
		expect(document.body).not.toHaveTextContent('hunter2')
		expect(calls.find((c) => c.path.endsWith('/plan'))?.body).toEqual({ file: FILE, files: {} })

		expect(within(dialog).getByRole('radio', { name: 'Managed database' })).toBeChecked()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Import, staged' }))
		expect(await within(dialog).findByText(/Nothing runs until the first deploy/)).toBeInTheDocument()
		expect(calls.find((c) => c.path.endsWith('/import'))?.body).toEqual({
			file: FILE,
			files: {},
			choices: { db: 'managed' },
		})
		expect(document.body).not.toHaveTextContent('hunter2')
	})

	it('a developer imports databases as apps, with extra files', async () => {
		const calls = open('developer', false, {
			[`POST ${E}/import`]: { body: { created: ['web', 'db'], report: [] } },
		})
		const dialog = await screen.findByRole('dialog')
		await userEvent.upload(
			within(dialog).getByLabelText('Add files it mounts'),
			new File(['worker_processes 1;'], 'nginx.conf', { type: 'text/plain' }),
		)
		expect(await within(dialog).findByDisplayValue('nginx.conf')).toBeInTheDocument()
		await userEvent.click(within(dialog).getByLabelText('Compose file'))
		await userEvent.paste(FILE)
		await userEvent.click(within(dialog).getByRole('button', { name: 'Check the file' }))
		await within(dialog).findByRole('group', { name: 'Not supported' })
		expect(within(dialog).queryByRole('radio', { name: 'Managed database' })).not.toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Import, staged' }))
		await within(dialog).findByText(/Nothing runs until the first deploy/)
		expect(calls.find((c) => c.path.endsWith('/import'))?.body).toEqual({
			file: FILE,
			files: { 'nginx.conf': 'worker_processes 1;' },
			choices: {},
		})
	})

	it('importing again stages the differences', async () => {
		const calls = open('owner', true, {
			[`POST ${E}/reimport`]: {
				body: {
					added: 2,
					changed: 1,
					notes: ['web: DB_PASSWORD differs in the file; change it in Variables if the file is right.'],
					report: [],
				},
			},
		})
		const dialog = await pasteAndCheck()
		await userEvent.click(await within(dialog).findByRole('button', { name: 'Stage the differences' }))
		expect(await within(dialog).findByText('2 added, 1 changed, staged.')).toBeInTheDocument()
		expect(within(dialog).getByText(/DB_PASSWORD differs in the file/)).toBeInTheDocument()
		expect(calls.find((c) => c.path.endsWith('/reimport'))?.body).toEqual({ file: FILE, files: {} })
	})

	it('offers the values for every part where an old import saved empty ones, and changes nothing by itself (#2479)', async () => {
		const USE = '/api/v1/workspaces/w1/environments/e1/variables/use-shared'
		const calls = open('owner', true, {
			[`POST ${E}/reimport`]: {
				body: { added: 0, changed: 0, notes: [], report: [], unused: ['v1', 'v2'], unusedNames: ['S3_KEY'] },
			},
			[`POST ${USE}`]: { body: { removed: 2 } },
		})
		const dialog = await pasteAndCheck()
		await userEvent.click(await within(dialog).findByRole('button', { name: 'Stage the differences' }))
		expect(await within(dialog).findByText(/S3_KEY: empty on some parts/)).toBeInTheDocument()
		expect(calls.some((c) => c.path === USE)).toBe(false)
		await userEvent.click(within(dialog).getByRole('button', { name: 'Use the value for every part' }))
		expect(await within(dialog).findByText(/are used from the next deploy/)).toBeInTheDocument()
		expect(calls.find((c) => c.path === USE)?.body).toEqual({ ids: ['v1', 'v2'] })
	})

	it('a part put in the app’s group is offered, one by one, the values limited to other parts by hand (#1244)', async () => {
		const calls = open('owner', true, {
			[`POST ${E}/reimport`]: {
				body: {
					added: 1,
					changed: 0,
					notes: [],
					report: [],
					reads: { queue: ['APP_NAME'] },
					could: { queue: ['STRIPE_KEY'] },
					ids: { queue: 'q1' },
				},
			},
			'POST /api/v1/workspaces/w1/services/q1/shared-variables': { body: { given: ['STRIPE_KEY'] } },
		})
		const dialog = await pasteAndCheck()
		await userEvent.click(await within(dialog).findByRole('button', { name: 'Stage the differences' }))
		expect(await within(dialog).findByText('queue reads APP_NAME from its next deploy.')).toBeInTheDocument()
		expect(
			within(dialog).getByText('queue could also read STRIPE_KEY, limited to other parts by hand.'),
		).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Let queue read STRIPE_KEY' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/services/q1/shared-variables'))?.body).toEqual({
				names: ['STRIPE_KEY'],
			}),
		)
		expect(
			await within(dialog).findByText('queue reads STRIPE_KEY from its next deploy.'),
		).toBeInTheDocument()
	})

	it('shows why the file could not be read', async () => {
		open('owner', false, {
			[`POST ${E}/plan`]: {
				status: 422,
				body: { error: { code: 'invalid', message: 'This Compose file could not be read: yaml: line 2' } },
			},
		})
		const dialog = await pasteAndCheck()
		expect(
			await within(dialog).findByText('This Compose file could not be read: yaml: line 2'),
		).toBeInTheDocument()
	})
})
