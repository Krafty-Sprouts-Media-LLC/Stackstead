// A lined table on a narrow screen (#1779): its header row goes, so each
// stacked cell says what it is by its column's name; the row's name and its
// end need none, and a table drawn without a header adds none.
import { render, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { LinedTable } from './lined-table'

type Row = { name: string; cpu: string }
const cols = [
	{ id: 'name', h: 'Server', w: '1fr', role: 'name' as const, cell: (r: Row) => r.name },
	{ id: 'cpu', h: 'CPU', w: '80px', cell: (r: Row) => r.cpu },
	{ id: 'open', h: '', hLabel: 'Open', w: '40px', role: 'end' as const, cell: () => '→' },
]

describe('LinedTable on a narrow screen', () => {
	it('labels each stacked cell with its column, for the eye only', () => {
		render(
			<LinedTable
				label="Servers"
				cols={cols}
				rows={[{ name: 'apps-01', cpu: '23%' }]}
				rowKey={(r) => r.name}
				empty="None"
			/>,
		)
		const row = screen.getAllByRole('row')[1]
		const [name, cpu, end] = within(row).getAllByRole('cell')
		const label = cpu.querySelector('[data-narrow-label]')
		expect(label?.textContent).toBe('CPU')
		expect(label).toHaveAttribute('aria-hidden', 'true')
		expect(label?.className).toContain('@max-row:')
		expect(name.querySelector('[data-narrow-label]')).toBeNull()
		expect(end.querySelector('[data-narrow-label]')).toBeNull()
		// A labelled value takes the whole row, not the column left beside the row's end (Backups' buttons).
		expect(cpu.className).toContain('@max-row:col-span-full')
		// The value is one block beside its label, so a tag in it keeps its own width.
		expect([...cpu.children].map((e) => e.tagName)).toEqual(['SPAN', 'DIV'])
		expect(cpu.lastElementChild?.textContent).toBe('23%')
		expect(cpu.className).not.toMatch(/@max-row:col-1(\s|$)/)
	})

	// #1948: an end that asks for it gets its own row under the name, not its line.
	it('puts an end cell under the name when it asks to', () => {
		render(
			<LinedTable
				label="Apps"
				cols={[cols[0], { ...cols[2], narrowBelow: true }]}
				rows={[{ name: 'kraftysprouts', cpu: '1%' }]}
				rowKey={(r) => r.name}
				empty="None"
			/>,
		)
		const [, end] = within(screen.getAllByRole('row')[1]).getAllByRole('cell')
		expect(end.className).toContain('@max-row:col-span-full')
		expect(end.className).not.toContain('@max-row:row-1')
	})

	it('adds no labels to a table drawn without a header', () => {
		render(
			<LinedTable
				label="Activity"
				hideHead
				cols={cols}
				rows={[{ name: 'apps-01', cpu: '23%' }]}
				rowKey={(r) => r.name}
				empty="None"
			/>,
		)
		expect(document.querySelector('[data-narrow-label]')).toBeNull()
	})
})
