// Guards against offering a saved Stackstead login in a service credential field.
import { readdirSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { expect, it } from 'vitest'

const src = resolve(process.cwd(), 'src')
const passwordAgain = new Set([
	'routes/backups/KeyChange.tsx',
	'routes/backups/KeyGive.tsx',
	'routes/settings/GitHubFollows.tsx',
	'routes/settings/TwoStepSettings.tsx',
])

it('uses SecretInput for credentials other than the current login password', () => {
	const fields = (readdirSync(src, { recursive: true }) as string[])
		.map((file) => file.replaceAll('\\', '/'))
		.filter(
			(file) => file.endsWith('.tsx') && !file.endsWith('.test.tsx') && !file.startsWith('routes/auth/'),
		)
	const hits = fields.flatMap((file) => {
		const source = readFileSync(join(src, file), 'utf8')
		const passwords = [...source.matchAll(/\btype\s*(?:=\s*\{?\s*|:\s*)['"]password['"]/g)]
		const current = source.match(/\bautoComplete=['"]current-password['"]/g)?.length ?? 0
		return passwords.length === (passwordAgain.has(file) ? Math.min(current, 1) : 0) ? [] : [file]
	})
	expect(hits).toEqual([])
})
