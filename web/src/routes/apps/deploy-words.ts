// The plain words of an app's Deployments tab and of one deployment's page
// (#1794, the design the owner approved on 2026-12-11): what a part runs
// ("PostgreSQL 18 (image postgres:18-trixie)"), what a deploy changed
// ("memory 384 MB → 512 MB"), its title, what started it, and the step a
// running deploy is at. Everything is worked out from what the API already
// gives, so the pages only lay it out.
import { dayLabel, when, whenIn } from '@/lib/format'
import { shortTag, updateWords } from '@/lib/version'
import type { Arrival, Entry, PartResult, PartVersion } from '@/routes/apps/deploy-entries'
import { everyWords, rollbackLine } from '@/routes/apps/deploy-entries'

/** Software the dashboard knows by its image: the last path segment of the image, and how it is written. */
const SOFTWARE: Record<string, string> = {
	postgres: 'PostgreSQL',
	postgresql: 'PostgreSQL',
	pgvector: 'PostgreSQL with pgvector',
	redis: 'Redis',
	valkey: 'Valkey',
	mysql: 'MySQL',
	mariadb: 'MariaDB',
	mongo: 'MongoDB',
	memcached: 'Memcached',
	rabbitmq: 'RabbitMQ',
	nginx: 'nginx',
	caddy: 'Caddy',
	minio: 'MinIO',
	clickhouse: 'ClickHouse',
	'clickhouse-server': 'ClickHouse',
	elasticsearch: 'Elasticsearch',
}

/** The software and version an image and tag stand for, with the image as deployed; null for an image not known. */
export function softwareOf(
	image: string,
	tag: string,
): { name: string; version: string | null; image: string } | null {
	const base = image.toLowerCase().split('/').at(-1) ?? ''
	const name = SOFTWARE[base]
	if (!name) return null
	const moving = shortTag(tag)
	// "18-trixie" is 18, "8.12.1-alpine" is 8.12.1, pgvector's "pg17" is 17; "latest" says no version.
	const version = /^(?:v|pg)?(\d+(?:\.\d+){0,2})/.exec(moving)?.[1] ?? null
	return { name, version, image: `${image}:${moving}` }
}

/** What a part runs as a sentence's words: the software and version, and the image behind it (null when the image is the words). */
export function softwareWords(image: string, tag: string): { text: string; image: string | null } {
	const s = softwareOf(image, tag)
	if (!s) return { text: `${image}:${shortTag(tag)}`, image: null }
	return { text: s.version ? `${s.name} ${s.version}` : s.name, image: s.image }
}

/** Memory in words: "384 MB", "1.5 GB"; "no limit" for none. */
export function memoryWords(bytes: number): string {
	if (!bytes) return 'no limit'
	const mb = bytes / (1 << 20)
	return mb >= 1024 ? `${Number((mb / 1024).toFixed(1))} GB` : `${Math.round(mb)} MB`
}

/** One thing a deploy changed about a part. */
/** `up` is whether it got bigger (no limit counts as the biggest). */
export type Change = {
	serviceId: string
	what: 'memory' | 'CPU' | 'copies'
	from: string
	to: string
	up: boolean
}

/** Whether a size grew: 0 is no limit, the biggest of all. */
const bigger = (was: number, now: number) => (now === 0 ? true : was === 0 ? false : now > was)

