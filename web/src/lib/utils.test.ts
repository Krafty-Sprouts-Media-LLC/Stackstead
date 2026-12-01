/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { cn } from './utils'

const theme = readFileSync(resolve(process.cwd(), 'src/styles.css'), 'utf8')
const named = (kind: string) =>
	[...theme.matchAll(new RegExp(`--${kind}-([a-z0-9-]+):`, 'g'))].map((m) => m[1])

describe('cn', () => {
	it("keeps v6's font sizes beside a text colour", () => {
		for (const size of ['text-title', 'text-ui', 'text-note', 'text-tag'])
			expect(cn(size, 'text-ink-3').split(' ')).toEqual([size, 'text-ink-3'])
	})
	// A size the theme names but cn does not know is taken for a colour and dropped beside one (the sidebar's counts, 2026-12-01).
	it('keeps every size the theme names beside a text colour', () => {
		for (const n of named('text').filter((n) => !n.includes('--')))
			expect(cn(`text-${n}`, 'text-brand-ink').split(' ')).toEqual([`text-${n}`, 'text-brand-ink'])
	})
	it('a later v6 size still replaces an earlier one', () => {
		expect(cn('text-sm', 'text-ui')).toBe('text-ui')
	})
})
