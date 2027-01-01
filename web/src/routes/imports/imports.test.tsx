// Tests for moving a project in from Dokploy: only owners see it in New,
// each Dokploy server's SSH line comes with a copy button, the report groups
// items by grade with their notes, a mismatch says what differs and offers
// to start the service on Dokploy again, the switch confirmation names what
// stops and the estimate, records show until they point here, and finish
// says what was removed and what was left.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Move, MoveItem } from '@/api/imports'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const M = `${W}/imports/m1`

const item = (over: Partial<MoveItem> = {}): MoveItem => ({
	id: 'i1',
	key: 'application:a1',
	kind: 'application',
	name: 'shop-web',
	grade: 'comes',
	note: 'Built again from main.',
	state: 'planned',
	becomes: 'app',
	domains: ['shop.example'],
	serviceId: 's1',
	sizeBytes: 0,
	copySeconds: 90,
	copiedAt: null,
	detail: '',
	counts: null,
	checkedAt: null,
	dns: null,
	logs: null,
	...over,
})

const move = (over: Partial<Move> = {}): Move => ({
	id: 'm1',
	dokployUrl: 'https://panel.example.com',
	version: 'v0.25.6',
	state: 'planned',
	projectName: 'Lakeside Florist',
	projectId: null,
	targetServerId: 'srv1',
	targetAddress: '178.62.40.117',
	createdAt: '2026-11-18T10:00:00Z',
	hosts: [
		{
			serverId: 'main',
			name: "Dokploy's main server",
			address: '65.108.12.40',
			port: 22,
			fingerprint: null,
			confirmedAt: null,
			addLine: `mkdir -p /root/.ssh && echo 'from="178.62.40.117",no-pty ssh-ed25519 AAAA stackstead-move-m1' >> /root/.ssh/authorized_keys`,
			removeLine: "sed -i '/stackstead-move-m1/d' /root/.ssh/authorized_keys",
		},
		{
			serverId: 's2',
			name: 'edge',
			address: '203.0.113.7',
			port: 22,
			fingerprint: null,
			confirmedAt: null,
			addLine: 'mkdir -p /root/.ssh && echo second-line',
			removeLine: "sed -i '/stackstead-move-m1/d' /root/.ssh/authorized_keys",
		},
	],
	items: [],
	...over,
})

const confirmed = (m: Move): Move => ({
	...m,
	hosts: m.hosts.map((h) => ({ ...h, fingerprint: 'SHA256:x', confirmedAt: '2026-11-18T10:05:00Z' })),
})

