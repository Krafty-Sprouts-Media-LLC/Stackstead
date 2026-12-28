// Every motion curve the styles use is one they define (#2391): an unknown
// one makes the whole animation invalid, and nothing moves.
import { readFileSync } from 'node:fs'
import { expect, it } from 'vitest'

it('defines every --ease- it uses', () => {
	const css = readFileSync('src/styles.css', 'utf8')
	const used = new Set([...css.matchAll(/var\((--ease-[\w-]+)/g)].map((m) => m[1]))
	const defined = new Set([...css.matchAll(/^\s*(--ease-[\w-]+):/gm)].map((m) => m[1]))
	const builtIn = ['--ease-in', '--ease-out', '--ease-in-out']
	expect([...used].filter((e) => !defined.has(e) && !builtIn.includes(e))).toEqual([])
})
