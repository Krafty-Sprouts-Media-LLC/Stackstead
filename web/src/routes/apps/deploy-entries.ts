// An app's deploys as the Deployments tab reads them (GET .../environments/{id}/deploys
// and .../triggers, #901). One entry per deploy, with a result per part. The
// helpers here turn those results into the words and tones the page shows, so
// the page itself only lays them out.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'
import { wsPath } from '@/routes/services/queries'

/** How one part did in a deploy (deploys/entries.go PartState). */
export type PartState =
	| 'waiting'
	| 'starting'
	| 'started'
	| 'live'
	| 'failed'
	| 'kept'
	| 'notStarted'
	| 'cancelled'

export type PartVersion = { image: string; tag: string; digest?: string; commit?: string }

export type PartResult = {
	serviceId: string
	name: string
	kind: 'app' | 'database'
	deploymentId: string
	state: PartState
	version: PartVersion | null
	before: { deployId: string; deploymentId: string; at: string; version: PartVersion | null } | null
	reason?: string
	lastLines?: string[]
}

export type EntryState = 'queued' | 'running' | 'waiting' | 'succeeded' | 'partial' | 'failed' | 'cancelled'

export type Entry = {
	id: string
	deploymentIds: string[]
	state: EntryState
	trigger: string
	startedBy: string
	startedByUserId: string | null
	createdAt: string
	startedAt: string | null
	finishedAt: string | null
	tag: string
	source: 'registry' | 'git'
	commit: string
	commitMessage: string
	label: string
	rollbackOf: { deployId: string; deploymentId: string; at: string } | null
	live: boolean
	versionLive: boolean
	failedStep: string
	reason: string
	parts: PartResult[]
	steps?: { deploymentId: string; key: string; serviceId?: string; state: string; message?: string }[]
}

export type TriggerPart = { id: string; name: string }

export type AppTrigger = {
	id: string
	at: string
	source: string
	outcome: 'deployed' | 'failed' | 'ignored' | 'queued'
	reason: string
	deployId: string | null
	parts: TriggerPart[]
	startedBy: string
}

export type RegistryWatch = {
	groupId: string
	image: string
	pattern: string
	everySeconds: number
	checkedAt: string | null
	parts: TriggerPart[]
}

/** The deploys of an app environment, newest first; a filter narrows them. */
export const appDeploysQuery = (ws: string, envId: string, state: string, part: string) =>
	queryOptions({
		queryKey: ['app-deploys', ws, envId, state, part],
		queryFn: () => {
			const q = new URLSearchParams()
			if (state !== 'all') q.set('state', state)
			if (part !== 'all') q.set('part', part)
			const qs = q.toString()
			return api<Entry[]>(`${wsPath(ws)}/environments/${envId}/deploys${qs ? `?${qs}` : ''}`)
		},
		refetchInterval: 10_000,
	})

/** The app's "What asked for a deploy" log, with the registry watches. */
export const appTriggersQuery = (ws: string, envId: string) =>
	queryOptions({
		queryKey: ['app-triggers', ws, envId],
		queryFn: () =>
			api<{ triggers: AppTrigger[]; registry: RegistryWatch[] }>(
				`${wsPath(ws)}/environments/${envId}/triggers`,
			),
		refetchInterval: 15_000,
	})

/** A running entry, or one waiting for its turn. */
export const isGoing = (e: Entry) => e.state === 'queued' || e.state === 'running' || e.state === 'waiting'

/**
 * Whether an entry can be rolled back to: some of it went live (a deploy
 * cancelled after a part went live counts), and it is not what is live now.
 */
export const canRollBack = (e: Entry) =>
	(e.state === 'succeeded' ||
		e.state === 'partial' ||
		(e.state === 'cancelled' && e.parts.some((p) => p.state === 'live'))) &&
	!e.live &&
	!e.versionLive &&
	e.source !== 'git'

/** The short form of a version: the commit, or the digest's first 7 after its prefix. */
export function shortVersion(v: PartVersion | null, fallbackTag = ''): string {
	if (!v) return fallbackTag
	if (v.commit) return v.commit.slice(0, 7)
	const d = v.digest ?? ''
	return d.length > 7 ? d.slice(7, 14) : v.tag
}

/** The version an entry is named by: its commit and message, or its tag and the digest's short form. */
export function entryTitle(e: Entry, _appName: string): string {
	if (e.commit) return `${e.commit.slice(0, 7)} ${e.commitMessage}`.trim()
	if (e.label) return e.label
	const v = e.parts.find((p) => p.version)?.version ?? null
	return v ? `${e.tag} · ${shortVersion(v)}` : e.tag
}

/** One part's chip: its tone for the colour, and its words. */
export function partChip(
	p: PartResult,
	prevName: string,
): { tone: 'ok' | 'bad' | 'run' | 'wait'; word: string } {
	switch (p.state) {
		case 'live':
			return { tone: 'ok', word: 'live' }
		case 'started':
			return { tone: 'run', word: 'started' }
		case 'starting':
			return { tone: 'run', word: 'starting' }
		case 'failed':
			return { tone: 'bad', word: 'failed its health check' }
		case 'kept':
			return { tone: 'wait', word: 'kept its version before' }
		case 'notStarted':
			return { tone: 'wait', word: 'not started' }
		case 'cancelled':
			return { tone: 'wait', word: 'cancelled' }
		default:
			return { tone: 'wait', word: prevName ? `waits for ${prevName}` : 'waiting' }
	}
}

/** The line that says how an entry ended, and its tone. */
export function entryWord(e: Entry): { text: string; tone: 'ok' | 'bad' | 'warn' | 'run' | 'off' } {
	if (e.live) return { text: 'Live now', tone: 'ok' }
	switch (e.state) {
		case 'failed':
			return { text: 'Failed', tone: 'bad' }
		case 'partial':
			return { text: 'Partly failed', tone: 'warn' }
		case 'queued':
		case 'running':
			return { text: 'Deploying', tone: 'run' }
		case 'waiting':
			return { text: 'Waiting for a choice', tone: 'warn' }
		case 'cancelled':
			return { text: 'Cancelled', tone: 'off' }
		default:
			return { text: 'Replaced', tone: 'off' }
	}
}

/** The line for the rollback: what it restored, named by its deploy's time. */
export function rollbackLine(e: Entry, whenOf: (iso: string) => string): string | null {
	if (!e.rollbackOf) return null
	return `Rolled back to the ${whenOf(e.rollbackOf.at)} deploy`
}
