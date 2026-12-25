// The backups API (Phase 4): coverage, runs, policies, storages, the key
// and restores. Storages never carry their secret key; the recovery key is
// shown through a one-off request, never a cached query.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'

export type CoverageState = 'covered' | 'one-place' | 'late' | 'failing' | 'none'

export interface PartCoverage {
	part: 'database' | 'volumes' | 'settings' | 'files'
	lastAt: string | null
	held: number
	wanted: number
}

export interface ServiceCoverage {
	serviceId: string
	name: string
	kind: 'app' | 'database' | 'platform'
	/** A database's engine: postgres, mysql, redis… */
	engine?: string
	projectId: string
	project: string
	env: string
	policyId: string | null
	policy: string
	state: CoverageState
	reason: string
	/** What the newest backup of each part holds, added up; absent from older servers (#1947). */
	sizeBytes?: number
	/** What those backups added to storage. */
	addedBytes?: number
	/** Parts whose newest backup has no size recorded yet. */
	unmeasured?: number
	parts: PartCoverage[]
	lastOk: string | null
	sqliteHint: boolean
	// The database engine whose files a volume holds (#599): "SQLite",
	// "MySQL", "MongoDB", "PostgreSQL", or "". Absent from older servers.
	liveDbHint?: string
	/**
	 * How the newest files backup of a MySQL or MariaDB app part made its
	 * database safe to restore (#1428): "dump", "stopped", "one" (only its own database, #1561), "missing", or "".
	 * Absent from older servers.
	 */
	dump?: string
	/** Where a dumped app part's dump is in its data folder when it is not stackstead-dump.sql: ClickHouse's own backup (#2061). */
	dumpFile?: string
	/** A backup running now, or one started by hand that ended lately (#1095). Absent from older servers. */
	now?: BackupNow | null
	/** Where in each storage's bucket its backups are (#1097). Absent from older servers. */
	places?: BucketPlace[] | null
}

/** What Back up now shows for one part (#1095). */
export interface BackupNow {
	state: 'running' | 'done' | 'failed'
	/** Running: when its first part was queued. */
	since?: string
	/** Ended: when, what it added, and why a part failed. */
	at?: string
	bytes?: number
	reason?: string
	/** Running, but every part waits for its server to be given the backup key (#1629); reason says what puts it right. */
	waitingForKey?: boolean
}

/** Where one storage keeps a service's backups (#1097). */
export interface BucketPlace {
	storageId: string
	storage: string
	/** bucket/prefix/stackstead/<workspace>/: the restic repository. */
	folder: string
	/** The restic host its restore points carry: the service's id. */
	host: string
	/** bucket/prefix/stackstead/wal/<database>/ when it keeps every change. */
	wal?: string
}

export interface Storage {
	id: string
	name: string
	endpoint: string
	bucket: string
	region: string
	prefix: string
	accessKeyId: string
	limitBytes: number | null
	usedBytes: number
	checkedAt: string | null
	checkError: string
	// Why removing old restore points last failed, or "" (#600).
	cleanupError: string
	// What the weekly read-back last found wrong with the stored data, or ""
	// (#601), and when it last ran. Absent from older servers.
	damage?: string
	verifiedAt?: string | null
	// What the last test found about the bucket's expiry rules (#777):
	// "" (not read), "none", "rules" (one would delete under stackstead/) or
	// "unchecked" (the provider could not say), and the sentence for the
	// last two. Absent from older servers.
	expiryState?: string
	expiryNote?: string
	ready: boolean
}

export interface Policy {
	id: string
	name: string
	every: 'hour' | 'day' | 'week' | 'month'
	/** Every N hours, for "hour". */
	hours: number
	/** "HH:MM" UTC, for "day", "week" and "month". */
	at: string
	/** The second time of a twice-a-day policy, or "". */
	at2: string
	/** Weekdays, 0 Sunday to 6 Saturday: those a daily policy runs on (none is every day), or a weekly policy's one. */
	days: number[]
	/** The day a monthly policy runs on, 1 to 28, or -1 for the last day. */
	monthDay: number
	/** When it runs next (ISO time). */
	next?: string
	keepHourly: number
	keepDaily: number
	keepWeekly: number
	keepMonthly: number
	storageIds: string[]
	isDefault: boolean
	services: number
}

export interface BackupRun {
	id: string
	serviceId: string
	service: string
	storageId: string
	storage: string
	part: string
	status: 'queued' | 'running' | 'succeeded' | 'failed' | 'skipped'
	reason: string
	snapshotId: string
	/** What the backup added to the storage after deduplication: what was new, not its size. */
	bytes: number
	/** The size of what the backup holds (#1947); null for a run from before the helper reported it. */
	sourceBytes: number | null
	kept: boolean
	trigger: 'schedule' | 'manual' | 'undo' | 'update'
	queuedAt: string
	startedAt: string | null
	finishedAt: string | null
}

/** A server on the key panel: holding the key, or waiting for it. */
export interface KeyServer {
	id: string
	name: string
	online: boolean
	/** A waiting server's own public key (base64), to wrap the key from the kit to (#1629). */
	publicKey?: string
}

