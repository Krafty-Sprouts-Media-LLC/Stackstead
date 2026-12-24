// Puts the last lines of copies that stopped among the lines a search found
// (#960). The drawing (the v6 drawing, views/logs2.js) marks a gone copy's lines
// with a red edge under a banner that names the copy and when it stopped.
// A server keeps its own lines of a copy for 14 days; the control server keeps
// the last ones for 7 days even when that server is away. A line that is in
// both is shown once.
import type { CopyDeath, KeptLine, StoppedCopy } from '@/api/observe'
import { mem } from '@/lib/format'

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
	// Counted, not a set: a copy that kept two identical lines when the search found one
	// still shows the other (#1836).
	const have = new Map<string, number>()
	for (const l of found) {
		const k = `${l.container}|${lineKey(l)}`
		have.set(k, (have.get(k) ?? 0) + 1)
	}
	const from = f.from ? Date.parse(f.from) : -Infinity
	const to = f.to ? Date.parse(f.to) : Infinity
	const text = f.text?.toLowerCase()
	for (const c of mine) {
		for (const l of c.lines) {
			const at = Date.parse(l.at)
			const k = `${c.container}|${lineKey(l)}`
			const n = have.get(k) ?? 0
			if (n > 0) {
				have.set(k, n - 1)
				continue
			}
			if (at < from || at >= to) continue
			if (text && !l.text.toLowerCase().includes(text)) continue
			out.push({ ...make({ ...l, container: c.container, serviceId: c.serviceId }, c), copy: c })
		}
	}
	return out
}

/** A line Stackstead adds to an app's output: a copy stopped here (#1785). */
export type StopMark = KeptLine & { stream: 'stackstead'; serviceId: string }

// A death and a stopped copy (not a replaced one) this close together, of the same copy, are one stop. The
// helper dates a death by Docker's exit, up to 2 minutes before it finds the copy
// stopped (internal/agent/deaths.go exitFresh), and then reads its lines: 3 minutes.
const SAME_STOP_MS = 180_000

function copyName(part: string, copy?: number) {
	return `${part}'s copy${copy ? ` ${copy}` : ''}`
}

/**
 * One line from Stackstead for every copy that stopped in the time searched
 * (#1785): one killed for memory usually writes nothing, and one Docker restarts
 * in place leaves no stopped copy, so without these a crash leaves no trace in
 * Logs or in its download. A death and a stopped copy of the same stop are said once.
 */
export function stopMarks(copies: StoppedCopy[], deaths: CopyDeath[], f: StoppedFilter): StopMark[] {
	const from = f.from ? Date.parse(f.from) : -Infinity
	const to = f.to ? Date.parse(f.to) : Infinity
	const inside = (at: string, serviceId: string) => {
		const t = Date.parse(at)
		return t >= from && t < to && (!f.serviceId || serviceId === f.serviceId)
	}
	const sameStop = (d: CopyDeath, c: StoppedCopy) =>
		d.serviceId === c.serviceId &&
		d.container === c.container &&
		Math.abs(Date.parse(d.at) - Date.parse(c.stoppedAt)) <= SAME_STOP_MS
	// What it had used at the most, when its server kept it (#1795): said only for a stop that
	// is not a memory kill (that one already says why) and not a replaced copy.
	const used = (peak?: number, limit?: number) =>
		peak && peak > 0 ? `, after using ${mem(peak)}${limit && limit > 0 ? ` of its ${mem(limit)}` : ''}` : ''
	const ended = (code: number | null, oom: boolean, peak?: number, limit?: number) =>
		oom
			? `: killed for using all of its memory${code != null ? ` (exit code ${code})` : ''}.`
			: `${code != null ? ` (exit code ${code})` : ''}${used(peak, limit)}.`
	// Each stopped copy tells one death, the nearest to it: several deaths close to one copy
	// are several stops, and the others are said on their own (#1786).
	const told = new Set<CopyDeath>()
	const oomOf = new Map<StoppedCopy, boolean>()
	for (const c of copies) {
		// A replaced copy is stopped by Stackstead, so no death belongs to it: a crash just before
		// a deploy replaced the copy is its own stop (#1851).
		if (c.replaced) continue
		let best: CopyDeath | undefined
		for (const d of deaths) {
			if (told.has(d) || !sameStop(d, c)) continue
			if (
				!best ||
				Math.abs(Date.parse(d.at) - Date.parse(c.stoppedAt)) <
					Math.abs(Date.parse(best.at) - Date.parse(c.stoppedAt))
			)
				best = d
		}
		if (best) {
			told.add(best)
			oomOf.set(c, best.oomKilled)
		}
	}
	const out: StopMark[] = []
	for (const c of copies) {
		if (!inside(c.stoppedAt, c.serviceId)) continue
		const name = copyName(c.part, c.copy)
		const oom = oomOf.get(c) ?? false
		out.push({
			at: c.stoppedAt,
			stream: 'stackstead',
			container: c.container,
			serviceId: c.serviceId,
			text: c.replaced
				? `Stackstead: ${name} was stopped by Stackstead to be replaced.`
				: `Stackstead: ${name} stopped on its own${ended(c.exitCode, oom, c.peakBytes, c.limitBytes)}`,
			level: c.replaced ? undefined : 'error',
		})
	}
	for (const d of deaths) {
		if (!inside(d.at, d.serviceId) || told.has(d)) continue
		out.push({
			at: d.at,
			stream: 'stackstead',
			container: d.container,
			serviceId: d.serviceId,
			text: `Stackstead: ${copyName(d.part, d.copy)} stopped on its own${ended(d.exitCode, d.oomKilled, d.peakBytes, d.limitBytes)}`,
			level: 'error',
		})
	}
	return out
}
