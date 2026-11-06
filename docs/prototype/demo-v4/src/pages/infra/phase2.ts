// Phase 2 sample state for the Data and Infrastructure pages, kept here so the
// shared sample data stays untouched: database details and links, tunnels from
// people's computers, server software versions and helper updates, and what DNS
// says about each address. One small store, read with useP2().
import { useSyncExternalStore } from 'react'
import type { Server, Service, WorkspaceData } from '../../data/types'

export type Role = 'Owner' | 'Admin' | 'Developer' | 'Viewer'
export const ROLES: Role[] = ['Owner', 'Admin', 'Developer', 'Viewer']
export const canAdmin = (r: Role) => r === 'Owner' || r === 'Admin'

export type Eviction = 'noeviction' | 'allkeys-lru' | 'allkeys-lfu' | 'volatile-lru' | 'volatile-ttl' | 'allkeys-random'
export type Persistence = 'none' | 'rdb' | 'aof'

export interface DbX {
	/** Major version (PostgreSQL 16, 17 or 18; Redis 8; MariaDB 11.4). */
	major: string
	minor: string
	pgvector: boolean
	/** Developers may open a tunnel from their computer (owners and admins always can). */
	allowDevs: boolean
	redis: { maxMb: number; eviction: Eviction; persistence: Persistence }
}

export interface Tunnel {
	id: string
	who: string
	role: Role
	opened: string
	used: string
}

export type HelperState = 'current' | 'available' | 'updating' | 'updated'
export type RolloutState = 'running' | 'paused' | 'stopped' | 'done'

export type DnsKind = 'here' | 'cloudflare' | 'elsewhere' | 'missing'

export interface DomX {
	forceHttps: boolean
	wwwToBare: boolean
	auth: { user: string; set: boolean } | null
	prefix: string
	proxied: boolean
}

interface P2 {
	role: Role
	db: Record<string, DbX>
	/** Databases each app is linked to, in link order: `${ws}:${app}` -> db ids. */
	links: Record<string, string[]>
	tunnels: Record<string, Tunnel[]>
	rollout: { state: RolloutState; updated: number; total: number; failed: boolean }
	helperDone: Record<string, boolean>
	dom: Record<string, DomX>
	cloudflare: Record<string, boolean>
	appDomain: Record<string, string>
}

let state: P2 = {
	role: 'Owner',
	db: {},
	links: {},
	tunnels: {
		'hp:orders-db': [{ id: 't-1', who: 'Kingsley', role: 'Owner', opened: '12 min ago', used: '1 min ago' }],
	},
	rollout: { state: 'running', updated: 3, total: 9, failed: false },
	helperDone: {},
	dom: {},
	cloudflare: { hp: true },
	appDomain: {},
}
const listeners = new Set<() => void>()
const subscribe = (f: () => void) => {
	listeners.add(f)
	return () => listeners.delete(f)
}

/** Change the Phase 2 state. */
export function setP2(fn: (s: P2) => void) {
	const copy = structuredClone(state)
	fn(copy)
	state = copy
	listeners.forEach((f) => f())
}

export function useP2(): P2 {
	return useSyncExternalStore(subscribe, () => state)
}

/* ---------- Databases ---------- */

const key = (wsId: string, id: string) => `${wsId}:${id}`

export function dbDefaults(d: Service): DbX {
	const e = d.engine ?? ''
	const major = d.type === 'postgres' ? (e.match(/\d+/)?.[0] ?? '18') : d.type === 'redis' ? '8' : (e.match(/[\d.]+/)?.[0] ?? '11.4')
	return {
		major,
		minor: d.type === 'postgres' ? `${major}.1` : d.type === 'redis' ? '8.2.3' : '11.4.8',
		pgvector: false,
		allowDevs: false,
		redis: { maxMb: Math.round(d.memLimitMb * 0.8), eviction: d.id === 'bakery-cache' ? 'allkeys-lru' : 'noeviction', persistence: d.id === 'bakery-cache' ? 'none' : 'rdb' },
	}
}

export function dbx(p: P2, wsId: string, d: Service): DbX {
	return p.db[key(wsId, d.id)] ?? dbDefaults(d)
}

