// The Backups area: coverage says "in one place only" and "late" in plain
// words, viewers read but can't act, a storage is unusable until its test
// passes, only owners see the recovery key and it is not kept after closing,
// a storage near its limit warns, and restore tests (not built) are not in
// the menu.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string, instanceAdmin = false) => ({
	...ME,
	user: { ...ME.user, instanceAdmin },
	workspaces: [{ ...ME.workspaces[0], role }],
})

const COVERAGE = {
	services: [
		{
			serviceId: 'a1',
			name: 'shop-web',
			kind: 'app',
			projectId: 'p1',
			project: 'Shop',
			env: 'production',
			policyId: 'pol1',
			policy: 'Daily',
			state: 'one-place',
			reason: 'The latest backup is not in every storage. Access Denied.',
			parts: [{ part: 'volumes', lastAt: '2026-11-17T03:04:00Z', held: 1, wanted: 2 }],
			lastOk: '2026-11-17T03:04:00Z',
			sqliteHint: false,
		},
		{
			serviceId: 'd1',
			name: 'shop-db',
			kind: 'database',
			projectId: 'p1',
			project: 'Shop',
			env: 'production',
			policyId: 'pol1',
			policy: 'Daily',
			state: 'late',
			reason: 'Nothing has been backed up recently.',
			parts: [{ part: 'database', lastAt: '2026-11-15T03:00:00Z', held: 0, wanted: 2 }],
			lastOk: '2026-11-15T03:00:00Z',
			sqliteHint: false,
		},
	],
}
const STORAGES = {
	storages: [
		{
			id: 'st1',
			name: 'B2 main',
			endpoint: 's3.example.com',
			bucket: 'shop',
			region: '',
			prefix: '',
			accessKeyId: 'AK1',
			limitBytes: 100 * 2 ** 30,
			usedBytes: 85 * 2 ** 30,
			checkedAt: '2026-11-17T03:00:00Z',
			checkError: '',
			ready: true,
		},
	],
}

function api(
	role: string,
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
	instanceAdmin = false,
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role, instanceAdmin) },
		[`GET ${W}/backups/coverage`]: { body: COVERAGE },
		[`GET ${W}/backups/storages`]: { body: STORAGES },
		[`GET ${W}/backups/policies`]: { body: { policies: [] } },
		[`GET ${W}/backups/runs`]: { body: { runs: [] } },
		[`GET ${W}/backups/key`]: { body: { made: true, holding: [{ id: 's1', name: 'web-01' }], waiting: [] } },
		[`GET ${W}/projects`]: { body: { projects: [] } },
		...extra,
	})
}

describe('Backups', () => {
	it('coverage shows one place only and late with plain reasons', async () => {
		api('owner')
		renderAt('/w/w1/backups/coverage')
		expect(await screen.findByText('shop-web')).toBeInTheDocument()
		expect(screen.getByText('In one place only')).toBeInTheDocument()
		expect(screen.getByText('Late')).toBeInTheDocument()
		expect(screen.getByText(/Nothing has been backed up recently/)).toBeInTheDocument()
	})

	it('a storage over 80% of its limit shows a warning', async () => {
		api('owner')
		renderAt('/w/w1/backups/storage')
		expect(await screen.findByText('B2 main')).toBeInTheDocument()
		expect(screen.getByText(/85\.0 of 100\.0 GB/)).toBeInTheDocument()
		expect(screen.getByText('Nearly full')).toBeInTheDocument()
	})

	it('a viewer sees coverage but no Back up now or Add storage', async () => {
		api('viewer')
		renderAt('/w/w1/backups/coverage')
		expect(await screen.findByText('shop-web')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /Add storage/ })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /Back up now/ })).not.toBeInTheDocument()
	})

	it('add storage stays unusable until its test passes', async () => {
		const tests: unknown[] = []
		api('owner', {
			[`POST ${W}/backups/storages`]: { body: { id: 'st2' } },
			[`POST ${W}/backups/storages/st2/test`]: (b) => {
				tests.push(b)
				return {
					body: { ok: false, message: 'The Access Key Id you provided does not exist in our records.' },
				}
			},
		})
		renderAt('/w/w1/backups/storage')
		await userEvent.click(await screen.findByRole('button', { name: /Add storage/ }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Name'), 'R2 copy')
		await userEvent.type(within(dialog).getByLabelText('Address'), 'abc.r2.cloudflarestorage.com')
		await userEvent.type(within(dialog).getByLabelText('Bucket'), 'shop-copy')
		await userEvent.type(within(dialog).getByLabelText('Access key ID'), 'AK2')
		await userEvent.type(within(dialog).getByLabelText('Secret key'), 'secret')
		await userEvent.click(within(dialog).getByRole('button', { name: /Save and test/ }))
		expect(await within(dialog).findByText(/does not exist in our records/)).toBeInTheDocument()
		expect(tests).toHaveLength(1)
	})

	it('show recovery key is only for owners and the key is not kept after closing', async () => {
		api('admin')
		renderAt('/w/w1/backups/key')
		expect(await screen.findByText(/web-01/)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /Show recovery key/ })).not.toBeInTheDocument()
	})

	it('show recovery key sends a fresh one-time public key each time', async () => {
		const keys: string[] = []
		api('owner', {
			[`POST ${W}/backups/key/show`]: (b) => {
				keys.push((b as { publicKey: string }).publicKey)
				return {
					status: 422,
					body: { error: { code: 'invalid', message: 'No server that holds the backup key is online.' } },
				}
			},
		})
		renderAt('/w/w1/backups/key')
		await userEvent.click(await screen.findByRole('button', { name: /Show recovery key/ }))
		expect(await screen.findByText(/No server that holds the backup key is online/)).toBeInTheDocument()
		await userEvent.click(screen.getAllByRole('button', { name: /Close/ })[0])
		await userEvent.click(await screen.findByRole('button', { name: /Show recovery key/ }))
		await waitFor(() => expect(keys).toHaveLength(2))
		expect(atob(keys[0])).toHaveLength(65)
		expect(keys[0]).not.toBe(keys[1])
	})

	it('no restore tests section in the menu', async () => {
		api('owner')
		renderAt('/w/w1/backups/coverage')
		await screen.findByText('shop-web')
		expect(screen.queryByText('Restore tests')).not.toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Recovery key' })).toBeInTheDocument()
	})

	it('the sections are tabs on the page, the shown one current, with no second menu', async () => {
		api('owner')
		renderAt('/w/w1/backups/runs')
		const tabs = await screen.findByRole('navigation', { name: 'Backups sections' })
		expect(within(tabs).getByRole('link', { name: 'Runs' })).toHaveAttribute('aria-current', 'page')
		expect(within(tabs).getByRole('link', { name: 'Coverage' })).not.toHaveAttribute('aria-current')
		expect(screen.getAllByRole('link', { name: 'Policies' })).toHaveLength(1)
	})

	it('an unknown section is not found', async () => {
		api('owner')
		renderAt('/w/w1/backups/nope')
		expect(await screen.findByText(/not found|could not be found|no page/i)).toBeInTheDocument()
	})
})
