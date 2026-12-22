import { fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import {
	failNote,
	laneCenters,
	MAP_MIN_WIDTH,
	mapMinWidth,
	PartsMap,
	type ShownPart,
} from '@/routes/apps/parts-map'

const part = (over: Partial<ShownPart>): ShownPart => ({
	id: 'p',
	name: 'web',
	kind: 'app',
	role: 'web',
	replicas: 1,
	status: 'running',
	port: 3000,
	public: false,
	domains: [],
	memBytes: 0,
	limitBytes: 0,
	cpuPct: null,
	reaches: [],
	...over,
})

describe('PartsMap', () => {
	it('flags an exception and draws an outside part without a state dot', () => {
		const parts = [
			part({ id: 'w', name: 'web', public: true, reaches: ['c'], exception: 'Keeps its own proxy' }),
			part({ id: 'c', name: 'cache', kind: 'app', role: 'cache' }),
			part({
				id: 'o',
				name: 'Files',
				kind: 'outside',
				role: 'files',
				status: 'outside',
				outside: true,
				where: 'Cloudflare R2, off the server',
			}),
		]
		render(<PartsMap parts={parts} selected={null} onSelect={() => {}} />)
		expect(screen.getByRole('img', { name: 'Exception: Keeps its own proxy' })).toBeTruthy()
		expect(screen.getAllByRole('button', { name: 'Files, Outside the server' }).length).toBeGreaterThan(0)
		expect(screen.getAllByRole('button', { name: 'cache, Running' }).length).toBeGreaterThan(0)
	})

	it('puts a proxy in front of the app, between the internet and the code', () => {
		const parts = [
			part({ id: 'x', name: 'proxy', role: 'proxy', public: true, reaches: ['w'] }),
			part({ id: 'w', name: 'web', public: false }),
		]
		render(<PartsMap parts={parts} selected={null} onSelect={() => {}} />)
		expect(screen.getAllByText('Its own proxy').length).toBeGreaterThan(0)
		expect(screen.getAllByRole('button', { name: 'proxy, Running' }).length).toBeGreaterThan(0)
	})

	it('lays the parts out in lanes and draws a line for each wire', () => {
		const parts = [
			part({ id: 'x', name: 'proxy', role: 'proxy', public: true, reaches: ['w'] }),
			part({ id: 'w', name: 'web', reaches: ['db'] }),
			part({ id: 'db', name: 'PostgreSQL', role: 'database', kind: 'database' }),
		]
		const { container } = render(<PartsMap parts={parts} selected={null} onSelect={() => {}} appId="app1" />)
		const lanes = ['Internet', 'Its own proxy', 'Runs its code', 'Keeps its data']
		for (const t of lanes.slice(1)) expect(screen.getAllByText(t).length).toBeGreaterThan(0)
		const group = screen.getByRole('group', { name: "The app's parts and what reaches what" })
		expect(within(group).getByRole('button', { name: 'web, Running' })).toBeTruthy()
		// The line's own words are the tooltip, so a hover says what it is.
		expect(container.querySelector('path[data-wire="w>db"] title')?.textContent).toBe(
			'web reaches PostgreSQL',
		)
	})

	it('shows a list in two groups when there are more than ten parts', () => {
		const many = Array.from({ length: 11 }, (_, i) => part({ id: `c${i}`, name: `app${i}` }))
		render(<PartsMap parts={many} selected={null} onSelect={() => {}} appId="big" />)
		expect(screen.getByRole('list', { name: "The app's parts" })).toBeTruthy()
		expect(screen.queryByRole('group', { name: "The app's parts and what reaches what" })).toBeNull()
	})

	it('remembers the Map or List choice per app', () => {
		const store = new Map<string, string>()
		vi.stubGlobal('localStorage', {
			getItem: (k: string) => store.get(k) ?? null,
			setItem: (k: string, v: string) => store.set(k, v),
		})
		const parts = [part({ id: 'w', name: 'web' })]
		const { unmount } = render(<PartsMap parts={parts} selected={null} onSelect={() => {}} appId="keep" />)
		fireEvent.click(screen.getByRole('radio', { name: 'List' }))
		expect(store.get('stackstead.partsMap.keep')).toBe('list')
		unmount()
		render(<PartsMap parts={parts} selected={null} onSelect={() => {}} appId="keep" />)
		expect(screen.getByRole('radio', { name: 'List' }).getAttribute('aria-checked')).toBe('true')
		expect(screen.queryByRole('group', { name: "The app's parts and what reaches what" })).toBeNull()
	})
})

describe('PartsMap width', () => {
	afterEach(() => vi.unstubAllGlobals())

	it('a map narrower than 620 px is a list, with the reason in words', () => {
		vi.spyOn(Element.prototype, 'getBoundingClientRect').mockReturnValue({
			width: 400,
			height: 300,
			top: 0,
			left: 0,
			right: 400,
			bottom: 300,
			x: 0,
			y: 0,
			toJSON() {},
		} as DOMRect)
		vi.stubGlobal(
			'ResizeObserver',
			class {
				cb: () => void
				constructor(cb: () => void) {
					this.cb = cb
				}
				observe() {
					this.cb()
				}
				disconnect() {}
			},
		)
		render(
			<PartsMap
				parts={[part({ id: 'w', name: 'web' })]}
				selected={null}
				onSelect={() => {}}
				appId="narrow"
			/>,
		)
		expect(screen.getByText(/The map needs more room here, so this is the list/)).toBeTruthy()
		vi.restoreAllMocks()
	})
})

describe('PartsMap lines and list (#974)', () => {
	const parts = [
		part({ id: 'w', name: 'web', public: true, reaches: ['db', 'c'], status: 'crashed' }),
		part({ id: 'db', name: 'PostgreSQL', role: 'database', kind: 'database' }),
		part({ id: 'c', name: 'Valkey', role: 'cache' }),
		part({
			id: 'o',
			name: 'Files',
			kind: 'outside',
			role: 'files',
			status: 'outside',
			outside: true,
			where: 'Cloudflare R2, off the server',
		}),
	]

	it('says the peak beside the memory now, in the viewer’s time (#1795)', () => {
		const MB = 1024 ** 2
		const at = new Date()
		at.setHours(5, 31, 0, 0)
		const busy = part({
			id: 'b',
			name: 'busy',
			memBytes: 146 * MB,
			limitBytes: 768 * MB,
			cpuPct: 3,
			peakBytes: 690 * MB,
			peakAt: at.toISOString(),
		})
		const calm = part({
			id: 'c',
			name: 'calm',
			memBytes: 146 * MB,
			cpuPct: 3,
			peakBytes: 146 * MB,
			peakAt: at.toISOString(),
		})
		// Two copies: the peak is one copy's, so it is compared with a copy's share of what they use now.
		const pair = part({
			id: 'd',
			name: 'pair',
			copies: 2,
			memBytes: 400 * MB,
			cpuPct: 3,
			peakBytes: 300 * MB,
			peakAt: at.toISOString(),
		})
		const old = part({ id: 'o', name: 'old', memBytes: 146 * MB, cpuPct: 3 })
		render(<PartsMap parts={[busy, calm, pair, old]} selected={null} onSelect={() => {}} />)
		expect(screen.getByRole('button', { name: /^busy/ }).textContent).toContain('peaked 690 MB at 05:31')
		expect(screen.getByRole('button', { name: /^busy/ }).textContent).not.toContain('one copy')
		// No higher than now, or an older server that sends none: nothing is added.
		expect(screen.getByRole('button', { name: /^calm/ }).textContent).not.toContain('peaked')
		expect(screen.getByRole('button', { name: /^pair/ }).textContent).toContain('one copy peaked 300 MB')
		expect(screen.getByRole('button', { name: /^old/ }).textContent).not.toContain('peaked')
	})

	it('says what an outside part is, not "No numbers"', () => {
		render(<PartsMap parts={parts} selected={null} onSelect={() => {}} />)
		const files = screen.getAllByRole('button', { name: 'Files, Outside the server' })[0]
		expect(files.textContent).toContain('Cloudflare R2, off the server')
		expect(files.textContent).not.toContain('No numbers')
	})

	it('names the variable in a line, and a failing part keeps its stopping words', () => {
		const { container } = render(<PartsMap parts={parts} selected={null} onSelect={() => {}} />)
		const labels = [...container.querySelectorAll('[data-wire]')].map((x) => x.getAttribute('aria-label'))
		expect(labels).toContain('web reaches PostgreSQL, but keeps stopping')
		expect(labels).toContain('web reaches Valkey, but keeps stopping')
	})

	it('a line can be focused, and its words show', () => {
		const { container } = render(<PartsMap parts={parts} selected={null} onSelect={() => {}} />)
		const wire = container.querySelector('[data-wire="w>db"]') as SVGPathElement
		expect(wire.getAttribute('tabindex')).toBe('0')
		fireEvent.focus(wire)
		expect(screen.getByText(/^web reaches PostgreSQL\b/, { selector: 'b' })).toBeTruthy()
		fireEvent.blur(wire)
		expect(screen.queryByText(/^web reaches PostgreSQL\b/, { selector: 'b' })).toBeNull()
	})

	it('the list joins the internet, what a part reaches and what uses it, and shows the problem', () => {
		localStorage.setItem('stackstead.partsMap.app9', 'list')
		render(<PartsMap parts={parts} selected={null} onSelect={() => {}} appId="app9" />)
		expect(screen.getByText('Reached from the internet · Reaches PostgreSQL, Valkey')).toBeTruthy()
		expect(screen.getAllByText('Used by web')).toHaveLength(2)
		expect(screen.getByText('Keeps stopping')).toBeTruthy()
		expect(failNote('unhealthy')).toBe('Fails its health check')
		expect(failNote('failed')).toBe('Its last start failed')
		localStorage.clear()
	})

	// #1199: a part in trouble says why: an alert's own title, or which way its
	// deploy failed; "Its last start failed" only when its own start did.
	it('a part in trouble says the real reason, on the map and in the list', () => {
		const parts = [
			part({ id: 'w', name: 'web', status: 'failed', why: 'web does not answer on /health', reaches: ['d'] }),
			part({
				id: 'd',
				name: 'db',
				kind: 'database',
				role: 'database',
				status: 'failed',
				why: 'Its last deploy failed',
			}),
		]
		const { unmount } = render(<PartsMap parts={parts} selected={null} onSelect={() => {}} appId="app7" />)
		expect(screen.getAllByText('web does not answer on /health').length).toBeGreaterThan(0)
		expect(screen.getAllByText('Its last deploy failed').length).toBeGreaterThan(0)
		expect(screen.queryByText('Its last start failed')).toBeNull()
		unmount()
		localStorage.setItem('stackstead.partsMap.app7', 'list')
		render(<PartsMap parts={parts} selected={null} onSelect={() => {}} appId="app7" />)
		expect(screen.getByText('web does not answer on /health')).toBeTruthy()
		expect(screen.queryByText('Its last start failed')).toBeNull()
		localStorage.clear()
	})
})

describe('the map’s lanes sit where the drawing puts them (#1090)', () => {
	it('centres Visitors, the code and the data as drawn', () => {
		expect(laneCenters(2, true)).toEqual([9, 40, 77])
		expect(laneCenters(2, false)).toEqual([40, 77])
		expect(laneCenters(1, true)).toEqual([10, 55])
	})
	it('shows a list rather than boxes that overlap or leave the map', () => {
		// Visitors' 60 px half at 9% needs 667 px; the usual app's map is wider at 1536.
		expect(mapMinWidth(2, true)).toBe(667)
		expect(mapMinWidth(1, false)).toBe(MAP_MIN_WIDTH)
		// Four lanes sit closer than drawn, so a proxy app's map fits at 1536 (owner, #1361), beside
		// v10's frame too (#2046 step 2).
		expect(mapMinWidth(3, true)).toBe(691)
	})
})