export function setDbx(wsId: string, d: Service, fn: (x: DbX) => void) {
	setP2((s) => {
		const k = key(wsId, d.id)
		const x = s.db[k] ?? dbDefaults(d)
		fn(x)
		s.db[k] = x
	})
}

/** "PostgreSQL 18 with pgvector", "Redis 8". */
export function engineLabel(p: P2, wsId: string, d: Service): string {
	const x = dbx(p, wsId, d)
	if (d.type === 'postgres') return `PostgreSQL ${x.major}${x.pgvector ? ' with pgvector' : ''}`
	if (d.type === 'redis') return `Redis ${x.major}`
	return d.engine ?? d.type
}

/** The data volume a database keeps its files on. */
export function dataVolume(d: Service): { name: string; mount: string; sizeGb: number } {
	const mount = d.type === 'postgres' ? '/var/lib/postgresql/data' : d.type === 'redis' ? '/data' : '/var/lib/mysql'
	return { name: `${d.name}-data`, mount, sizeGb: 20 }
}

/** The file inside the database container that holds its password. */
export function passwordFile(d: Service): string {
	return d.type === 'postgres' ? '/run/secrets/postgres-password' : d.type === 'redis' ? '/run/secrets/redis-password' : '/run/secrets/mariadb-password'
}

const isDb = (ws: WorkspaceData, id: string) => ws.services.some((s) => s.id === id && s.kind === 'database')

/** The databases an app is linked to, in link order. */
export function appLinks(p: P2, wsId: string, ws: WorkspaceData, appId: string): string[] {
	const k = key(wsId, appId)
	if (p.links[k]) return p.links[k].filter((id) => isDb(ws, id))
	return (ws.services.find((s) => s.id === appId)?.depends ?? []).filter((id) => isDb(ws, id))
}

export function setAppLinks(wsId: string, ws: WorkspaceData, appId: string, fn: (ids: string[]) => string[]) {
	setP2((s) => {
		s.links[key(wsId, appId)] = fn(appLinks(s, wsId, ws, appId))
	})
}

const family = (t: string) => (t === 'redis' ? 'REDIS_URL' : 'DATABASE_URL')
const suffix = (name: string) =>
	name
		.replace(/-(db|cache|database)$/, '')
		.replace(/[^a-z0-9]+/gi, '_')
		.toUpperCase()

/**
 * The variable an app gets for a linked database: the first PostgreSQL (or
 * MariaDB) gets DATABASE_URL, a second one DATABASE_URL_<NAME> (analytics-db
 * gives DATABASE_URL_ANALYTICS); Redis gives REDIS_URL the same way.
 */
export function linkVar(ws: WorkspaceData, links: string[], dbId: string): string {
	const d = ws.services.find((s) => s.id === dbId)
	if (!d) return ''
	const f = family(d.type)
	const same = links.filter((id) => family(ws.services.find((s) => s.id === id)?.type ?? '') === f)
	const i = same.indexOf(dbId)
	return i <= 0 ? f : `${f}_${suffix(d.name)}`
}

/** Apps linked to a database, with the variable each gets. */
export function linkedApps(p: P2, wsId: string, ws: WorkspaceData, dbId: string): { app: Service; v: string }[] {
	return ws.services
		.filter((s) => s.kind === 'app')
		.map((app) => ({ app, links: appLinks(p, wsId, ws, app.id) }))
		.filter((x) => x.links.includes(dbId))
		.map((x) => ({ app: x.app, v: linkVar(ws, x.links, dbId) }))
}

export function tunnels(p: P2, wsId: string, dbId: string): Tunnel[] {
	return p.tunnels[key(wsId, dbId)] ?? []
}

/* ---------- Servers ---------- */

export const HELPER_LATEST = '0.2.0'
export const DOCKER_VERSION = '29.9.3'
export const PROXY_VERSION = 'Caddy v2.11.7'

/** A server added under the control server's own name runs the control server too
 * (Settings, Control server, Apps on this machine). In the sample data control-01 is a
 * machine of its own, so no server is marked until someone adds it. */
