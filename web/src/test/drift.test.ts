/// <reference types="node" />
// The drift guard (spec 2026-11-23-dashboard-v6-design.md, section 8): the dashboard
// follows the v6 drawing, and this keeps old styling from creeping back. It runs with the tests in CI.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'
import { makeRouter } from '@/router'
import { arbitraryValues, paletteColours, rawColours, unsteppedSpacing } from '@/test/drift'
import { PARITY } from '@/test/parity'
import { COLOUR_OK, PALETTE_OLD, RETIRED } from '@/test/retired'

const SRC = resolve(process.cwd(), 'src')
const files = (readdirSync(SRC, { recursive: true }) as string[])
	.map((f) => f.replaceAll('\\', '/'))
	.filter((f) => /\.(tsx?|css)$/.test(f) && !/\.test\.tsx?$/.test(f) && !f.startsWith('test/'))
const read = (f: string) => readFileSync(join(SRC, f), 'utf8')
/** The guard's own files hold the patterns it looks for. */
const GUARD = new Set(['test/drift.ts', 'test/retired.ts'])
const lineOf = (src: string, hit: string) => src.slice(0, src.indexOf(hit)).split('\n').length

/**
 * Files held to the token rules: all of src/ except shadcn's own building blocks
 * (components/ui/, used as they come) and the guard's own files. Nothing is
 * exempt by being old: a hand-set size anywhere is drift (issue 460).
 */
const TOKEN_FILES = new Set(files.filter((f) => !f.startsWith('components/ui/') && !GUARD.has(f)))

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

describe('unsteppedSpacing', () => {
	it('finds a spacing step the scale does not have', () => {
		expect(
			unsteppedSpacing(
				'className="absolute top-0.625 left-0.625 size-4 gap-1.5 md:px-1.125 translate-x-3.75"',
			),
		).toEqual(['top-0.625', 'left-0.625', 'md:px-1.125'])
		expect(unsteppedSpacing('const v = 0.625; className="h-5.25 w-9"')).toEqual([])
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

	it('every file outside components/ui uses tokens only', () => {
		const hits = [...TOKEN_FILES].flatMap((f) => {
			const src = read(f)
			const bad = [...arbitraryValues(src), ...paletteColours(src)].map((v) => `${f}: ${v}`)
			if (/from '@\/components\/kit'/.test(src)) bad.push(`${f}: imports the old kit`)
			return bad
		})
		expect(hits).toEqual([])
	})

	// #1430: `top-0.625` is not a step of the spacing scale, so Tailwind dropped it and the
	// switch's knob sat off its track on every V7 Settings page.
	it('every spacing class is a step the scale has', () => {
		const hits = [...TOKEN_FILES]
			.filter((f) => f.endsWith('.tsx'))
			.flatMap((f) => unsteppedSpacing(read(f)).map((v) => `${f}: ${v}`))
		expect(hits).toEqual([])
	})

	// #811: `bg-fill` named a colour the theme did not have, so seven boxes drew no
	// background and the page looked unlike the drawing with no error anywhere.
	it('every colour a class names is one the theme has', () => {
		const theme = read('styles.css')
		const known = new Set([...theme.matchAll(/--color-([a-z0-9-]+):/g)].map((m) => m[1]))
		// A size the theme names (--text-lead) is a size, not a colour.
		const sizes = new Set([...theme.matchAll(/--text-([a-z0-9-]+):/g)].map((m) => m[1]))
		const keyword = new Set(['transparent', 'current', 'inherit', 'none', 'white', 'black'])
		// Components only: the stylesheet's own CSS properties (text-shadow, stroke-dashoffset) are not classes.
		const hits = [...TOKEN_FILES]
			.filter((f) => f.endsWith('.tsx'))
			.flatMap((f) =>
				[
					...stripCommentsForColours(read(f)).matchAll(
						/(?<![\w-])(?:[a-z-]+:)*(bg|text|border|ring|stroke|fill|divide|decoration|outline)-([a-z][a-z0-9-]*?)(?:\/\d+)?(?![\w-])/g,
					),
				]
					.map((m) => [m[1], m[2]] as const)
					.filter(
						([kind, name]) =>
							looksLikeColour(kind, name) &&
							!known.has(name) &&
							!keyword.has(name) &&
							!(kind === 'text' && sizes.has(name)),
					)
					.map(([kind, name]) => `${f}: ${kind}-${name}`),
			)
		expect([...new Set(hits)]).toEqual([])
	})

	it('uses no retired piece', () => {
		const hits = files
			.filter((f) => !GUARD.has(f))
			.flatMap((f) =>
				RETIRED.filter((r) => read(f).includes(r.find)).map((r) => `${f}: ${r.find} (${r.why})`),
			)
		expect(hits).toEqual([])
	})

	// One writer of event times (issue 842): lib/format.ts. Reading the time zone's name is fine.
	// Named exceptions: log lines and the log search histogram (a log keeps its own clock), chart
	// axes (a scale, not an event), and dates the server fixes in UTC (billing day, next run).
	const OWN_CLOCK = new Set([
		'lib/format.ts',
		'components/logs7.tsx',
		'routes/apps/part/Logs.tsx',
		'routes/apps/part/Search.tsx',
		'routes/apps/part/stopped.ts',
		'routes/apps/AppMetrics.tsx',
		'routes/apps/part/Metrics.tsx',
		'assistant/Dock.tsx',
		'routes/backups/shared.ts',
	])
	it('writes event times only through lib/format', () => {
		const find = /toLocale(?:Date|Time)String\(|Intl\.DateTimeFormat\((?!\)\.resolvedOptions)/
		const hits = files.filter((f) => !OWN_CLOCK.has(f) && find.test(read(f)))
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

	it('a screen names its files', () => {
		expect(PARITY.filter((s) => s.files.length === 0).map((s) => s.path)).toEqual([])
	})
})

/** Comments hold prose like "text-ok" in explanations; only code counts. */
function stripCommentsForColours(src: string): string {
	return src.replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:'"`])\/\/.*$/gm, '$1')
}

/** Utilities that share a colour's prefix but are not colours: sizes, widths, styles, places. */
const NOT_COLOUR: Record<string, RegExp> = {
	bg: /^(clip-|origin-|blend-|repeat|no-repeat|fixed|local|scroll|cover|contain|center|top|bottom|left|right|linear|radial|conic|gradient|none$)/,
	text: /^(title|title-s|say|head|h2|sec|fine|sline|mono|ui|note|more|tag|figure|smaller|chip|avatar|xs|sm|base|lg|xl|\d*xl|left|right|center|justify|start|end|wrap|nowrap|balance|pretty|ellipsis|clip)$/,
	border: /^(x|y|t|b|l|r|s|e|\d|solid|dashed|dotted|double|hidden|none|collapse|separate|spacing)/,
	ring: /^(\d|inset|offset)/,
	stroke: /^\d/,
	fill: /^none$/,
	divide: /^(x|y|\d|solid|dashed|dotted|double|none)/,
	decoration: /^(\d|solid|dashed|dotted|double|wavy|from-font|auto|clone|slice)/,
	outline: /^(\d|none|hidden|dashed|dotted|double|solid|offset)/,
}
function looksLikeColour(kind: string, name: string): boolean {
	return !NOT_COLOUR[kind]?.test(name)
}
