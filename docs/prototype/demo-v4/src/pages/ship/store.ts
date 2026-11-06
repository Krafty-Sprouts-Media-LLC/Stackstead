// Ship session stores for demo state that is not in the sample data: each
// service's own variables, required variable names, the environment's shared
// variables, the trigger log, scheduled-job runs and schedules. They live
// outside React (like observe/store.ts) so they survive switching tabs, and
// staged variable changes are written into them when they are deployed.
import { useSyncExternalStore } from 'react'
import type { Deployment, Service, WorkspaceData } from '../../data/types'
import { onApplied, type Pending } from '../../state'

function createStore<T>(initial: T) {
	let value = initial
	const subs = new Set<() => void>()
	const set = (fn: (v: T) => T) => {
		value = fn(value)
		subs.forEach((f) => f())
	}
	const subscribe = (cb: () => void) => {
		subs.add(cb)
		return () => {
			subs.delete(cb)
		}
	}
	return { get: () => value, set, use: () => useSyncExternalStore(subscribe, () => value) }
}

/* ---------- Shapes ---------- */

/** A service's own variable (the service layer). */
export interface Var {
	key: string
	value: string
	secret: boolean
	/** Mounted as a file at this path instead of an environment variable. */
	file?: string
	note?: string
}

/** A shared variable of one environment; `only` limits it to some services (names). */
export interface SharedVar {
	key: string
	value: string
	secret: boolean
	only?: string[]
}

export type Layer = 'automatic' | 'environment shared' | 'service'

export type TriggerSource = 'Dashboard' | 'CI' | 'Registry' | 'Rollback' | 'Promote'
export type Outcome = 'deployed' | 'nothing new' | 'ignored' | 'failed' | 'queued'
export interface Trigger {
	at: string
	source: TriggerSource
	outcome: Outcome
	reason: string
	dep?: string
}

export type RunOutcome = 'succeeded' | 'failed' | 'skipped' | 'timed out' | 'running'
export interface Run {
	id: string
	started: string
	duration: string
	exit: number | null
	outcome: RunOutcome
	output: string
}

export interface Schedule {
	/** What the person typed: cron or plain words. */
	when: string
	cron: string
	words: string
}

interface ShipState {
	vars: Record<string, Var[]>
	required: Record<string, string[]>
	shared: Record<string, SharedVar[]>
	triggers: Record<string, Trigger[]>
	runs: Record<string, Run[]>
	schedules: Record<string, Schedule | null>
	/** Values of staged variables (the pending row only says "(secret)"). */
	staged: Record<string, { value: string; secret: boolean; file?: string }>
	/** Services made by a copy or an import that have not been deployed yet. */
	fresh: Record<string, true>
}

const store = createStore<ShipState>({ vars: {}, required: {}, shared: {}, triggers: {}, runs: {}, schedules: {}, staged: {}, fresh: {} })
export const useShip = store.use
export const setShip = store.set
export const getShip = store.get

export const key = (wsId: string, svcId: string) => `${wsId}:${svcId}`
export const envKey = (wsId: string, project: string, env: string) => `${wsId}:${project}|${env}`

/** The scheduled-job sample service (added to Harbour & Pine once per session). */
export const SCHEDULED_ID = 'booking-cleanup'

/* ---------- Seeds ---------- */