export const CONTROL_NAME = 'control-01'
export const runsControl = (s: Server) => s.name === CONTROL_NAME || s.id === CONTROL_NAME

const HELPER0: Record<string, HelperState> = { 'main-01': 'updated', 'edge-01': 'updating', 'build-01': 'available', 'old-web-02': 'available', 'ok-01': 'updated' }

export function helperState(p: P2, s: Server): HelperState {
	if (p.helperDone[s.id] || (p.rollout.state === 'done' && s.status !== 'offline')) return 'updated'
	if (s.status === 'waiting') return 'current'
	const h = HELPER0[s.id] ?? 'current'
	if (h === 'updating' && p.rollout.state !== 'running') return 'available'
	return h
}

export function helperVersion(p: P2, s: Server): string {
	const h = helperState(p, s)
	return h === 'updated' || h === 'current' ? HELPER_LATEST : s.agent
}

/* ---------- Domains ---------- */

/** What public DNS answers for each sample address (by host). */
const DNS0: Record<string, { kind: DnsKind; answer?: string; managed?: boolean; foreign?: boolean }> = {
	'portal.example.com': { kind: 'cloudflare', answer: '104.18.32.47', managed: true },
	'api.portal.example.com': { kind: 'cloudflare', answer: '104.18.33.47', managed: true },
	'booking.harbourpine.example': { kind: 'elsewhere', answer: '104.21.7.88', foreign: true },
	'flows.harbourpine.example': { kind: 'here', managed: true },
	'status.harbourpine.example': { kind: 'here', managed: true },
	'stats.harbourpine.example': { kind: 'here', managed: true },
}

/** Zones in the connected Cloudflare account. */
export const CF_ZONES = ['example.com', 'harbourpine.example']
export const inCloudflare = (p: P2, wsId: string, host: string) => !!p.cloudflare[wsId] && CF_ZONES.some((z) => host === z || host.endsWith(`.${z}`))

export interface DnsInfo {
	kind: DnsKind
	answer?: string
	managed: boolean
	foreign: boolean
	/** Certificates come through DNS (Cloudflare) or from the web proxy's HTTP check. */
	via: 'dns' | 'proxy'
}

export function dnsInfo(p: P2, wsId: string, host: string, dns: string, ip: string): DnsInfo {
	const cf = inCloudflare(p, wsId, host)
	const x = DNS0[host]
	const dx = p.dom[key(wsId, host)]
	// Stackstead made the record itself when the zone is in Cloudflare and nobody else had one.
	const managed = cf && (x ? !!x.managed : dns === 'ok')
	let kind: DnsKind = x?.kind ?? (dns === 'ok' ? 'here' : dns === 'wrong' ? 'elsewhere' : 'missing')
	if (managed && dx) kind = dx.proxied ? 'cloudflare' : 'here'
	return {
		kind,
		answer: kind === 'here' ? ip : kind === 'cloudflare' ? (x?.answer ?? '104.18.40.12') : (x?.answer ?? (kind === 'elsewhere' ? '104.21.7.88' : undefined)),
		managed,
		foreign: cf && (x?.foreign ?? false),
		via: cf ? 'dns' : 'proxy',
	}
}

export function domDefaults(host: string, dns: string): DomX {
	const x = DNS0[host]
	return { forceHttps: true, wwwToBare: host.startsWith('www.') ? false : true, auth: null, prefix: '', proxied: x ? x.kind === 'cloudflare' : dns === 'cloudflare' }
}

export function domx(p: P2, wsId: string, host: string, dns: string): DomX {
	return p.dom[key(wsId, host)] ?? domDefaults(host, dns)
}

export function setDomx(wsId: string, host: string, dns: string, fn: (x: DomX) => void) {
	setP2((s) => {
		const k = key(wsId, host)
		const x = s.dom[k] ?? domDefaults(host, dns)
		fn(x)
		s.dom[k] = x
	})
}

/** An app's temporary address on its server's IP, for testing. */
export function tempAddress(s: Service, srv?: Server): string | null {
	if (!srv?.ip) return null
	return `${s.name}.${srv.ip.replace(/\./g, '-')}.sslip.io`
}