export interface KeyState {
	made: boolean
	holding: KeyServer[]
	waiting: KeyServer[]
}

// A change of the workspace's backup key (#251).
export interface KeyChange {
	id: string
	state:
		| 'making'
		| 'adding'
		| 'proving'
		| 'switching'
		| 'platform'
		| 'removing'
		| 'done'
		| 'cancelling'
		| 'cancelled'
		| 'failed'
	fromGeneration: number
	toGeneration: number
	startedBy: string
	rotateAccess: boolean
	startedAt: string
	savedAt: string | null
	switchedAt: string | null
	platformAt: string | null
	finishedAt: string | null
	message: string
	failedReason?: string
	cancellable: boolean
	storages: {
		id: string
		name: string
		status: 'waiting' | 'added' | 'proven' | 'removed'
		proof?: string
		newRemoved: boolean
		lastError?: string
		waiting?: string
	}[]
	databases: { serviceId: string; name: string; switchedAt: string; baseAt: string | null }[]
}

export interface KeyChangeStart {
	id: string
	generation: number
	wrapped: string
	kit: string
	checkServer: string
	checkPublicKey: string
}

export interface Restore {
	id: string
	serviceId: string
	storageId: string
	pointAt: string
	parts: string[]
	state: 'preparing' | 'checking' | 'ready' | 'applying' | 'applied' | 'discarded' | 'failed' | 'undone'
	copies: Record<string, string>
	checks: { name: string; ok: boolean; detail: string }[]
	address: string
	username: string
	error: string
	createdAt: string
	updatedAt: string
	members: string[]
	alsoAffected: string[]
	/** The environment of the restored service (#1099). */
	environmentId?: string
	/** The services Apply deploys: a change waiting on one blocks it (#1099). */
	deploys?: string[]
	/**
	 * The settings Apply would change, the backup's against today's, one per setting
	 * (#1098); null while they are not known (not restored, or not read yet).
	 */
	settings?:
		| { target: string; change: 'added' | 'changed' | 'deleted'; before?: string; after?: string }[]
		| null
}

const base = (ws: string) => `/api/v1/workspaces/${ws}/backups`

export const coverageQuery = (ws: string) =>
	queryOptions({
		queryKey: ['backups', ws, 'coverage'],
		queryFn: () => api<{ services: ServiceCoverage[] }>(`${base(ws)}/coverage`).then((r) => r.services),
		// Every 2 s while a backup runs, so Back up now shows it end (#1095).
		refetchInterval: (q) => (q.state.data?.some((s) => s.now?.state === 'running') ? 2_000 : 30_000),
	})

export const storagesQuery = (ws: string) =>
	queryOptions({
		queryKey: ['backups', ws, 'storages'],
		queryFn: () => api<{ storages: Storage[] }>(`${base(ws)}/storages`).then((r) => r.storages),
	})

export const policiesQuery = (ws: string) =>
	queryOptions({
		queryKey: ['backups', ws, 'policies'],
		queryFn: () => api<{ policies: Policy[] }>(`${base(ws)}/policies`).then((r) => r.policies),
	})

export const runsQuery = (ws: string, filter: { service?: string; status?: string; limit?: number } = {}) => {
	const q = new URLSearchParams()
	if (filter.service) q.set('service', filter.service)
	if (filter.status) q.set('status', filter.status)
	if (filter.limit) q.set('limit', String(filter.limit))
	const qs = q.toString()
	return queryOptions({
		queryKey: ['backups', ws, 'runs', qs],
		queryFn: () => api<{ runs: BackupRun[] }>(`${base(ws)}/runs${qs ? `?${qs}` : ''}`).then((r) => r.runs),
		refetchInterval: 15_000,
	})
}

/** How a night's backups ended: each part counted once, by its success if it had one that night (#2244). */
export interface BackupNight {
	ok: number
	failed: number
	skipped: number
	finishedAt?: string
}

/** What was missed of a night's backups, in words: "3 failed, 64 skipped". */
export const missedWords = (n: BackupNight) =>
	[n.failed && `${n.failed} failed`, n.skipped && `${n.skipped} skipped`].filter(Boolean).join(', ')

/** GET /workspaces/{ws}/backups/nights: the last 14 days, oldest first, and the last 24 hours. */
export const nightsQuery = (ws: string) => {
	const today = new Date()
	today.setHours(0, 0, 0, 0)
	const from = today.toISOString()
	return queryOptions({
		queryKey: ['backups', ws, 'nights', from],
		queryFn: () =>
			api<{ nights: BackupNight[]; last: BackupNight }>(
				`${base(ws)}/nights?today=${encodeURIComponent(from)}`,
			),
		refetchInterval: 15_000,
	})
}

/** One restore-test result as the Backups page shows it. */
export interface RestoreTestLast {
	/** The part's service. Absent from older servers. */
	serviceId?: string
	part: string
	/** A database part's engine (postgres, redis). Absent from older servers. */
	engine?: string
	app: string
	label: string
	state: 'passed' | 'failed' | 'skipped'
	found: { tables?: number; keys?: number; files?: number }
	expected?: { tables?: number; keys?: number; files?: number } | null
	reason: string
	endedAt: string
}

