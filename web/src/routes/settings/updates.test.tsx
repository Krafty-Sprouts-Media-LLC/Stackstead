// Settings, Control server, Updates (redesign/v3/control-updates.html): up to
// date, a version waiting with its changelog, asking before updating without
// a backup, a version that needs another first, an undone update, a check
// that could not be trusted, the automatic window and the bucket key.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const CONTROL = {
	primary: 'stackstead.example.com',
	hosts: ['stackstead.example.com'],
	publicUrl: 'https://stackstead.example.com',
	tls: 'auto',
}

const BASE = {
	running: 'v0.3.0-rc.1',
	channel: 'rc',
	checkedAt: '2026-11-22T10:00:00Z',
	checkError: '',
	offer: null as null | object,
	newest: '',
	needsFirst: '',
	undone: '',
	auto: false,
	hour: 3,
	days: [1, 2, 3, 4],
	timeZone: 'UTC',
	last: null as null | object,
	sourceSet: true,
	endpoint: 'https://r2.example',
	bucket: 'stackstead-releases',
	keyId: 'id1',
	backupSet: true,
	autoWaiting: '',
	progress: { version: '', step: '', error: '' },
}

const OFFER = {
	version: 'v0.3.0-rc.2',
	channel: 'rc',
	date: '2026-11-22',
	changelog: '### Fixed\n- A backup that was late is told once.',
	files: [],
}

function api(state: object | (() => Reply), extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin: true } } },
		'GET /api/v1/admin/control': { body: CONTROL },
		'GET /api/v1/admin/updates': typeof state === 'function' ? (state as () => Reply) : { body: state },
		...extra,
	})
}

// The page once its state has loaded.
const panel = async () => (await screen.findByRole('region', { name: 'Updates' })) as HTMLElement
/** Update settings, opened with Edit. */
const settings = async (button = 'Edit') => {
	await userEvent.click(within(await panel()).getByRole('button', { name: button }))
	return (await screen.findByRole('dialog', { name: 'Update settings' })) as HTMLElement
}

