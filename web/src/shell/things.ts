// What each kind of thing lists in the sidebar when you open one, from the
// redesign (redesign/v3/shell.js THINGS) and the new frame's design
// (docs/superpowers/specs/2026-11-16-new-frame-design.md, "The frame").
// Only sections that are built are listed; each has its own address.
import type { Role } from '@/api/types'

/** A kind of thing that has sections. */
export type ThingKind = 'database' | 'project' | 'server' | 'settings'

/** One section of a thing. */
export interface Section {
	id: string
	label: string
	/** The least role that may open it. */
	minRole?: Role
	/** Only instance admins. */
	instanceAdmin?: boolean
	/** Shown only when this says so for the thing (a scheduled service's runs). */
	when?: (thing: { scheduled?: boolean }) => boolean
}

/** A group of sections, with an optional label ("Setup"). */
export interface SectionGroup {
	label?: string
	items: Section[]
}

/** A kind whose sections the router checks. */
export type SectionKind = Exclude<ThingKind, 'settings'>

export const THINGS: Record<SectionKind, SectionGroup[]> = {
	database: [
		{
			items: [
				{ id: 'overview', label: 'Overview' },
				{ id: 'backups', label: 'Backups' },
				{ id: 'settings', label: 'Settings', minRole: 'developer' },
			],
		},
	],
	project: [
		{
			items: [
				{ id: 'backups', label: 'Backups' },
				{ id: 'variables', label: 'Shared variables', minRole: 'developer' },
				{ id: 'settings', label: 'Settings', minRole: 'developer' },
			],
		},
	],
	server: [
		{
			items: [
				{ id: 'terminal', label: 'Terminal', minRole: 'developer' },
				{ id: 'settings', label: 'Settings' },
			],
		},
	],
}

const RANK: Record<Role, number> = { viewer: 0, developer: 1, admin: 2, owner: 3 }

/** The sections a person may open on this thing, in groups (empty groups dropped). */
export function visibleSections(
	kind: SectionKind,
	who: { role?: Role; instanceAdmin?: boolean },
	thing: { scheduled?: boolean } = {},
): SectionGroup[] {
	return THINGS[kind]
		.map((g) => ({
			...g,
			items: g.items.filter(
				(s) =>
					(!s.minRole || (who.role != null && RANK[who.role] >= RANK[s.minRole])) &&
					(!s.instanceAdmin || !!who.instanceAdmin) &&
					(!s.when || s.when(thing)),
			),
		}))
		.filter((g) => g.items.length > 0)
}

const ROOT: Record<ThingKind, string> = {
	database: 'databases',
	project: 'projects',
	server: 'servers',
	settings: 'settings',
}

/** Kinds with sections but no item: one per workspace. */
const SINGLE = new Set<ThingKind>(['settings'])

/** The address of a thing's section: /w/<ws>/servers/<id>/<section>, or /w/<ws>/settings/<section>. */
export function sectionPath(ws: string, kind: ThingKind, id: string | undefined, section: string): string {
	return SINGLE.has(kind) ? `/w/${ws}/${ROOT[kind]}/${section}` : `/w/${ws}/${ROOT[kind]}/${id}/${section}`
}

/** Which thing an address is in, if any: ["server", "s1", "settings"]. */
export function thingAt(path: string): { kind: ThingKind; id?: string; section?: string } | undefined {
	const parts = path.split('/').filter(Boolean)
	if (parts[0] !== 'w' || parts.length < 3) return undefined
	const single = [...SINGLE].find((k) => ROOT[k] === parts[2])
	if (single) return { kind: single, section: parts[3] }
	const kind = (Object.keys(ROOT) as ThingKind[]).find((k) => ROOT[k] === parts[2] && !SINGLE.has(k))
	if (!kind || !parts[3]) return undefined
	return { kind, id: parts[3], section: parts[4] }
}
