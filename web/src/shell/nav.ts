import type { GlyphName } from '@/components/glyph'
// The workspace menu's fixed links, v10's (redesign/v10 workspace.js navigation8, with ?now=1):
// before it V7's sidebar (the v7 drawing views/side7.js). Only areas that are built are listed: an
// entry that leads nowhere is a broken state.

/** A workspace page path that the workspace menu links to. */
export type WsPath =
	| '/$ws'
	| '/$ws/activity'
	| '/$ws/apps'
	| '/$ws/deployments'
	| '/$ws/servers'
	| '/$ws/backups'
	| '/$ws/alerts'
	| '/$ws/addresses'
	| '/$ws/ai'

/** An area of the workspace menu. */
export type Area = { id: string; to: WsPath; label: string; icon: GlyphName }

/**
 * The workspace menu's first group (redesign/v10 navigation8, first five): Overview, Apps,
 * Deployments, Servers and Addresses. Overview is the workspace's home page.
 */
export const TOP_AREAS: Area[] = [
	{ id: 'home', to: '/$ws', label: 'Overview', icon: 'dashboard' },
	{ id: 'apps', to: '/$ws/apps', label: 'Apps', icon: 'box' },
	{ id: 'deployments', to: '/$ws/deployments', label: 'Deployments', icon: 'rocket' },
	{ id: 'servers', to: '/$ws/servers', label: 'Servers', icon: 'server' },
	{ id: 'addresses', to: '/$ws/addresses', label: 'Addresses', icon: 'globe' },
]

/** Its second group, under a line: what keeps the workspace safe and what happened in it. */
export const WORKSPACE_AREAS: Area[] = [
	{ id: 'backups', to: '/$ws/backups', label: 'Backups', icon: 'database' },
	{ id: 'alerts', to: '/$ws/alerts', label: 'Alerts', icon: 'bell' },
	{ id: 'activity', to: '/$ws/activity', label: 'Activity', icon: 'pulse' },
	// What AIs ask to change, and how one connects (redesign/3-2-0-ai).
	{ id: 'ai', to: '/$ws/ai', label: 'AI', icon: 'sparkle' },
]

/** The breadcrumb label for a path inside a workspace ("/<workspace>/servers/<x>" -> "Servers"). */
export function pageLabel(path: string): string {
	const part = path.split('/')[2] ?? ''
	return (
		{
			'': 'Overview',
			apps: 'Apps',
			services: 'Apps',
			deployments: 'Deployments',
			servers: 'Servers',
			backups: 'Backups',
			activity: 'Activity',
			alerts: 'Alerts',
			addresses: 'Addresses',
			ai: 'AI',
			imports: 'Moving in from Dokploy',
			new: path.split('/')[3] === 'server' ? 'Add a server' : 'Add an app',
			settings: 'Settings',
			control: 'Control server',
		}[part] ?? 'Not found'
	)
}
