// The installation's backup state gives the next step and unlocks the kit after a good backup.
import { screen, within } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const STORAGE = { id: 's1', name: 'Remote backup', usedBytes: 0 }
const SETUP_REASON =
	'Choose a storage in Settings, Its own backup. Get the recovery kit once State says Covered.'

async function openBackup(coverage: object, storage: object | null) {
	mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin: true } } },
		'GET /api/v1/instance/backup': { body: { coverage, storage } },
		'GET /api/v1/instance/notifications/channels': { body: { channels: [] } },
	})
	renderAt('/w1/control/settings?sec=backup')
	const panel = within(await screen.findByRole('region', { name: 'Its own backup' }))
	await panel.findByText('State')
	return panel
}

it('points to the storage control below and keeps the recovery kit locked', async () => {
	const panel = await openBackup({ state: 'none', reason: SETUP_REASON, parts: [] }, null)
	expect(panel.getByText('Not backed up')).toBeInTheDocument()
	expect(
		panel.getByText('Choose a storage below, then get the recovery kit once State says Covered.'),
	).toBeInTheDocument()
	expect(panel.getByRole('button', { name: 'Choose a storage' })).toBeEnabled()
	expect(panel.getByRole('button', { name: 'Get the platform recovery kit' })).toBeDisabled()
})

it('waits for both parts of the first backup', async () => {
	const panel = await openBackup(
		{
			state: 'none',
			reason: 'The first backup is on its way.',
			lastOk: '2026-12-09T17:00:00Z',
			parts: [{ lastAt: '2026-12-09T17:00:00Z' }, { lastAt: null }],
		},
		STORAGE,
	)
	expect(panel.getByRole('button', { name: 'Get the platform recovery kit' })).toBeDisabled()
})

it('offers the recovery kit when State says Covered', async () => {
	const panel = await openBackup(
		{ state: 'covered', reason: 'Backed up within the hour.', parts: [] },
		STORAGE,
	)
	expect(panel.getByRole('button', { name: 'Get the platform recovery kit' })).toBeEnabled()
})