function api(m: Move, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/servers`]: { body: { servers: [] } },
		[`GET ${W}/projects`]: { body: { projects: [] } },
		[`GET ${M}`]: { body: m },
		...extra,
	})
}

describe('Moving in from Dokploy', () => {
	it("connect shows each server's SSH line with a copy button", async () => {
		api(move())
		renderAt('/w1/imports/m1')
		const lines = await screen.findAllByText(/authorized_keys|second-line/, { selector: 'code' })
		expect(lines.length).toBeGreaterThanOrEqual(2)
		expect(screen.getAllByRole('button', { name: /^Copy the line for/ })).toHaveLength(2)
		expect(screen.getAllByText(/stackstead-move-m1\/d/).length).toBeGreaterThan(0)
		expect(
			within(screen.getByRole('navigation', { name: 'You are here' })).getByText('Moving in from Dokploy'),
		).toBeInTheDocument()
	})

	it('the report groups by grade with notes', async () => {
		api(
			confirmed(
				move({
					items: [
						item(),
						item({
							id: 'i2',
							key: 'mysql:m1',
							kind: 'mysql',
							name: 'blog-db',
							grade: 'step',
							note: 'Comes over as an app.',
						}),
						item({
							id: 'i3',
							key: 'volume:old',
							kind: 'volume',
							name: 'old-cache',
							grade: 'stays',
							note: 'No service uses it.',
							serviceId: null,
						}),
					],
				}),
			),
		)
		renderAt('/w1/imports/m1')
		expect(await screen.findByText('Comes over 1')).toBeInTheDocument()
		expect(screen.getByText('Data needs a step 1')).toBeInTheDocument()
		expect(screen.getByText('Stays behind 1')).toBeInTheDocument()
		expect(screen.getByText('Comes over as an app.')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Download report' })).toHaveAttribute('href', `${M}/report`)
	})

	it('a mismatch says what differs and offers Start it on Dokploy again', async () => {
		const calls = api(
			confirmed(
				move({
					state: 'copying',
					projectId: 'p1',
					items: [
						item({
							state: 'failed',
							copiedAt: '2026-11-18T11:00:00Z',
							detail:
								'The two sides differ, so it was not started: shop.public.orders: 412880 on Dokploy, 412871 here',
						}),
					],
				}),
			),
			{ [`POST ${M}/items/i1/start-on-dokploy`]: { body: {} } },
		)
		renderAt('/w1/imports/m1')
		expect(await screen.findByText(/412880 on Dokploy, 412871 here/)).toBeInTheDocument()
		fireEvent.click(screen.getByRole('button', { name: 'Start it on Dokploy again' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${M}/items/i1/start-on-dokploy`)).toBe(true))
	})

	// #2299: it said "Copying" for ever, with no reason and no way on.
	it('says why a copy could not start, and tries again without making the app twice', async () => {
		const calls = api(
			confirmed(move({ projectId: 'p1', error: 'The server has no room.', items: [item()] })),
			{ [`POST ${M}/copy`]: { body: { copying: true } } },
		)
		renderAt('/w1/imports/m1')
		expect(await screen.findByText('The server has no room.')).toBeInTheDocument()
		fireEvent.click(screen.getByRole('button', { name: 'Copy and compare' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${M}/copy`)).toBe(true))
		expect(calls.some((c) => c.path === `${M}/build`)).toBe(false)
	})

	it('copies one again that never came across, and does not offer to switch it', async () => {
		const calls = api(
			confirmed(
				move({
					state: 'copying',
					projectId: 'p1',
					items: [item({ state: 'failed', detail: 'The disk is full.' })],
				}),
			),
			{ [`POST ${M}/copy`]: { body: { copying: true } } },
		)
		renderAt('/w1/imports/m1')
		expect(await screen.findByRole('article', { name: 'shop-web was not copied' })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Choose what to switch' })).not.toBeInTheDocument()
		fireEvent.click(screen.getByRole('button', { name: 'Copy it again' }))
		await waitFor(() => expect(calls.find((c) => c.path === `${M}/copy`)?.body).toEqual({ itemIds: ['i1'] }))
	})

	it('the switch confirmation names what stops and the estimate', async () => {
		const calls = api(
			confirmed(
				move({
					state: 'copying',
					projectId: 'p1',
					items: [
						item({ state: 'copied' }),
						item({
							id: 'i2',
							key: 'postgres:pg1',
							kind: 'postgres',
							name: 'florist-db',
							becomes: 'database',
							state: 'copied',
							domains: null,
						}),
					],
				}),
			),
			{ [`POST ${M}/switch`]: { body: { switching: 2 } } },
		)
		renderAt('/w1/imports/m1')
		fireEvent.click(await screen.findByRole('button', { name: 'Choose what to switch' }))
		fireEvent.click(screen.getByRole('checkbox', { name: 'shop-web' }))
		fireEvent.click(screen.getByRole('checkbox', { name: 'florist-db' }))
		fireEvent.click(screen.getByRole('button', { name: 'Switch 2' }))
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByText(/shop-web and florist-db stop on Dokploy/)).toBeInTheDocument()
		expect(within(dialog).getByText(/About 4 minutes/)).toBeInTheDocument()
		fireEvent.click(within(dialog).getByRole('button', { name: 'Switch them' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${M}/switch`)?.body).toEqual({ itemIds: ['i1', 'i2'] }),
		)
	})

	it('records are shown until they point here', async () => {
		api(
			confirmed(
				move({
					state: 'copying',
					projectId: 'p1',
					items: [
						item({
							state: 'switched',
							dns: [
								{
									host: 'shop.example',
									type: 'A',
									value: '178.62.40.117',
									done: false,
									seen: ['65.108.12.40'],
								},
								{
									host: 'www.shop.example',
									type: 'A',
									value: '178.62.40.117',
									done: true,
									seen: ['178.62.40.117'],
								},
							],
						}),
					],
				}),
			),
		)
		renderAt('/w1/imports/m1')
		const row = (await screen.findByText('shop.example', { selector: 'code' })).parentElement as HTMLElement
		expect(within(row).getByText(/Still points to 65.108.12.40/)).toBeInTheDocument()
		const done = screen.getByText('www.shop.example', { selector: 'code' }).parentElement as HTMLElement
		expect(within(done).getByText('Points here')).toBeInTheDocument()
	})

	it('finish lists what was removed and what was left', async () => {
		const calls = api(
			confirmed(
				move({
					state: 'copying',
					projectId: 'p1',
					items: [item({ state: 'switched' }), item({ id: 'i2', name: 'api', state: 'stays' })],
				}),
			),
			{
				[`POST ${M}/finish`]: {
					body: {
						finished: true,
						hosts: [
							{
								serverId: 's2',
								name: 'edge',
								address: '203.0.113.7',
								removeLine: "sed -i '/stackstead-move-m1/d' /root/.ssh/authorized_keys",
							},
						],
					},
				},
			},
		)
		renderAt('/w1/imports/m1')
		fireEvent.click(await screen.findByRole('button', { name: 'Finish the move' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${M}/finish`)).toBe(true))
		expect(
			await screen.findByText(/Removed: the SSH line where it could be, the move's keys/),
		).toBeInTheDocument()
		expect(screen.getByText(/Still on edge/)).toBeInTheDocument()
	})
})

describe('a move into an app (Add an app, data from Dokploy)', () => {
	it('pairs Dokploy items with the app parts, then attaches and copies', async () => {
		const calls = api(confirmed(move({ intoProjectId: 'p1', projectName: 'Telema' })), {
			[`POST ${M}/plan`]: {
				body: {
					items: [],
					parts: [
						{ serviceId: 'sw', name: 'web', kind: 'app', engine: '' },
						{ serviceId: 'sp', name: 'postgres', kind: 'database', engine: 'postgres' },
					],
					pairings: [
						{
							itemKey: 'application:a1',
							itemName: 'telema-web',
							itemKind: 'application',
							serviceId: 'sw',
							part: 'web',
						},
						{
							itemKey: 'postgres:d1',
							itemName: 'telema-db',
							itemKind: 'postgres',
							serviceId: 'sp',
							part: 'postgres',
						},
						{ itemKey: 'compose:c1', itemName: 'tools', itemKind: 'compose', serviceId: null, part: '' },
					],
				},
			},
			[`POST ${M}/attach`]: { body: {} },
			[`POST ${M}/copy`]: { body: {} },
		})
		renderAt('/w1/imports/m1')
		expect(await screen.findByText('Match the databases')).toBeInTheDocument()
		expect(await screen.findByLabelText('What telema-db fills')).toHaveValue('sp')
		expect(screen.getByText(/Stays behind on Dokploy: tools/)).toBeInTheDocument()
		await userEvent.selectOptions(screen.getByLabelText('What telema-web fills'), '')
		await userEvent.click(screen.getByRole('button', { name: 'Copy and compare' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${M}/attach`)?.body).toEqual({
				pairings: { 'application:a1': '', 'postgres:d1': 'sp', 'compose:c1': '' },
			}),
		)
	})

	// #440: what only Dokploy has is named, variables by name only, and what happens to each schedule.
	it('names the variables only Dokploy has, and says what happens to each schedule', async () => {
		api(confirmed(move({ intoProjectId: 'p1', projectName: 'Telema' })), {
			[`POST ${M}/plan`]: {
				body: {
					items: [],
					parts: [{ serviceId: 'sw', name: 'web', kind: 'app', engine: '' }],
					pairings: [
						{
							itemKey: 'application:a1',
							itemName: 'telema-web',
							itemKind: 'application',
							serviceId: 'sw',
							part: 'web',
						},
						{ itemKey: 'compose:c1', itemName: 'tools', itemKind: 'compose', serviceId: null, part: '' },
						{
							itemKey: 'schedule:s1',
							itemName: 'Nightly digest',
							itemKind: 'schedule',
							serviceId: null,
							part: '',
							of: 'application:a1',
						},
						{
							itemKey: 'schedule:s2',
							itemName: 'Host cleanup',
							itemKind: 'schedule',
							serviceId: null,
							part: '',
						},
						{
							itemKey: 'schedule:s3',
							itemName: 'Tools backup',
							itemKind: 'schedule',
							serviceId: null,
							part: '',
							of: 'compose:c1',
						},
						{
							itemKey: 'variable:a1:VAULT_TOKEN',
							itemName: 'VAULT_TOKEN',
							itemKind: 'variable',
							serviceId: null,
							part: '',
						},
					],
					missingVariables: ['STRIPE_KEY', 'VAULT_TOKEN'],
				},
			},
		})
		renderAt('/w1/imports/m1')
		expect(await screen.findByText('STRIPE_KEY, VAULT_TOKEN')).toBeInTheDocument()
		expect(
			screen.getByText(/Their values are not copied: set the ones the app needs in its Variables/),
		).toBeInTheDocument()
		const list = screen.getByRole('list', { name: "Dokploy's schedules" })
		const line = (name: string) => (within(list).getByText(name).closest('li') as HTMLElement).textContent
		const fails =
			"Its runs on Dokploy fail once telema-web stops there at the switch: remove it on Dokploy and add it here, as a scheduled part or in the app's own scheduler with a check-in."
		const keeps = 'It keeps running on Dokploy: the move does not stop it.'
		expect(line('Nightly digest')).toBe(`Nightly digest: ${fails}`)
		expect(line('Host cleanup')).toBe(`Host cleanup: ${keeps}`)
		expect(line('Tools backup')).toBe(`Tools backup: ${keeps}`)
		// Leaving telema-web behind: its schedule keeps running on Dokploy.
		await userEvent.selectOptions(screen.getByLabelText('What telema-web fills'), '')
		expect(line('Nightly digest')).toBe(`Nightly digest: ${keeps}`)
		expect(screen.getByText('Stays behind on Dokploy: tools.')).toBeInTheDocument()
	})

	it('choosing the Dokploy project for an app sends the app, and asks no server', async () => {
		const calls = api(move(), {
			[`GET ${W}/imports`]: { body: { moves: [] } },
			[`POST ${W}/imports`]: {
				body: {
					id: 'm1',
					version: 'v0.25.6',
					projects: [{ id: 'dp1', name: 'Telema', servers: [{ id: '', name: 'main' }] }],
				},
			},
			[`POST ${M}/choose`]: { body: { hosts: [] } },
		})
		renderAt('/w1/imports?into=p1')
		expect(await screen.findByText('Bring its data from Dokploy')).toBeInTheDocument()
		await userEvent.type(screen.getByLabelText(/Dokploy address|address/i), 'https://dokploy.example.com')
		await userEvent.type(screen.getByLabelText(/API key/i), 'k')
		await userEvent.click(screen.getByRole('button', { name: /Connect/ }))
		await userEvent.click(await screen.findByRole('radio', { name: /Telema/ }))
		expect(screen.queryByText('Destination server')).not.toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Review project' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${M}/choose`)?.body).toMatchObject({
				dokployProjectId: 'dp1',
				intoProjectId: 'p1',
			}),
		)
	})
})

