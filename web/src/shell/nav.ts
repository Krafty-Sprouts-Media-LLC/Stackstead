import type { GlyphName } from '@/components/glyph'
// The sidebar's fixed links, V7's (redesign/v7 views/side7.js); before it v6's platform menu
// (redesign/v6/app.js chrome()). Only areas that are built are listed: an entry that leads
// nowhere is a broken state.

/** A workspace page path that the platform menu links to. */
export type WsPath =
	| '/$ws'
	| '/$ws/activity'
	| '/$ws/apps'
	| '/$ws/deployments'
	| '/$ws/servers'
	| '/$ws/backups'
	| '/$ws/alerts'
	| '/$ws/addresses'

/** An area of the platform menu. */
export type Area = { id: string; to: WsPath; label: string; icon: GlyphName }

/**
 * The sidebar's fixed links, V7 (redesign/v7 views/side7.js, approved 2026-11-30): Home,
 * Deployments and Alerts at the top; the workspace's own pages under "Workspace". Apps and
 * Servers are not links here: the sidebar lists the apps and servers themselves.
 */
export const TOP_AREAS: Area[] = [
	{ id: 'home', to: '/$ws', label: 'Home', icon: 'home' },
	{ id: 'deployments', to: '/$ws/deployments', label: 'Deployments', icon: 'rocket' },
	{ id: 'alerts', to: '/$ws/alerts', label: 'Alerts', icon: 'bell' },
]

/** The workspace's own pages, at the foot of the list. */
export const WORKSPACE_AREAS: Area[] = [
	{ id: 'backups', to: '/$ws/backups', label: 'Backups', icon: 'shield' },
	{ id: 'addresses', to: '/$ws/addresses', label: 'Addresses', icon: 'globe' },
	{ id: 'activity', to: '/$ws/activity', label: 'Activity', icon: 'list' },
]

/** The breadcrumb label for a path inside a workspace ("/<workspace>/servers/<x>" -> "Servers"). */
export function pageLabel(path: string): string {
	const part = path.split('/')[2] ?? ''
	return (
		{
			'': 'Home',
			apps: 'Apps',
			services: 'Apps',
			deployments: 'Deployments',
			servers: 'Servers',
			backups: 'Backups',
			activity: 'Activity',
			alerts: 'Alerts',
			addresses: 'Addresses',
			imports: 'Moving in from Dokploy',
			new: path.split('/')[3] === 'server' ? 'Add a server' : 'Add an app',
			settings: 'Settings',
			control: 'Control server',
		}[part] ?? 'Page not found'
	)
}
