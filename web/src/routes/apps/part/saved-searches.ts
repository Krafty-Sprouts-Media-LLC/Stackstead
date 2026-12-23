// The log searches someone saved for an app (redesign/v10 diagnostics.js searches81), kept in this
// browser like the pinned apps: the newest first, five at most.
import { useState } from 'react'

/** A saved search: its text, level and part (a part's name, or "all"). */
export interface SavedSearch {
	query: string
	level: string
	part: string
}

const KEEP = 5
const key = (project: string) => `stackstead.log-searches.${project}`
const same = (a: SavedSearch, b: SavedSearch) =>
	a.query === b.query && a.level === b.level && a.part === b.part

/** The searches kept for an app; none when the browser keeps nothing or what it kept cannot be read. */
export function savedSearches(project: string): SavedSearch[] {
	try {
		const list = JSON.parse(localStorage.getItem(key(project)) ?? '[]')
		return Array.isArray(list)
			? list.filter((s) => [s?.query, s?.level, s?.part].every((v) => typeof v === 'string')).slice(0, KEEP)
			: []
	} catch {
		return []
	}
}

/** The saved searches of an app, a way to add one, and a way to take one away. */
export function useSavedSearches(project: string) {
	const [list, setList] = useState(() => savedSearches(project))
	const keep = (next: SavedSearch[]) => {
		setList(next)
		try {
			localStorage.setItem(key(project), JSON.stringify(next))
		} catch {
			// A browser that keeps nothing still shows them until the page reloads.
		}
	}
	return {
		list,
		add: (s: SavedSearch) => keep([s, ...list.filter((x) => !same(x, s))].slice(0, KEEP)),
		remove: (s: SavedSearch) => keep(list.filter((x) => !same(x, s))),
	}
}
