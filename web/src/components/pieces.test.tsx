// v6's pieces used by Home and the screens after it.
import { fireEvent, render, screen, within } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { Empty } from '@/components/empty'
import { Figures } from '@/components/figures'
import { appHue, Lane } from '@/components/lane'
import { Meter } from '@/components/meter'
import { Problem } from '@/components/problem'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { Table } from '@/components/table'
import { TooltipProvider } from '@/components/ui/tooltip'

/** A Seg with its own state, for the keyboard test. */
function SizePick() {
	const [v, setV] = useState<'a' | 'b' | 'c'>('a')
	return (
		<Seg
			label="Size"
			value={v}
			onChange={setV}
			options={[
				['a', 'Small'],
				['b', 'Medium'],
				['c', 'Large'],
			]}
		/>
	)
}

const wrap = (ui: React.ReactNode) => render(<TooltipProvider>{ui}</TooltipProvider>)

describe('Figures', () => {
	it('shows each label, value, unit and note, with a live dot when live', () => {
		wrap(
			<Figures
				items={[
					{ label: 'Requests, last minute', value: '362', live: true, note: 'All apps' },
					{ label: 'Failed', value: '0.18', unit: '%', hint: 'Answers of 500 and above.' },
				]}
			/>,
		)
		const first = screen.getByText('Requests, last minute').closest('div') as HTMLElement
		expect(within(first).getByText('362')).toBeInTheDocument()
		expect(within(first).getByText('All apps')).toBeInTheDocument()
		expect(first.querySelector('[data-live]')).not.toBeNull()
		expect(screen.getByText('%')).toBeInTheDocument()
		expect(screen.getByRole('note', { name: 'Answers of 500 and above.' })).toBeInTheDocument()
	})
})

describe('Problem', () => {
	it('shows the title, the cause and its actions', () => {
		wrap(
			<Problem tone="err" title="edge-01 is not reporting" cause="Not since 21:53.">
				<button type="button">Open the server</button>
			</Problem>,
		)
		expect(screen.getByText('edge-01 is not reporting')).toBeInTheDocument()
		expect(screen.getByText('Not since 21:53.')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Open the server' })).toBeInTheDocument()
	})
})

describe('Lane', () => {
	it('sizes each app by its parts and marks data parts and failing ones', () => {
		wrap(
			<Lane
				totalBytes={1000}
				systemBytes={100}
				apps={[
					{
						id: 'p1',
						name: 'Telema',
						href: '/w1/apps/p1',
						hue: 222,
						parts: [
							{ name: 'pg', bytes: 300, data: true, bad: false, live: false },
							{ name: 'web', bytes: 200, data: false, bad: true, live: false },
						],
					},
				]}
			/>,
		)
		const app = screen.getByRole('link', { name: 'Telema' })
		expect(app.style.flexBasis).toBe('50%')
		const stripes = app.querySelectorAll('[data-part]')
		expect(stripes).toHaveLength(2)
		expect(stripes[0]).toHaveAttribute('data-kind', 'data')
		expect(stripes[1]).toHaveAttribute('data-bad', 'true')
	})

	// #1954: a name shows only when it fits its block, whole, never clipped mid-word.
	it("shows an app's name only when it fits its block", () => {
		const widths = new Map([
			['Wide', [200, 60]],
			['Narrow', [40, 60]],
		])
		const cw = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (
			this: HTMLElement,
		) {
			const name = this.getAttribute('aria-label') ?? ''
			return widths.get(name)?.[0] ?? 0
		})
		const sw = vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(function (
			this: HTMLElement,
		) {
			const name = this.textContent ?? ''
			return widths.get(name)?.[1] ?? 0
		})
		const part = (name: string) => ({ name, bytes: 100, data: false, bad: false, live: false })
		wrap(
			<Lane
				totalBytes={1000}
				systemBytes={0}
				apps={[
					{ id: 'a', name: 'Wide', href: '/w1/apps/a', hue: 10, parts: [part('web')] },
					{ id: 'b', name: 'Narrow', href: '/w1/apps/b', hue: 200, parts: [part('web')] },
				]}
			/>,
		)
		expect(within(screen.getByRole('link', { name: 'Wide' })).getByText('Wide')).toBeVisible()
		expect(within(screen.getByRole('link', { name: 'Narrow' })).queryByText('Narrow')).toBeNull()
		cw.mockRestore()
		sw.mockRestore()
	})

	it('a stable hue per app name', () => {
		expect(appHue('Telema')).toBe(appHue('Telema'))
		expect(appHue('Telema')).toBeGreaterThanOrEqual(0)
		expect(appHue('Telema')).toBeLessThan(360)
		expect(appHue('Telema')).not.toBe(appHue('Bingegy'))
	})
})

