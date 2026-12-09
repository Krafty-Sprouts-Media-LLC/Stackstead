// Opens the settings sheets with real rows so a full-page table cannot slip into a panel.
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

const W = '/api/v1/workspaces/w1'
const AT = '2026-12-09T03:00:00Z'

afterEach(() => localStorage.clear())

async function open(section: string, manage: string) {
	renderAt(`/w1/settings/${section}`)
	const controls =
		section === 'backups'
			? within((await screen.findByText('Other policies')).closest('[data-line]') as HTMLElement)
			: screen
	await userEvent.click(await controls.findByRole('button', { name: manage }))
	const sheet = within(await screen.findByRole('dialog'))
	expect(sheet.getByRole('button', { name: 'Close' })).toBeVisible()
	return sheet
}

function mock(replies: Record<string, { body: unknown }>) {
	mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		...replies,
	})
}

it('lists backup policies with their schedule, retention, destination and actions', async () => {
	const alternate = {
		id: 'p1',
		name: 'Nightly',
		every: 'day',
		at: '03:00',
		keepDaily: 7,
		keepWeekly: 4,
		keepMonthly: 6,
		keepHourly: 0,
		next: '2026-12-10T03:00:00Z',
		storageIds: ['s1'],
		services: 0,
	}
	mock({
		[`GET ${W}/backups/policies`]: {
			body: { policies: [{ ...alternate, id: 'default', name: 'Daily', isDefault: true }, alternate] },
		},
		[`GET ${W}/backups/storages`]: {
			body: { storages: [{ id: 's1', name: 'R2 workspace backups', ready: true }] },
		},
	})
	const sheet = await open('backups', 'Manage')
	await sheet.findByText('Nightly')
	expect(sheet.queryByRole('table')).not.toBeInTheDocument()
	const list = within(sheet.getByRole('list', { name: 'Policies' }))
	const rows = list.getAllByRole('listitem')
	expect(rows).toHaveLength(2)
	const last = within(rows[1])
	expect(last.getByText(/Every day at 03:00 UTC.*next Thu 10 Dec/i)).toBeVisible()
	expect(last.getByText(/Keeps 7 daily, 4 weekly, 6 monthly/)).toBeVisible()
	expect(last.getByText(/R2 workspace backups.*0 services/)).toBeVisible()
	expect(last.getByRole('button', { name: 'Edit' })).toBeEnabled()
	expect(last.getByRole('button', { name: 'Remove' })).toBeEnabled()
	expect(within(rows[0]).getByText('Default')).toBeVisible()
	expect(within(rows[0]).queryByRole('button', { name: 'Remove' })).not.toBeInTheDocument()
})

it('lists AI client keys and recent calls under the standard sheet title', async () => {
	mock({
		[`GET ${W}/mcp`]: {
			body: { enabled: true, installationEnabled: true, canSwitch: true, address: '/mcp' },
		},
		[`GET ${W}/tokens`]: {
			body: {
				tokens: [
					{ id: 'k1', userId: ME.user.id, name: 'My editor', scope: 'mcp', allProjects: true, createdAt: AT },
				],
			},
		},
		[`GET ${W}/mcp/calls`]: {
			body: {
				calls: [
					{
						id: 'c1',
						at: AT,
						key: 'My editor',
						person: 'dev@example.test',
						tool: 'uptime',
						target: 'api',
						result: 'answered',
					},
				],
			},
		},
	})
	const sheet = await open('account', 'Manage: AI clients')
	await sheet.findByText("api's uptime")
	expect(sheet.getByText('AI clients', { selector: '[data-slot="sheet-title"]' })).toBeVisible()
	expect(sheet.queryByRole('heading', { level: 1 })).not.toBeInTheDocument()
	expect(sheet.queryByRole('table')).not.toBeInTheDocument()
	const keys = within(sheet.getByRole('list', { name: 'MCP keys' }))
	const key = within(keys.getByRole('listitem'))
	expect(key.getByText('My editor')).toBeVisible()
	expect(key.getByText('All my projects')).toBeVisible()
	expect(key.getByRole('button', { name: 'Revoke My editor' })).toBeEnabled()
	const call = within(within(sheet.getByRole('list', { name: 'MCP calls' })).getByRole('listitem'))
	expect(call.getByText('Answered')).toBeVisible()
	expect(call.getByText(/dev@example.test/)).toBeVisible()
	expect(sheet.getByRole('button', { name: 'Make a key' })).toBeEnabled()
})

