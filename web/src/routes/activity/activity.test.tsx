// Activity, v6: plain lines (who, what they did, when), no filter, and Show
// older when there is a next page.
import { screen, within } from '@testing-library/react'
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
	it('writes the thing acted on in bold, whole words only, and plain without a name', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: {
				body: {
					items: [
						item(3, { summary: 'Restarted shop-web', thing: 'shop-web' }),
						item(2, { summary: 'Restarted shop-web-two', thing: 'shop' }),
						item(1, { summary: 'Removed the old copy', thing: '' }),
					],
				},
			},
		})
		renderAt('/w1/activity')
		const table = await screen.findByRole('table', { name: 'Activity' })
		const bold = within(table)
			.getAllByText((_, el) => el?.tagName === 'B')
			.map((b) => b.textContent)
		// The person on every row, and the name only where it stands alone in the summary.
		expect(bold.filter((t) => t !== 'kingsley@example.com')).toEqual(['shop-web'])
		expect(within(table).getByText(/restarted shop-web-two/)).toBeInTheDocument()
	})

	it('a name with < or * is shown as plain text, never as markup', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: {
				body: {
					items: [
						item(2, {
							summary: 'Removed <img src=x onerror=alert(1)> now',
							thing: '<img src=x onerror=alert(1)>',
						}),
						item(1, { summary: 'Renamed *big* app', thing: '*big*' }),
					],
				},
			},
		})
		renderAt('/w1/activity')
		const table = await screen.findByRole('table', { name: 'Activity' })
		expect(await within(table).findByText('<img src=x onerror=alert(1)>')).toBeInTheDocument()
		expect(within(table).getByText('*big*').tagName).toBe('B')
		expect(table.querySelector('img')).toBeNull()
		expect(table.querySelector('em')).toBeNull()
	})

	it("GitHub's own mark marks what GitHub did", async () => {
		api({
			[`GET ${W}/activity?limit=50`]: {
				body: {
					items: [
						item(1, {
							actorKind: 'github',
							actorLabel: 'GitHub',
							summary: 'Started a deploy of Teme',
							thing: 'Teme',
						}),
					],
				},
			},
		})
		renderAt('/w1/activity')
		const table = await screen.findByRole('table', { name: 'Activity' })
		expect(table.querySelector('svg[data-glyph="github"]')).not.toBeNull()
	})

	it('on a phone keeps the face beside what happened and puts the time under it (#1779)', async () => {
		api({ [`GET ${W}/activity?limit=50`]: { body: { items: [item(1)] } } })
		renderAt('/w1/activity')
		const table = await screen.findByRole('table', { name: 'Activity' })
		const row = within(table).getAllByRole('row').at(-1) as HTMLElement
		expect(row.style.getPropertyValue('--cols-narrow')).toBe('34px minmax(0, 1fr)')
		const [who, what, at] = within(row).getAllByRole('cell')
		expect(who).toHaveClass('@max-row:col-1', '@max-row:row-span-2')
		expect(what).toHaveClass('@max-row:col-2')
		expect(at).toHaveClass('@max-row:col-2', '@max-row:text-left')
		expect(what).not.toHaveClass('@max-row:col-1')
	})

	it('lists every change with who made it', async () => {
		api({ [`GET ${W}/activity?limit=50`]: { body: { items: [item(2, { tag: 'by hand' }), item(1)] } } })
		renderAt('/w1/activity')
		expect(await screen.findByText(/deployed shop-web \(2\)/)).toBeInTheDocument()
		expect(
			within(screen.getByRole('table', { name: 'Activity' })).getAllByText('kingsley@example.com'),
		).toHaveLength(2)
		expect(screen.getByText('by hand')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Show older' })).not.toBeInTheDocument()
	})

	it('switches by person, Everyone first, and You for the signed-in one (V7)', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: {
				body: { items: [item(1, { actorKind: 'assistant', actorLabel: 'Assistant' })] },
			},
		})
		renderAt('/w1/activity')
		expect(await screen.findByText(/deployed shop-web \(1\)/)).toBeInTheDocument()
		const who = screen.getByRole('radiogroup', { name: 'Who' })
		expect(
			within(who)
				.getAllByRole('radio')
				.map((r) => r.textContent),
		).toEqual(['Everyone', 'Assistant'])
		expect(screen.getByRole('table', { name: 'Activity' })).toBeInTheDocument()
	})

	it('a full page offers Show older', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: {
				body: { items: Array.from({ length: 50 }, (_, i) => item(100 - i)) },
			},
			[`GET ${W}/activity?limit=50&before=51`]: { body: { items: [item(7)] } },
		})
		renderAt('/w1/activity')
		await userEvent.click(await screen.findByRole('button', { name: 'Show older' }))
		expect(await screen.findByText(/deployed shop-web \(7\)/)).toBeInTheDocument()
	})

	it('an error offers Try again', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: { status: 500, body: { error: { code: 'x', message: 'Broken.' } } },
		})
		renderAt('/w1/activity')
		expect(await screen.findByText('Broken.')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument()
	})
})