function seedVars(s: Service): Var[] {
	const db = s.depends?.find((d) => /db/.test(d)) ?? `${s.name}-db`
	if (s.kind === 'database') return []
	if (s.id === SCHEDULED_ID) return [{ key: 'APP_KEY', value: 'base64:Zk9qL2xB0x1d7Qw==', secret: true }]
	switch (s.type) {
		case 'laravel':
			return [
				{ key: 'APP_KEY', value: 'base64:Zk9qL2xB0x1d7Qw==', secret: true },
				{ key: 'DB_HOST', value: db, secret: false, note: `Linked to ${db}` },
				{ key: 'DB_PASSWORD', value: 'p4Rk-Gl3n-77x', secret: true, note: `Linked to ${db}` },
				{ key: 'CACHE_DRIVER', value: 'redis', secret: false },
				{ key: 'STRIPE_SECRET_KEY', value: 'sk_live_51H…9fQ', secret: true, note: 'check' },
				{ key: 'GOOGLE_APPLICATION_CREDENTIALS', value: '{ "type": "service_account", … }', secret: true, file: '/run/secrets/google.json' },
			]
		case 'wordpress':
			return [
				{ key: 'WORDPRESS_DB_HOST', value: db, secret: false, note: `Linked to ${db}` },
				{ key: 'WORDPRESS_DB_USER', value: 'shop', secret: false },
				{ key: 'WORDPRESS_DB_PASSWORD', value: 'w00d-Ov3n-21', secret: true, note: `Linked to ${db}` },
				{ key: 'WORDPRESS_DB_NAME', value: 'shop', secret: false },
				{ key: 'STRIPE_KEY', value: 'sk_live_51J…k2P', secret: true },
			]
		case 'next':
			return [
				{ key: 'NEXT_PUBLIC_API_URL', value: 'https://api.portal.example.com', secret: false },
				{ key: 'SESSION_SECRET', value: 'f2c9e1a7d4b8', secret: true },
			]
		case 'n8n':
			return [{ key: 'N8N_ENCRYPTION_KEY', value: 'n8n-Qw7-p2x', secret: true }]
		case 'plausible':
			return [
				{ key: 'BASE_URL', value: `https://${s.url}`, secret: false },
				{ key: 'SECRET_KEY_BASE', value: 'pl4us-1bl3-k3y', secret: true },
			]
		default:
			return []
	}
}

function seedRequired(s: Service): string[] {
	if (s.name === 'booking-api') return ['APP_KEY', 'DB_HOST', 'DB_PASSWORD', 'CACHE_DRIVER', 'SMTP_HOST', 'STRIPE_SECRET_KEY', 'DATABASE_URL', 'MAIL_FROM']
	if (s.type === 'wordpress') return ['WORDPRESS_DB_HOST', 'WORDPRESS_DB_USER', 'WORDPRESS_DB_PASSWORD', 'WORDPRESS_DB_NAME']
	return []
}

function seedShared(wsId: string, env: string): SharedVar[] {
	if (wsId !== 'hp') return []
	return [
		{ key: 'APP_ENV', value: env, secret: false },
		{ key: 'MAIL_FROM', value: 'hello@harbourpine.example', secret: false },
		{ key: 'SENTRY_DSN', value: 'https://8f2…@sentry.example/42', secret: true, only: ['portal-web', 'booking-api'] },
		{ key: 'TZ', value: 'Africa/Lagos', secret: false },
	]
}

const VIA: Record<string, TriggerSource> = {
	'GitHub push': 'CI',
	'Pull request #142': 'CI',
	'Scheduled update': 'Registry',
	'Safe update': 'Registry',
	'Auto-heal': 'Dashboard',
	Clone: 'Dashboard',
	Rollback: 'Rollback',
	Promote: 'Promote',
}

function fromDeploys(deps: Deployment[]): Trigger[] {
	return deps.map((d) => ({
		at: d.started,
		source: VIA[d.via] ?? 'Dashboard',
		outcome: d.status === 'failed' ? 'failed' : d.status === 'building' || d.status === 'queued' ? 'queued' : d.status === 'cancelled' ? 'ignored' : 'deployed',
		reason:
			d.status === 'failed'
				? `deploy failed: ${d.failReason?.split('.')[0] ?? 'the health check did not pass'}. The previous version kept running.`
				: d.status === 'cancelled'
					? `cancelled by ${d.by} before it went live`
					: d.status === 'building'
						? 'deploying now'
						: `deployed ${d.commit ?? 'the new image'} (${d.msg})`,
		dep: d.id,
	}))
}

