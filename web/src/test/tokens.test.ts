// v6's tokens are the dashboard's tokens (docs/superpowers/plans/2026-11-23-dashboard-v6-foundation.md, Task 1).
/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

// Vitest runs from web/; CSS imports are empty under test, so the file is read from disk.
const css = readFileSync(resolve(process.cwd(), 'src/styles.css'), 'utf8')

const block = (selector: string) => {
	const at = css.indexOf(`${selector} {`)
	return at < 0 ? '' : css.slice(at, css.indexOf('\n}', at))
}
const light = block(':root')
const dark = block('.dark')
/** Our own tokens: the ones with a value of their own, not shadcn's names mapped onto them. */
const own = (b: string) =>
	new Set(
		[...b.matchAll(/^\s*(--[\w-]+):\s*([^;]+);/gm)].filter((m) => !m[2].startsWith('var(')).map((m) => m[1]),
	)

describe('v6 tokens', () => {
	it('light tokens are v6', () => {
		for (const t of [
			'--bg: #ffffff',
			'--side: #f6f7f9',
			'--sunken: #f3f4f7',
			'--line: #e7e9ee',
			'--line-strong: #d6d9e0',
			'--ink: #12151c',
			'--ink-2: #4a5160',
			'--ink-3: #6f7686',
			'--brand: #2b59e6',
			'--brand-soft: #edf1ff',
			'--ok: #108a56',
			'--warn: #ad5f00',
			'--err: #d03b3b',
		])
			expect(light).toContain(t)
	})

	it('dark tokens are v6', () => {
		for (const t of [
			'--bg: #0d0f14',
			'--side: #0a0c10',
			'--ink: #eceef4',
			'--brand: #7392ff',
			'--ok: #44cf8f',
			'--warn: #f0b34a',
			'--err: #ff7d7d',
		])
			expect(dark).toContain(t)
	})

	it('every light token has a dark value', () => {
		const missing = [...own(light)].filter((t) => !own(dark).has(t) && t !== '--radius')
		expect(missing).toEqual([])
	})

	it('the cobalt scale is gone', () => {
		expect(css).not.toContain('cobalt')
	})

	it('status text on its soft background reads at 4.5:1 or more (WCAG AA), light and dark', () => {
		const value = (b: string, name: string) => b.match(new RegExp(`${name}: (#[0-9a-f]{6})`))?.[1] ?? ''
		const lum = (hex: string) => {
			const c = [1, 3, 5].map((i) => Number.parseInt(hex.slice(i, i + 2), 16) / 255)
			const l = c.map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
			return 0.2126 * l[0] + 0.7152 * l[1] + 0.0722 * l[2]
		}
		const ratio = (a: string, b: string) => {
			const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p)
			return (x + 0.05) / (y + 0.05)
		}
		const low: string[] = []
		for (const [name, b] of [
			['light', light],
			['dark', dark],
		] as const)
			for (const t of ['ok', 'warn', 'err']) {
				const r = ratio(value(b, `--${t}-ink`), value(b, `--${t}-soft`))
				if (r < 4.5) low.push(`${name} ${t}: ${r.toFixed(2)}`)
			}
		expect(low).toEqual([])
	})

	it('the scrim behind a sliding menu is dark in both themes', () => {
		expect(light).toMatch(/--scrim: rgb\(10 12 16/)
		expect(dark).toMatch(/--scrim: rgb\(0 0 0/)
	})

	it('a failing part is red in the lane in dark mode too, database or not', () => {
		expect(css).toMatch(/\.dark \.v6-lane-part\[data-bad="true"\][^{]*\{\s*background: var\(--err\)/)
	})
})
