// The last places a person opened in a workspace, for Find anything with
// nothing typed. Kept in this browser only; a browser that refuses storage
// simply shows none.

/** A place to go back to. */
export interface Place {
	label: string
	hint?: string
	href: string
}

const KEY = (ws: string) => `stackstead.recent.${ws}`

/** At most this many places are kept. */
export const RECENT_MAX = 5

/** The last places opened in workspace ws, newest first. */
export function recentPlaces(ws: string): Place[] {
	try {
		const raw = localStorage.getItem(KEY(ws))
		const list = raw ? (JSON.parse(raw) as Place[]) : []
		return Array.isArray(list) ? list.slice(0, RECENT_MAX) : []
	} catch {
		return []
	}
}

/** Puts place first among workspace ws's recent places. */
export function rememberPlace(ws: string, place: Place) {
	try {
		const list = [place, ...recentPlaces(ws).filter((p) => p.href !== place.href)].slice(0, RECENT_MAX)
		localStorage.setItem(KEY(ws), JSON.stringify(list))
	} catch {
		// Storage refused: nothing to remember.
	}
}
