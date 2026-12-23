// What the pipeline screen draws from: a deployment, its steps, and the rows
// of its timeline in the plan's step-key order (queued, clone, build,
// build:<service>, checks, checks:<name>, snapshot, snapshot:<database>,
// backup:<database> (a MariaDB or MySQL update's own backup),
// moment:<database>, release, start, start:<service>, switch, stop), parents above their parts.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { Entry } from '@/routes/apps/deploy-entries'
import type { DeploymentDetail } from '../services/queries'

/** A step's state (internal/deploys StepState). */
export type StepState = 'waiting' | 'running' | 'succeeded' | 'failed' | 'skipped' | 'cancelled'

/** One recorded step (GET .../deployments/{id}/steps). */
export type Step = {
	key: string
	state: StepState
	startedAt: string
	runAt: string | null
	finishedAt: string | null
	message?: string | null
}

/** An image built from Git for one service. */
export type BuiltImage = { image: string; digest: string; commit: string; repo: string }

/** A deployment as the pipeline screen shows it (GET .../deployments/{id}). */
export type Pipeline = Omit<DeploymentDetail, 'status'> & {
	status: DeploymentDetail['status'] | 'waiting'
	source: 'registry' | 'git' | string
	commit: string
	label: string
	environmentId: string
	environmentName: string
	projectId: string
	serverName: string
	groupName: string
	services: { id: string; name: string }[]
	images: Record<string, BuiltImage>
	/** The deploy this deployment belongs to, as the app's list has it (#1794); absent from older servers. */
	entry?: Entry | null
}

const base = (ws: string) => `/api/v1/workspaces/${ws}/deployments`
const live = (s?: string) => s === 'queued' || s === 'running' || s === 'waiting'

/** GET .../deployments/{id}, read again every 2 seconds while it runs. */
export const pipelineQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['pipeline', ws, id],
		queryFn: () => api<Pipeline>(`${base(ws)}/${id}`),
		refetchInterval: (q) => (live(q.state.data?.status) ? 2000 : false),
	})

/** GET .../deployments/{id}/steps, read again while the deployment runs. */
export const stepsQuery = (ws: string, id: string, running: boolean) =>
	queryOptions({
		queryKey: ['pipeline', ws, id, 'steps'],
		queryFn: async () => (await api<{ steps: Step[] }>(`${base(ws)}/${id}/steps`)).steps,
		refetchInterval: running ? 2000 : false,
	})

/**
 * The step whose log a deploy shows: the last that failed; else, while steps
 * run, a part's own step (its stage's has no log) and of those the one that
 * started first, so the log stays put while parts run side by side instead of
 * jumping to the newest; else the last waiting one; else the last.
 */
export function logFocus(steps: Step[]): Step | undefined {
	const failed = steps.filter((s) => s.state === 'failed').at(-1)
	if (failed) return failed
	const running = steps.filter((s) => s.state === 'running')
	const parts = running.filter((s) => s.key.includes(':'))
	const pool = parts.length ? parts : running
	if (pool.length) {
		const at = (s: Step) => (s.runAt ? Date.parse(s.runAt) : Number.POSITIVE_INFINITY)
		return pool.reduce((a, b) => (at(b) < at(a) ? b : a))
	}
	const waiting = steps.filter((s) => s.state === 'waiting')
	if (waiting.length) {
		// Never a step that has not started while one has (#1087): it has no log yet.
		const done = steps.filter((s) => s.state === 'succeeded')
		return done.filter((s) => s.key.includes(':')).at(-1) ?? done.at(-1) ?? waiting.at(-1)
	}
	return steps.at(-1)
}

/** A step's log as text. */
export async function stepLog(ws: string, id: string, key: string): Promise<string> {
	const res = await fetch(`${base(ws)}/${id}/steps/${encodeURI(key)}/log`, {
		headers: { Accept: 'text/plain' },
	})
	if (res.status === 404) return ''
	if (!res.ok) throw new Error('The log could not be read.')
	return res.text()
}

/** Whether a deployment is still going. */
export const isLive = live

/** The order of the top-level steps. */
const ORDER = [
	'queued',
	'clone',
	'build',
	'checks',
	'before',
	'snapshot',
	'backup',
	'moment',
	'pull',
	'folders',
	'release',
	'start',
	'switch',
	'stop',
	'after',
]
const PARTS: Record<string, string> = {
	build: 'build',
	checks: 'checks',
	snapshot: 'snapshot',
	backup: 'backup',
	moment: 'moment',
	start: 'start',
}

/** The words for a top-level step. */
export const STEP_LABEL: Record<string, string> = {
	queued: 'Queued',
	clone: 'Get the code',
	build: 'Build',
	checks: 'Checks',
	snapshot: 'Snapshot',
	// A MariaDB or MySQL database's normal backup before its update (#96).
	backup: 'Backup',
	// A restore point named on a database that keeps every change (#1201).
	moment: 'Name a restore point',
	pull: 'Download the image',
	// What the image keeps, before any copy starts (#227).
	folders: 'Image folders',
	release: 'Release step',
	before: 'Before the release',
	after: 'After the deploy',
	start: 'Start and check',
	health: 'Start and check',
	switch: 'Go live',
	stop: 'Stop the old version',
}

