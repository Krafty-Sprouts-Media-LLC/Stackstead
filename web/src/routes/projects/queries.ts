// Projects screens: their own queries and the small helpers the list, the
// project page and the new-service dialog share. Shared app data lives in
// @/api/apps; these are only for the projects screens.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { Tone } from '@/lib/tone'

/** A registry login or another connection (internal/integrations Integration). Secrets are never sent. */
export type Integration = {
	id: string
	kind: 'registry' | 'cloudflare' | string
	name: string
	meta: Record<string, string>
	createdAt: string
	lastCheckAt: string | null
	lastError?: string
}

/** GET /workspaces/{ws}/integrations. */
export const integrationsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['integrations', ws],
		queryFn: () =>
			api<{ integrations: Integration[] }>(`/api/v1/workspaces/${ws}/integrations`).then(
				(r) => r.integrations,
			),
	})

/** What environment.copy answers (internal/deploys copy.go). */
export type CopyResult = { id: string; secretsToSet: string[] | null }

/**
 * The registry an image comes from, as the control server reads it
 * (internal/registry ServerOf): the first part when it looks like a host,
 * else Docker Hub.
 */
export function registryOf(image: string): string {
	const first = image.trim().split('/')[0] ?? ''
	if (image.includes('/') && (first.includes('.') || first.includes(':') || first === 'localhost'))
		return first.toLowerCase()
	return 'docker.io'
}

/** A service's state as a tone and a word. "new" means it was never deployed. */
export function serviceTone(status: string): [Tone, string] {
	switch (status) {
		case 'new':
			return ['idle', 'Not deployed yet']
		case 'running':
		case 'healthy':
			return ['ok', 'Running']
		case 'deploying':
		case 'starting':
			return ['run', 'Deploying']
		case 'degraded':
		case 'unhealthy':
			return ['warn', 'Unhealthy']
		case 'failed':
			return ['err', 'Failed']
		case 'stopped':
			return ['idle', 'Stopped']
		default:
			return ['idle', status ? status[0].toUpperCase() + status.slice(1) : 'Unknown']
	}
}

/** "1 service", "2 services". */
export const count = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
