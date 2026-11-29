// Tests for the .env text rules (#969): reading a pasted file, writing a
// part's values out, which lines changed, and the localhost check.
import { describe, expect, it } from 'vitest'
import { envChanges, formatEnv, looksLikeEnv, parseEnv, pointsAtLocalhost } from '@/routes/apps/env-text'

describe('parseEnv', () => {
	it('skips comments, blank lines, lines with no = and the word export', () => {
		const r = parseEnv('# a comment\n\nexport A=1\nB = two\nnot a line\n  C=3  ')
		expect(r.lines).toEqual([
			{ name: 'A', value: '1' },
			{ name: 'B', value: 'two' },
			{ name: 'C', value: '3' },
		])
		expect(r.bad).toEqual([])
	})
	it('takes off one pair of quotes and keeps an = inside the value', () => {
		const r = parseEnv('URL="https://x.test/?a=b"\nQ=\'it works\'\nE=')
		expect(r.lines).toEqual([
			{ name: 'URL', value: 'https://x.test/?a=b' },
			{ name: 'Q', value: 'it works' },
			{ name: 'E', value: '' },
		])
	})
	it('drops a trailing comment on an unquoted value only', () => {
		const r = parseEnv('A=one # why\nB="two # kept"')
		expect(r.lines).toEqual([
			{ name: 'A', value: 'one' },
			{ name: 'B', value: 'two # kept' },
		])
	})
	it('lists names the server would refuse, and lets the last of a name win', () => {
		const r = parseEnv('my-key=1\nA=1\nA=2')
		expect(r.bad).toEqual(['my-key'])
		expect(r.lines).toEqual([{ name: 'A', value: '2' }])
	})
})

describe('looksLikeEnv', () => {
	it('tells one name from a whole file', () => {
		expect(looksLikeEnv('SMTP_HOST')).toBe(false)
		expect(looksLikeEnv('A=1')).toBe(true)
		expect(looksLikeEnv('A\nB')).toBe(true)
	})
})

describe('formatEnv and envChanges', () => {
	it('writes values, quotes the ones that need it, and names secrets as left out', () => {
		const text = formatEnv(
			[
				{ name: 'A', value: '1' },
				{ name: 'B', value: 'two words' },
				{ name: 'C', value: '' },
			],
			['TOKEN'],
		)
		expect(text).toBe('A=1\nB="two words"\nC=\n# TOKEN is a secret: change it in the list')
		expect(parseEnv(text).lines).toEqual([
			{ name: 'A', value: '1' },
			{ name: 'B', value: 'two words' },
			{ name: 'C', value: '' },
		])
	})
	it('lists only new and changed lines', () => {
		const before = [
			{ name: 'A', value: '1' },
			{ name: 'B', value: '2' },
		]
		const after = [
			{ name: 'A', value: '1' },
			{ name: 'B', value: '3' },
			{ name: 'C', value: '4' },
		]
		expect(envChanges(before, after)).toEqual([
			{ name: 'B', value: '3' },
			{ name: 'C', value: '4' },
		])
	})
})

describe('pointsAtLocalhost', () => {
	it('finds localhost, 127.x and ::1 in a value, and not a name that only contains it', () => {
		expect(pointsAtLocalhost('localhost')).toBe(true)
		expect(pointsAtLocalhost('postgresql://u:p@localhost:5432/app')).toBe(true)
		expect(pointsAtLocalhost('http://127.0.0.1:3000')).toBe(true)
		expect(pointsAtLocalhost('http://[::1]:3000')).toBe(true)
		expect(pointsAtLocalhost('https://localhost.example.com')).toBe(false)
		expect(pointsAtLocalhost('https://telema.app')).toBe(false)
	})
})