describe('Meter and Section', () => {
	it('a meter turns warn at 80% and err at 90%', () => {
		const { container } = wrap(
			<>
				<Meter pct={50} label="CPU" />
				<Meter pct={85} label="Memory" />
				<Meter pct={95} label="Disk" />
			</>,
		)
		const bars = container.querySelectorAll('[role="meter"] > span')
		expect(bars[0].className).toContain('bg-ink-2')
		expect(bars[1].className).toContain('bg-warn')
		expect(bars[2].className).toContain('bg-err')
	})

	it('a section has a heading with its count and an action', () => {
		wrap(
			<Section title="For you" count={2} action={<a href="/x">All</a>}>
				body
			</Section>,
		)
		expect(screen.getByRole('heading', { name: /For you/ })).toHaveTextContent('2')
		expect(screen.getByRole('link', { name: 'All' })).toBeInTheDocument()
	})

	it("a section's hint is beside its heading, not part of its name", () => {
		wrap(
			<Section title="Your addresses" hint="Each one is checked every minute.">
				body
			</Section>,
		)
		expect(screen.getByRole('heading', { name: 'Your addresses' })).toBeInTheDocument()
	})

	it('a segmented switch is one tab stop, and the arrow keys move the choice', () => {
		render(<SizePick />)
		const [a, b, c] = screen.getAllByRole('radio')
		expect(a).toHaveAttribute('tabindex', '0')
		expect(b).toHaveAttribute('tabindex', '-1')
		fireEvent.keyDown(a, { key: 'ArrowRight' })
		expect(b).toHaveAttribute('aria-checked', 'true')
		expect(b).toHaveFocus()
		fireEvent.keyDown(b, { key: 'ArrowLeft' })
		expect(a).toHaveAttribute('aria-checked', 'true')
		fireEvent.keyDown(a, { key: 'ArrowLeft' })
		expect(c).toHaveAttribute('aria-checked', 'true')
	})

	it("a section's note stays on screen, apart from its heading", () => {
		wrap(
			<Section title="Tokens" note="Tokens are never shown again after saving.">
				body
			</Section>,
		)
		expect(screen.getByText('Tokens are never shown again after saving.')).toBeVisible()
		expect(screen.getByRole('heading', { name: 'Tokens' })).toBeInTheDocument()
	})

	it('a state word says the state in words and hides its dot from screen readers', () => {
		const { container } = render(<StateWord tone="err">Failing</StateWord>)
		expect(screen.getByText('Failing')).toHaveClass('text-err-ink')
		expect(container.querySelector('[aria-hidden="true"]')).toHaveClass('bg-err')
	})

	it('a table shows its empty text with no rows, and named headers and cells with rows', () => {
		const cols = [{ id: 'n', h: 'Name', cell: (r: { n: string }) => r.n }]
		const { rerender } = render(
			<Table label="Things" rows={[]} rowKey={(r) => r.n} cols={cols} empty="Nothing yet." />,
		)
		expect(screen.getByText('Nothing yet.')).toBeInTheDocument()
		rerender(
			<Table label="Things" rows={[{ n: 'web' }]} rowKey={(r) => r.n} cols={cols} empty="Nothing yet." />,
		)
		const table = screen.getByRole('table', { name: 'Things' })
		expect(within(table).getByRole('columnheader', { name: 'Name' })).toBeInTheDocument()
		expect(within(table).getByRole('cell', { name: 'web' })).toBeInTheDocument()
	})

	it('an empty state says what is missing and offers its step', () => {
		render(<Empty title="No apps yet" text="Add one." action={<button type="button">Add an app</button>} />)
		expect(screen.getByText('No apps yet')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Add an app' })).toBeInTheDocument()
	})
})

describe('Seg that fits a phone (#1779)', () => {
	it('sets its choices two to a row, each as wide, only when asked', () => {
		const opts: [string, string][] = [
			['512', '512 MB'],
			['768', '768 MB'],
			['1024', '1 GB'],
			['2048', '2 GB'],
		]
		const { rerender } = render(<Seg label="Memory" value="1024" options={opts} onChange={() => {}} fit />)
		const group = screen.getByRole('radiogroup', { name: 'Memory' })
		expect(group).toHaveClass('max-sm:grid', 'max-sm:grid-cols-2', 'max-sm:w-full')
		for (const b of within(group).getAllByRole('radio')) expect(b).toHaveClass('justify-center')
		rerender(<Seg label="Memory" value="1024" options={opts} onChange={() => {}} />)
		expect(screen.getByRole('radiogroup', { name: 'Memory' })).not.toHaveClass('max-sm:grid')
	})
})