function seedTriggers(wsId: string, s: Service, ws: WorkspaceData): Trigger[] {
	if (wsId === 'hp' && s.id === 'booking-api')
		return [
			{ at: 'Today 10:31', source: 'CI', outcome: 'queued', reason: 'waiting for the deploy that is running to finish' },
			{ at: 'Today 10:29', source: 'CI', outcome: 'queued', reason: 'deploying v2.4.1 now', dep: 'd-1050' },
			{ at: 'Today 09:08', source: 'CI', outcome: 'deployed', reason: 'deployed v2.4.0; 2 staged changes were not included', dep: 'd-1049' },
			{ at: 'Today 08:40', source: 'Registry', outcome: 'ignored', reason: 'ignored: tag v1.2 does not match v2.*' },
			{ at: 'Today 08:12', source: 'Registry', outcome: 'nothing new', reason: 'nothing new: v2.3.1 is already running' },
			{ at: 'Yesterday 15:03', source: 'Registry', outcome: 'nothing new', reason: 'registry asked us to slow down; next check at 15:04' },
			{ at: 'Yesterday 14:10', source: 'Registry', outcome: 'failed', reason: 'registry check failed: ghcr.io refused to let Stackstead read ghcr.io/org/app:v2. Add or fix the registry login in Settings, Integrations.' },
			{ at: 'Last Thu 11:20', source: 'CI', outcome: 'deployed', reason: 'deployed v2.3.1 (https://github.com/org/booking/actions/runs/4512)', dep: 'd-1044' },
			{ at: 'Last Thu 10:51', source: 'Dashboard', outcome: 'ignored', reason: 'cancelled by Adaeze Nwosu before it went live', dep: 'd-1043' },
		]
	if (wsId === 'hp' && s.id === 'bakery-shop')
		return [
			{ at: '2 days ago', source: 'Promote', outcome: 'deployed', reason: 'promoted from staging: wordpress:php8.3-fpm-alpine (sha256:4f1c…9a2e)', dep: 'd-1042' },
			{ at: '3 days ago', source: 'Registry', outcome: 'nothing new', reason: 'nothing new: php8.3-fpm-alpine still points at the same image' },
		]
	return fromDeploys(ws.deployments.filter((d) => d.svc === s.id))
}

function seedRuns(s: Service): Run[] {
	if (s.id !== SCHEDULED_ID) return []
	return [
		{ id: 'r-58', started: 'Today 03:00', duration: '41 s', exit: 0, outcome: 'succeeded', output: 'Pruning bookings older than 18 months...\nDeleted 1,284 bookings and 3,902 reminders.\nDone in 40.6 s.' },
		{ id: 'r-57', started: 'Yesterday 03:00', duration: '38 s', exit: 0, outcome: 'succeeded', output: 'Pruning bookings older than 18 months...\nDeleted 1,190 bookings and 3,511 reminders.\nDone in 37.9 s.' },
		{ id: 'r-56', started: 'Tue 03:00', duration: '0 s', exit: null, outcome: 'skipped', output: 'skipped: the previous run is still going' },
		{ id: 'r-55', started: 'Mon 03:00', duration: '30 min', exit: null, outcome: 'timed out', output: 'Pruning bookings older than 18 months...\nWaiting for a lock on bookings (held by a migration)...\nStopped after the 30 minute limit. The next run starts as scheduled.' },
		{ id: 'r-54', started: 'Sun 03:00', duration: '6 s', exit: 1, outcome: 'failed', output: 'Pruning bookings older than 18 months...\nSQLSTATE[08006] could not connect to server: Connection refused (orders-db:5432)\nExit code 1.' },
	]
}

/* ---------- Readers (seed on first read) ---------- */

export function varsOf(st: ShipState, wsId: string, s: Service): Var[] {
	return st.vars[key(wsId, s.id)] ?? seedVars(s)
}
export function requiredOf(st: ShipState, wsId: string, s: Service): string[] {
	return st.required[key(wsId, s.id)] ?? seedRequired(s)
}
export function sharedOf(st: ShipState, wsId: string, project: string, env: string): SharedVar[] {
	return st.shared[envKey(wsId, project, env)] ?? seedShared(wsId, env)
}
export function triggersOf(st: ShipState, wsId: string, s: Service, ws: WorkspaceData): Trigger[] {
	return st.triggers[key(wsId, s.id)] ?? seedTriggers(wsId, s, ws)
}
export function runsOf(st: ShipState, wsId: string, s: Service): Run[] {
	return st.runs[key(wsId, s.id)] ?? seedRuns(s)
}
export function scheduleOf(st: ShipState, wsId: string, s: Service): Schedule | null {
	const k = key(wsId, s.id)
	if (k in st.schedules) return st.schedules[k]
	return s.id === SCHEDULED_ID ? { when: '0 3 * * *', cron: '0 3 * * *', words: 'every day at 03:00' } : null
}

