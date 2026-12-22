// The dashboard's tokens: v10's values (redesign/v10/HANDOFF.md, #2046) under the names the screens already use.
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

// V10's tokens (redesign/v10/HANDOFF.md, "Step 1: the tokens", #2046): the same names the
// screens already use, given the drawing's values. The page is grey and panels are white.
const TABLE: [name: string, light: string, dark: string][] = [
	['--bg', '#f6f7fb', '#10121c'],
	['--surface', '#ffffff', '#191d2b'],
	['--sunken', '#f4f5f9', '#222637'],
	['--fill-2', '#e9ebf2', '#30364a'],
	['--line', '#e6e8ef', '#2a3042'],
	['--line-strong', '#d9dce7', '#383e51'],
	['--ink', '#191c2c', '#f1f3fc'],
	['--ink-2', '#52596e', '#c0c5d8'],
	['--ink-3', '#60687f', '#9ca4bf'],
	['--brand', '#6250eb', '#a092ff'],
	['--run', '#6250eb', '#a092ff'],
	['--data', '#6250eb', '#a092ff'],
	['--brand-2', '#5040d4', '#b9afff'],
	['--brand-soft', '#f0eeff', '#302d53'],
	['--run-soft', '#f0eeff', '#302d53'],
	['--brand-ink', '#ffffff', '#18132b'],
	['--ok', '#13ab79', '#44cf8f'],
	['--ok-ink', '#06714e', '#44cf8f'],
	['--ok-soft', '#e5f8f0', '#0f2a1f'],
	['--warn', '#ee9819', '#f0b34a'],
	['--warn-ink', '#985307', '#f0b34a'],
	['--warn-soft', '#fff3df', '#2d2410'],
	['--err', '#e6495f', '#ff7d7d'],
	['--err-ink', '#ba2e47', '#ff7d7d'],
	['--err-soft', '#ffebee', '#351819'],
	['--rail', '#171a29', '#141723'],
	['--rail-text', '#c3c8d9', '#c3c8d9'],
	['--rail-label', '#929ab3', '#929ab3'],
	['--rail-line', '#2c3041', '#2c3041'],
	['--compare', '#acb2c6', '#656e8a'],
]

describe('v10 tokens', () => {
	it('light tokens are v10', () => {
		for (const [name, value] of TABLE) expect(light).toContain(`${name}: ${value};`)
	})

	it('dark tokens are v10', () => {
		for (const [name, , value] of TABLE) expect(dark).toContain(`${name}: ${value};`)
	})

	it('the page and the panels on it are no longer the same colour', () => {
		const value = (b: string, name: string) => b.match(new RegExp(`\\n\\t${name}: ([^;]+);`))?.[1]
		expect(value(light, '--bg')).not.toBe(value(light, '--surface'))
		expect(value(dark, '--bg')).not.toBe(value(dark, '--surface'))
	})

	it('the old blue is gone', () => {
		expect(css).not.toMatch(/#2b59e6|#7392ff|rgb\(43 89 230/)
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
		expect(css).toMatch(/\.dark \.lane-part\[data-bad="true"\][^{]*\{\s*background: var\(--err\)/)
	})
})
