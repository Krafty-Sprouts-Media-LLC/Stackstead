// Database data and helpers shared by the databases list and a database's page.
// Shapes follow internal/databases (Settings, RedisSettings) and
// internal/api (variable_handlers.go, integration_handlers.go).
import { queryOptions } from '@tanstack/react-query'
import type { Project, ServiceSummary } from '@/api/apps'
import { api } from '@/api/client'
import type { Tone } from '@/components/kit'

/** The engines on offer (internal/databases). */
export type Engine = 'postgres' | 'redis'

/** PostgreSQL versions offered; the newest is the default. */
export const POSTGRES_VERSIONS = ['16', '17', '18'] as const
/** Redis versions offered. */
export const REDIS_VERSIONS = ['8'] as const

/** A Redis instance's own settings. */
export type RedisSettings = {
	maxmemoryBytes?: number
	policy?: string
	persistence?: 'none' | 'rdb' | 'aof' | string
}

/** A database's part of its service settings (settings.database). */
export type DatabaseSettings = {
	engine: Engine | string
	version: string
	extensions?: string[]
	redis?: RedisSettings
	allowDeveloperTunnel?: boolean
	/** A Postgres database's own user and database; absent means app. */
	user?: string
	dbName?: string
}

/**
 * The connection address with the given password, as an app or a tunnel
 * sees it: the database's own user and name, the password escaped. A
 * placeholder such as <password> is shown as it is.
 */
export function connectionAddress(d: DatabaseSettings, host: string, port: number, pw: string) {
	const p = /^<.*>$/.test(pw) ? pw : encodeURIComponent(pw)
	return d.engine === 'redis'
		? `redis://:${p}@${host}:${port}/0`
		: `postgresql://${encodeURIComponent(d.user || 'app')}:${p}@${host}:${port}/${encodeURIComponent(d.dbName || 'app')}`
}

/** One variable of an environment, as GET /environments/{id}/variables lists it. */
export type EnvVariable = {
	id: string
	name: string
	serviceId: string | null
	secret: boolean
	set: boolean
	value?: string
	asFile?: string
	version: number
}

/** One variable a service gets with its next deploy, with where it comes from. */
export type ServiceVariable = {
	name: string
	source: 'automatic' | 'environment' | 'service' | string
	secret?: boolean
	value?: string
	asFile?: boolean
}

const base = (ws: string) => `/api/v1/workspaces/${ws}`

/** GET /environments/{id}/variables: shared and per-service, secret values left out. */
export const envVariablesQuery = (ws: string, envId: string) =>
	queryOptions({
		queryKey: ['variables', ws, envId],
		queryFn: () =>
			api<{ variables: EnvVariable[] }>(`${base(ws)}/environments/${envId}/variables`).then(
				(r) => r.variables,
			),
	})

/** GET /services/{id}/variables: the final list a service gets, with sources. */
export const serviceVariablesQuery = (ws: string, serviceId: string) =>
	queryOptions({
		queryKey: ['service-variables', ws, serviceId],
		queryFn: () =>
			api<{ variables: ServiceVariable[] }>(`${base(ws)}/services/${serviceId}/variables`).then(
				(r) => r.variables,
			),
	})

/** The engine of a database service, read from its image (the list carries no settings). */
export function engineOf(s: Pick<ServiceSummary, 'image' | 'tag'>): {
	engine: Engine | 'other'
	label: string
} {
	const image = s.image.toLowerCase()
	if (image === 'pgvector/pgvector' || image.endsWith('/pgvector'))
		return { engine: 'postgres', label: `PostgreSQL ${s.tag.replace(/^pg/, '')} with pgvector` }
	if (image === 'postgres' || image.endsWith('/postgres'))
		return { engine: 'postgres', label: `PostgreSQL ${s.tag}` }
	if (image === 'redis' || image.endsWith('/redis')) return { engine: 'redis', label: `Redis ${s.tag}` }
	return { engine: 'other', label: `${s.image}:${s.tag}` }
}

/** The engine label from a database's own settings. */
export function engineLabel(d: DatabaseSettings): string {
	if (d.engine === 'redis') return `Redis ${d.version}`
	return `PostgreSQL ${d.version}${d.extensions?.includes('pgvector') ? ' with pgvector' : ''}`
}

/** A database row: the service and where it lives. */
export type DatabaseRow = {
	service: ServiceSummary
	project: Project
	environment: Project['environments'][number]
}

/** Every database service in the project list. */
export function allDatabases(projects: Project[] | undefined): DatabaseRow[] {
	const out: DatabaseRow[] = []
	for (const project of projects ?? [])
		for (const environment of project.environments)
			for (const service of environment.services)
				if (service.kind === 'database') out.push({ service, project, environment })
	return out
}

/** A service's status as a tone and a word. */
export function serviceState(status: string): [Tone, string] {
	switch (status) {
		case 'running':
			return ['ok', 'Running']
		case 'new':
			return ['idle', 'Not deployed yet']
		case 'deploying':
			return ['run', 'Deploying']
		case 'failed':
		case 'crashed':
			return ['err', status === 'failed' ? 'Failed' : 'Crashed']
		case 'stopped':
			return ['idle', 'Stopped']
		default:
			return ['idle', status ? status[0].toUpperCase() + status.slice(1) : 'Not known']
	}
}

/** The variable a linked app gets: DATABASE_URL or REDIS_URL, with a suffix for a second one. */
export function linkVariable(engine: Engine | string, name: string, second: boolean): string {
	const b = engine === 'redis' ? 'REDIS_URL' : 'DATABASE_URL'
	return second ? `${b}_${name.toUpperCase().replaceAll('-', '_')}` : b
}

/** The base variable name of an engine. */
export const baseVariable = (engine: Engine | string) => linkVariable(engine, '', false)

/** Reads the Redis password from its configuration (requirepass). */
export function redisPassword(conf: string): string {
	for (const line of conf.split('\n')) if (line.startsWith('requirepass ')) return line.slice(12).trim()
	return ''
}
