// One row for each name (#2478, redesign/variables): puts an app's variables together by name, each
// value once with the parts that really read it, and says where a part's own empty value keeps it
// from the one set for every part (#2479). No screen here, only the working out.
import type { VarEntry } from '@/routes/services/queries'

/** Where a variable goes, as the server says it. */
export type Reach = Partial<Pick<VarEntry, 'scope' | 'serviceId' | 'limitedTo'>>

/**
 * The parts a variable reaches, by what the server says (#900). A variable with
 * no scope gets one from its place. 'none': limited only to parts since removed.
 */
export function scopeOf(v: Reach): 'all' | 'parts' | 'part' | 'none' {
	if (v.scope) return v.scope
	if (v.serviceId) return 'part'
	return v.limitedTo?.length ? 'parts' : 'all'
}

type Named = { id: string; name: string }

/** One value of a name: the parts that read it, and the rows it is kept in. */
export type NameValue = {
	/** The row to show and to reveal. */
	row: VarEntry
	rows: VarEntry[]
	empty: boolean
	/** The ids of the parts that read it; none when every part has its own. */
	parts: string[]
}

/** One name of the list. */
export type NameGroup = {
	name: string
	rows: VarEntry[]
	values: NameValue[]
	/** The value kept for every part, or for some at once. */
	shared?: VarEntry
	/** The parts whose own empty value keeps them from the shared one, with that value's id. */
	unused: { part: string; id: string }[]
	secret: boolean
	/** The rows that wait for the next deployment. */
	staged: VarEntry[]
	/** Every row of it is to be removed. */
	gone: boolean
}

export const isEmpty = (v: VarEntry) => !v.follows && (v.empty || (!v.secret && v.value === ''))

/** Whether two rows hold one value. A secret's is never here: the server says which are the same. */
function sameValue(a: VarEntry, b: VarEntry): boolean {
	if ((a.asFile ?? '') !== (b.asFile ?? '')) return false
	if (isEmpty(a) || isEmpty(b)) return isEmpty(a) === isEmpty(b)
	if (a.secret || b.secret) return a.id === b.id || (!!a.sameAs && a.sameAs === b.sameAs)
	return a.value === b.value
}

/** Puts one name's rows together, for the app's parts in their order. */
export function groupName(name: string, rows: VarEntry[], parts: Named[]): NameGroup {
	const staged = rows.filter((v) => v.pending)
	const gone = rows.every((v) => v.pending === 'deleted')
	// What the next deployment uses; a name on its way out still shows what it was.
	const live = gone ? rows : rows.filter((v) => v.pending !== 'deleted')
	const shared = live.find((v) => !v.serviceId)
	const values: NameValue[] = []
	const unused: NameGroup['unused'] = []
	for (const p of parts) {
		const own = live.find((v) => v.serviceId === p.id)
		const reach =
			shared && (scopeOf(shared) === 'all' || (shared.limitedTo ?? []).includes(p.id)) ? shared : undefined
		const row = own && !own.follows ? own : (reach ?? own)
		if (!row) continue
		// A reference to its own name with nothing to read comes out empty.
		const empty = isEmpty(row) || !!row.follows
		let at = values.find((x) => (empty ? x.empty : !x.empty && sameValue(x.row, row)))
		if (!at) {
			at = { row, rows: [], empty, parts: [] }
			values.push(at)
		}
		at.parts.push(p.id)
		for (const r of [row, own]) if (r && !at.rows.includes(r)) at.rows.push(r)
		if (own && reach && isEmpty(own) && !isEmpty(reach) && !gone) unused.push({ part: p.id, id: own.id })
	}
	if (shared && !values.some((x) => x.rows.includes(shared)))
		values.unshift({ row: shared, rows: [shared], empty: isEmpty(shared), parts: [] })
	return { name, rows, values, shared, unused, secret: rows.some((v) => v.secret), staged, gone }
}

/** Every name once, in the order the list gives them. */
export function groupNames(rows: VarEntry[], parts: Named[]): NameGroup[] {
	const by = new Map<string, VarEntry[]>()
	for (const v of rows) by.set(v.name, [...(by.get(v.name) ?? []), v])
	return [...by].map(([name, vs]) => groupName(name, vs, parts)).filter((g) => g.values.length > 0)
}

/** Names in a sentence: "web", "web and worker", "web, worker and jobs". */
export const listed = (names: string[]) =>
	names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`

/** Who reads a value, in few words: "Every part", "web", "web and worker", "web and 3 others". */
export function whoReads(ids: string[], parts: Named[]): string {
	const names = parts.filter((p) => ids.includes(p.id)).map((p) => p.name)
	if (names.length === 0) return 'No part'
	if (names.length === parts.length) return 'Every part'
	return names.length < 3 ? names.join(' and ') : `${names[0]} and ${names.length - 1} others`
}

/** The same after "Empty on": "all 5 parts" or "both parts" rather than "Every part". */
export const emptyOn = (ids: string[], parts: Named[]) =>
	parts.length > 1 && ids.length === parts.length
		? ids.length === 2
			? 'both parts'
			: `all ${ids.length} parts`
		: listed(parts.filter((p) => ids.includes(p.id)).map((p) => p.name))
