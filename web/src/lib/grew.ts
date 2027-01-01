// How much something on a server's disk grew (#2524), in a few words beside its size.
import { gb } from '@/lib/format'

/** Bytes more than a day, a week and a month before; one not known is absent. */
export type Grew = { day?: number; week?: number; month?: number }

/** Under this a growth would say 0.0 GB. */
const LEAST = 50 * 1024 ** 2

/** "+40 GB this week", over the week when that is known, else since yesterday; empty for little or nothing known. */
export function grewWords(g: Grew | undefined): string {
	const [n, span] = g?.week != null ? [g.week, 'this week'] : [g?.day ?? 0, 'since yesterday']
	if (Math.abs(n) < LEAST) return ''
	return `${n > 0 ? '+' : '−'}${gb(Math.abs(n))} ${span}`
}