/** A step as a sentence's word: "the release step", "the build step". */
export function stepWord(key: string | null | undefined): string {
	const top = (key ?? '').split(':')[0]
	if (top === 'health') return 'start'
	// The hooks are steps of their own, read as the control server says them (#1863).
	if (top === 'before') return 'before-release'
	if (top === 'after') return 'after-deploy'
	return top || 'deploy'
}

/** A row of the timeline. */
export type Row = {
	key: string
	label: string
	sub: string
	parent?: string
	state: StepState | 'idle'
	startedAt?: string
	runAt?: string | null
	finishedAt?: string | null
	message?: string | null
	/** A row made of its parts (build, snapshot) has no log of its own. */
	synthetic?: boolean
}

function merge(key: string, parts: Step[]): Omit<Row, 'label' | 'sub'> {
	const has = (s: StepState) => parts.some((p) => p.state === s)
	// Every part skipped: the step was, too (#1201), rather than done.
	const state: StepState =
		parts.length > 0 && parts.every((p) => p.state === 'skipped')
			? 'skipped'
			: has('failed')
				? 'failed'
				: has('running')
					? 'running'
					: has('waiting')
						? 'waiting'
						: has('cancelled')
							? 'cancelled'
							: 'succeeded'
	const times = (f: (p: Step) => string | null) =>
		parts
			.map(f)
			.filter((t): t is string => Boolean(t))
			.sort()
	const ends = times((p) => p.finishedAt)
	return {
		key,
		state,
		startedAt: times((p) => p.startedAt)[0],
		runAt: times((p) => p.runAt)[0] ?? null,
		finishedAt: ends.length === parts.length ? ends[ends.length - 1] : null,
		synthetic: true,
	}
}

/** The rows of a deployment's timeline, parents first, each followed by its parts. */
export function rows(d: Pipeline, steps: Step[]): Row[] {
	const names = Object.fromEntries(d.services.map((s) => [s.id, s.name]))
	const byTop = new Map<string, { own?: Step; parts: Step[] }>()
	for (const s of steps) {
		const [top, ...rest] = s.key.split(':')
		const t = top === 'health' ? 'start' : top
		const e = byTop.get(t) ?? { parts: [] }
		if (rest.length && PARTS[t]) e.parts.push(s)
		else if (!e.own) e.own = s
		byTop.set(t, e)
	}
	const tops = [...byTop.keys()].sort((a, b) => {
		const ia = ORDER.indexOf(a)
		const ib = ORDER.indexOf(b)
		return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib)
	})
	const out: Row[] = []
	for (const t of tops) {
		const e = byTop.get(t)
		if (!e) continue
		const label = t === 'checks' && d.source === 'git' ? 'GitHub checks' : (STEP_LABEL[t] ?? t)
		const head = e.own ? { ...e.own, key: e.own.key === 'health' ? 'start' : e.own.key } : merge(t, e.parts)
		const sub =
			t === 'release'
				? 'while the old version keeps serving'
				: t === 'switch'
					? 'the old version is kept for rolling back'
					: ''
		out.push({ ...head, label, sub })
		for (const p of e.parts) {
			const name = p.key.slice(t.length + 1)
			const svc = names[name]
			out.push({
				...p,
				parent: t,
				label: svc ?? (t === 'snapshot' || t === 'backup' || t === 'moment' ? 'Database' : name),
				sub:
					t === 'build'
						? (d.images[name]?.image.split(':')[1] ?? '')
						: t === 'snapshot'
							? name.slice(-8)
							: '',
			})
		}
	}
	return out
}

/**
 * The row a person sees first: the failed one; else the one running (a part's
 * own row before its stage's, the one that started first, so it stays put
 * while parts run side by side); else, when something has started, the last
 * step that did (#1087: never one that has not started, which has no log);
 * a waiting step only when nothing has started; else the last.
 */
export function chosen(list: Row[]): Row | undefined {
	const pick = (s: Row['state']) => list.filter((r) => r.state === s)
	const failed = pick('failed').at(-1)
	if (failed) return failed
	const running = pick('running')
	const own = running.filter((r) => !r.synthetic)
	const pool = own.length ? own : running
	if (pool.length) {
		const at = (r: Row) => (r.runAt ? Date.parse(r.runAt) : Number.POSITIVE_INFINITY)
		return pool.reduce((a, b) => (at(b) < at(a) ? b : a))
	}
	const waiting = pick('waiting')
	if (waiting.length) {
		const started = list.filter((r) => !r.synthetic && (r.state === 'succeeded' || r.state === 'cancelled'))
		return started.at(-1) ?? waiting.at(-1)
	}
	// A skipped step has nothing to show: the last that ran (#1201).
	return list.filter((r) => r.state !== 'skipped').at(-1) ?? list.at(-1)
}

/** Seconds as "1 m 37 s". */
export function secs(n: number): string {
	const s = Math.max(0, Math.round(n))
	if (s < 60) return `${s} s`
	const m = Math.floor(s / 60)
	if (m < 60) return `${m} m ${String(s % 60).padStart(2, '0')} s`
	return `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, '0')} m`
}

/** The deployments a newer one took over, from a list with the newest first: one is live until a newer one of the same part succeeds. */
export function replacedIds(deps: { id: string; status: string; serviceIds: string[] }[]): Set<string> {
	const seen = new Set<string>()
	const out = new Set<string>()
	for (const d of deps) {
		if (d.status !== 'succeeded') continue
		if (d.serviceIds.some((s) => seen.has(s))) out.add(d.id)
		for (const s of d.serviceIds) seen.add(s)
	}
	return out
}
