// Server data for one workspace, shared by Home, the list and the server page.
import { queryOptions, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { api } from '@/api/client'
import type { MetricsRange, Server, ServerMetrics } from '@/api/types'
import { localUtcClocks } from '@/lib/format'
import type { Grew } from '@/lib/grew'

/** A server with the times in its sentence in the viewer's own time (#1806). */
const inMyTime = (s: Server): Server => ({
	...s,
	statusSentence: localUtcClocks(s.statusSentence ?? '', s.lastSeenAt),
})

/** GET /workspaces/{ws}/servers, refreshed often so status stays live. */
export const serversQuery = (ws: string) =>
	queryOptions({
		queryKey: ['servers', ws],
		queryFn: () =>
			api<{ servers: Server[] }>(`/api/v1/workspaces/${ws}/servers`).then((r) => r.servers.map(inMyTime)),
		refetchInterval: 15_000,
	})

/** GET /workspaces/{ws}/servers/{id}. */
export const serverQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['servers', ws, id],
		queryFn: () => api<Server>(`/api/v1/workspaces/${ws}/servers/${id}`).then(inMyTime),
		refetchInterval: 15_000,
	})

/**
 * One server, kept in step with the list the sidebar reads (#1953). Both are polled, but on their
 * own clocks: the sidebar could show the old state for up to a poll after the page showed the new
 * one. What this page reads is written into the list too, unless the list is newer.
 */
export function useServer(ws: string, id: string, options?: { enabled?: boolean }) {
	const qc = useQueryClient()
	const q = useQuery({ ...serverQuery(ws, id), ...options })
	// The list is only watched here, not fetched: the sidebar polls it.
	const list = useQuery({ ...serversQuery(ws), enabled: false })
	const { data, dataUpdatedAt } = q
	const listData = list.data
	const listAt = list.dataUpdatedAt
	useEffect(() => {
		if (!data || !listData) return
		// Rows are compared by what the helper last reported, so an older list answer arriving
		// later cannot undo this one; equal reports go to the newer read.
		const seen = (x: Server) => (x.lastSeenAt ? Date.parse(x.lastSeenAt) : 0)
		const row = listData.find((x) => x.id === data.id)
		if (!row || seen(row) > seen(data) || (seen(row) === seen(data) && listAt >= dataUpdatedAt)) return
		qc.setQueryData<Server[]>(
			serversQuery(ws).queryKey,
			(l) => l?.map((x) => (x.id === data.id ? { ...x, ...data } : x)),
			{ updatedAt: dataUpdatedAt },
		)
	}, [qc, ws, data, dataUpdatedAt, listData, listAt])
	return q
}

/** GET /workspaces/{ws}/servers/{id}/metrics?range=. */
export const metricsQuery = (ws: string, id: string, range: MetricsRange) =>
	queryOptions({
		queryKey: ['servers', ws, id, 'metrics', range],
		queryFn: () => api<ServerMetrics>(`/api/v1/workspaces/${ws}/servers/${id}/metrics?range=${range}`),
		refetchInterval: 60_000,
	})

/** What fills a server's disk, by group, in bytes (#845). The list Clear would remove comes to admins and owners only. */
export type ServerDisk = {
	at: string
	/** A newer measure is under way; these are the last figures. */
	measuring?: boolean
	/** Why the last try to measure failed. */
	failed?: string
	/** The server's own files; 0 from an older helper, or while not counted to the end. */
	system?: number
	appsData: number
	kept: number
	logs: number
	unused: number
	other: number
	otherName?: string
	/** Of other: images with neither a name nor a digest, never cleared (#845). */
	nameless?: number
	buildCache: number
	backups: number
	partial?: string
	canClear: boolean
	/** unsure: an older image of an app's, with no record of who downloaded it (#2083); not in unused. */
	clearable?: { id: string; name: string; bytes: number; unsure?: boolean }[]
	/** What each app keeps, largest first (#2193); absent from older helpers. */
	apps?: DiskApp[]
}

/** One copy of an app on a server's disk; without a slug, what deleted or moved apps left. */
export type DiskApp = {
	/** The copy's ID, as its volumes' names carry it (#2493). */
	id?: string
	name: string
	slug?: string
	env?: string
	/** No app here has it any more: a deleted or moved app left it. */
	gone?: boolean
	bytes: number
	grew?: Grew
	/** `name`: what the server calls a volume; none for files outside them. */
	items: { part: string; what: string; name?: string; bytes: number; grew?: Grew }[]
}

/** The first measure of a server, still under way: nothing to show yet. */
export type DiskMeasuring = { measuring: true; at?: undefined }

/**
 * GET /workspaces/{ws}/servers/{id}/disk: the last measure at once (#2521), read again soon while a
 * newer one is under way. `fresh` waits for a new one.
 */
export const diskQuery = (ws: string, id: string, fresh = false) =>
	queryOptions({
		queryKey: ['servers', ws, id, 'disk'],
		queryFn: () =>
			api<ServerDisk | DiskMeasuring>(
				`/api/v1/workspaces/${ws}/servers/${id}/disk${fresh ? '?fresh=1' : ''}`,
			),
		staleTime: 60_000,
		refetchInterval: (q) => (q.state.data?.measuring ? 3_000 : 5 * 60_000),
		retry: false,
	})
