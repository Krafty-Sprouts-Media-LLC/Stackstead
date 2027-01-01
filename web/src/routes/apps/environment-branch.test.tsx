// The branch box belongs to the copy shown: picking another copy shows that one's branch (#2317).
import { screen, waitFor } from '@testing-library/react'
import { expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

const W = '/api/v1/workspaces/w1'

it('shows the branch of the copy picked', async () => {
	const env = (id: string, name: string, gitBranch: string) => ({
		id,
		name,
		gitBranch,
		serverId: 'sv1',
		serverName: 'apps-01',
		services: [],
	})
	mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/projects`]: {
			body: {
				projects: [
					{
						id: 'p1',
						slug: 'shop',
						name: 'Shop',
						createdAt: '2026-11-01T10:00:00Z',
						environments: [env('e1', 'production', 'main'), env('e2', 'staging', 'develop')],
					},
				],
			},
		},
	})
	const router = renderAt('/w1/apps/shop/environments')
	const box = () => screen.getByLabelText('Branch this environment follows')
	await waitFor(() => expect(box()).toHaveValue('main'))
	await router.navigate({ href: '/w1/apps/shop/environments?env=staging' })
	await waitFor(() => expect(box()).toHaveValue('develop'))
})
