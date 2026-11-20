// What each kind of thing lists in the sidebar when you open one, from the
// redesign (redesign/v3/shell.js THINGS) and the new frame's design
// (docs/superpowers/specs/2026-11-16-new-frame-design.md, "The frame").
// Only sections that are built are listed; each has its own address.
import type { Role } from '@/api/types'

/** A kind of thing that has sections. */
export type ThingKind = 'service' | 'database' | 'project' | 'server' | 'settings' | 'backups'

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

export const THINGS: Record<ThingKind, SectionGroup[]> = {
	service: [
		{
			items: [
				{ id: 'overview', label: 'Overview' },
				{ id: 'metrics', label: 'Metrics' },
				{ id: 'deployments', label: 'Deployments' },
				{ id: 'runs', label: 'Scheduled runs', when: (t) => !!t.scheduled },
				{ id: 'logs', label: 'Logs', minRole: 'developer' },
				{ id: 'backups', label: 'Backups' },
			],
		},
		{
			label: 'Setup',
			items: [
				{ id: 'source', label: 'Source & build', minRole: 'developer' },
				{ id: 'variables', label: 'Environment variables', minRole: 'developer' },
				{ id: 'domains', label: 'Domains & routing', minRole: 'developer' },
				{ id: 'reaching', label: 'Reaching it', minRole: 'developer' },
				{ id: 'resources', label: 'Resources & copies', minRole: 'developer' },
				{ id: 'deploy', label: 'Deploy behaviour', minRole: 'developer' },
				{ id: 'danger', label: 'Danger zone', minRole: 'developer' },
			],
		},
	],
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
				{ id: 'services', label: 'Services' },
				{ id: 'backups', label: 'Backups' },
				{ id: 'variables', label: 'Shared variables', minRole: 'developer' },
				{ id: 'settings', label: 'Settings', minRole: 'developer' },
			],
		},
	],
	server: [
		{
			items: [
				{ id: 'overview', label: 'Overview' },
				{ id: 'builds', label: 'Builds' },
				{ id: 'settings', label: 'Settings' },
			],
		},
	],
	backups: [
		{
			items: [
				{ id: 'coverage', label: 'Coverage' },
				{ id: 'runs', label: 'Runs' },
				{ id: 'policies', label: 'Policies' },
				{ id: 'storage', label: 'Storage' },
				{ id: 'key', label: 'Recovery key' },
			],
		},
	],
	settings: [
		{
			label: 'Workspace',
			items: [
				{ id: 'members', label: 'Members & roles' },
				{ id: 'tokens', label: 'API tokens' },
				{ id: 'ai', label: 'AI clients' },
				{ id: 'ai-assistant', label: 'AI assistant' },
				{ id: 'notifications', label: 'Notifications', minRole: 'admin' },
			],
		},
		{
			label: 'Integrations',
			items: [
				{ id: 'git', label: 'Git' },
				{ id: 'connections', label: 'All connections' },
			],
		},
		{
			label: 'Platform',
			items: [
				{ id: 'control', label: 'Control server', instanceAdmin: true },
				{ id: 'installation', label: 'This installation', instanceAdmin: true },
			],
		},
		{ label: 'You', items: [{ id: 'account', label: 'Your account' }] },
	],
}

const RANK: Record<Role, number> = { viewer: 0, developer: 1, admin: 2, owner: 3 }

/** The sections a person may open on this thing, in groups (empty groups dropped). */
export function visibleSections(
	kind: ThingKind,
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
	service: 'services',
	database: 'databases',
	project: 'projects',
	server: 'servers',
	settings: 'settings',
	backups: 'backups',
}

/** Kinds with sections but no item: one per workspace. */
const SINGLE = new Set<ThingKind>(['settings', 'backups'])

/** The address of a thing's section: /w/<ws>/services/<id>/<section>, or /w/<ws>/settings/<section>. */
export function sectionPath(ws: string, kind: ThingKind, id: string | undefined, section: string): string {
	return SINGLE.has(kind) ? `/w/${ws}/${ROOT[kind]}/${section}` : `/w/${ws}/${ROOT[kind]}/${id}/${section}`
}

/** Which thing an address is in, if any: ["service", "s1", "variables"]. */
export function thingAt(path: string): { kind: ThingKind; id?: string; section?: string } | undefined {
	const parts = path.split('/').filter(Boolean)
	if (parts[0] !== 'w' || parts.length < 3) return undefined
	const single = [...SINGLE].find((k) => ROOT[k] === parts[2])
	if (single) return { kind: single, section: parts[3] }
	const kind = (Object.keys(ROOT) as ThingKind[]).find((k) => ROOT[k] === parts[2] && !SINGLE.has(k))
	if (!kind || !parts[3]) return undefined
	return { kind, id: parts[3], section: parts[4] }
}
