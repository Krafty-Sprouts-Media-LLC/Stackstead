// An app's Disk panel on Metrics (#2524): the total, how it grew, its chart and what takes the room.

import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import { expect, it } from 'vitest'
import { makeQueryClient } from '@/query-client'
import { AppDisk } from '@/routes/apps/app-disk'
import { mockApi } from '@/test/app'

const GiB = 1024 ** 3
const show = (body: unknown) => {
	mockApi({ 'GET /api/v1/workspaces/w1/environments/e1/storage': { body } })
	render(
		<QueryClientProvider client={makeQueryClient(() => {})}>
			<AppDisk ws="w1" env="e1" />
		</QueryClientProvider>,
	)
	return screen.findByRole('region', { name: 'Disk' })
}
const day = (ago: number) => new Date(Date.now() - ago * 86_400_000).toISOString().slice(0, 10)

it('says the total, the growth, the chart and what will be gone', async () => {
	const panel = await show({
		at: new Date().toISOString(),
		measuring: false,
		bytes: 26 * GiB,
		grew: { week: 21 * GiB },
		items: [
			{ part: 'web', what: 'wordpress', name: 'ss-vol-x', bytes: 25 * GiB, grew: { week: 20 * GiB } },
			{ part: 'web', what: 'Files outside its volumes', bytes: GiB, grew: {}, outside: true },
		],
		days: [
			{ day: day(7), bytes: 5 * GiB },
			{ day: day(0), bytes: 26 * GiB },
		],
	})
	expect(await within(panel).findByText('26 GB')).toBeInTheDocument()
	expect(panel).toHaveTextContent('+21 GB this week')
	expect(within(panel).getByRole('list', { name: 'What takes the room' })).toHaveTextContent(
		'Files outside its volumesGone at the next deploy.',
	)
	expect(within(panel).queryByText(/two days/)).not.toBeInTheDocument()
})

it('says it is measuring before the first figures', async () => {
	const panel = await show({ at: null, measuring: true, bytes: 0, grew: {}, items: [], days: [] })
	await waitFor(() => expect(panel).toHaveTextContent('Measuring the disk…'))
})
