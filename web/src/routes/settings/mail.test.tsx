// Settings, Mail (Phase 10): the lines of the drawing in order, the records
// only checked (no button adds one), DKIM without a selector "not checked",
// the separate key for apps, and a test that says which port answered.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'
import { recordsWords } from './ws/MailLines'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string) => ({ ...ME, workspaces: [{ ...ME.workspaces[0], role }] })

function api(role: string, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/projects`]: { body: { projects: [] } },
		...extra,
	})
}

const HOURS_AGO = new Date(Date.now() - 2 * 3600 * 1000).toISOString()
const MAIL = {
	configured: true,
	provider: 'ZeptoMail',
	host: 'smtp.zeptomail.com',
	port: 587,
	tls: 'starttls',
	username: 'emailapikey',
	from: 'Stackstead <alerts@kraftysprouts.com>',
	hasSecret: true,
	status: 'on',
	apps: { configured: true, username: 'apps-key', from: 'noreply@kraftysprouts.com' },
	records: {
		returnPath: '',
		selector: 'zmail',
		spf: 'ok',
		dkim: 'ok',
		dmarc: 'missing',
		checkedAt: HOURS_AGO,
	},
	appsUsing: [
		{ id: 'p1', name: 'Telema', redeployed: true },
		{ id: 'p2', name: 'Beleteye', redeployed: false },
	],
}
const SETTINGS = {
	outage: { nobody: false, sentence: 'An outage reaches email to ada@example.com, at any hour.' },
	quiet: { on: false, from: '23:00', until: '07:00', zone: 'UTC', now: false, next: null, says: '' },
	roleDefaults: { owner: 'all', admin: 'all', developer: 'mine', viewer: 'mine' },
	admin: true,
	channels: [],
	mail: MAIL,
}

describe('Settings, Mail', () => {
	it('shows the lines of the drawing in order, and no button adds a record', async () => {
		api('owner', { [`GET ${W}/notifications`]: { body: SETTINGS } })
		renderAt('/w1/settings/mail')
		expect(await screen.findByText('ZeptoMail')).toBeInTheDocument()
		const labels = [
			'Provider',
			'Sends from',
			'What Stackstead sends',
			'For apps',
			'Its records, checked',
			'Apps that send through it',
			'Its limits',
			'Send a test',
		]
		const found = labels.map((l) => screen.getByText(l))
		for (let i = 1; i < found.length; i++) {
			// Each label comes after the one before it.
			expect(found[i - 1].compareDocumentPosition(found[i]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
		}
		expect(screen.getByText('kraftysprouts.com')).toBeInTheDocument()
		expect(screen.getByText('Alerts, invitations, password resets')).toBeInTheDocument()
		expect(screen.getByText('SPF ✓ · DKIM ✓ · DMARC –')).toBeInTheDocument()
		expect(screen.queryByText(/DMARC not found/)).not.toBeInTheDocument()
		expect(screen.getByText('Key set')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Change: For apps' }))
		const panel = await screen.findByRole('dialog', { name: 'Mail for apps' })
		expect(within(panel).getByLabelText('Login')).toHaveValue('apps-key')
		expect(screen.getByText('Telema,')).toBeInTheDocument()
		expect(screen.getByText('Beleteye (Not yet redeployed)')).toBeInTheDocument()
		expect(screen.getByText('All of it shares ZeptoMail’s limits for this account.')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /add .*record|fix|create/i })).toBeNull()
	})

	it('without a mail service, invitations and resets are links you pass on', async () => {
		api('owner', { [`GET ${W}/notifications`]: { body: { ...SETTINGS, mail: { configured: false } } } })
		renderAt('/w1/settings/mail')
		expect(await screen.findByText('Invitations and resets are links you pass on')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Change: Provider' })).toHaveTextContent('Set up')
		expect(screen.queryByText('For apps')).toBeNull()
	})

	it('a DKIM record with no selector is not checked, never not found', () => {
		const words = recordsWords({
			returnPath: '',
			selector: '',
			spf: 'ok',
			dkim: 'not-checked',
			dmarc: 'ok',
			checkedAt: null,
		})
		expect(words).toBe('SPF found · DKIM not checked: name its selector · DMARC found · Not checked yet')
	})

	it('adds the key for apps in a side panel', async () => {
		let sent: unknown
		api('owner', {
			[`GET ${W}/notifications`]: {
				body: { ...SETTINGS, mail: { ...MAIL, apps: { configured: false, username: '', from: '' } } },
			},
			[`PUT ${W}/notifications/mail/apps`]: (b) => {
				sent = b
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/settings/mail')
		expect(await screen.findByText('No key yet')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Change: For apps' }))
		const panel = await screen.findByRole('dialog')
		expect(within(panel).getByText(/never send Stackstead’s own mail/)).toBeInTheDocument()
		await userEvent.type(within(panel).getByLabelText('Login'), 'apps-key')
		await userEvent.type(within(panel).getByLabelText('Password'), 'pw')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(sent).toEqual({ username: 'apps-key', secret: 'pw', from: '' }))
	})

	it('names where the records are looked up', async () => {
		let sent: unknown
		api('owner', {
			[`GET ${W}/notifications`]: { body: SETTINGS },
			[`PUT ${W}/notifications/mail/records`]: (b) => {
				sent = b
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/settings/mail')
		await userEvent.click(await screen.findByRole('button', { name: 'Where to look: records' }))
		const panel = await screen.findByRole('dialog')
		expect(within(panel).getByText(/never adds or changes one/)).toBeInTheDocument()
		expect(within(panel).getByText(/DMARC not found.*Checked 2 h ago/)).toBeInTheDocument()
		await userEvent.type(within(panel).getByLabelText('Return-path domain'), 'bounce.kraftysprouts.com')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save and look up' }))
		await waitFor(() => expect(sent).toEqual({ returnPath: 'bounce.kraftysprouts.com', selector: 'zmail' }))
	})

	it('a test says which port answered', async () => {
		const ok = vi.spyOn(toast, 'success')
		api('owner', {
			[`GET ${W}/notifications`]: { body: SETTINGS },
			[`POST ${W}/notifications/mail/test`]: {
				body: { ok: true, ports: 'Port 465 (TLS) answers; the mail service is set to 587.' },
			},
		})
		renderAt('/w1/settings/mail')
		await userEvent.click(await screen.findByRole('button', { name: 'Send to you' }))
		await waitFor(() =>
			expect(ok).toHaveBeenCalledWith('Test sent to you. Check that it arrived.', {
				description: 'Port 465 (TLS) answers; the mail service is set to 587.',
			}),
		)
		ok.mockRestore()
	})

	it('a developer is told who sets it up', async () => {
		api('developer')
		renderAt('/w1/settings/mail')
		expect(await screen.findByText('Owners and admins set up the workspace’s mail.')).toBeInTheDocument()
	})
})