/** What a deploy changed in its parts' sizes, from each version and the one before it. */
export function changesOf(e: Entry): Change[] {
	const out: Change[] = []
	for (const p of e.parts) {
		const was = p.before?.version
		const now = p.version
		if (!was || !now) continue
		if ((was.memoryBytes ?? 0) !== (now.memoryBytes ?? 0))
			out.push({
				serviceId: p.serviceId,
				what: 'memory',
				from: memoryWords(was.memoryBytes ?? 0),
				to: memoryWords(now.memoryBytes ?? 0),
				up: bigger(was.memoryBytes ?? 0, now.memoryBytes ?? 0),
			})
		if ((was.cpu ?? 0) !== (now.cpu ?? 0))
			out.push({
				serviceId: p.serviceId,
				what: 'CPU',
				from: was.cpu ? String(was.cpu) : 'no limit',
				to: now.cpu ? String(now.cpu) : 'no limit',
				up: bigger(was.cpu ?? 0, now.cpu ?? 0),
			})
		if ((was.replicas ?? 0) !== (now.replicas ?? 0) && was.replicas && now.replicas)
			out.push({
				serviceId: p.serviceId,
				what: 'copies',
				from: String(was.replicas),
				to: String(now.replicas),
				up: now.replicas > was.replicas,
			})
	}
	return out
}

/** "web", "web and worker", "a, b and c". */
export function joinNames(names: string[]): string {
	if (names.length < 2) return names[0] ?? ''
	return `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`
}

/** The labels the server puts on a deploy that changes no code. */
/** Turning on pgvector changes the image, so it is a Code deploy and not in this list. */
const SETTINGS_LABELS = ['Changed its memory and CPU', 'Started again']

const sameImage = (a: PartVersion, b: PartVersion) =>
	a.image === b.image &&
	a.tag === b.tag &&
	(a.digest ?? '') === (b.digest ?? '') &&
	(a.commit ?? '') === (b.commit ?? '')

/** Which filter a deploy is under: Code (new code or a new image) or Settings (the same image, only its size or state changed). */
export function kindOf(e: Entry): 'code' | 'settings' {
	if (e.commit || e.rollbackOf) return 'code'
	if (SETTINGS_LABELS.includes(e.label)) return 'settings'
	if (e.parts.length === 0) return 'code'
	const sameEverywhere = e.parts.every(
		(p) => p.before?.version && p.version && sameImage(p.before.version, p.version),
	)
	return sameEverywhere && changesOf(e).length > 0 ? 'settings' : 'code'
}

/** The words for what changed, as the title and the second line use them: "memory and CPU". */
export function changedThings(changes: Change[]): string {
	const things = ['memory', 'CPU', 'copies'].filter((w) => changes.some((c) => c.what === w))
	return joinNames(things)
}

/** A deploy's title in words: the commit message, or what it changed. */
export function titleOf(
	e: Entry,
	nameOf: (p: PartResult) => string,
	/** How many parts the environment has, so "every part" is only said when every one was new. */
	envParts?: number,
): string {
	const rb = rollbackLine(e, whenIn)
	if (rb) return rb
	const update = updateWords(e)
	if (update) return update
	const all = joinNames(e.parts.map(nameOf))
	if (!e.label && e.parts.length > 0 && e.parts.every((p) => !p.before)) {
		const every = e.parts.length > 1 && (envParts === undefined || e.parts.length >= envParts)
		return every ? 'First deploy of every part' : `First deploy of ${all}`
	}
	if (e.commit && e.commitMessage) return e.commitMessage
	if (e.label === 'Changed its memory and CPU') return `New memory and CPU for ${all}`
	if (e.label === 'Started again') return `Started ${all} again`
	if (e.label === 'Turned on pgvector') return `Turned on pgvector for ${all}`
	if (e.label) return e.label
	const changes = changesOf(e)
	if (kindOf(e) === 'settings' && changes.length > 0) {
		const ids = new Set(changes.map((c) => c.serviceId))
		const who = joinNames(e.parts.filter((p) => ids.has(p.serviceId)).map(nameOf))
		return `New ${changedThings(changes).replace('copies', 'number of copies')} for ${who}`
	}
	return e.commit ? `New code for ${all}` : `New version of ${all}`
}

/** What a deploy changed, said after "You": "changed its memory and CPU". */
function changedWords(e: Entry): string | null {
	const changes = changesOf(e)
	const things =
		changes.length > 0
			? changedThings(changes)
			: e.label === 'Changed its memory and CPU'
				? 'memory and CPU'
				: ''
	if (!things) return null
	const many = e.parts.length > 1
	return `changed ${many ? 'their' : 'its'} ${things}`
}

