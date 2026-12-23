// Exercises the image and pasted Compose paths through the Add an app page.
import { cleanup, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'
import { localTime } from '@/routes/backups/shared'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

const workspace = '/api/v1/workspaces/w1'
const image = 'louislam/uptime-kuma:1'
const needFiles = ['logs.xml', 'ipv4-only.xml', 'low-resources.xml'].map((name) => ({
	service: 'plausible_events_db',
	path: `clickhouse/${name}`,
	target: `/etc/clickhouse-server/config.d/${name}`,
}))

function api(
	proposal: Reply | ((body: unknown) => Reply),
	repositories: unknown[] = [],
	extra: Record<string, Reply> = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${workspace}/projects`]: { body: { projects: [] } },
		[`GET ${workspace}/servers`]: { body: { servers: [{ id: 's1', name: 'apps-01', status: 'online' }] } },
		[`GET ${workspace}/github/repositories`]: { body: { repositories } },
		[`GET ${workspace}/images/port?image=${encodeURIComponent(image)}`]: {
			body: { ports: [3001], port: 3001, found: true, note: 'The image says it listens on 3001.' },
		},
		[`POST ${workspace}/apps/proposal/source`]: proposal,
		[`POST ${workspace}/apps`]: { body: { projectId: 'p1', groupId: 'g1', databaseIds: [], services: {} } },
		[`GET ${workspace}/backups/policies`]: { body: { policies: [DAILY] } },
		[`GET ${workspace}/backups/storages`]: { body: { storages: [{ id: 'st1', name: 'R2', ready: true }] } },
		...extra,
	})
}

// The workspace's default backup policy, as the Backups page keeps it.
const DAILY = {
	id: 'pol1',
	name: 'Daily',
	every: 'day',
	at: '03:00',
	at2: '',
	days: [],
	hours: 1,
	monthDay: 1,
	storageIds: ['st1'],
	isDefault: true,
}

const volumeLine = 'It keeps its data in `/app/data` (`VOLUME` in the image)'
const watch = { pattern: '1.*', line: '1.x' }

function proposal(
	name: string,
	source: unknown,
	{
		files = false,
		needPort = false,
		unread = false,
		cantMakeWhy,
		watch: watching,
		found = ['A ready image'],
		warnings,
	}: {
		files?: boolean
		needPort?: boolean
		unread?: boolean
		cantMakeWhy?: string
		watch?: typeof watch
		found?: string[]
		warnings?: string[]
	} = {},
): Reply {
	return {
		body: {
			proposal: {
				source,
				name,
				found,
				warnings,
				watch: watching,
				parts: [
					{
						name: name === 'Uptime Kuma' ? 'uptime-kuma' : 'plausible',
						kind: 'image',
						what: 'A ready image',
						port: needPort || unread ? 0 : 3001,
						memoryMb: 256,
						public: !needPort,
					},
				],
				variables: [],
				needFiles: files ? needFiles : undefined,
				needPort,
				canMake: cantMakeWhy === undefined,
				cantMakeWhy,
			},
			servers: [{ id: 's1', name: 'apps-01', spec: '1 vCPU, 2 GB', freeMb: 1024, needMb: 256, fits: true }],
			takenNames: [],
		},
	}
}

it('offers all four sources and sends From Dokploy to imports', async () => {
	api({ body: {} }, [
		{ installationId: 1, repoId: 2, fullName: 'org/app', defaultBranch: 'main', private: false },
	])
	const router = renderAt('/w1/new/app')
	const seg = within(await screen.findByRole('group', { name: 'Where its code is' }))
	for (const name of ['GitHub', 'Docker image', 'Compose', 'Dokploy']) {
		expect(seg.getByRole('button', { name })).toBeInTheDocument()
	}
	await userEvent.click(seg.getByRole('button', { name: 'Dokploy' }))
	await waitFor(() => expect(router.state.location.pathname).toBe('/w1/imports'))
})

it('looks up an image while typing and opens its proposal with registry watching on', async () => {
	const source = { kind: 'image', image }
	const calls = api(proposal('Uptime Kuma', source, { watch, found: ['A ready image', volumeLine] }))
	renderAt('/w1/new/app')
	await userEvent.click(await screen.findByRole('button', { name: 'Docker image' }))
	const box = screen.getByRole('textbox', { name: 'Image' })
	await userEvent.type(box, image)
	expect(await screen.findByText('Found on Docker Hub.')).toBeInTheDocument()
	expect(screen.getByText(/answers on port 3001/)).toBeInTheDocument()
	await userEvent.click(screen.getByRole('button', { name: 'Read it' }))
	expect(await screen.findByRole('heading', { name: 'Add Uptime Kuma' })).toBeInTheDocument()
	expect(screen.queryByRole('heading', { name: /Where it builds/ })).not.toBeInTheDocument()
	expect(screen.queryByText('Volume backups')).not.toBeInTheDocument()
	const backup = await screen.findByText('Its data is backed up')
	expect(
		within(backup.closest('li') as HTMLElement).getByText(
			`Its folders, every night at ${localTime('03:00')} your time, by the Daily policy. Change it later in Backups.`,
		),
	).toBeInTheDocument()
	const setting = screen.getByText('Deploys a new 1.x version when the image gets one')
	expect(
		within(setting.closest('li') as HTMLElement).getByRole('switch', {
			name: 'Deploys a new 1.x version when the image gets one',
		}),
	).toBeChecked()
	expect(calls.find((call) => call.path.endsWith('/apps/proposal/source'))?.body).toEqual({ source })
	await userEvent.click(screen.getByRole('button', { name: 'Change' }))
	const changed = screen.getByRole('textbox', { name: 'Image' })
	await userEvent.clear(changed)
	await userEvent.click(screen.getByRole('button', { name: 'Try louislam/uptime-kuma:1' }))
	expect(changed).toHaveValue(image)
})

it('counts lines and services, then sends all three required files with the Compose source', async () => {
	const calls = api((body) => proposal('Plausible', (body as { source: unknown }).source, { files: true }))
	renderAt('/w1/new/app')
	await userEvent.click(await screen.findByRole('button', { name: 'Compose' }))
	const box = screen.getByRole('textbox', { name: 'Compose file' })
	await userEvent.click(screen.getByRole('button', { name: "Use Plausible's file" }))
	const file = (box as HTMLTextAreaElement).value
	expect(file).toContain('image: postgres:16-alpine')
	await userEvent.clear(box)
	await userEvent.paste(file)
	expect(screen.getByText('32 lines, 3 services. Nothing runs until you choose Deploy.')).toBeInTheDocument()
	await userEvent.click(screen.getByRole('button', { name: 'Read it' }))
	expect(await screen.findByRole('heading', { name: 'Add Plausible' })).toBeInTheDocument()
	expect(screen.getByRole('heading', { name: 'Files it reads 3 to paste' })).toBeInTheDocument()
	expect(screen.getByRole('button', { name: 'logs.xml still needs pasting' })).toBeDisabled()
	expect(screen.getByText('Its images are not watched yet')).toBeInTheDocument()
	expect(screen.queryByRole('switch', { name: /new version/ })).not.toBeInTheDocument()
	for (const { path } of needFiles) {
		fireEvent.change(screen.getByRole('textbox', { name: path }), { target: { value: '<clickhouse/>\n' } })
	}
	const deploy = screen.getByRole('button', { name: 'Deploy Plausible' })
	expect(deploy).toBeEnabled()
	await userEvent.click(deploy)
	await waitFor(() =>
		expect(calls.find((call) => call.method === 'POST' && call.path.endsWith('/apps'))?.body).toMatchObject({
			source: {
				kind: 'compose',
				file,
				files: Object.fromEntries(needFiles.map(({ path }) => [path, '<clickhouse/>\n'])),
			},
		}),
	)
})

it('shows the proposal error beneath the Compose file', async () => {
	const message = 'The Compose file could not be read. Check its YAML, then try again.'
	api(apiError(422, 'invalid', message))
	renderAt('/w1/new/app')
	await userEvent.click(await screen.findByRole('button', { name: 'Compose' }))
	const box = screen.getByRole('textbox', { name: 'Compose file' })
	await userEvent.type(box, 'broken')
	await userEvent.click(screen.getByRole('button', { name: 'Read it' }))
	expect(await screen.findByText(message)).toBeInTheDocument()
	expect(box).toHaveAccessibleDescription(expect.stringContaining(message))
})

it('holds Deploy until a valid port is entered and sends it with the image part', async () => {
	const calls = api(proposal('Uptime Kuma', { kind: 'image', image }, { needPort: true }))
	renderAt('/w1/new/app')
	await userEvent.click(await screen.findByRole('button', { name: 'Docker image' }))
	await userEvent.click(screen.getByRole('button', { name: 'Try louislam/uptime-kuma:1' }))
	expect(screen.getByRole('link', { name: 'registry login' })).toHaveAttribute('href', '/w1/settings/general')
	await userEvent.click(screen.getByRole('button', { name: 'Read it' }))
	const port = await screen.findByRole('spinbutton', { name: 'Port' })
	const blocked = screen.getByRole('button', { name: 'Give its port' })
	expect(blocked).toBeDisabled()
	fireEvent.change(port, { target: { value: '65536' } })
	expect(blocked).toBeDisabled()
	fireEvent.change(port, { target: { value: '3001' } })
	await userEvent.click(screen.getByRole('button', { name: 'Deploy Uptime Kuma' }))
	await waitFor(() =>
		expect(calls.find((call) => call.method === 'POST' && call.path.endsWith('/apps'))?.body).toMatchObject({
			parts: [{ name: 'uptime-kuma', port: 3001, public: true }],
			source: { kind: 'image', image },
		}),
	)
})

it('offers images and Compose even when GitHub needs connecting', async () => {
	api({ body: {} })
	renderAt('/w1/new/app')
	expect(await screen.findByRole('link', { name: 'Connect GitHub' })).toBeInTheDocument()
	expect(screen.getByRole('button', { name: 'Docker image' })).toBeEnabled()
	expect(screen.getByRole('button', { name: 'Compose' })).toBeEnabled()
})

/** Reads the image, then presses Deploy; resolves to the body of the create call. */
async function deployImage(calls: ReturnType<typeof api>, turnOff: boolean) {
	renderAt('/w1/new/app')
	await userEvent.click(await screen.findByRole('button', { name: 'Docker image' }))
	await userEvent.click(screen.getByRole('button', { name: 'Try louislam/uptime-kuma:1' }))
	await userEvent.click(screen.getByRole('button', { name: 'Read it' }))
	const toggle = await screen.findByRole('switch', {
		name: 'Deploys a new 1.x version when the image gets one',
	})
	expect(screen.getByText('Deploys a new 1.x version when the image gets one')).toBeInTheDocument()
	if (turnOff) {
		await userEvent.click(toggle)
		expect(toggle).not.toBeChecked()
	}
	await userEvent.click(screen.getByRole('button', { name: 'Deploy Uptime Kuma' }))
	await waitFor(() => expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/apps'))).toBe(true))
	return calls.find((c) => c.method === 'POST' && c.path.endsWith('/apps'))?.body as Record<string, unknown>
}

it('sends nothing about watching while the switch stays on', async () => {
	const calls = api(proposal('Uptime Kuma', { kind: 'image', image }, { watch }))
	const body = await deployImage(calls, false)
	expect(body).not.toHaveProperty('watch')
})

it('sends watch: false once the switch is turned off', async () => {
	const calls = api(proposal('Uptime Kuma', { kind: 'image', image }, { watch }))
	const body = await deployImage(calls, true)
	expect(body).toMatchObject({ watch: false, source: { kind: 'image', image } })
})

it('says a tag that names no version is not followed, and says no backup for an image with no folders', async () => {
	api(proposal('Uptime Kuma', { kind: 'image', image }))
	renderAt('/w1/new/app')
	await userEvent.click(await screen.findByRole('button', { name: 'Docker image' }))
	await userEvent.click(screen.getByRole('button', { name: 'Try louislam/uptime-kuma:1' }))
	await userEvent.click(screen.getByRole('button', { name: 'Read it' }))
	const line = await screen.findByText('Does not follow new versions')
	expect(within(line.closest('li') as HTMLElement).getByText('Off')).toBeInTheDocument()
	expect(screen.queryByRole('switch', { name: /new version/ })).not.toBeInTheDocument()
	expect(screen.getByText('No backup')).toBeInTheDocument()
})

it('an image that names no port is not said to have failed: it asks for the port', async () => {
	api(proposal('Uptime Kuma', { kind: 'image', image }), [], {
		[`GET ${workspace}/images/port?image=${encodeURIComponent(image)}`]: {
			body: {
				found: false,
				port: 3000,
				note: 'The image does not say which port it listens on, so 3000 is proposed. Change it if its documentation says otherwise.',
			},
		},
	})
	renderAt('/w1/new/app')
	await userEvent.click(await screen.findByRole('button', { name: 'Docker image' }))
	await userEvent.click(screen.getByRole('button', { name: 'Try louislam/uptime-kuma:1' }))
	const look = await screen.findByRole('status')
	await waitFor(() => expect(look).toHaveTextContent('give the port it answers on'))
	expect(look).not.toHaveTextContent('can read its registry')
})

it('the registry could not be read: a warning is shown, there is no port box, and Deploy is held', async () => {
	const unread =
		'Docker Hub is limiting how often Stackstead may read it right now. Wait a few minutes, or save a login for it in Settings, Integrations, which lifts the limit. Try again in a few minutes.'
	const cantMakeWhy =
		'Docker Hub is limiting how often Stackstead may read it right now, so nothing was made. Try again in a few minutes.'
	const looked = proposal(
		'Uptime Kuma',
		{ kind: 'image', image },
		{ warnings: [unread], unread: true, cantMakeWhy },
	)
	api(looked, [], {
		[`GET ${workspace}/images/port?image=${encodeURIComponent(image)}`]: {
			body: {
				found: false,
				port: 3000,
				note: 'Its port could not be read from the registry, so 3000 is proposed.',
				unread: true,
			},
		},
	})
	renderAt('/w1/new/app')
	await userEvent.click(await screen.findByRole('button', { name: 'Docker image' }))
	await userEvent.click(screen.getByRole('button', { name: 'Try louislam/uptime-kuma:1' }))
	const look = await screen.findByRole('status')
	await waitFor(() =>
		expect(look).toHaveTextContent('the app can be added only while Stackstead can read its registry'),
	)
	expect(look).not.toHaveTextContent('give its port')
	await userEvent.click(screen.getByRole('button', { name: 'Read it' }))
	expect(await screen.findByText(unread)).toBeInTheDocument()
	expect(screen.queryByRole('spinbutton', { name: 'Port' })).not.toBeInTheDocument()
	expect(screen.getByRole('button', { name: 'Nothing can be made from it yet' })).toBeDisabled()
	expect(screen.getByText(cantMakeWhy)).toBeInTheDocument()
})

// #1932: the backup line says what the workspace's default policy really
// does: nothing when there is no default policy, or no storage it can use.
it('says no backup when the workspace has no default policy, or it has no storage that works', async () => {
	for (const [policies, storages, title, note] of [
		[[], [], 'Not backed up', /no default backup policy/],
		[
			[DAILY],
			[{ id: 'st1', name: 'R2', ready: false }],
			'Not backed up yet',
			/Daily has no storage that passed its test/,
		],
	] as const) {
		api(proposal('Uptime Kuma', { kind: 'image', image }, { found: ['A ready image', volumeLine] }), [], {
			[`GET ${workspace}/backups/policies`]: { body: { policies } },
			[`GET ${workspace}/backups/storages`]: { body: { storages } },
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: 'Docker image' }))
		await userEvent.click(screen.getByRole('button', { name: 'Try louislam/uptime-kuma:1' }))
		await userEvent.click(screen.getByRole('button', { name: 'Read it' }))
		const line = await screen.findByText(title)
		expect(within(line.closest('li') as HTMLElement).getByText(note)).toBeInTheDocument()
		expect(screen.queryByText(/backed up every night/)).not.toBeInTheDocument()
		cleanup()
	}
})