describe('control server updates', () => {
	it('leads with the setup step when there is no update source', async () => {
		api({ ...BASE, sourceSet: false })
		renderAt('/w1/control/settings?sec=updates')
		const p = within(await panel())
		expect(p.getByText('This installation cannot update yet')).toBeInTheDocument()
		const d = within(await settings('Set where updates come from'))
		expect(d.getByText('Where updates come from: not set yet')).toBeInTheDocument()
	})

	it('up to date, with no Check now button (the check runs by itself)', async () => {
		const calls = api(BASE)
		renderAt('/w1/control/settings?sec=updates')
		const p = await panel()
		expect(within(p).getByText('Stackstead is up to date')).toBeInTheDocument()
		expect(within(p).getByText(/v0\.3\.0-rc\.1 is the newest on your channel/)).toBeInTheDocument()
		expect(within(p).queryByRole('button', { name: 'Check now' })).toBeNull()
		expect(calls.some((c) => c.path === '/api/v1/admin/updates/check')).toBe(false)
	})

	it('a waiting version shows its changelog and Update', async () => {
		const calls = api(
			{ ...BASE, offer: OFFER, newest: 'v0.3.0-rc.2' },
			{ 'POST /api/v1/admin/updates/apply': { status: 202, body: { started: true } } },
		)
		renderAt('/w1/control/settings?sec=updates')
		const p = await panel()
		// The day it came out, as a day, not the manifest's raw text (#1779).
		expect(
			within(p).getByText(/^Released Nov 22( 2026)?\. Stackstead is backed up first/),
		).toBeInTheDocument()
		await userEvent.click(within(p).getByRole('button', { name: 'Release notes' }))
		const notes = await screen.findByRole('dialog', { name: 'Release notes, v0.3.0-rc.2' })
		expect(within(notes).getByText('A backup that was late is told once.')).toBeInTheDocument()
		await userEvent.keyboard('{Escape}')
		await waitFor(() => expect(notes).not.toBeInTheDocument())
		await userEvent.click(within(p).getByRole('button', { name: 'Update to v0.3.0-rc.2' }))
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path === '/api/v1/admin/updates/apply')?.body,
			).toEqual({
				version: 'v0.3.0-rc.2',
				confirmNoBackup: false,
			}),
		)
	})

	it('no backup asks before updating', async () => {
		const calls = api(
			{ ...BASE, offer: OFFER, backupSet: false },
			{ 'POST /api/v1/admin/updates/apply': { status: 202, body: {} } },
		)
		renderAt('/w1/control/settings?sec=updates')
		await userEvent.click(within(await panel()).getByRole('button', { name: 'Update to v0.3.0-rc.2' }))
		const ask = await screen.findByRole('alertdialog')
		expect(within(ask).getByText(/There is no backup of Stackstead to go back to/)).toBeInTheDocument()
		await userEvent.click(within(ask).getByRole('button', { name: 'Update anyway' }))
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path === '/api/v1/admin/updates/apply')?.body,
			).toEqual({
				version: 'v0.3.0-rc.2',
				confirmNoBackup: true,
			}),
		)
	})

	it('needs another version first says which', async () => {
		api({ ...BASE, offer: { ...OFFER, version: 'v0.4.0' }, newest: 'v0.5.0', needsFirst: 'v0.4.0' })
		renderAt('/w1/control/settings?sec=updates')
		const p = await panel()
		expect(
			within(p).getByText(
				'v0.5.0 needs v0.4.0 first. This update goes to v0.4.0; v0.5.0 is offered after it.',
			),
		).toBeInTheDocument()
		expect(within(p).getByRole('button', { name: 'Update to v0.4.0' })).toBeInTheDocument()
	})

	it('the last update undone says so and Update again', async () => {
		api({ ...BASE, offer: OFFER, undone: 'v0.3.0-rc.2' })
		renderAt('/w1/control/settings?sec=updates')
		const p = await panel()
		expect(
			within(p).getByText(/v0\.3\.0-rc\.2 did not start, so v0\.3\.0-rc\.1 came back by itself/),
		).toBeInTheDocument()
		expect(within(p).getByRole('button', { name: 'Update again' })).toBeInTheDocument()
	})

	it('untrusted check says so', async () => {
		api({ ...BASE, checkError: 'The last check could not be trusted.' })
		renderAt('/w1/control/settings?sec=updates')
		expect(within(await panel()).getByText(/The last check could not be trusted\./)).toBeInTheDocument()
	})

	it('new versions and which versions save at once, and the window keeps its own Save', async () => {
		const calls = api(BASE, { 'PUT /api/v1/admin/updates/settings': { body: { ok: true } } })
		renderAt('/w1/control/settings?sec=updates')
		const p = await settings()
		const puts = () => calls.filter((c) => c.method === 'PUT' && c.path === '/api/v1/admin/updates/settings')
		await userEvent.selectOptions(within(p).getByLabelText('New versions'), 'Install by themselves at night')
		await waitFor(() =>
			expect(puts().at(-1)?.body).toEqual({
				channel: 'rc',
				auto: true,
				hour: 3,
				days: [1, 2, 3, 4],
				timeZone: 'UTC',
			}),
		)
		await userEvent.selectOptions(within(p).getByLabelText('Which versions'), 'Releases only')
		await waitFor(() => expect(puts().at(-1)?.body).toMatchObject({ channel: 'final' }))
		await userEvent.click(within(p).getByRole('checkbox', { name: 'Fri' }))
		await userEvent.click(within(p).getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(puts().at(-1)?.body).toMatchObject({ days: [1, 2, 3, 4, 5] }))
	})

	it('release key is written once and never shown', async () => {
		const calls = api(
			{ ...BASE, sourceSet: false, endpoint: '', bucket: '', keyId: '' },
			{
				'PUT /api/v1/admin/updates/source': { body: { ok: true } },
			},
		)
		renderAt('/w1/control/settings?sec=updates')
		const p = await settings('Set where updates come from')
		expect(within(p).getByText(/Where updates come from: not set yet/)).toBeInTheDocument()
		// Cloudflare's own words, with where each is found, and the example marked as one.
		expect(within(p).getByText(/R2, your bucket, Settings, S3 API/)).toBeInTheDocument()
		expect(within(p).getByLabelText('S3 API')).toHaveAttribute(
			'placeholder',
			expect.stringMatching(/^Example:/),
		)
		expect(within(p).getByLabelText('Bucket name')).toHaveAttribute('placeholder', '')
		expect(within(p).getByText(/Object Read only/)).toBeInTheDocument()
		expect(within(p).getByText(/No update is offered until this is saved/)).toBeInTheDocument()
		await userEvent.type(within(p).getByLabelText('S3 API'), 'https://r2.example')
		await userEvent.type(within(p).getByLabelText('Bucket name'), 'stackstead-releases')
		const keyID = within(p).getByLabelText('Access Key ID')
		const secret = within(p).getByLabelText('Secret Access Key')
		expect(keyID).toHaveAttribute('data-1p-ignore', 'true')
		expect(secret).toHaveAttribute('data-1p-ignore', 'true')
		expect(keyID).toHaveAttribute('type', 'text')
		expect(secret).toHaveAttribute('type', 'password')
		await userEvent.type(keyID, 'id1')
		await userEvent.type(within(p).getByLabelText('Secret Access Key'), 'the-secret')
		await userEvent.click(within(p).getByRole('button', { name: 'Save where updates come from' }))
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'PUT' && c.path === '/api/v1/admin/updates/source')?.body,
			).toEqual({
				endpoint: 'https://r2.example',
				bucket: 'stackstead-releases',
				keyId: 'id1',
				secret: 'the-secret',
			}),
		)
		expect(within(p).queryByDisplayValue('the-secret')).not.toBeInTheDocument()
	})

	it('the time zone is chosen and saved, and the hours say which', async () => {
		const calls = api(
			{ ...BASE, timeZone: 'Europe/Helsinki' },
			{ 'PUT /api/v1/admin/updates/settings': { body: { ok: true } } },
		)
		renderAt('/w1/control/settings?sec=updates')
		const p = await settings()
		expect(within(p).getByLabelText('Time zone')).toHaveValue('Europe/Helsinki')
		await userEvent.selectOptions(within(p).getByLabelText('Time zone'), 'UTC')
		await userEvent.click(within(p).getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'PUT' && c.path === '/api/v1/admin/updates/settings')?.body,
			).toMatchObject({
				timeZone: 'UTC',
			}),
		)
	})

	it('how the last update ended shows until dismissed', async () => {
		const calls = api(
			{
				...BASE,
				last: {
					version: 'v0.3.0-rc.2',
					from: 'v0.3.0-rc.1',
					outcome: 'refused',
					output: 'The release was not signed by Stackstead.',
					at: '2026-11-22T03:04:00Z',
				},
			},
			{ 'POST /api/v1/admin/updates/dismiss': { body: { ok: true } } },
		)
		renderAt('/w1/control/settings?sec=updates')
		const p = await panel()
		expect(within(p).getByText(/The update to v0\.3\.0-rc\.2 was refused/)).toBeInTheDocument()
		expect(within(p).getByText('The release was not signed by Stackstead.')).toBeInTheDocument()
		await userEvent.click(within(p).getByRole('button', { name: 'Dismiss' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === '/api/v1/admin/updates/dismiss')).toBe(true),
		)
	})

	it('keeps showing the update while the dashboard restarts', async () => {
		let n = 0
		api(() => {
			n++
			return n === 1
				? {
						body: {
							...BASE,
							offer: OFFER,
							progress: { version: 'v0.3.0-rc.2', step: 'updating', error: '' },
						},
					}
				: { status: 502, body: { error: { code: 'unavailable', message: 'Bad gateway' } } }
		})
		renderAt('/w1/control/settings?sec=updates')
		const p = await panel()
		expect(within(p).getByText('Updating Stackstead')).toBeInTheDocument()
		// Its steps, from the update's own step.
		const steps = within(p).getByRole('list', { name: "The update's steps" })
		expect(
			within(steps)
				.getAllByRole('listitem')
				.map((li) => li.dataset.state),
		).toEqual(['ok', 'ok', 'run', 'wait'])
		expect(within(p).getByRole('progressbar')).toHaveAttribute(
			'aria-valuetext',
			'Step 3 of 4: Install the update',
		)
		await waitFor(() => expect(n).toBeGreaterThan(1), { timeout: 6000 })
		expect(within(p).getByText('Updating Stackstead')).toBeInTheDocument()
		expect(within(p).queryByText('Bad gateway')).not.toBeInTheDocument()
	}, 10000)
})
