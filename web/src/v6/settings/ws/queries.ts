// The workspace's own settings: its name and the address new apps get.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'

export type WorkspaceSettings = { name: string; appDomain: string }

/** GET /workspaces/{ws}/settings. */
export const workspaceSettingsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['workspace-settings', ws],
		queryFn: () => api<WorkspaceSettings>(`/api/v1/workspaces/${ws}/settings`),
	})
