// Activity, v6: the list, the who filter (a radio group that moves by arrow
// key), and Show older when there is a next page.
import { fireEvent, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { ActivityItem } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

const W = '/api/v1/workspaces/w1'

const item = (id: number, o: Partial<ActivityItem> = {}): ActivityItem => ({
	id,
	at: '2026-11-20T10:00:00Z',
	actorKind: 'person',
	actorLabel: 'kingsley@example.com',
	action: 'deploy',
	targetKind: 'service',
	targetId: 's1',
	summary: `Deployed shop-web (${id})`,
	tag: '',
	detail: null,
	...o,
})

function api(routes: Record<string, Reply> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }] },
		},
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		...routes,
	})
}

describe('Activity', () => {
	it('lists every change with who made it', async () => {
		api({ [`GET ${W}/activity?limit=50`]: { body: { items: [item(2, { tag: 'by hand' }), item(1)] } } })
		renderAt('/w/w1/activity')
		expect(await screen.findByText('Deployed shop-web (2)')).toBeInTheDocument()
		expect(screen.getAllByText('kingsley@example.com')).toHaveLength(2)
		expect(screen.getByText('by hand')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Show older' })).not.toBeInTheDocument()
	})

	it('the filter is a radio group, and choosing People asks for people only', async () => {
		const calls = api({
			[`GET ${W}/activity?limit=50`]: { body: { items: [item(1)] } },
			[`GET ${W}/activity?limit=50&actor=person`]: { body: { items: [] } },
		})
		renderAt('/w/w1/activity')
		const all = await screen.findByRole('radio', { name: 'Everything' })
		expect(all).toHaveAttribute('aria-checked', 'true')
		fireEvent.keyDown(all, { key: 'ArrowRight' })
		expect(await screen.findByText('No activity matches this filter.')).toBeInTheDocument()
		expect(screen.getByRole('radio', { name: 'People' })).toHaveAttribute('aria-checked', 'true')
		expect(calls.some((c) => c.path.endsWith('actor=person'))).toBe(true)
	})

	it('a full page offers Show older', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: {
				body: { items: Array.from({ length: 50 }, (_, i) => item(100 - i)) },
			},
			[`GET ${W}/activity?limit=50&before=51`]: { body: { items: [item(7)] } },
		})
		renderAt('/w/w1/activity')
		await userEvent.click(await screen.findByRole('button', { name: 'Show older' }))
		expect(await screen.findByText('Deployed shop-web (7)')).toBeInTheDocument()
	})

	it('an error offers Try again', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: { status: 500, body: { error: { code: 'x', message: 'Broken.' } } },
		})
		renderAt('/w/w1/activity')
		expect(await screen.findByText('Broken.')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument()
	})
})
