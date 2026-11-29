// Puts the last lines of copies that stopped among the lines a search found
// (#960). The drawing (redesign/v6/views/logs2.js) marks a gone copy's lines
// with a red edge under a banner that names the copy and when it stopped.
// A server keeps its own lines of a copy for 14 days; the control server keeps
// the last ones for 7 days even when that server is away. A line that is in
// both is shown once.
import type { KeptLine, StoppedCopy } from '@/api/observe'

/** What decides which stopped lines belong in the result on screen. */
export interface StoppedFilter {
	from?: string
	to?: string
	/** The text searched for, matched as it is written, whatever its case. */
	text?: string
	/** Only this part's copies (one part chosen). */
	serviceId?: string
}

const lineKey = (l: { at: string; text: string }) => `${Date.parse(l.at)}|${l.text}`
const time = (iso: string) => new Date(iso).toLocaleTimeString([], { hour12: false })

/** "From Worker's copy 2, which stopped on its own at 20:43:13 (exit code 1)". */
export function bannerText(c: StoppedCopy, partName: string): string {
	const what = c.replaced ? 'which was replaced' : 'which stopped on its own'
	const code = c.exitCode != null ? ` (exit code ${c.exitCode})` : ''
	return `From ${partName}'s copy${c.copy ? ` ${c.copy}` : ''}, ${what} at ${time(c.stoppedAt)}${code}`
}

/**
 * Returns the found lines, each marked with its stopped copy when it came from
 * one, plus the kept lines of stopped copies the search did not find that match
 * its time, text and part. `make` builds a line of the caller's own kind from a
 * kept line and its copy. The result is not sorted.
 */
export function withStopped<T extends KeptLine>(
	found: T[],
	copies: StoppedCopy[],
	f: StoppedFilter,
	make: (l: KeptLine, c: StoppedCopy) => T,
): (T & { copy?: StoppedCopy })[] {
	const mine = copies.filter((c) => !f.serviceId || c.serviceId === f.serviceId)
	const byContainer = new Map(mine.map((c) => [`${c.serviceId}|${c.container}`, c]))
	const out: (T & { copy?: StoppedCopy })[] = found.map((l) => {
		const copy = byContainer.get(`${l.serviceId ?? f.serviceId ?? ''}|${l.container}`)
		return copy ? { ...l, copy } : l
	})
	const have = new Set(found.map((l) => `${l.container}|${lineKey(l)}`))
	const from = f.from ? Date.parse(f.from) : -Infinity
	const to = f.to ? Date.parse(f.to) : Infinity
	const text = f.text?.toLowerCase()
	for (const c of mine) {
		for (const l of c.lines) {
			const at = Date.parse(l.at)
			if (have.has(`${c.container}|${lineKey(l)}`)) continue
			if (at < from || at >= to) continue
			if (text && !l.text.toLowerCase().includes(text)) continue
			out.push({ ...make({ ...l, container: c.container, serviceId: c.serviceId }, c), copy: c })
		}
	}
	return out
}
