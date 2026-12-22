// Database data and helpers shared by the databases list and a database's page.
// Shapes follow internal/databases (Settings, RedisSettings) and
// internal/api (variable_handlers.go, integration_handlers.go).
import { queryOptions } from '@tanstack/react-query'
import type { Project, ServiceSummary } from '@/api/apps'
import { api } from '@/api/client'
import type { Tone } from '@/lib/tone'

/** The engines on offer (internal/databases). */
export type Engine = 'postgres' | 'redis' | 'valkey' | 'mariadb' | 'mysql' | 'clickhouse'

/** Whether an engine speaks Redis's protocol: Redis, or Valkey, its open fork (#864). */
export const redisLike = (engine: string | undefined) => engine === 'redis' || engine === 'valkey'

/** Whether an engine is MariaDB or MySQL, which Stackstead runs one way (decision 0020). */
export const mysqlLike = (engine: string | undefined) => engine === 'mariadb' || engine === 'mysql'

/** Engines where each app gets its own database and user: MariaDB, MySQL and ClickHouse (#715). */
export const ownDatabaseEach = (engine: string | undefined) => mysqlLike(engine) || engine === 'clickhouse'

/** MariaDB lines a new database may pick, newest first (the default); 11.4 and 10.11 are for imports only. */
export const MARIADB_NEW_VERSIONS = ['12.3', '11.8'] as const
/** Every MariaDB line Stackstead runs, newest first: a database moves up to a newer one (#96). */
export const MARIADB_VERSIONS = ['12.3', '11.8', '11.4', '10.11'] as const
/** MySQL lines offered: 8.4 only. */
export const MYSQL_VERSIONS = ['8.4'] as const

/** PostgreSQL versions offered; the newest is the default. */
export const POSTGRES_VERSIONS = ['16', '17', '18'] as const
/** Redis versions offered. */
export const REDIS_VERSIONS = ['8'] as const
/** Valkey versions offered: 9 for a new one, 8 for one brought from elsewhere. */
export const VALKEY_VERSIONS = ['9', '8'] as const
/** ClickHouse's long-term-support lines, newest first (#715). */
export const CLICKHOUSE_VERSIONS = ['26.8', '26.3'] as const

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
	return redisLike(d.engine)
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

/** A part a database is linked to (GET /databases/{id}/links, #115). */
export type DatabaseLink = {
	serviceId: string
	name: string
	/** The variable its address goes in at the part's next deploy. */
	variable: string
	/** It is the unsuffixed DATABASE_URL or REDIS_URL. */
	plain: boolean
	/** The part has deployed since the link was made. */
	deployed: boolean
	/** The part's last deploy gave it this variable. */
	live: boolean
	linkedAt: string
	/** MariaDB or MySQL: the databases its user is granted on, the first in its address; none until its user is recorded (#2010). */
	databases: string[]
}

/** GET /databases/{id}/links: the parts a database is linked to. */
export const databaseLinksQuery = (ws: string, databaseId: string) =>
	queryOptions({
		queryKey: ['database-links', ws, databaseId],
		queryFn: () =>
			api<{ links: DatabaseLink[] }>(`${base(ws)}/databases/${databaseId}/links`).then((r) => r.links),
	})

/** One linked part's user in a database (GET /databases/{id}/users). No password. */
export type LinkedUser = {
	serviceId: string
	/** The app's name, for "Shop" in the words that name it. */
	appName: string
	/** The part's own name: the name that signs in and shows in the panel. */
	partName: string
	/** True when the part uses an address it set itself, so Stackstead's user is not in use. */
	ownAddress: boolean
	user: {
		id: string
		databaseId: string
		serviceId: string | null
		name: string
		active: boolean
		madeAt: string | null
		proofAt: string | null
		provedAt: string | null
		proofError?: string
		unlinkedAt: string | null
	} | null
	/** A password change is under way for this part. */
	changing: boolean
}

/**
 * GET /databases/{id}/users: each linked part's user. While a change is under
 * way the list is asked again every two seconds, so the words follow it.
 */
export const usersQuery = (ws: string, databaseId: string) =>
	queryOptions({
		queryKey: ['database-users', ws, databaseId],
		queryFn: () =>
			api<{ users: LinkedUser[] }>(`${base(ws)}/databases/${databaseId}/users`).then((r) => r.users),
		refetchInterval: (q) => (q.state.data?.some((u) => u.changing) ? 2000 : false),
	})

/** The engine of a database service, read from its image (the list carries no settings). */
export function engineOf(s: Pick<ServiceSummary, 'image' | 'tag'>): {
	engine: Engine | 'other'
	label: string
} {
	const image = s.image.toLowerCase()
	// After an update the tag is pinned to its image ("18@sha256:…", #710):
	// people see the version it follows.
	const tag = s.tag.split('@')[0]
	if (image === 'pgvector/pgvector' || image.endsWith('/pgvector'))
		return {
			engine: 'postgres',
			label: `PostgreSQL ${tag.replace(/^pg/, '').replace(/-.*$/, '')} with pgvector`,
		}
	if (image === 'postgres' || image.endsWith('/postgres'))
		return { engine: 'postgres', label: `PostgreSQL ${tag}` }
	if (image === 'redis' || image.endsWith('/redis')) return { engine: 'redis', label: `Redis ${tag}` }
	if (image === 'valkey/valkey' || image.endsWith('/valkey'))
		return { engine: 'valkey', label: `Valkey ${tag}` }
	if (image === 'mariadb' || image.endsWith('/mariadb')) return { engine: 'mariadb', label: `MariaDB ${tag}` }
	if (image === 'mysql' || image.endsWith('/mysql')) return { engine: 'mysql', label: `MySQL ${tag}` }
	if (image.endsWith('clickhouse-server')) return { engine: 'clickhouse', label: `ClickHouse ${tag}` }
	return { engine: 'other', label: `${s.image}:${s.tag}` }
}

/** The engine label from a database's own settings. */
export function engineLabel(d: DatabaseSettings): string {
	if (d.engine === 'redis') return `Redis ${d.version}`
	if (d.engine === 'valkey') return `Valkey ${d.version}`
	if (d.engine === 'mariadb') return `MariaDB ${d.version}`
	if (d.engine === 'mysql') return `MySQL ${d.version}`
	if (d.engine === 'clickhouse') return `ClickHouse ${d.version}`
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

/** The variable a linked app gets: DATABASE_URL or REDIS_URL (Redis and Valkey), with a suffix for a second one. */
export function linkVariable(engine: Engine | string, name: string, second: boolean): string {
	const b = redisLike(engine) ? 'REDIS_URL' : 'DATABASE_URL'
	return second ? `${b}_${name.toUpperCase().replaceAll('-', '_')}` : b
}

/** The base variable name of an engine. */
export const baseVariable = (engine: Engine | string) => linkVariable(engine, '', false)

/** Reads the Redis password from its configuration (requirepass). */
export function redisPassword(conf: string): string {
	for (const line of conf.split('\n')) if (line.startsWith('requirepass ')) return line.slice(12).trim()
	return ''
}
