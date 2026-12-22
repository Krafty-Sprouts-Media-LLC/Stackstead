// The apps pinned to the workspace menu (redesign/v10 workspace.js W.pins), kept in this browser
// for each workspace: a choice of what to keep in reach, like light or dark, not workspace data.
// Until someone chooses, the menu pins the apps the sidebar listed first before v10: those that
// need you first, five of them (side-lists.tsx sideApps, APPS_SHOWN).
import { useCallback, useSyncExternalStore } from 'react'

const key = (ws: string) => `stackstead.pins.${ws}`
const listeners = new Set<() => void>()

/** The apps (by id) pinned in this workspace, or null while nobody has chosen. */
export function savedPins(ws: string): string[] | null {
	try {
		const raw = localStorage.getItem(key(ws))
		if (raw == null) return null
		const list = JSON.parse(raw)
		return Array.isArray(list) ? list.filter((x): x is string => typeof x === 'string') : null
	} catch {
		return null
	}
}

/** Keeps the pinned apps of a workspace, and tells every menu on screen. */
export function savePins(ws: string, ids: string[]) {
	try {
		localStorage.setItem(key(ws), JSON.stringify(ids))
	} catch {
		// A browser that keeps nothing still shows the choice until the page reloads.
	}
	for (const l of listeners) l()
}

function subscribe(l: () => void) {
	listeners.add(l)
	const onStorage = (e: StorageEvent) => e.key?.startsWith('stackstead.pins.') && l()
	window.addEventListener('storage', onStorage)
	return () => {
		listeners.delete(l)
		window.removeEventListener('storage', onStorage)
	}
}

/** The pinned apps of a workspace (null until chosen), and a way to pin or unpin one. */
export function usePins(ws: string): [string[] | null, (id: string, fallback: string[]) => void] {
	const raw = useSyncExternalStore(
		subscribe,
		() => (ws ? localStorage.getItem(key(ws)) : null),
		() => null,
	)
	const pins = raw == null ? null : savedPins(ws)
	const toggle = useCallback(
		(id: string, fallback: string[]) => {
			const now = savedPins(ws) ?? fallback
			savePins(ws, now.includes(id) ? now.filter((x) => x !== id) : [...now, id])
		},
		[ws],
	)
	return [pins, toggle]
}
