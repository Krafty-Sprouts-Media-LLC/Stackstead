// Activity, v10 (redesign/v10 events.js VIEWS.activity): what was done, by day, found by words, by
// person and by date, and Show older when there is a next page.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { ActivityItem } from '@/api/types'
import { dayHead, dayKey } from '@/lib/format'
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

/** The panel that holds the lines, once the first is read. */
const journal = async () => {
	const panel = await screen.findByRole('region', { name: 'Activity' })
	await within(panel).findAllByRole('listitem')
	return panel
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
		const table = await journal()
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
		const table = await journal()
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
		const table = await journal()
		expect(table.querySelector('svg[data-glyph="github"]')).not.toBeNull()
	})

	it('on a phone keeps the mark beside what happened and puts the time under it (#1779)', async () => {
		api({ [`GET ${W}/activity?limit=50`]: { body: { items: [item(1)] } } })
		renderAt('/w1/activity')
		const row = within(await journal()).getByRole('listitem')
		const [at, mark, what] = [...row.children]
		expect(mark).toHaveClass('@max-perf-s:col-start-1', '@max-perf-s:row-start-1')
		expect(what).toHaveClass('@max-perf-s:col-start-2', '@max-perf-s:row-start-1')
		expect(at).toHaveClass('@max-perf-s:col-start-2', '@max-perf-s:row-start-2')
	})

	it('groups what happened by day, newest first', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: {
				body: { items: [item(3), item(2), item(1, { at: '2025-11-19T10:00:00Z' })] },
			},
		})
		renderAt('/w1/activity')
		const days = within(await journal()).getAllByRole('heading', { level: 2 })
		// A day of another year says which.
		expect(days.map((d) => d.textContent)).toEqual([
			dayHead('2026-11-20T10:00:00Z'),
			dayHead('2025-11-19T10:00:00Z'),
		])
		expect(days[1]).toHaveTextContent('2025')
	})

	it('finds a line by its words, and says so when nothing matches', async () => {
		api({ [`GET ${W}/activity?limit=50`]: { body: { items: [item(2, { tag: 'by hand' }), item(1)] } } })
		renderAt('/w1/activity')
		await journal()
		const find = screen.getByRole('searchbox', { name: 'Search activity' })
		await userEvent.type(find, 'by hand')
		expect(within(await journal()).getAllByRole('listitem')).toHaveLength(1)
		await userEvent.type(find, ' nothing')
		expect(screen.getByText(/^No matching activity\./)).toBeInTheDocument()
	})

	it('a date reads older pages until it is reached', async () => {
		const calls = api({
			[`GET ${W}/activity?limit=50`]: {
				body: { items: Array.from({ length: 50 }, (_, i) => item(100 - i)) },
			},
			[`GET ${W}/activity?limit=50&before=51`]: {
				body: { items: [item(7, { at: '2026-11-02T10:00:00Z', summary: 'Added the app Teme' })] },
			},
		})
		renderAt('/w1/activity')
		await journal()
		fireEvent.change(screen.getByLabelText('Activity date'), {
			target: { value: dayKey('2026-11-02T10:00:00Z') },
		})
		expect(await screen.findByText(/added the app Teme/)).toBeInTheDocument()
		expect(within(await journal()).getAllByRole('listitem')).toHaveLength(1)
		expect(calls.some((c) => c.path.includes('before=51'))).toBe(true)
		await userEvent.click(screen.getByRole('button', { name: 'Clear the date' }))
		expect(within(await journal()).getAllByRole('listitem')).toHaveLength(51)
	})

	it('lists every change with who made it', async () => {
		api({ [`GET ${W}/activity?limit=50`]: { body: { items: [item(2, { tag: 'by hand' }), item(1)] } } })
		renderAt('/w1/activity')
		expect(await screen.findByText(/deployed shop-web \(2\)/)).toBeInTheDocument()
		expect(within(await journal()).getAllByText('kingsley@example.com', { selector: 'b' })).toHaveLength(2)
		expect(screen.getByText('by hand')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Show older' })).not.toBeInTheDocument()
	})

	it('narrows by person or system, Everyone first, and You for the signed-in one', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: {
				body: {
					items: [
						item(2, { actorKind: 'assistant', actorLabel: 'Assistant' }),
						item(1, { actorLabel: ME.user.email }),
					],
				},
			},
		})
		renderAt('/w1/activity')
		await journal()
		const who = screen.getByRole('combobox', { name: 'Filter by person or system' })
		await waitFor(() =>
			expect(
				within(who)
					.getAllByRole('option')
					.map((o) => o.textContent),
			).toEqual(['Everyone', 'Assistant', 'You']),
		)
		await userEvent.selectOptions(who, 'Assistant')
		expect(screen.getByText(/deployed shop-web \(2\)/)).toBeInTheDocument()
		expect(screen.queryByText(/deployed shop-web \(1\)/)).not.toBeInTheDocument()
	})

	it('a deployment’s line leads to it, and a line about nothing that is left leads nowhere', async () => {
		api({
			[`GET ${W}/activity?limit=50`]: {
				body: {
					items: [item(2, { targetKind: 'deployment', targetId: 'd9' }), item(1, { targetId: 'gone' })],
				},
			},
		})
		renderAt('/w1/activity')
		const links = within(await journal()).getAllByRole('link', { name: 'Inspect' })
		expect(links.map((l) => l.getAttribute('href'))).toEqual(['/w1/deployments/d9'])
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

it('says which app a part is of, and which copy (#2514)', async () => {
	const said = 'scheduler hit its 256 MB memory limit.'
	api({
		[`GET ${W}/activity?limit=50`]: {
			body: {
				items: [
					item(4, { summary: said, app: { name: 'Blog', part: 'scheduler' } }),
					item(3, { summary: said, app: { name: 'Shop', part: 'scheduler', copy: 'staging' } }),
					item(2, { summary: 'Deleted the note of Blog', app: { name: 'Blog' } }),
				],
			},
		},
	})
	renderAt('/w1/activity')
	const rows = within(await journal()).getAllByRole('listitem')
	expect(within(rows[0]).getByText('Blog · scheduler')).toBeInTheDocument()
	expect(within(rows[1]).getByText('Shop (staging) · scheduler')).toBeInTheDocument()
	// The summary says the app already.
	expect(within(rows[2]).queryByText('Blog')).not.toBeInTheDocument()
})
