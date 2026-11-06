// The sidebar's navigation, inside a workspace. Groups follow the approved
// design (Overview, Ship, Data, Infrastructure, Observe, Assistant); only
// screens that exist are listed, so groups appear as their first screen lands.

/** A workspace page path. */
export type WsPath =
	| '/w/$ws'
	| '/w/$ws/projects'
	| '/w/$ws/databases'
	| '/w/$ws/servers'
	| '/w/$ws/activity'
	| '/w/$ws/settings'

/** One navigation entry: a workspace path, its label and its icon (demo v4 names). */
export type NavItem = { to: WsPath; label: string; icon: string }

/** Navigation groups, in sidebar order. */
export const NAV: { group: string; items: NavItem[] }[] = [
	{
		group: 'Overview',
		items: [
			{ to: '/w/$ws', label: 'Home', icon: 'ph-house' },
			{ to: '/w/$ws/activity', label: 'Activity', icon: 'ph-list-checks' },
		],
	},
	{ group: 'Ship', items: [{ to: '/w/$ws/projects', label: 'Projects', icon: 'ph-folders' }] },
	{ group: 'Data', items: [{ to: '/w/$ws/databases', label: 'Databases', icon: 'ph-database' }] },
	{ group: 'Infrastructure', items: [{ to: '/w/$ws/servers', label: 'Servers', icon: 'ph-hard-drives' }] },
]

/** Settings sits at the bottom of the sidebar. */
export const SETTINGS: NavItem = { to: '/w/$ws/settings', label: 'Settings', icon: 'ph-gear' }

/** The breadcrumb label for a path inside a workspace ("/w/<id>/servers/<x>" -> "Servers"). */
export function pageLabel(path: string): string {
	const part = path.split('/')[3] ?? ''
	return (
		{
			'': 'Home',
			projects: 'Projects',
			services: 'Projects',
			databases: 'Databases',
			servers: 'Servers',
			activity: 'Activity',
			settings: 'Settings',
		}[part] ?? 'Page not found'
	)
}
