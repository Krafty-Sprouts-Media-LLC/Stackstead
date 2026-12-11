// An app's deploys as the Deployments tab reads them (GET .../environments/{id}/deploys
// and .../triggers, #901). One entry per deploy, with a result per part. The
// helpers here turn those results into the words and tones the page shows, so
// the page itself only lays them out.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'
import { updateWords, versionLabel } from '@/lib/version'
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

export type PartVersion = {
	image: string
	tag: string
	digest?: string
	commit?: string
	/** The size it was deployed at (0 or absent: none set), so a settings deploy can say what changed (#1794). */
	memoryBytes?: number
	cpu?: number
	replicas?: number
}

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
	/** The branch a push came from, kept when it was made; empty for older ones and for anything not a push. */
	branch?: string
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

/** The deploys of an app environment, newest first (the server gives the latest 30); a filter narrows them. */
export const appDeploysQuery = (ws: string, envId: string, state: string, part: string) =>
	queryOptions({
		queryKey: ['app-deploys', ws, envId, state, part],
		queryFn: async () => {
			const q = new URLSearchParams()
			if (state !== 'all') q.set('state', state)
			if (part !== 'all') q.set('part', part)
			const qs = q.toString()
			// The server answers { deploys, live, liveDeployId, next } (#963); read
			// as a plain list it crashed the page ("E.find is not a function",
			// owner's Telema test, 2026-11-30). A plain list is still taken.
			const r = await api<{ deploys: Entry[] | null } | Entry[]>(
				`${wsPath(ws)}/environments/${envId}/deploys${qs ? `?${qs}` : ''}`,
			)
			return Array.isArray(r) ? r : (r?.deploys ?? [])
		},
		// A running deploy is watched closely; a quiet list is read every half minute.
		refetchInterval: (query) => (query.state.data?.some(isGoing) ? 5_000 : 30_000),
	})

/** The app's "What asked for a deploy" log, with the registry watches. */
export const appTriggersQuery = (ws: string, envId: string) =>
	queryOptions({
		queryKey: ['app-triggers', ws, envId],
		queryFn: () =>
			api<{ triggers: AppTrigger[]; registry: RegistryWatch[] }>(
				`${wsPath(ws)}/environments/${envId}/triggers`,
			),
		refetchInterval: 30_000,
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
	return d.length > 7 ? d.slice(7, 14) : versionLabel(v.tag)
}

/** The version an entry is named by: its commit and message, or its tag and the digest's short form. */
export function entryTitle(e: Entry, _appName: string): string {
	if (e.commit) return `${e.commit.slice(0, 7)} ${e.commitMessage}`.trim()
	if (e.label) return e.label
	// A database's tag is pinned as tag@digest (#734): show its tag and short digest, never the raw digest (#812).
	const v = e.parts.find((p) => p.version)?.version ?? null
	const pinned = e.tag.includes('@') || !v?.digest ? e.tag : `${e.tag}@${v.digest}`
	return versionLabel(pinned)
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
			return { text: updateWords(e) ? 'Updating' : 'Deploying', tone: 'run' }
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

/** The deployment to explain for a deploy: the first part that failed, not one that worked. */
export function failedDeploymentId(e: Entry): string {
	return e.parts.find((p) => p.state === 'failed')?.deploymentId ?? e.deploymentIds[0]
}

/** What a part's version shows in full on hover: the digest, or the commit. */
export function fullVersion(v: PartVersion | null): string {
	return v?.digest || v?.commit || ''
}

/** What the page knows about how a part gets new versions (its source, and the registry watches). */
export type Arrival = {
	/** Parts built from Git whose pushes deploy. */
	git: { names: string[]; waitsForChecks: boolean }
	/** Parts built from Git that Stackstead can no longer read. */
	lost: string[]
	/** Registry watches: the image and how often it is checked. */
	registry: { image: string; tag: string; everySeconds: number }[]
	/** A deploy came from CI (a deploy token). */
	ci: boolean
}

/** "every minute", "every 5 minutes", "every 2 hours". */
export function everyWords(seconds: number): string {
	if (seconds <= 0) return 'regularly'
	if (seconds < 90) return 'every minute'
	if (seconds < 5400) return `every ${Math.round(seconds / 60)} minutes`
	return `every ${Math.round(seconds / 3600)} hours`
}

/**
 * The top line: how new versions reach the app, from each part's real source and
 * the registry watches, never from what past deploys came by (#890). Always ends
 * with the dashboard, because Deploy always works.
 */
export function arrivalsLine(a: Arrival, branch: string | undefined): string {
	// Only a registry: the drawing's own sentence (deploys7.js).
	if (a.registry.length > 0 && a.git.names.length === 0 && a.lost.length === 0 && !a.ci)
		return `${a.registry.map((r) => `New versions come from ${r.image}, tag ${r.tag}, ${everyWords(r.everySeconds).replace('every', 'checked every')}`).join('; ')}.`
	const how: string[] = []
	if (a.git.names.length > 0 && branch) {
		how.push(
			a.git.waitsForChecks
				? `every push to ${branch} deploys ${a.git.names.join(', ')} by itself, once GitHub's checks pass`
				: `every push to ${branch} deploys ${a.git.names.join(', ')} by itself`,
		)
	}
	for (const r of a.registry)
		how.push(`Stackstead checks ${r.image} ${everyWords(r.everySeconds)} for a new image`)
	if (a.ci) how.push('CI can deploy with a deploy token')
	if (a.lost.length > 0)
		how.push(`${a.lost.join(', ')} cannot be read on GitHub any more, so its pushes do not deploy`)
	how.push('you can always press Deploy')
	const text = how.join('; ')
	return `${text[0].toUpperCase()}${text.slice(1)}.`
}
