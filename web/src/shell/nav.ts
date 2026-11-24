// The platform menu, v6's (redesign/v6/app.js chrome()); first drawn in redesign/v3/shell.js. Only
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
	| '/w/$ws/addresses'

/** An area of the platform menu. */
export type Area = { id: string; to: WsPath; label: string; icon: string }

/** The platform menu: groups and their areas, in sidebar order (v6, redesign/v6 app.js chrome()).
 * "Apps" leads to the projects list until the v6 apps screens land with their own address. */
export const AREAS: { group?: string; items: Area[] }[] = [
	{
		items: [
			{ id: 'home', to: '/w/$ws', label: 'Home', icon: 'house' },
			{ id: 'projects', to: '/w/$ws/projects', label: 'Apps', icon: 'box' },
			{ id: 'deployments', to: '/w/$ws/deployments', label: 'Deployments', icon: 'rocket' },
		],
	},
	{
		group: 'Infrastructure',
		items: [
			{ id: 'servers', to: '/w/$ws/servers', label: 'Servers', icon: 'server' },
			{ id: 'backups', to: '/w/$ws/backups', label: 'Backups', icon: 'shield-check' },
		],
	},
	{
		group: 'Watching',
		items: [
			{ id: 'alerts', to: '/w/$ws/alerts', label: 'Alerts', icon: 'bell' },
			{ id: 'addresses', to: '/w/$ws/addresses', label: 'Addresses', icon: 'globe' },
			{ id: 'activity', to: '/w/$ws/activity', label: 'Activity', icon: 'list-checks' },
		],
	},
]

/** The breadcrumb label for a path inside a workspace ("/w/<id>/servers/<x>" -> "Servers"). */
export function pageLabel(path: string): string {
	const part = path.split('/')[3] ?? ''
	return (
		{
			'': 'Home',
			projects: 'Apps',
			services: 'Apps',
			databases: 'Databases',
			deployments: 'Deployments',
			servers: 'Servers',
			backups: 'Backups',
			activity: 'Activity',
			alerts: 'Alerts',
			addresses: 'Addresses',
			imports: 'Moving in from Dokploy',
			new: path.split('/')[4] === 'server' ? 'Add a server' : 'Add an app',
			settings: 'Settings',
		}[part] ?? 'Page not found'
	)
}