it('lists deploy tokens with their scope and actions', async () => {
	mock({
		[`GET ${W}/tokens`]: {
			body: {
				tokens: [{ id: 't1', userId: ME.user.id, name: 'Release CI', scope: 'deploy', createdAt: AT }],
			},
		},
	})
	const sheet = await open('account', 'Manage: Your tokens')
	await sheet.findByText('Release CI')
	expect(sheet.queryByRole('table')).not.toBeInTheDocument()
	const token = within(within(sheet.getByRole('list', { name: 'Tokens' })).getByRole('listitem'))
	expect(token.getByText('Deploy')).toBeVisible()
	expect(token.getByText('Can only deploy one deploy group or service')).toBeVisible()
	expect(token.getByRole('button', { name: 'Webhook secret for Release CI' })).toBeEnabled()
	expect(token.getByRole('button', { name: 'Rotate Release CI' })).toBeEnabled()
	expect(token.getByRole('button', { name: 'Revoke Release CI' })).toBeEnabled()
})

it('lists Cloudflare domains and registry logins in Connections', async () => {
	mock({
		[`GET ${W}/integrations`]: {
			body: {
				integrations: [
					{
						id: 'cf',
						name: 'Cloudflare',
						kind: 'cloudflare',
						meta: { domains: 'apps.example.test' },
						createdAt: AT,
						lastCheckAt: AT,
					},
					{
						id: 'reg',
						name: 'ghcr.io',
						kind: 'registry',
						meta: { server: 'ghcr.io', username: 'deploy-bot' },
						createdAt: AT,
						lastCheckAt: AT,
					},
				],
			},
		},
	})
	const sheet = await open('general', 'Manage: Connections')
	await sheet.findByText('deploy-bot')
	expect(sheet.queryByRole('table')).not.toBeInTheDocument()
	const domain = within(within(sheet.getByRole('list', { name: 'Cloudflare domains' })).getByRole('listitem'))
	expect(domain.getByText('apps.example.test')).toBeVisible()
	expect(domain.getByText('Can edit')).toBeVisible()
	const login = within(within(sheet.getByRole('list', { name: 'Registry logins' })).getByRole('listitem'))
	expect(login.getByText('ghcr.io')).toBeVisible()
	expect(login.getByText(/Checked/)).toBeVisible()
	expect(login.getByRole('button', { name: 'Remove the login for ghcr.io' })).toBeEnabled()
	expect(sheet.getByRole('button', { name: 'Disconnect' })).toBeEnabled()
})

it('keeps alert channels in the same list pattern', async () => {
	mock({
		[`GET ${W}/notifications/channels`]: {
			body: {
				channels: [
					{ id: 'ch1', name: 'Operations', kind: 'telegram', status: 'on', config: { chatId: '123' } },
				],
			},
		},
	})
	const sheet = await open('alerts', 'Manage: Where alerts go')
	await sheet.findByText('Operations')
	expect(sheet.queryByRole('table')).not.toBeInTheDocument()
	const channel = within(within(sheet.getByRole('list', { name: 'Channels' })).getByRole('listitem'))
	expect(channel.getByText('Tested')).toBeVisible()
	expect(channel.getByText('Telegram chat 123')).toBeVisible()
	expect(channel.getByRole('button', { name: 'Send test' })).toBeEnabled()
})
