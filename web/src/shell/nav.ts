// The platform menu, from the redesign (redesign/v3/shell.js AREAS). Only
// areas that are built are listed: an entry that leads nowhere is a broken
// state, so the rest join as their phases land.

/** A workspace page path that the platform menu links to. */
export type WsPath =
	| '/w/$ws'
	| '/w/$ws/activity'
	| '/w/$ws/projects'
	| '/w/$ws/deployments'
	| '/w/$ws/servers'
	| '/w/$ws/backups'
	| '/w/$ws/alerts'
	| '/w/$ws/uptime'

/** An area of the platform menu. */
export type Area = { id: string; to: WsPath; label: string; icon: string }

/** The platform menu: groups and their areas, in sidebar order. */
export const AREAS: { group?: string; items: Area[] }[] = [
	{
		items: [
			{ id: 'home', to: '/w/$ws', label: 'Home', icon: 'house' },
			{ id: 'activity', to: '/w/$ws/activity', label: 'Activity', icon: 'list-checks' },
		],
	},
	{
		group: 'Apps',
		items: [
			{ id: 'projects', to: '/w/$ws/projects', label: 'Projects', icon: 'folders' },
			{ id: 'deployments', to: '/w/$ws/deployments', label: 'Deployments', icon: 'rocket' },
		],
	},
	{
		group: 'Monitoring',
		items: [
			{ id: 'alerts', to: '/w/$ws/alerts', label: 'Alerts', icon: 'bell' },
			{ id: 'uptime', to: '/w/$ws/uptime', label: 'Uptime', icon: 'activity' },
		],
	},
	{
		group: 'Infrastructure',
		items: [
			{ id: 'servers', to: '/w/$ws/servers', label: 'Servers', icon: 'server' },
			{ id: 'backups', to: '/w/$ws/backups', label: 'Backups', icon: 'shield-check' },
		],
	},
]

/** The breadcrumb label for a path inside a workspace ("/w/<id>/servers/<x>" -> "Servers"). */
export function pageLabel(path: string): string {
	const part = path.split('/')[3] ?? ''
	return (
		{
			'': 'Home',
			projects: 'Projects',
			services: 'Projects',
			databases: 'Databases',
			deployments: 'Deployments',
			servers: 'Servers',
			backups: 'Backups',
			activity: 'Activity',
			alerts: 'Alerts',
			uptime: 'Uptime',
			imports: 'Moving in from Dokploy',
			new: 'Add an app',
			settings: 'Settings',
		}[part] ?? 'Page not found'
	)
}
