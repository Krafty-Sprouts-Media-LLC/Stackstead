import { expect, it } from 'vitest'
import { grewWords } from '@/lib/grew'

const GiB = 1024 ** 3

it('says the week when it is known, else the day, and nothing for little', () => {
	expect(grewWords({ day: GiB, week: 40 * GiB })).toBe('+40 GB this week')
	expect(grewWords({ day: -2 * GiB })).toBe('−2.0 GB since yesterday')
	expect(grewWords({ week: 1000 })).toBe('')
	expect(grewWords(undefined)).toBe('')
})