/** Automatic variables: made by Stackstead from links and addresses. */
export function automaticOf(s: Service, ws: WorkspaceData): Var[] {
	if (s.kind === 'database') return []
	const out: Var[] = []
	const db = ws.services.find((x) => x.kind === 'database' && x.project === s.project && x.env === s.env && (s.depends ?? []).includes(x.name))
	if (db) {
		const scheme = db.type === 'postgres' ? 'postgres' : db.type === 'redis' ? 'redis' : 'mysql'
		const port = db.url.match(/:(\d+)/)?.[1] ?? '5432'
		out.push({ key: 'DATABASE_URL', value: `${scheme}://app:Xk2…@${db.name}:${port}/${db.name.replace(/-db$/, '')}`, secret: true, note: `From the link to ${db.name}` })
	}
	out.push({ key: 'PUBLIC_URL', value: `https://${s.url}`, secret: false, note: 'From its web address' })
	return out
}

/** Every key a service gets, from all three layers. */
export function allKeys(st: ShipState, wsId: string, s: Service, ws: WorkspaceData): Set<string> {
	const shared = sharedOf(st, wsId, s.project, s.env).filter((v) => !v.only || v.only.includes(s.name))
	return new Set([...automaticOf(s, ws), ...shared, ...varsOf(st, wsId, s)].map((v) => v.key))
}

/* ---------- Writers ---------- */

export function setVars(wsId: string, s: Service, fn: (v: Var[]) => Var[]) {
	setShip((st) => ({ ...st, vars: { ...st.vars, [key(wsId, s.id)]: fn(varsOf(st, wsId, s)) } }))
}
export function setRequired(wsId: string, s: Service, names: string[]) {
	setShip((st) => ({ ...st, required: { ...st.required, [key(wsId, s.id)]: names } }))
}
export function setShared(wsId: string, project: string, env: string, fn: (v: SharedVar[]) => SharedVar[]) {
	setShip((st) => ({ ...st, shared: { ...st.shared, [envKey(wsId, project, env)]: fn(sharedOf(st, wsId, project, env)) } }))
}
export function addTrigger(wsId: string, s: Service, ws: WorkspaceData, t: Trigger) {
	setShip((st) => ({ ...st, triggers: { ...st.triggers, [key(wsId, s.id)]: [t, ...triggersOf(st, wsId, s, ws)] } }))
}
export function addRun(wsId: string, s: Service, r: Run) {
	setShip((st) => ({ ...st, runs: { ...st.runs, [key(wsId, s.id)]: [r, ...runsOf(st, wsId, s)] } }))
}
export function setSchedule(wsId: string, svcId: string, sch: Schedule | null) {
	setShip((st) => ({ ...st, schedules: { ...st.schedules, [key(wsId, svcId)]: sch } }))
}
export function rememberStaged(wsId: string, svcId: string, k: string, v: { value: string; secret: boolean; file?: string }) {
	setShip((st) => ({ ...st, staged: { ...st.staged, [`${key(wsId, svcId)}:${k}`]: v } }))
}
export function markFresh(wsId: string, svcId: string, on: boolean) {
	setShip((st) => {
		const fresh = { ...st.fresh }
		if (on) fresh[key(wsId, svcId)] = true
		else delete fresh[key(wsId, svcId)]
		return { ...st, fresh }
	})
}
/** Copies a service's store entries to a new service (environment copy). Secrets are not copied, except linked ones. */
export function copyServiceStore(wsId: string, from: Service, toId: string) {
	setShip((st) => {
		const vars = varsOf(st, wsId, from).filter((v) => !v.secret || v.note?.startsWith('Linked'))
		return {
			...st,
			vars: { ...st.vars, [key(wsId, toId)]: vars },
			required: { ...st.required, [key(wsId, toId)]: requiredOf(st, wsId, from) },
			triggers: { ...st.triggers, [key(wsId, toId)]: [] },
			runs: { ...st.runs, [key(wsId, toId)]: [] },
			schedules: { ...st.schedules, [key(wsId, toId)]: scheduleOf(st, wsId, from) },
			fresh: { ...st.fresh, [key(wsId, toId)]: true },
		}
	})
}

