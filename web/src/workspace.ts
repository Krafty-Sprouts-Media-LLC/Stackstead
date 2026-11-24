// The workspace in the address (/<its short name>/...) and the signed-in person's role
// in it. Workspaces are separate: nothing on a page mixes two of them.
import { useParams } from '@tanstack/react-router'
import type { Me, Role } from './api/types'
import { useMe } from './auth/session'

const LAST = 'stackstead.workspace'
const RANK: Record<Role, number> = { viewer: 0, developer: 1, admin: 2, owner: 3 }

/** A workspace the person belongs to, with their role in it. */
export type MyWorkspace = Me['workspaces'][number]

/** True when role is at least min (viewer < developer < admin < owner). */
export function atLeast(role: Role | undefined, min: Role): boolean {
	return role != null && RANK[role] >= RANK[min]
}

/** Remembers the workspace last opened in this browser. */
export function rememberWorkspace(id: string) {
	localStorage.setItem(LAST, id)
}

/** The workspace to open by default: the last one opened, else the first. */
export function defaultWorkspace(me: Me): MyWorkspace | undefined {
	const last = localStorage.getItem(LAST)
	return me.workspaces.find((w) => w.id === last) ?? me.workspaces[0]
}

/** The workspace in the address, or undefined outside a workspace. */
export function useWorkspace(): MyWorkspace | undefined {
	const { ws } = useParams({ strict: false }) as { ws?: string }
	const me = useMe()
	return me.data?.workspaces.find((w) => w.id === ws)
}

/** Like useWorkspace, for pages that only render inside a workspace. */
export function useCurrentWorkspace(): MyWorkspace {
	const w = useWorkspace()
	if (!w) throw new Error('useCurrentWorkspace outside a workspace route')
	return w
}
