// Projects screens: their own queries and the small helpers the list, the
// project page and the new-service dialog share. Shared app data lives in
// @/api/apps; these are only for the projects screens.
import { queryOptions } from '@tanstack/react-query'
import type { Environment, ServiceSummary } from '@/api/apps'
import { api } from '@/api/client'
import type { Tone } from '@/components/kit'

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

/** The worst state across services: a tone and a word for a project or an environment. */
export function servicesTone(svcs: ServiceSummary[]): [Tone, string] {
	if (svcs.length === 0) return ['idle', 'Empty']
	const tones = svcs.map((s) => serviceTone(s.status)[0])
	if (tones.includes('err')) return ['err', 'Failing']
	if (tones.includes('warn')) return ['warn', 'Unhealthy']
	if (tones.includes('run')) return ['run', 'Deploying']
	if (svcs.every((s) => s.status === 'new')) return ['idle', 'Not deployed yet']
	if (tones.every((t) => t === 'ok')) return ['ok', 'Running']
	return ['idle', 'Partly running']
}

/** One plain sentence about an environment's services. */
export function servicesSentence(env: Environment): string {
	const n = env.services.length
	if (n === 0) return `No services in ${env.name} yet.`
	const running = env.services.filter((s) => serviceTone(s.status)[0] === 'ok').length
	const fresh = env.services.filter((s) => s.status === 'new').length
	let out = `${running} of ${n} service${n === 1 ? '' : 's'} running in ${env.name}.`
	if (fresh) out += ` ${fresh} not deployed yet.`
	return out
}

/** "1 service", "2 services". */
export const count = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