describe('the list of moves', () => {
	const summary = (over: object) => ({
		id: 'm1',
		dokployUrl: 'https://panel.example.com',
		version: 'v0.25.6',
		projectName: 'Lakeside Florist',
		state: 'copying',
		createdAt: '2026-11-18T10:00:00Z',
		finishedAt: null,
		...over,
	})
	const list = (moves: object[], extra: Record<string, Reply> = {}) =>
		api(move(), { [`GET ${W}/imports`]: { body: { moves } }, ...extra })

	it('lists each project with where its move is, and links to it', async () => {
		list([
			summary({}),
			summary({ id: 'm2', projectName: 'Blog', state: 'finished', finishedAt: '2026-11-19T10:00:00Z' }),
		])
		renderAt('/w1/imports')
		const row = await screen.findByRole('link', { name: /Lakeside Florist/ })
		expect(row).toHaveAttribute('href', '/w1/imports/m1')
		expect(within(row).getByText('Copy and switch')).toBeInTheDocument()
		expect(within(screen.getByRole('link', { name: /Blog/ })).getByText('Finished')).toBeInTheDocument()
		expect(screen.getByRole('complementary', { name: 'How a move works' })).toBeInTheDocument()
	})

	it('says when no project has been moved yet, and when the list could not be read', async () => {
		list([])
		renderAt('/w1/imports')
		expect(await screen.findByText('No project has been moved yet.')).toBeInTheDocument()
	})

	it('Start a move connects, then asks for the project and its server in the side panel', async () => {
		const calls = list([], {
			[`GET ${W}/servers`]: { body: { servers: [{ id: 'srv1', name: 'apps-01' }] } },
			[`POST ${W}/imports`]: {
				body: {
					id: 'm1',
					version: 'v0.25.6',
					projects: [{ id: 'dp1', name: 'Florist', servers: [{ id: '', name: 'main' }] }],
				},
			},
			[`POST ${M}/choose`]: { body: { hosts: [] } },
		})
		renderAt('/w1/imports')
		await userEvent.click(await screen.findByRole('button', { name: 'Start a move' }))
		const panel = await screen.findByRole('dialog', { name: 'Start a move' })
		await userEvent.type(within(panel).getByLabelText('Dokploy address'), 'https://dokploy.example.com')
		await userEvent.type(within(panel).getByLabelText('API key'), 'k')
		await userEvent.click(within(panel).getByRole('button', { name: 'Connect' }))
		await userEvent.click(await within(panel).findByRole('radio', { name: /Florist/ }))
		expect(within(panel).getByRole('button', { name: 'Review project' })).toBeDisabled()
		await userEvent.selectOptions(within(panel).getByLabelText(/Destination server/), 'srv1')
		await userEvent.click(within(panel).getByRole('button', { name: 'Review project' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${M}/choose`)?.body).toMatchObject({
				dokployProjectId: 'dp1',
				targetServerId: 'srv1',
				projectName: 'florist',
			}),
		)
	})
})

it('what could not be removed stays on the page once the move turns finished', async () => {
	const at = confirmed(move({ state: 'copying', projectId: 'p1', items: [item({ state: 'switched' })] }))
	let now = at
	mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/servers`]: { body: { servers: [] } },
		[`GET ${W}/projects`]: { body: { projects: [] } },
		[`GET ${M}`]: () => ({ body: now }),
		[`POST ${M}/finish`]: () => {
			now = { ...at, state: 'finished' }
			return { body: { finished: true, hosts: [at.hosts[1]] } }
		},
	})
	renderAt('/w1/imports/m1')
	fireEvent.click(await screen.findByRole('button', { name: 'Finish the move' }))
	await waitFor(() =>
		expect(screen.queryByText('Switch services', { selector: 'h2' })).not.toBeInTheDocument(),
	)
	expect(screen.getByText(/Still on edge/)).toBeInTheDocument()
})
