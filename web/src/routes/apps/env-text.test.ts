// biome-ignore-all lint/suspicious/noTemplateCurlyInString: the strings are ${NAME} references a person types, not templates
// Tests for the .env text rules (#969): reading a pasted file, writing a
// part's values out, which lines changed, and the localhost check.
import { describe, expect, it } from 'vitest'
import {
	envChanges,
	formatEnv,
	looksLikeEnv,
	looksSecret,
	parseEnv,
	pointsAtLocalhost,
} from '@/routes/apps/env-text'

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

describe('round trip (#989): what is written is read back exactly', () => {
	const values = [
		'C:\\data\\app',
		'{"a":1,"b":"two"}',
		'say "hi"',
		'ends with \\',
		'\\n is not a new line here',
		'-----BEGIN KEY-----\nMIIB\nabc==\n-----END KEY-----',
		'line one\r\nline two',
		'tab\there',
		'  spaces kept  ',
		'a # not a comment',
		"it's",
		'k=v&x=y',
		'=starts with equals',
		'',
		'plain',
	]
	for (const value of values) {
		it(`keeps ${JSON.stringify(value)}`, () => {
			const lines = [{ name: 'V', value }]
			const text = formatEnv(lines, [])
			expect(parseEnv(text).lines).toEqual(lines)
			// Saving the text untouched changes nothing.
			expect(envChanges(lines, parseEnv(text).lines)).toEqual([])
		})
	}
	it('writes every value on one line, so a file never splits mid-value', () => {
		const text = formatEnv([{ name: 'KEY', value: 'a\nb\nc' }], [])
		expect(text.split('\n')).toHaveLength(1)
	})
})

describe('pasted .env files the way people write them', () => {
	it('reads a double-quoted value that runs over several lines', () => {
		const r = parseEnv('A=1\nKEY="-----BEGIN-----\nMIIB\n-----END-----"\nB=2')
		expect(r.lines).toEqual([
			{ name: 'A', value: '1' },
			{ name: 'KEY', value: '-----BEGIN-----\nMIIB\n-----END-----' },
			{ name: 'B', value: '2' },
		])
	})
	it('drops a comment after a quoted value, and keeps the value without its quotes', () => {
		const r = parseEnv('A="a b" # note\nB=\'c d\' # note')
		expect(r.lines).toEqual([
			{ name: 'A', value: 'a b' },
			{ name: 'B', value: 'c d' },
		])
	})
	it('takes a single-quoted value exactly as written, backslashes and all', () => {
		expect(parseEnv("P='C:\\new\\table'").lines).toEqual([{ name: 'P', value: 'C:\\new\\table' }])
	})
	it('reads \\n inside double quotes as a new line, and keeps other backslashes', () => {
		expect(parseEnv('A="x\\ny"\nB="C:\\data"').lines).toEqual([
			{ name: 'A', value: 'x\ny' },
			{ name: 'B', value: 'C:\\data' },
		])
	})
	it('reads a quote that is never closed as a plain value on its own line', () => {
		expect(parseEnv('A="open\nB=2').lines).toEqual([
			{ name: 'A', value: '"open' },
			{ name: 'B', value: '2' },
		])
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

describe('looksSecret (#989): a pasted value that is a secret is kept secret, whatever its name', () => {
	it('by its name', () => {
		expect(looksSecret('DB_PASSWORD', 'x')).toBe(true)
		expect(looksSecret('STRIPE_KEY', 'x')).toBe(true)
		expect(looksSecret('SENTRY_DSN', 'x')).toBe(true)
	})
	it('by its value: a private key, an address with a password, a long random token', () => {
		expect(looksSecret('CERT', '-----BEGIN PRIVATE KEY-----\nMIIB\n-----END PRIVATE KEY-----')).toBe(true)
		expect(looksSecret('DB_URL', 'postgres://app:s3cr3t@db:5432/app')).toBe(true)
		expect(looksSecret('UPSTREAM', 'tok9f2Kq7Lm3Np8Rs4Tv6Wx1Yz0Ab5Cd')).toBe(true)
	})
	it('not plain settings', () => {
		expect(looksSecret('LOG_LEVEL', 'info')).toBe(false)
		expect(looksSecret('APP_URL', 'https://telema.kraftysprouts.app/some/long/path/2026')).toBe(false)
		expect(looksSecret('DB_URL', 'postgres://db:5432/app')).toBe(false)
		expect(looksSecret('MAX_WIDTH', '2400')).toBe(false)
		expect(looksSecret('VERSION', '1.2.3')).toBe(false)
		expect(looksSecret('S3_BUCKET', 'telema-files')).toBe(false)
	})
	it('not an address whose password is a reference, which the server fills in (#1197)', () => {
		expect(looksSecret('DB_URL', 'postgres://app:${DB_PASSWORD}@db/app')).toBe(false)
		expect(looksSecret('DB_URL', 'postgres://app:x${DB_PASSWORD}@db/app')).toBe(true)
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
