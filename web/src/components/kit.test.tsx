import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type { MetricsRange } from '@/api/types'
import { PrefsProvider } from '@/lib/prefs'
import {
	EmptyState,
	Facts,
	Hint,
	Issue,
	Issues,
	KV,
	Meter,
	Numbers,
	Outcome,
	PageTitle,
	RangePicker,
	SimpleTable,
	Status,
} from './kit'
import { chartRows, isolated } from './metric-chart'

describe('Status', () => {
	it('says the state in words and hides the dot from screen readers', () => {
		const { container } = render(<Status tone="err">Failed</Status>)
		expect(screen.getByText('Failed')).toBeInTheDocument()
		expect(container.querySelector('[data-tone="err"]')).toHaveAttribute('aria-hidden')
	})
})

describe('Meter', () => {
	it('reports its value and clamps it to 0..100', () => {
		render(<Meter pct={140} label="Disk" />)
		expect(screen.getByRole('meter', { name: 'Disk' })).toHaveAttribute('aria-valuenow', '100')
	})

	it('turns amber at warnAt and red at errAt', () => {
		const fill = (pct: number) => {
			const { container, unmount } = render(<Meter pct={pct} />)
			const cls = (container.querySelector('[role=meter] > div') as HTMLElement).className
			unmount()
			return cls
		}
		expect(fill(50)).toContain('bg-zinc-800')
		expect(fill(85)).toContain('bg-amber-500')
		expect(fill(95)).toContain('bg-rose-500')
	})
})

describe('SimpleTable', () => {
	const cols = [{ id: 'name', h: 'Name', cell: (r: { id: string; name: string }) => r.name }]

	it('shows the empty message when there are no rows', () => {
		render(<SimpleTable cols={cols} rows={[]} rowKey={(r) => r.id} empty="No servers yet." />)
		expect(screen.getByText('No servers yet.')).toBeInTheDocument()
		expect(screen.queryByRole('table')).not.toBeInTheDocument()
	})

	it('renders rows and opens one on click', async () => {
		const onRow = vi.fn()
		const rows = [
			{ id: 'a', name: 'edge-01' },
			{ id: 'b', name: 'main-01' },
		]
		render(<SimpleTable cols={cols} rows={rows} rowKey={(r) => r.id} onRow={onRow} />)
		expect(screen.getByRole('columnheader', { name: 'Name' })).toBeInTheDocument()
		await userEvent.click(screen.getByText('main-01'))
		expect(onRow).toHaveBeenCalledWith(rows[1])
	})
})

describe('RangePicker', () => {
	it('offers the five API ranges and reports a pick', async () => {
		const onChange = vi.fn<(r: MetricsRange) => void>()
		render(<RangePicker value="24h" onChange={onChange} />)
		const group = screen.getByRole('group', { name: 'Time range' })
		expect(group).toHaveTextContent('1h6h24h7d30d')
		await userEvent.click(screen.getByRole('button', { name: '7d' }))
		expect(onChange).toHaveBeenCalledWith('7d')
	})
})

describe('Hint', () => {
	it('hides when guidance hints are off', () => {
		localStorage.setItem('stackstead.hints', 'off')
		render(
			<PrefsProvider>
				<Hint>Helpful words</Hint>
			</PrefsProvider>,
		)
		expect(screen.queryByText('Helpful words')).not.toBeInTheDocument()
		localStorage.removeItem('stackstead.hints')
	})
})

describe('Facts and EmptyState', () => {
	it('render their content', () => {
		render(
			<>
				<Facts items={[['Region', 'fsn1']]} />
				<EmptyState icon="ph-hard-drives" title="No servers yet" text="Add your first server." />
			</>,
		)
		expect(screen.getByText('fsn1')).toBeInTheDocument()
		expect(screen.getByText('No servers yet')).toBeInTheDocument()
	})
})

describe('chartRows', () => {
	it('keeps missing samples as null so the line breaks there', () => {
		const rows = chartRows(['10:00', '10:01', '10:02'], [{ key: 'cpu', name: 'CPU', values: [12, null, 30] }])
		expect(rows).toEqual([
			{ label: '10:00', cpu: 12 },
			{ label: '10:01', cpu: null },
			{ label: '10:02', cpu: 30 },
		])
	})

	it('fills a short series with null rather than zero', () => {
		const rows = chartRows(['a', 'b'], [{ key: 'm', name: 'Memory', values: [5] }])
		expect(rows[1].m).toBeNull()
	})
})

describe('isolated', () => {
	it('marks samples with no neighbour, which a line alone cannot show', () => {
		expect(isolated([null, 5, null, 3, 4, null])).toEqual([false, true, false, false, false, false])
		expect(isolated([7])).toEqual([true])
	})
})

describe('PageTitle', () => {
	it('renders kind, title, state and sentence', () => {
		const { container } = render(
			<PageTitle
				kind="server"
				title="edge-01"
				state={{ tone: 'warn', label: 'Disk 81%' }}
				sentence="It is filling up."
			/>,
		)
		expect(screen.getByRole('heading', { level: 1, name: 'edge-01' })).toBeInTheDocument()
		expect(screen.getByText('Disk 81%')).toBeInTheDocument()
		expect(container.querySelector('[data-tone="warn"]')).not.toBeNull()
		expect(screen.getByText('It is filling up.').tagName).toBe('P')
		expect(container.querySelector('[data-kind-tile]')).not.toBeNull()
	})
})

describe('Issues', () => {
	it('counts its issues in the head', () => {
		render(
			<Issues>
				<Issue title="One" body="a" />
				<Issue title="Two" body="b" />
				<Issue title="Three" body="c" />
			</Issues>,
		)
		expect(screen.getByRole('heading', { name: 'Needs attention' })).toBeInTheDocument()
		expect(screen.getByLabelText('3 to look at')).toHaveTextContent('3')
	})
})

describe('Outcome', () => {
	it('marks each item by kind', () => {
		const { container } = render(
			<Outcome
				items={[
					{ kind: 'stays', icon: 'check', title: 'Kept', body: 'a' },
					{ kind: 'goes', icon: 'x', title: 'Gone', body: 'b' },
					{ kind: 'hurts', icon: 'triangle-alert', title: 'Careful', body: 'c' },
				]}
			/>,
		)
		expect(container.querySelectorAll('li')[2]).toHaveAttribute('data-kind', 'hurts')
	})
})

describe('KV and Numbers', () => {
	it('lists label and value pairs', () => {
		render(<KV items={[['Provider', 'Hetzner']]} />)
		expect(screen.getByText('Provider').tagName).toBe('DT')
		expect(screen.getByText('Hetzner').tagName).toBe('DD')
	})
	it('shows each number with its note', () => {
		render(<Numbers items={[{ label: 'Servers', value: '3 of 4', note: 'one is silent', tone: 'warn' }]} />)
		expect(screen.getByText('3 of 4')).toBeInTheDocument()
		expect(screen.getByText('one is silent')).toBeInTheDocument()
	})
})

describe('PageTitle, final review', () => {
	it('shows a long title in full on hover', () => {
		const long = 'Add SMS booking reminders and send them an hour before every booking, in the visitor zone'
		render(<PageTitle kind="rocket" title={long} />)
		expect(screen.getByRole('heading', { level: 1 })).toHaveAttribute('title', long)
	})
})
