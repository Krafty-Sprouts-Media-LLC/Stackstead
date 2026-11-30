// Who is signed in, and whether the control server still needs first-time
// setup. Route guards and screens share these queries through TanStack Query.
import { queryOptions, useQuery } from '@tanstack/react-query'
import { ApiError, api } from '@/api/client'
import type { Me, SetupStatus } from '@/api/types'

/** GET /api/v1/setup/status. */
export const setupStatusQuery = queryOptions({
	queryKey: ['setup-status'],
	queryFn: () => api<SetupStatus>('/api/v1/setup/status'),
	staleTime: 60_000,
})

/** GET /api/v1/me (TanStack Query key ["me"]). */
export const meQuery = queryOptions({
	queryKey: ['me'],
	// A workspace is known by its short name in the dashboard (issue 453).
	queryFn: () =>
		api<Me>('/api/v1/me').then((me) => ({
			...me,
			workspaces: me.workspaces.map((w) => ({ ...w, uuid: w.id, id: w.slug || w.id })),
		})),
	staleTime: 30_000,
})

/** The signed-in person and their workspaces. */
export function useMe() {
	return useQuery(meQuery)
}

/** True for "nobody is signed in" (as opposed to the server failing). */
export function isSignedOut(err: unknown): boolean {
	return err instanceof ApiError && err.status === 401
}

/**
 * True when the password step passed but the two-step code is still owed
 * (`mfa_pending`), so the person goes back to the code, not the password (#33).
 */
export function owesCode(err: unknown): boolean {
	return err instanceof ApiError && err.status === 401 && err.code === 'mfa_pending'
}

/**
 * A path to return to after signing in, or "/". Only same-site paths are
 * accepted, so a crafted link cannot send someone to another site.
 */
export function safeRedirect(to: unknown): string {
	if (typeof to !== 'string' || !to.startsWith('/') || to.startsWith('//') || to.startsWith('/\\')) return '/'
	return to
}
