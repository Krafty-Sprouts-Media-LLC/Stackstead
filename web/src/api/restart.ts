// Restart: every part of an app's environment, or one part (#551). Each answers
// 202 at once and runs in the background; its outcome arrives as an Activity
// record. A 422 carries a sentence saying why it cannot run now.
import { api } from '@/api/client'

export type RestartResult = { restarting: boolean; parts: string[] }

/** Restarts every part of an environment. Developers and above. */
export const restartEnvironment = (ws: string, envId: string) =>
	api<RestartResult>(`/api/v1/workspaces/${ws}/environments/${envId}/restart`, { method: 'POST' })

/** Restarts one part. Developers and above. */
export const restartService = (ws: string, id: string) =>
	api<RestartResult>(`/api/v1/workspaces/${ws}/services/${id}/restart`, { method: 'POST' })
