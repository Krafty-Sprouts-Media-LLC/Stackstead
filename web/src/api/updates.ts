// The control server updating itself (design 2026-11-20): what is running,
// what is on offer, and the settings. Shapes follow internal/update (State,
// Manifest, Progress) and internal/api/update_handlers.go. The bucket's
// read-only key is never sent back.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'

/** A release on offer, from its signed manifest. */
export type Offer = { version: string; channel: string; date: string; changelog: string }

/** Where a started update is. */
export type UpdateProgress = {
	version: string
	step: '' | 'downloading' | 'backing up' | 'updating' | string
	error: string
}

/** GET /api/v1/admin/updates. */
export type UpdatesState = {
	running: string
	channel: 'rc' | 'final' | string
	checkedAt: string | null
	checkError: string
	offer: Offer | null
	newest: string
	needsFirst: string
	undone: string
	auto: boolean
	hour: number
	days: number[]
	/** The automatic window's time zone, such as Europe/Helsinki. */
	timeZone: string
	/** How the last update ended, until dismissed. */
	last: {
		version: string
		from: string
		outcome: 'updated' | 'undone' | 'failed' | 'refused' | string
		output: string
		at: string
	} | null
	/** Updates come from a release storage set here, not from GitHub (#2496). */
	ownStorage: boolean
	endpoint: string
	bucket: string
	keyId: string
	backupSet: boolean
	autoWaiting: string
	progress?: UpdateProgress
}

export const updatesQuery = queryOptions({
	queryKey: ['admin', 'updates'],
	queryFn: () => api<UpdatesState>('/api/v1/admin/updates'),
})

/**
 * GET /api/v1/control: what any signed-in member sees of the control server (ruling 2026-11-26);
 * updating says an update is under way (#1778).
 */
export type ControlInfo = { name: string; running: string; newerReady: boolean; updating?: boolean }

export const controlInfoQuery = queryOptions({
	queryKey: ['control', 'info'],
	queryFn: () => api<ControlInfo>('/api/v1/control'),
	// Read again while it updates, so Updating ends when it does.
	refetchInterval: (q) => (q.state.data?.updating ? 10_000 : false),
})
