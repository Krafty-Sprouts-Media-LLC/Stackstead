// Settings, AI assistant (redesign/v3/ai-settings-2.html): off by default
// with what turning it on means, a key and a cap to turn it on, the key
// written once and never shown, spending marked "at least" when a price is
// unknown, members reading it without changing it, and the installation
// switch.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string) => ({ ...ME, workspaces: [{ ...ME.workspaces[0], role }] })

const settings = (over: object = {}) => ({
	on: false,
	provider: '',
	model: '',
	capCents: 2000,
	keySet: false,
	installationOn: true,
	spentMicros: 0,
	allKnown: true,
	models: {
		anthropic: ['claude-sonnet-5-5', 'claude-haiku-5-5', 'claude-opus-5-5'],
		openrouter: ['anthropic/claude-sonnet-5.5', 'anthropic/claude-haiku-5.5', 'anthropic/claude-opus-5.5'],
	},
	canChange: true,
	...over,
})

const on = {
	on: true,
	provider: 'anthropic',
	model: 'claude-sonnet-5-5',
	keySet: true,
	spentMicros: 3_400_000,
}

function api(s: object, role = 'owner', extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/assistant/settings`]: { body: s },
		[`PUT ${W}/assistant/settings`]: (b) => ({ body: b }),
		...extra,
	})
}

const put = (calls: ReturnType<typeof api>) =>
	calls.find((c) => c.method === 'PUT' && c.path === `${W}/assistant/settings`)

describe('AI assistant settings', () => {
	it('off by default explains what turning on means', async () => {
		api(settings())
		renderAt('/w/w1/settings/ai-assistant')
		expect(await screen.findByRole('heading', { name: 'AI assistant' })).toBeInTheDocument()
		expect(
			await screen.findByText(
				/The assistant is off\. Turning it on lets members ask about what they can see/,
			),
		).toBeInTheDocument()
		expect(screen.getByText('What goes to the AI provider')).toBeInTheDocument()
		expect(screen.getByText('Secret values of variables and databases')).toBeInTheDocument()
	})

	it('turning on needs a key and a cap', async () => {
		const calls = api(settings())
		renderAt('/w/w1/settings/ai-assistant')
		const form = await screen.findByRole('form', { name: 'Provider and key' })
		const cap = within(form).getByLabelText('Monthly cap, US dollars')
		await userEvent.clear(cap)
		await userEvent.click(within(form).getByRole('button', { name: 'Save and turn on' }))
		expect(await within(form).findByText('Paste a key to turn the assistant on.')).toBeInTheDocument()
		await userEvent.type(within(form).getByLabelText('Key'), 'sk-ant-new-key')
		await userEvent.click(within(form).getByRole('button', { name: 'Save and turn on' }))
		expect(await within(form).findByText('Set a monthly cap of at least $0.01.')).toBeInTheDocument()
		expect(put(calls)).toBeUndefined()
		await userEvent.type(cap, '15')
		await userEvent.click(within(form).getByRole('button', { name: 'Save and turn on' }))
		await waitFor(() =>
			expect(put(calls)?.body).toEqual({
				on: true,
				provider: 'anthropic',
				model: 'claude-sonnet-5-5',
				key: 'sk-ant-new-key',
				capCents: 1500,
			}),
		)
	})

	it('the key is written once and never shown', async () => {
		const calls = api(settings(on))
		renderAt('/w/w1/settings/ai-assistant')
		const form = await screen.findByRole('form', { name: 'Provider and key' })
		const key = within(form).getByLabelText('Key') as HTMLInputElement
		expect(key.value).toBe('')
		expect(key.placeholder).toMatch(/Saved\. Paste a new key to replace it/)
		await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(put(calls)?.body).toEqual({
				on: true,
				provider: 'anthropic',
				model: 'claude-sonnet-5-5',
				capCents: 2000,
			}),
		)
	})

	// Acceptance step 5 sets the cap below a small month's spend.
	it('a cap under $1 can be set', async () => {
		const calls = api(settings(on))
		renderAt('/w/w1/settings/ai-assistant')
		const form = await screen.findByRole('form', { name: 'Provider and key' })
		const cap = within(form).getByLabelText('Monthly cap, US dollars')
		await userEvent.clear(cap)
		await userEvent.type(cap, '0.05')
		await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
		await waitFor(() => expect((put(calls)?.body as { capCents: number })?.capCents).toBe(5))
	})

	it('spend shows at least when a price is unknown', async () => {
		api(settings({ ...on, allKnown: false }))
		renderAt('/w/w1/settings/ai-assistant')
		expect(await screen.findByText('at least $3.40 of $20.00')).toBeInTheDocument()
	})

	it('members see it but cannot change it', async () => {
		api(settings({ ...on, canChange: false }), 'developer')
		renderAt('/w/w1/settings/ai-assistant')
		expect(
			await screen.findByText(
				/Anthropic, Claude Sonnet 5\.5, \$3\.40 of \$20\.00 this month\. Only owners and admins change this\./,
			),
		).toBeInTheDocument()
		expect(screen.queryByRole('form', { name: 'Provider and key' })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Turn off' })).not.toBeInTheDocument()
	})

	it('the installation switch', async () => {
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: as('owner') },
			[`GET ${W}/assistant/settings`]: { body: settings(on) },
			'PUT /api/v1/platform/assistant': { body: { enabled: false } },
		})
		renderAt('/w/w1/settings/installation')
		const panel = (await screen.findByText('The AI assistant on this installation')).closest(
			'[data-slot="card"]',
		) as HTMLElement
		await userEvent.click(within(panel).getByRole('switch', { name: 'The assistant on this installation' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path === '/api/v1/platform/assistant')?.body).toEqual({
				enabled: false,
			}),
		)
	})
})