/** What started a deploy, as the row's second line: "You pressed Deploy · code 6045517". */
export function startedWords(
	e: Entry,
	ctx: { me: string | undefined; branch?: string; waitedForChecks: boolean },
): string {
	const who = e.startedByUserId && e.startedByUserId === ctx.me ? 'You' : e.startedBy || 'Someone'
	const code = e.commit ? ` · code ${e.commit.slice(0, 7)}` : ''
	let what: string
	switch (e.trigger) {
		case 'git':
			what = `A push to ${e.branch || ctx.branch || 'its branch'}${ctx.waitedForChecks && e.failedStep !== 'checks' ? ', after GitHub’s checks passed' : ''}`
			break
		case 'ci':
			what = 'CI, with a deploy token'
			break
		case 'registry':
		case 'watch':
			what = 'Stackstead saw a new image'
			break
		case 'rollback':
			what = `${who} rolled back`
			break
		case 'promote':
			what = 'A promotion from another environment'
			break
		case 'refresh':
			what = 'A password refresh'
			break
		default: {
			const changed = kindOf(e) === 'settings' ? changedWords(e) : null
			what = changed
				? `${who} ${changed}`
				: e.label === 'Started again'
					? `${who} pressed Start`
					: `${who} pressed Deploy`
		}
	}
	return `${what}${code}`
}

/** The heading of a day's rows: Today, Yesterday, or "Thu 3 Dec". */
export function dayName(iso: string, now = new Date()): string {
	const d = new Date(iso)
	const days = Math.round(
		(new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime() -
			new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()) /
			86_400_000,
	)
	return days === 0 ? 'Today' : days === 1 ? 'Yesterday' : dayLabel(iso)
}

/** The engine step keys' place among the words a running deploy shows. */
function group(key: string): 'get' | 'backup' | 'release' | 'start' | 'health' | 'move' | null {
	const k = key.split(':')[0]
	if (k === 'checks' || k === 'clone' || k === 'build' || k === 'pull' || k === 'folders') return 'get'
	if (k === 'snapshot' || k === 'moment' || k === 'backup') return 'backup'
	if (k === 'before' || k === 'release') return 'release'
	if (k === 'start') return 'start'
	if (k === 'health') return 'health'
	if (k === 'switch' || k === 'stop') return 'move'
	return null
}

/**
 * The steps of a deploy that is going, in words, and the one it is at (1-based):
 * "step 4 of 6: starting redis". A backup or release step is listed only when the
 * deploy has one; a step the engine has not reached yet waits.
 */
export function goingSteps(e: Entry, nameOf: (p: PartResult) => string): { list: string[]; at: number } {
	const steps = e.steps ?? []
	const done = (g: ReturnType<typeof group>, svc?: string) => {
		const own = steps.filter(
			(s) => group(s.key) === g && (!svc || (s.serviceId ?? s.key.split(':')[1]) === svc),
		)
		return own.length > 0 && own.every((s) => s.state === 'succeeded' || s.state === 'skipped')
	}
	const has = (g: ReturnType<typeof group>) => steps.some((s) => group(s.key) === g)
	const list: { word: string; done: boolean }[] = [
		{ word: e.source === 'git' ? 'building your code' : 'getting the images', done: done('get') },
	]
	if (has('backup')) list.push({ word: 'backing up the databases', done: done('backup') })
	if (has('release')) list.push({ word: 'running the release step', done: done('release') })
	for (const p of e.parts) list.push({ word: `starting ${nameOf(p)}`, done: done('start', p.serviceId) })
	list.push({ word: 'checking they answer', done: done('health') })
	list.push({ word: 'moving visitors over', done: done('move') })
	const first = list.findIndex((s) => !s.done)
	return { list: list.map((s) => s.word), at: first < 0 ? list.length : first + 1 }
}

