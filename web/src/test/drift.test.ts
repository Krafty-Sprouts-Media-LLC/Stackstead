/// <reference types="node" />
// The drift guard (spec 2026-11-23-dashboard-v6-design.md, section 8): v6 replaces
// the old UI, and this keeps the two from mixing. It runs with the tests in CI.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'
import { makeRouter } from '@/router'
import { arbitraryValues, paletteColours, rawColours } from '@/v6/drift'
import { PARITY } from '@/v6/parity'
import { COLOUR_OK, PALETTE_OLD, RETIRED } from '@/v6/retired'

const SRC = resolve(process.cwd(), 'src')
const files = (readdirSync(SRC, { recursive: true }) as string[])
	.map((f) => f.replaceAll('\\', '/'))
	.filter((f) => /\.(tsx?|css)$/.test(f) && !/\.test\.tsx?$/.test(f) && !f.startsWith('test/'))
const read = (f: string) => readFileSync(join(SRC, f), 'utf8')
/** The guard's own files hold the patterns it looks for. */
const GUARD = new Set(['v6/drift.ts', 'v6/retired.ts'])
const lineOf = (src: string, hit: string) => src.slice(0, src.indexOf(hit)).split('\n').length

/** Files held to v6's rules: every v6 screen's files, v6's own pieces, and the frame. */
const V6_FILES = new Set([
	...PARITY.filter((s) => s.state === 'v6').flatMap((s) => s.files),
	...files.filter((f) => f.startsWith('v6/') && !GUARD.has(f)),
	// The frame. Bell, thing-nav and search stay old until their v6 screens land.
	'shell/shell.tsx',
	'shell/nav.ts',
	'shell/new-menu.tsx',
	'shell/account-menu.tsx',
])

describe('the finders', () => {
	it('finds a raw colour', () => {
		expect(rawColours("className='text-[#ff0000]'")).toEqual(['#ff0000'])
		expect(rawColours('color: oklch(0.5 0.1 20);')).toHaveLength(1)
		expect(rawColours('<path stroke="#fff" />')).toEqual(['#fff'])
	})
	it('does not read an issue number or an anchor as a colour', () => {
		expect(rawColours('// fixed in (#414)')).toEqual([])
		expect(rawColours('{/* The guide stays (#414). */}')).toEqual([])
		expect(rawColours("href='/settings#a1b'")).toEqual([])
	})
	it('finds a palette colour', () => {
		expect(paletteColours("cn('text-emerald-500', 'bg-ink')")).toEqual(['text-emerald-500'])
		expect(paletteColours("'bg-err text-white'")).toEqual(['text-white'])
	})
	it('finds an arbitrary value', () => {
		expect(arbitraryValues('className="w-[232px] text-ink"')).toEqual(['w-[232px]'])
		expect(arbitraryValues('className="md:pt-[22px] [&_svg]:size-4"')).toEqual([
			'md:pt-[22px]',
			'[&_svg]:size-4',
		])
		expect(arbitraryValues('const a = list[0]; type T = string[]')).toEqual([])
	})
})

describe('the dashboard', () => {
	it('has no raw colours outside the token files', () => {
		const ok = new Set([...COLOUR_OK.map((c) => c.file), ...GUARD])
		const hits = files
			.filter((f) => !ok.has(f))
			.flatMap((f) => {
				const src = read(f)
				return rawColours(src).map((c) => `${f}:${lineOf(src, c)} ${c}`)
			})
		expect(hits).toEqual([])
	})

	it("uses Tailwind's palette only in old screens on the shrinking list", () => {
		const ok = new Set([...COLOUR_OK.map((c) => c.file), ...PALETTE_OLD, ...GUARD])
		const hits = files.filter((f) => !ok.has(f) && paletteColours(read(f)).length)
		expect(hits).toEqual([])
		const stale = PALETTE_OLD.filter((f) => !existsSync(join(SRC, f)) || !paletteColours(read(f)).length)
		expect(stale, 'take these off PALETTE_OLD: they no longer use the palette').toEqual([])
	})

	it('v6 files use tokens only', () => {
		const hits = [...V6_FILES].flatMap((f) => {
			const src = read(f)
			const bad = [...arbitraryValues(src), ...paletteColours(src)].map((v) => `${f}: ${v}`)
			if (/from '@\/components\/kit'/.test(src)) bad.push(`${f}: imports the old kit`)
			return bad
		})
		expect(hits).toEqual([])
	})

	it('uses no retired piece', () => {
		const hits = files
			.filter((f) => !GUARD.has(f))
			.flatMap((f) =>
				RETIRED.filter((r) => read(f).includes(r.find)).map((r) => `${f}: ${r.find} (${r.why})`),
			)
		expect(hits).toEqual([])
	})
})

describe('the parity map', () => {
	it('names every route once, and no route that is gone', () => {
		const routes = Object.keys(makeRouter(new QueryClient()).routesByPath).sort()
		const mapped = PARITY.map((s) => s.path)
		expect(mapped.length, 'a route is listed twice').toBe(new Set(mapped).size)
		expect([...mapped].sort()).toEqual(routes)
	})

	it('every file it names exists', () => {
		const missing = PARITY.flatMap((s) => s.files).filter((f) => !existsSync(join(SRC, f)))
		expect(missing).toEqual([])
	})

	it('a v6 screen names its files', () => {
		expect(PARITY.filter((s) => s.state === 'v6' && s.files.length === 0).map((s) => s.path)).toEqual([])
	})
})
