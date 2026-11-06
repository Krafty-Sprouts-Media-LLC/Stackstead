// Workspace roles in the words people see (plan Task 18, exact copy): used by
// the invite screen, the invite dialog and the role selector.
import type { Role } from './api/types'

/** Roles from most to least access. */
export const ROLES: Role[] = ['owner', 'admin', 'developer', 'viewer']

/** Each role's label and what it can do. */
export const ROLE_TEXT: Record<Role, [label: string, text: string]> = {
	owner: ['Owner', 'Everything, including removing servers and deleting the workspace.'],
	admin: ['Admin', 'Everything except removing owners, removing servers and deleting the workspace.'],
	developer: [
		'Developer',
		'Deploy and change apps, read logs, use app terminals. No access to people, servers or integrations.',
	],
	viewer: [
		'Viewer',
		'See status, charts, uptime and backups. Cannot change anything, and cannot read logs or secret values.',
	],
}

/** The rule shown wherever the owner role could be given or taken. */
export const OWNER_ONLY = 'Only owners can grant or remove the owner role.'

/** Why the last owner cannot leave, be removed or be demoted (the API's own words). */
export const NEED_OWNER = 'A workspace needs at least one owner. Make someone else owner first.'
