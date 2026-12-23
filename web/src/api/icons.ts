// The icons people chose for apps and servers, and the workspace's logo (#2162). Shapes follow
// internal/icons/icons.go. Anything not in the list draws itself: an app its first letter, a
// server the server symbol, the workspace its initials.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'

export interface SavedIcon {
	kind: 'app' | 'server' | 'workspace'
	id?: string
	name?: string
	mode: 'upload' | 'library' | 'initials'
	letters?: string
	/** Which of COLOURS initials stand on. */
	color: number
	/** Which of LIBRARY it is. */
	glyph?: string
	/** An uploaded image's name, at imageUrl. */
	image?: string
}

/** What icon.set takes. */
export type NewIcon = { projectId?: string; serverId?: string } & (
	| { mode: 'auto' }
	| { mode: 'upload'; png: string }
	| { mode: 'library'; glyph: string }
	| { mode: 'initials'; letters: string; color: number }
)

export const iconsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['icons', ws],
		queryFn: () => api<{ icons: SavedIcon[] }>(`/api/v1/workspaces/${ws}/icons`).then((r) => r.icons),
		staleTime: 60_000,
	})

export const setIcon = (ws: string, body: NewIcon) =>
	api<{ ok: true }>(`/api/v1/workspaces/${ws}/icons`, { method: 'PUT', body })

export const imageUrl = (ws: string, image: string) => `/api/v1/workspaces/${ws}/icons/${image}`
