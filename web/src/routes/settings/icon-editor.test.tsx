// Choosing an icon (#2162): what is saved, what shows it, and who may change it.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { SavedIcon } from '@/api/icons'
import { COLOURS, LIBRARY } from '@/components/mark-library'
import { squarePng } from '@/routes/settings/IconEditor'
import { ME, mockApi, renderAt } from '@/test/app'

const W = '/api/v1/workspaces/w1'

function api(role: string, icons: () => Partial<SavedIcon>[]) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role }] } },
		[`GET ${W}/settings`]: { body: { name: ME.workspaces[0].name, appDomain: '' } },
		[`GET ${W}/icons`]: () => ({ body: { icons: icons() } }),
		[`PUT ${W}/icons`]: { body: { ok: true } },
	})
}

const logo = async () => (await screen.findByRole('button', { name: /^Workspace: / })) as HTMLElement

describe('Icons', () => {
	afterEach(() => vi.unstubAllGlobals())

	it('saves initials on a colour as the workspace’s logo, and shows them in the top bar', async () => {
		let saved: Partial<SavedIcon>[] = []
		const calls = api('owner', () => saved)
		renderAt('/w1/settings/general')
		await userEvent.click(await screen.findByRole('button', { name: 'Change: Workspace logo' }))
		const panel = await screen.findByRole('dialog', { name: 'Workspace logo' })
		await userEvent.click(within(panel).getByRole('button', { name: 'Initials' }))
		const field = within(panel).getByLabelText('Initials')
		await userEvent.clear(field)
		expect(within(panel).getByRole('button', { name: 'Save' })).toBeDisabled()
		await userEvent.type(field, 'k9')
		await userEvent.click(within(panel).getByRole('button', { name: 'Teal' }))
		saved = [{ kind: 'workspace', mode: 'initials', letters: 'K9', color: 6 }]
		await userEvent.click(within(panel).getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
		expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ mode: 'initials', letters: 'K9', color: 6 })
		await waitFor(async () => expect((await logo()).querySelector('[data-icon]')).toHaveTextContent('K9'))
	})

	it('goes back to automatic, and Cancel saves nothing', async () => {
		const calls = api('admin', () => [{ kind: 'workspace', mode: 'library', glyph: 'cloud', color: 0 }])
		renderAt('/w1/settings/general')
		await waitFor(async () => expect((await logo()).querySelector('[data-icon="library"]')).toBeTruthy())
		const change = screen.getByRole('button', { name: 'Change: Workspace logo' })
		await userEvent.click(change)
		let panel = await screen.findByRole('dialog', { name: 'Workspace logo' })
		expect(within(panel).getByRole('button', { name: 'Cloud' })).toHaveAttribute('aria-pressed', 'true')
		await userEvent.click(within(panel).getByRole('button', { name: 'Launch' }))
		await userEvent.click(within(panel).getByRole('button', { name: 'Cancel' }))
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
		expect(calls.some((c) => c.method === 'PUT')).toBe(false)
		await userEvent.click(change)
		panel = await screen.findByRole('dialog', { name: 'Workspace logo' })
		// The draft left behind is gone.
		expect(within(panel).getByRole('button', { name: 'Cloud' })).toHaveAttribute('aria-pressed', 'true')
		await userEvent.click(within(panel).getByRole('button', { name: 'Automatic' }))
		await userEvent.click(within(panel).getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ mode: 'auto' }))
	})

	it('says why a file cannot be used, and keeps Save off', async () => {
		api('owner', () => [])
		renderAt('/w1/settings/general')
		await userEvent.click(await screen.findByRole('button', { name: 'Change: Workspace logo' }))
		const panel = await screen.findByRole('dialog', { name: 'Workspace logo' })
		await userEvent.click(within(panel).getByRole('button', { name: 'Upload' }))
		await userEvent.upload(
			within(panel).getByLabelText('Choose an image'),
			new File(['x'.repeat(2 * 1024 * 1024 + 1)], 'big.png', { type: 'image/png' }),
		)
		expect(await within(panel).findByRole('alert')).toHaveTextContent(/up to 2 MB/)
		expect(within(panel).getByRole('button', { name: 'Save' })).toBeDisabled()
		await expect(squarePng(new File(['x'], 'page.html'))).rejects.toThrow(/could not be used/)
	})

	it('offers no change to a developer', async () => {
		api('developer', () => [])
		renderAt('/w1/settings/general')
		expect(await screen.findByText('Workspace logo')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Change: Workspace logo' })).not.toBeInTheDocument()
	})

	it('has the colours and the icons the server accepts', () => {
		expect(COLOURS).toHaveLength(8)
		expect(Object.keys(LIBRARY).sort()).toEqual(
			'box chart clickhouse cloud cpu database docker files github globe laravel layers postgres redis rocket server terminal valkey wordpress zap'.split(
				' ',
			),
		)
	})
})
