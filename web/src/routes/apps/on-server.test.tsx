// What an app has on its server (#2493): in words, each with the server's own name and its size, the one
// searched for marked; what is not known is said, never shown as nothing.

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import { expect, it } from 'vitest'
import { copyId, partId } from '@/lib/ids'
import { OnServerPanel } from '@/routes/apps/on-server'
import { mockApi } from '@/test/app'

const W = '/api/v1/workspaces/w1'
const VOL = 'ss-vol-7c41e09ab352-uploads'
const has = (over: object = {}) => ({
	id: '7c41e09ab352',
	parts: [{ id: 's1', name: 'web', code: '0a1b2c3d' }],
	copies: [{ part: 'web', name: 'ss-0a1b2c3d-1122aabb-1', state: 'running' }],
	copiesKnown: true,
	volumes: [{ what: 'uploads', part: 'web', name: VOL }],
	network: 'ss-env-7c41e09ab352',
	...over,
})
const show = (body: object, shows?: string) => {
	mockApi({
		[`GET ${W}/environments/e1/on-server`]: { body },
		[`GET ${W}/servers/sv1/disk`]: {
			body: {
				at: '2026-12-27T10:00:00Z',
				apps: [
					{
						name: 'Telema',
						bytes: 2 * 1024 ** 3,
						items: [{ part: 'web', what: 'uploads', name: VOL, bytes: 2 * 1024 ** 3 }],
					},
				],
			},
		},
	})
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<OnServerPanel
				ws="w1"
				app="Telema"
				slug="telema"
				env={{ id: 'e1', serverId: 'sv1' }}
				server="apps-01"
				shows={shows}
				onClose={() => {}}
			/>
		</QueryClientProvider>,
	)
}

it('names everything in words and as the server does, with its size, and marks what was searched for', async () => {
	show(has(), VOL)
	const row = (await screen.findByText('web, uploads')).closest('li') as HTMLElement
	expect(row).toHaveAttribute('aria-current', 'true')
	expect(within(row).getByText(VOL)).toBeInTheDocument()
	expect(await within(row).findByText(/2(\.0)? GB/)).toBeInTheDocument()
	expect(screen.getByText('ss-0a1b2c3d-1122aabb-1')).toBeInTheDocument()
	expect(screen.getByText('docker ps --filter label=stackstead.app=telema')).toBeInTheDocument()
})

it('says when what runs is not known', async () => {
	show(has({ copies: [], copiesKnown: false }))
	expect(await screen.findByText('apps-01 is not connected, so this is not known.')).toBeInTheDocument()
})

it('an ID is the last letters, as the server names carry them', () => {
	expect(copyId('01a2d2f4-c805-71af-ae23-6284a1878c41')).toBe('6284a1878c41')
	expect(partId('01a2d2f4-c805-71af-ae23-6284a1878c41')).toBe('a1878c41')
})
