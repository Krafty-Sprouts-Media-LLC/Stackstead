import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

// V10's page is grey and its panels are white (#2046 step 1). An outlined panel that names no
// background shows the page through it, and white words need the darker red and amber behind them.
const root = join(process.cwd(), 'src')
const strings = readdirSync(root, { recursive: true, encoding: 'utf8' })
	.filter((f) => f.endsWith('.tsx') && !f.endsWith('.test.tsx'))
	.flatMap((f) =>
		[...readFileSync(join(root, f), 'utf8').matchAll(/(["'`])((?:(?!\1)[^\n])*)\1/g)].map((m) => ({
			f,
			s: m[2],
		})),
	)

describe('v10 surfaces', () => {
	it('every outlined panel names its background', () => {
		const bare = strings.filter(
			({ s }) =>
				/(^| )rounded-(card|16)( |$)/.test(s) &&
				/(^| )(shadow-line|shadow-ring|ring-1)( |$)/.test(s) &&
				!/(^| )bg-/.test(s),
		)
		expect(bare).toEqual([])
	})

	it('white words never sit on the bright red or amber', () => {
		const pale = strings.filter(
			({ s }) => /(^| )bg-(err|warn)( |$)/.test(s) && /(^| )text-(brand-ink|surface|white)( |$)/.test(s),
		)
		expect(pale).toEqual([])
	})
})
