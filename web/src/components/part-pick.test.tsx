// The part picker: a row of buttons for five parts or fewer, one Part menu above that.
import { fireEvent, render, screen, within } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { EVERY_PART, orderParts, PartPick, type PickPart } from '@/components/part-pick'

const parts = (n: number): PickPart[] =>
	Array.from({ length: n }, (_, i) => ({
		id: `p${i}`,
		name: `Part ${i}`,
		runsCode: i % 2 === 0,
	}))

/** A picker with its own state, as a page holds it. */
function Harness({ list, counts }: { list: PickPart[]; counts?: Record<string, number> }) {
	const [v, setV] = useState(EVERY_PART)
	return (
		<>
			<PartPick parts={list} value={v} onChange={setV} counts={counts} />
			<output data-testid="value">{v}</output>
		</>
	)
}

describe('PartPick with five parts or fewer', () => {
	it('shows Every part first, then one button per part', () => {
		render(<Harness list={parts(3)} />)
		const group = screen.getByRole('radiogroup', { name: 'Part' })
		const buttons = within(group).getAllByRole('radio')
		expect(buttons.map((b) => b.textContent)).toEqual(['Every part', 'Part 0', 'Part 1', 'Part 2'])
		expect(screen.queryByRole('combobox')).toBeNull()
	})

	it('marks the chosen part and changes it on click', () => {
		render(<Harness list={parts(2)} />)
		fireEvent.click(screen.getByRole('radio', { name: 'Part 1' }))
		expect(screen.getByRole('radio', { name: 'Part 1' }).getAttribute('aria-checked')).toBe('true')
		expect(screen.getByTestId('value').textContent).toBe('p1')
	})

	it('shows a count beside a part only when it is above zero', () => {
		render(<Harness list={parts(2)} counts={{ p0: 3, p1: 0 }} />)
		expect(screen.getByRole('radio', { name: /Part 0.*3/ })).toBeTruthy()
		expect(screen.getByRole('radio', { name: 'Part 1' })).toBeTruthy()
	})

	it('uses the row for exactly five parts', () => {
		render(<Harness list={parts(5)} />)
		expect(screen.getAllByRole('radio')).toHaveLength(6)
		expect(screen.queryByRole('combobox')).toBeNull()
	})
})

describe('PartPick with more than five parts', () => {
	it('shows one Part menu with Every part (N) first', () => {
		render(<Harness list={parts(8)} />)
		const menu = screen.getByRole('combobox', { name: 'Part' })
		const options = within(menu).getAllByRole('option')
		expect(options[0].textContent).toBe('Every part (8)')
		expect(screen.queryByRole('radio')).toBeNull()
	})

	it('groups the parts as Runs its code and Keeps its data', () => {
		render(<Harness list={parts(6)} />)
		const groups = Array.from(document.querySelectorAll('optgroup'))
		expect(groups.map((g) => g.label)).toEqual(['Runs its code', 'Keeps its data'])
		expect(
			within(groups[0] as HTMLElement)
				.getAllByRole('option')
				.map((o) => o.textContent),
		).toEqual(['Part 0', 'Part 2', 'Part 4'])
		expect(
			within(groups[1] as HTMLElement)
				.getAllByRole('option')
				.map((o) => o.textContent),
		).toEqual(['Part 1', 'Part 3', 'Part 5'])
	})

	it('leaves out an empty group', () => {
		const onlyCode: PickPart[] = parts(6).map((p) => ({ ...p, runsCode: true }))
		render(<Harness list={onlyCode} />)
		expect(document.querySelectorAll('optgroup')).toHaveLength(1)
	})

	it('shows counts in the menu and changes the value', () => {
		render(<Harness list={parts(6)} counts={{ p1: 2 }} />)
		const menu = screen.getByRole('combobox', { name: 'Part' })
		expect(within(menu).getByRole('option', { name: 'Part 1 · 2' })).toBeTruthy()
		fireEvent.change(menu, { target: { value: 'p3' } })
		expect(screen.getByTestId('value').textContent).toBe('p3')
	})
})

describe('PartPick with its own first choice (Settings: The app)', () => {
	it('names the first choice in the row and in the menu', () => {
		const { unmount } = render(
			<PartPick parts={parts(2)} value={EVERY_PART} onChange={() => {}} everyLabel="The app" />,
		)
		expect(screen.getByRole('radio', { name: 'The app' })).toBeTruthy()
		unmount()
		render(<PartPick parts={parts(6)} value={EVERY_PART} onChange={() => {}} everyLabel="The app" />)
		expect(
			within(screen.getByRole('combobox', { name: 'Part' })).getByRole('option', { name: 'The app' }),
		).toBeTruthy()
	})
})

describe('orderParts', () => {
	it('lists the parts that run code first, then the ones that keep data, each by name (#1032)', () => {
		const list: PickPart[] = [
			{ id: 'a1', name: 'redis', runsCode: false },
			{ id: 'b2', name: 'worker', runsCode: true },
			{ id: 'c3', name: 'postgres', runsCode: false },
			{ id: 'd4', name: 'web', runsCode: true },
		]
		expect(orderParts(list).map((p) => p.name)).toEqual(['web', 'worker', 'postgres', 'redis'])
	})
})
