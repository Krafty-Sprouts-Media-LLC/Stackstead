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
})
