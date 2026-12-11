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

/** The assistant's lines: Settings, Assistant. */
const section = () => renderAt('/w1/settings/assistant')

/** The provider form, opened from its line. */
async function providerForm(word: 'Choose' | 'Change') {
	section()
	const group = await screen.findByRole('region', { name: 'Assistant' })
	await userEvent.click(await within(group).findByRole('button', { name: `${word}: Provider` }))
	return screen.findByRole('form', { name: 'Provider and key' })
}

describe('AI assistant settings', () => {
	it('shows what goes to the provider on the page and keeps the dialog focused on setup', async () => {
		api(settings())
		section()
		// With no key yet it cannot be turned on: no switch, and the provider to choose first.
		expect(await screen.findByText('What goes to the AI provider')).toBeInTheDocument()
		expect(screen.getByText('Secret values of variables and databases')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Choose: Provider' }))
		const dialog = await screen.findByRole('dialog', { name: "The assistant's provider" })
		expect(within(dialog).getByRole('heading', { name: "The assistant's provider" })).toBeVisible()
		expect(within(dialog).queryByText('What goes to the AI provider')).not.toBeInTheDocument()
		expect(within(dialog).getByLabelText('Key')).toHaveAttribute('data-1p-ignore', 'true')
	})

	it('says the installation is off with a short value and the reason as a note (#1808)', async () => {
		api(settings({ installationOn: false }))
		section()
		const row = (await screen.findByText('For this installation')).closest('[data-line]') as HTMLElement
		expect(within(row).getByText('Off')).toBeInTheDocument()
		expect(
			screen.getByText('An instance admin turned the assistant off for every workspace.'),
		).toBeInTheDocument()
	})

	it('turning on needs a key and a cap', async () => {
		const calls = api(settings())
		const form = await providerForm('Choose')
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
		const form = await providerForm('Change')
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
		const form = await providerForm('Change')
		const cap = within(form).getByLabelText('Monthly cap, US dollars')
		await userEvent.clear(cap)
		await userEvent.type(cap, '0.05')
		await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
		await waitFor(() => expect((put(calls)?.body as { capCents: number })?.capCents).toBe(5))
	})

	it('spend shows at least when a price is unknown', async () => {
		api(settings({ ...on, allKnown: false }))
		section()
		expect(await screen.findByText('at least $3.40 of $20.00')).toBeInTheDocument()
	})

	it('members see it but cannot change it', async () => {
		api(settings({ ...on, canChange: false }), 'developer')
		section()
		expect(await screen.findByText('$3.40 of $20.00')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Change: Provider' })).not.toBeInTheDocument()
		// What they may not change is shown as words, not as a control.
		expect(screen.queryByRole('switch', { name: 'The assistant' })).not.toBeInTheDocument()
	})

	it('the installation switch', async () => {
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: as('owner') },
			[`GET ${W}/assistant/settings`]: { body: settings(on) },
			'PUT /api/v1/platform/assistant': { body: { enabled: false } },
		})
		renderAt('/w1/control/settings?sec=ai')
		const panel = await screen.findByRole('region', { name: 'AI for the installation' })
		await userEvent.click(within(panel).getByRole('switch', { name: 'The assistant on this installation' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path === '/api/v1/platform/assistant')?.body).toEqual({
				enabled: false,
			}),
		)
	})
})