/** One line of Live now: what some parts run. */
export type RunsRow =
	| { label: string; kind: 'code'; code: string }
	| { label: string; kind: 'software'; text: string; image: string | null }

type RunsBody = { kind: 'code'; code: string } | { kind: 'software'; text: string; image: string | null }

/** What each part runs now, in words, parts that run the same together ("web and worker run your code, 6045517"). */
export function runsRows(
	parts: { id: string; name: string; kind: string; image: string; tag: string; git: boolean }[],
	entries: Entry[],
): RunsRow[] {
	const rows = new Map<string, { names: string[]; row: RunsBody }>()
	for (const s of parts) {
		const live = entries
			.flatMap((e) => e.parts)
			.find((p) => p.serviceId === s.id && p.state === 'live' && p.version)?.version
		let row: RunsBody
		if (s.git) {
			// Only what is live says which code runs; a deploy that failed never does.
			const code = live?.commit ?? ''
			row = { kind: 'code', code: code.slice(0, 7) }
		} else {
			row = { kind: 'software', ...softwareWords(live?.image ?? s.image, live?.tag ?? s.tag) }
		}
		const key = JSON.stringify(row)
		const found = rows.get(key)
		if (found) found.names.push(s.name)
		else rows.set(key, { names: [s.name], row })
	}
	return [...rows.values()].map(({ names, row }) => ({
		...row,
		label: `${joinNames(names)} ${names.length > 1 ? 'run' : 'runs'}`,
	})) as RunsRow[]
}

/** The rows after what runs: when a push deploys by itself, and where new images come from. */
export function arrivalRows(a: Arrival, branch: string | undefined): { label: string; text: string }[] {
	const out: { label: string; text: string }[] = []
	if (a.git.names.length > 0 && branch)
		out.push({
			label: `When you push to ${branch}`,
			text: `${joinNames(a.git.names)} ${a.git.names.length > 1 ? 'deploy by themselves' : 'deploys by itself'}${a.git.waitsForChecks ? ', once GitHub’s checks pass' : ''}`,
		})
	if (a.lost.length > 0)
		out.push({
			label: 'Pushes that do not deploy',
			text: `${joinNames(a.lost)} cannot be read on GitHub any more`,
		})
	if (a.registry.length > 0)
		out.push({
			label: 'New versions come from',
			text: a.registry
				.map(
					(r) => `${r.image}, tag ${r.tag}, ${everyWords(r.everySeconds).replace('every', 'checked every')}`,
				)
				.join('; '),
		})
	if (a.ci) out.push({ label: 'From CI', text: 'a deploy token can deploy this app' })
	return out
}

/** A time as a sentence has it: "today at 04:27", "yesterday at 20:28", "3 Dec at 20:28". */
export function whenAt(iso: string, now = new Date()): string {
	return when(iso, now).replace(/ (\d{2}:\d{2})$/, ' at $1')
}

/** Who or what started a deploy, in the middle of a sentence: "you", "Ada", "a push to main", "CI". */
export function byWords(e: Entry, me: string | undefined, branch?: string): string {
	if (e.startedByUserId && e.startedByUserId === me) return 'you'
	switch (e.trigger) {
		case 'git':
			return `a push to ${e.branch || branch || 'its branch'}`
		case 'ci':
			return 'CI'
		case 'registry':
		case 'watch':
			return 'the registry'
		default:
			return e.startedBy || 'Stackstead'
	}
}

/** The live deploy's line under its title: "Your code at 6045517, deployed today at 04:27 by you · took 43 s". */
export function liveMeta(
	e: Entry,
	me: string | undefined,
	branch: string | undefined,
	took: string,
	now = new Date(),
): string {
	const code = e.commit ? `Your code at ${e.commit.slice(0, 7)}, deployed` : 'Deployed'
	const line = `${code} ${whenAt(e.finishedAt ?? e.createdAt, now)} by ${byWords(e, me, branch)}`
	return took ? `${line} · took ${took}` : line
}