/* ---------- Schedules in plain words ---------- */

/** Reads a schedule written as cron or in plain words; null when it cannot. */
export function parseSchedule(text: string): Schedule | null {
	const t = text.trim().toLowerCase()
	if (!t) return null
	const pad = (n: number) => String(n).padStart(2, '0')
	if (/^(\S+\s+){4}\S+$/.test(t) && /^[\d*/,\-\s]+$/.test(t)) {
		const [m, h, dom, mon, dow] = t.split(/\s+/)
		let words = `cron ${t}`
		if (/^\d+$/.test(m) && /^\d+$/.test(h) && dom === '*' && mon === '*' && dow === '*') words = `every day at ${pad(+h)}:${pad(+m)}`
		else if (/^\*\/\d+$/.test(m) && h === '*' && dom === '*') words = `every ${m.slice(2)} minutes`
		else if (m === '0' && /^\*\/\d+$/.test(h)) words = `every ${h.slice(2)} hours`
		else if (/^\d+$/.test(m) && /^\d+$/.test(h) && dom === '*' && /^\d$/.test(dow)) words = `every ${['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'][+dow % 7]} at ${pad(+h)}:${pad(+m)}`
		return { when: text.trim(), cron: t, words }
	}
	let r = t.match(/^every (\d+) minutes?$/)
	if (r) return { when: text.trim(), cron: `*/${r[1]} * * * *`, words: `every ${r[1]} minutes` }
	r = t.match(/^every (\d+) hours?$/)
	if (r) return { when: text.trim(), cron: `0 */${r[1]} * * *`, words: `every ${r[1]} hours` }
	if (t === 'every hour' || t === 'hourly') return { when: text.trim(), cron: '0 * * * *', words: 'every hour' }
	r = t.match(/^(?:every day|daily)(?: at (\d{1,2})(?::(\d{2}))?)?$/)
	if (r) {
		const h = +(r[1] ?? 0)
		const m = +(r[2] ?? 0)
		if (h < 24 && m < 60) return { when: text.trim(), cron: `${m} ${h} * * *`, words: `every day at ${pad(h)}:${pad(m)}` }
	}
	r = t.match(/^every (monday|tuesday|wednesday|thursday|friday|saturday|sunday)(?: at (\d{1,2})(?::(\d{2}))?)?$/)
	if (r) {
		const days = ['sunday', 'monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday']
		const h = +(r[2] ?? 9)
		const m = +(r[3] ?? 0)
		if (h < 24 && m < 60) return { when: text.trim(), cron: `${m} ${h} * * ${days.indexOf(r[1])}`, words: `every ${r[1][0].toUpperCase()}${r[1].slice(1)} at ${pad(h)}:${pad(m)}` }
	}
	return null
}

/* ---------- Deployed staged changes reach the stores ---------- */

/** Applies deployed variable and schedule changes to the stores (also when the shell bar deploys them). */
export function applyToStores(applied: Pending[], wsId: string, ws: WorkspaceData) {
	const st = getShip()
	for (const p of applied) {
		const s = ws.services.find((x) => x.id === p.svc)
		if (!s) continue
		if (p.field.startsWith('Variable ')) {
			const k = p.field.slice(9)
			const meta = st.staged[`${key(wsId, s.id)}:${k}`]
			if (p.to === '(removed)') setVars(wsId, s, (vs) => vs.filter((v) => v.key !== k))
			else {
				const hidden = p.to.startsWith('(secret')
				setVars(wsId, s, (vs) => {
					const was = vs.find((v) => v.key === k)
					return [...vs.filter((v) => v.key !== k), { key: k, value: meta?.value ?? (hidden ? (was?.value ?? '') : p.to), secret: meta?.secret ?? (hidden || !!was?.secret), file: meta?.file ?? was?.file, note: was?.note }]
				})
			}
		}
		if (p.field === 'Schedule') setSchedule(wsId, s.id, p.to === '(none)' ? null : parseSchedule(p.to))
		if (p.field === 'Service') markFresh(wsId, s.id, false)
	}
}
onApplied.add(applyToStores)
