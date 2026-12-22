// V7's shared pieces (redesign/v7 app.css .v7c-alert, .v7c-card, .v7c-facts,
// .tb7, .d7-sum): each test says what the drawing asks of the piece.
import { render, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ChartCard, compareWithBefore, meanOf } from '@/components/chart-card'
import { FactsStrip } from '@/components/facts-strip'
import { LinedTable } from '@/components/lined-table'
import { PageSum } from '@/components/page-sum'
import { ProblemStrip } from '@/components/problem-strip'

describe('ProblemStrip', () => {
	it('is one flat surface with its fix inside it, named by its title', () => {
		render(
			<ProblemStrip tone="err" title="Worker keeps stopping" cause="It ran out of memory 3 times today.">
				<button type="button">Give it more memory</button>
			</ProblemStrip>,
		)
		const strip = screen.getByRole('article', { name: 'Worker keeps stopping' })
		expect(strip).toHaveAttribute('data-tone', 'err')
		expect(strip.className).toContain('bg-err-soft')
		// No box in a box: the strip holds no bordered or ringed card of its own.
		expect(strip.querySelector('[class*="ring-"], [class*="border"]')).toBeNull()
		expect(within(strip).getByRole('button', { name: 'Give it more memory' })).toBeInTheDocument()
		expect(within(strip).getByText('It ran out of memory 3 times today.')).toBeInTheDocument()
	})

	it('turns green when it is done, and amber for a warning', () => {
		const { rerender } = render(
			<ProblemStrip tone="done" title="Fixed" cause="Worker has more memory now." />,
		)
		expect(screen.getByRole('article', { name: 'Fixed' }).className).toContain('bg-ok-soft')
		rerender(<ProblemStrip tone="warn" title="Disk 81% full" cause="About 21 days left." />)
		expect(screen.getByRole('article', { name: 'Disk 81% full' }).className).toContain('bg-warn-soft')
	})
})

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

describe('PageSum', () => {
	it('is a line of numbers under a page title', () => {
		render(
			<PageSum
				label="Apps in numbers"
				items={[
					{ label: 'Apps', value: 11 },
					{ label: 'Need you', value: 2 },
				]}
			/>,
		)
		const sum = screen.getByLabelText('Apps in numbers')
		expect(sum.tagName).toBe('DL')
		expect(
			within(sum)
				.getAllByRole('definition')
				.map((d) => d.textContent),
		).toEqual(['11', '2'])
	})

	// #1948: on a phone a long name gives way to a short one, and what it leaves out goes under the number.
	it('says a figure by a shorter name on a phone, with the rest under the number', () => {
		render(
			<PageSum
				label="The backups in numbers"
				items={[
					{
						label: 'In Cloudflare R2 Stackstead-apps-backup',
						narrowLabel: 'In storage',
						narrowNote: 'Cloudflare R2 Stackstead-apps-backup',
						value: '61 GB',
					},
				]}
			/>,
		)
		const sum = screen.getByLabelText('The backups in numbers')
		expect(within(sum).getByText('In Cloudflare R2 Stackstead-apps-backup').className).toContain(
			'max-sm:hidden',
		)
		expect(within(sum).getByText('In storage').className).toContain('sm:hidden')
		expect(within(sum).getByRole('definition').textContent).toBe('61 GBCloudflare R2 Stackstead-apps-backup')
	})
})
