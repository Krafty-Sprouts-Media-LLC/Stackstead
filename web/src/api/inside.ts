// Look inside a database (Phase 9 database tools, tasks 4 and 5): its tables,
// a question that only reads, and an owner's 15 minutes of changes. Shapes
// follow internal/api/database_inside_handlers.go and
// database_changes_handlers.go. Answers come only to the person who asked.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'

const inside = (ws: string, id: string) => `/api/v1/workspaces/${ws}/services/${id}/inside`

/** One table: its size with indexes, and rows (estimated over a million). */
export interface InsideTable {
	name: string
	sizeBytes: number
	rows: number
	estimated: boolean
	/** The table as SQL names it, quoted, and its columns in order; helpers before 3.3.0 send neither (#2467). */
	from?: string
	columns?: { name: string; type: string; key?: boolean }[]
}

/** A question's answer. `error` is the database's own words; rows' null is NULL. */
export interface InsideAnswer {
	columns?: string[]
	rows?: (string | null)[][]
	rowCount: number
	truncated?: boolean
	ms: number
	error?: string
}

/** The time changes are allowed, when open. `mine`: the person asking opened it. */
export interface ChangeWindow {
	id: string
	openedBy: string
	openedAt: string
	until: string
	snapshotId: string | null
	snapshotAt: string | null
	tooLargeBytes?: number
	mine: boolean
}

/** Starting changes: opened, or too large for a snapshot (asks first). */
export type ChangesStart =
	| { id: string; until: string; tooLarge?: undefined; noBackup?: undefined }
	| { tooLarge: true; sizeBytes: number; backupAt: string | null; noBackup?: undefined }
	/** MariaDB and MySQL: it follows no backup plan, so there is none to take first (decision 0020). */
	| { noBackup: true; tooLarge?: undefined }

/** A tried change: how many rows it would change, and whether the table's name is needed. */
export interface ChangeTry {
	rowsAffected: number
	needsTableName: boolean
	table?: string
	ms: number
	error?: string
}

/** A change that ran. */
export interface ChangeRun {
	rowsAffected: number
	ms: number
	error?: string
}

export const insideTablesQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'inside', 'tables'],
		queryFn: () => api<{ tables: InsideTable[] }>(`${inside(ws, id)}/tables`),
	})

export const askInside = (ws: string, id: string, sql: string) =>
	api<InsideAnswer>(`${inside(ws, id)}/query`, { method: 'POST', body: { sql } })

export const changesQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'inside', 'changes'],
		queryFn: () => api<{ window: ChangeWindow | null }>(`${inside(ws, id)}/changes`),
		refetchInterval: 30_000,
	})

export const startChanges = (ws: string, id: string, goOnWithoutSnapshot = false) =>
	api<ChangesStart>(`${inside(ws, id)}/changes`, {
		method: 'POST',
		body: goOnWithoutSnapshot ? { goOnWithoutSnapshot } : undefined,
	})

/** The owner's page is still open: changes stay allowed. */
export const pingChanges = (ws: string, id: string) =>
	api<unknown>(`${inside(ws, id)}/changes/ping`, { method: 'POST' })

export const tryChange = (ws: string, id: string, sql: string) =>
	api<ChangeTry>(`${inside(ws, id)}/changes/try`, { method: 'POST', body: { sql } })

export const runChange = (ws: string, id: string, sql: string, tableName?: string) =>
	api<ChangeRun>(`${inside(ws, id)}/changes/run`, { method: 'POST', body: { sql, tableName } })

export const endChanges = (ws: string, id: string) =>
	api<unknown>(`${inside(ws, id)}/changes`, { method: 'DELETE' })
