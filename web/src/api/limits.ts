// An app's own limits (Phase 8 rest): "tell me when requests go above 400 a
// minute for 5 minutes". GET/POST /projects/{id}/limits and PUT/DELETE
// /projects/{id}/limits/{limitId}; developers and above change them.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { LimitMeasure } from '@/routes/apps/part/spike'

export type { LimitMeasure } from '@/routes/apps/part/spike'

/** One limit, with the line Settings shows. */
export type Limit = {
	id: string
	environmentId: string
	environment: string
	serviceId: string | null
	/** The part, for CPU and memory. */
	part?: string
	measure: LimitMeasure
	direction: 'above' | 'below'
	value: number
	minutes: number
	level: 'today' | 'wake'
	/** "Requests above 580 a minute for 5 minutes, Tell me today". */
	line: string
	createdBy?: string
	createdAt: string
	production: boolean
}

/** What a limit is made or changed with. */
export type LimitBody = {
	environmentId?: string
	serviceId?: string | null
	measure: LimitMeasure
	direction: 'above' | 'below'
	value: number
	minutes: number
	level: 'today' | 'wake'
}

const root = (ws: string, project: string) => `/api/v1/workspaces/${ws}/projects/${project}/limits`

/** An app's limits, oldest first. */
export const limitsQuery = (ws: string, project: string) =>
	queryOptions({
		queryKey: ['projects', ws, project, 'limits'],
		queryFn: () => api<{ limits: Limit[] }>(root(ws, project)).then((r) => r.limits),
	})

/** Makes a limit. */
export const addLimit = (ws: string, project: string, body: LimitBody) =>
	api(root(ws, project), { method: 'POST', body })

/** Changes a limit. */
export const changeLimit = (ws: string, project: string, id: string, body: Partial<LimitBody>) =>
	api(`${root(ws, project)}/${id}`, { method: 'PUT', body })

/** Removes a limit. */
export const removeLimit = (ws: string, project: string, id: string) =>
	api(`${root(ws, project)}/${id}`, { method: 'DELETE' })