/** Workspace restore-test schedule and last result. */
export interface RestoreTests {
	setting: 'week' | 'month' | 'never'
	next: string | null
	last: RestoreTestLast | null
	/** The newest ended test of each part, for the part's own panel (#1943). Absent from older servers. */
	parts?: RestoreTestLast[]
}

export const keyQuery = (ws: string) =>
	queryOptions({ queryKey: ['backups', ws, 'key'], queryFn: () => api<KeyState>(`${base(ws)}/key`) })

export const keyChangeQuery = (ws: string) =>
	queryOptions({
		queryKey: ['backups', ws, 'key', 'change'],
		queryFn: () => api<{ change: KeyChange | null }>(`${base(ws)}/key/change`).then((r) => r.change),
		// Every 10 s while a change goes on, so each storage's step shows.
		refetchInterval: (q) => {
			const s = q.state.data?.state
			return s && !['done', 'cancelled', 'failed'].includes(s) ? 10_000 : false
		},
	})

export const testsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['backups', ws, 'tests'],
		queryFn: () => api<RestoreTests>(`${base(ws)}/tests`),
		refetchInterval: 60_000,
	})

export const restoreQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['backups', ws, 'restore', id],
		queryFn: () => api<Restore>(`${base(ws)}/restores/${id}`),
		refetchInterval: (q) => {
			const s = q.state.data?.state
			return s === 'preparing' || s === 'checking' || s === 'applying' ? 2000 : false
		},
	})

/** Calls an action route with a JSON body. */
export const post = <T = unknown>(path: string, body: unknown = {}, method = 'POST') =>
	api<T>(path, { method, body })

export const backupsPath = base

/**
 * A restore's test-copy password, held in memory only between starting the
 * restore and leaving its page: it is shown once and never fetched again.
 */
export const restorePasswords = new Map<string, string>()

const GiB = 1024 ** 3

/** "85.0 of 100.0 GB", or "85.0 GB" without a limit. */
export function usedOf(s: Pick<Storage, 'usedBytes' | 'limitBytes'>): string {
	const used = (s.usedBytes / GiB).toFixed(1)
	return s.limitBytes ? `${used} of ${(s.limitBytes / GiB).toFixed(1)} GB` : `${used} GB`
}

/** How full a storage with a limit is, 0 to 100 (0 without a limit). */
export function fullness(s: Pick<Storage, 'usedBytes' | 'limitBytes'>): number {
	return s.limitBytes ? Math.round((s.usedBytes / s.limitBytes) * 100) : 0
}

/** What a coverage state is called on screen. */
export const STATE_LABEL: Record<CoverageState, string> = {
	covered: 'Covered',
	'one-place': 'In one place only',
	late: 'Late',
	failing: 'Failing',
	none: 'Not backed up',
}

/** A part's name for people. */
export const PART_LABEL: Record<string, string> = {
	database: 'Database',
	volumes: 'Files',
	files: 'Files',
	settings: 'Settings',
}

/** A part of a deleted app, and what it has restore points of (#1031). */
export interface DeletedPart {
	id: string
	name: string
	kind: 'app' | 'database'
	environment: string
	engine?: string
	parts: ('database' | 'volumes' | 'settings')[]
}

/** What deleting an app would do with its backups, for the delete dialog. */
export interface BackupsOnDelete {
	points: number
	bytes: number
	/** When the kept backups go, if the app is deleted now. */
	keepUntil: string
	parts: DeletedPart[]
	storages: string[]
}

/** A restore of a deleted app into a new app. */
export interface DeletedRestore {
	id: string
	state: 'preparing' | 'ready' | 'failed'
	projectId: string | null
	/** The new app's name, while it exists. */
	project: string
	/** What was restored, and what is left to do, in sentences. */
	detail: string
	error: string
	createdAt: string
}

/** A deleted app whose backups are kept until keepUntil (#1031). */
export interface DeletedApp {
	id: string
	projectId: string
	name: string
	description: string
	deletedAt: string
	deletedBy: string
	keepUntil: string
	/** kept: restorable; removing: its backups are being deleted. */
	state: 'kept' | 'removing'
	deleteNow: boolean
	points: number
	bytes: number
	newest: string | null
	parts: DeletedPart[]
	restore: DeletedRestore | null
}

export const backupsOnDeleteQuery = (ws: string, project: string) =>
	queryOptions({
		queryKey: ['backups', ws, 'on-delete', project],
		queryFn: () => api<BackupsOnDelete>(`/api/v1/workspaces/${ws}/projects/${project}/backups-on-delete`),
	})

export const deletedAppsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['backups', ws, 'deleted'],
		queryFn: () => api<{ apps: DeletedApp[] }>(`${base(ws)}/deleted`).then((r) => r.apps),
		// Every 3 s while a restore puts its data back.
		refetchInterval: (q) => (q.state.data?.some((a) => a.restore?.state === 'preparing') ? 3_000 : 60_000),
	})
