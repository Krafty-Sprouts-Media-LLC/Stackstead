// V7's shared pieces (the v7 drawing app.css .v7c-card, .v7c-facts,
// .tb7): each test says what the drawing asks of the piece.
import { render, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ChartCard, compareWithBefore, meanOf } from '@/components/chart-card'
import { FactsStrip } from '@/components/facts-strip'
import { LinedTable } from '@/components/lined-table'

describe('compareWithBefore', () => {
	it('says a count in words against yesterday', () => {
		expect(compareWithBefore({ now: 108, before: 100, kind: 'count' })).toEqual({
			text: 'Up 8% on yesterday',
			dir: 'up',
			bad: false,
		})
		expect(compareWithBefore({ now: 101, before: 100, kind: 'count' }).text).toBe('Same as yesterday')
		expect(compareWithBefore({ now: 50, before: 100, kind: 'count', when: 'last week' }).text).toBe(
			'Down 50% on last week',
		)
	})

	it('says answer times as quicker or slower, slower being bad', () => {
		expect(compareWithBefore({ now: 60, before: 64, kind: 'ms' })).toEqual({
			text: '4 ms quicker than yesterday',
			dir: 'down',
			bad: false,
		})
		expect(compareWithBefore({ now: 90, before: 60, kind: 'ms' })).toEqual({
			text: '30 ms slower than yesterday',
			dir: 'up',
			bad: true,
		})
	})

	it('says failures as where they came from, more being bad', () => {
		expect(compareWithBefore({ now: 1, before: 0.1, kind: 'pct' })).toEqual({
			text: 'Up from 0.1% yesterday',
			dir: 'up',
			bad: true,
		})
		expect(compareWithBefore({ now: 0.1, before: 0.12, kind: 'pct' }).text).toBe('Same as yesterday')
	})

	it('says nothing it cannot know', () => {
		expect(compareWithBefore({ now: 5, before: undefined, kind: 'count' }).text).toBe(
			'Nothing from yesterday to compare',
		)
	})

	it('averages a series, skipping gaps', () => {
		expect(meanOf([1, null, 3])).toBe(2)
		expect(meanOf([null, null])).toBeUndefined()
		expect(meanOf(undefined)).toBeUndefined()
	})
})

describe('ChartCard', () => {
	it('has its label, a big number with its unit, the comparison and a chart', () => {
		render(
			<ChartCard
				label="Half answer within"
				value="64"
				unit="ms"
				compare={{ text: '4 ms quicker than yesterday', dir: 'down' }}
				chart={<svg role="img" aria-label="answer times" />}
			/>,
		)
		const card = screen.getByRole('figure', { name: 'Half answer within' })
		expect(within(card).getByText('64')).toBeInTheDocument()
		expect(within(card).getByText('ms')).toBeInTheDocument()
		expect(within(card).getByText('4 ms quicker than yesterday')).toBeInTheDocument()
		expect(within(card).getByRole('img', { name: 'answer times' })).toBeInTheDocument()
	})

	it('reads red when it is bad, with its note', () => {
		render(
			<ChartCard
				label="Failed"
				value="1.0"
				unit="%"
				bad
				compare={{ text: 'Up from 0.1% yesterday', dir: 'up', bad: true }}
				note="All on /api/clusters"
			/>,
		)
		const card = screen.getByRole('figure', { name: 'Failed' })
		expect(card).toHaveAttribute('data-bad', 'true')
		expect(within(card).getByText('All on /api/clusters')).toBeInTheDocument()
		expect(within(card).getByText('Up from 0.1% yesterday').className).toContain('text-err-ink')
	})
})

describe('FactsStrip', () => {
	it('is one list of facts across the width, each a term with its value and note', () => {
		render(
			<FactsStrip
				label="What Telema is made of"
				items={[
					{ id: 'a', label: 'Address', value: 'telema.app', note: 'HTTPS, renewed by itself' },
					{ id: 's', label: 'Server', value: 'apps-01' },
				]}
			/>,
		)
		const list = screen.getByLabelText('What Telema is made of')
		expect(list.tagName).toBe('DL')
		expect(
			within(list)
				.getAllByRole('term')
				.map((t) => t.textContent),
		).toEqual(['Address', 'Server'])
		expect(within(list).getByText('HTTPS, renewed by itself')).toBeInTheDocument()
	})
})

describe('LinedTable', () => {
	const rows = [
		{ id: '1', name: 'web', mem: '210 MB' },
		{ id: '2', name: 'worker', mem: '512 MB' },
	]
	it('lines every row up under one header from one grid', () => {
		render(
			<LinedTable
				label="Parts"
				cols={[
					{ id: 'n', h: 'Name', w: 'minmax(0, 2fr)', cell: (r) => r.name },
					{ id: 'm', h: 'Memory', w: '120px', cell: (r) => r.mem },
				]}
				rows={rows}
				rowKey={(r) => r.id}
				empty="No parts"
			/>,
		)
		const table = screen.getByRole('table', { name: 'Parts' })
		expect(
			within(table)
				.getAllByRole('columnheader')
				.map((c) => c.textContent),
		).toEqual(['Name', 'Memory'])
		const all = within(table).getAllByRole('row')
		expect(all).toHaveLength(3)
		// Header and rows share one column template, so the columns line up.
		const tpl = (all[0] as HTMLElement).style.getPropertyValue('--cols')
		expect(tpl).toMatch(/^minmax\(0(px)?, 2fr\) 120px$/)
		for (const r of all) expect((r as HTMLElement).style.getPropertyValue('--cols')).toBe(tpl)
		expect(
			within(all[2])
				.getAllByRole('cell')
				// A narrow table labels each cell (#1779); the value is what follows.
				.map((c) =>
					[...c.childNodes]
						.filter((n) => !(n as HTMLElement).dataset?.narrowLabel)
						.map((n) => n.textContent)
						.join(''),
				),
		).toEqual(['worker', '512 MB'])
	})

	it('says what is missing when empty', () => {
		render(<LinedTable label="Parts" cols={[]} rows={[]} rowKey={() => ''} empty="No parts yet" />)
		expect(screen.getByText('No parts yet')).toBeInTheDocument()
		expect(screen.queryByRole('table')).toBeNull()
	})
})
