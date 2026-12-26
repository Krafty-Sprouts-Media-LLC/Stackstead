// The logic behind the changes-waiting bar and its Review (#951, drawing
// the v6 drawing, views/changes2.js): which staged changes are the person's, an
// app that was never deployed, the words for each part's effect, and the
// follow of a deploy the bar handed the changes to. The pieces that draw it
// are in part/StagedBar.tsx, so this file has no layout, only what is true.
import { useQuery } from '@tanstack/react-query'
import { useMemo, useSyncExternalStore } from 'react'
import { type Environment, type ServiceSummary, type StagedChange, stagedQuery } from '@/api/apps'

/**
 * The person's changes: an edit to a variable or a setting, a new image, or a
 * part added to an app that runs. Values that only changed since a part was
 * deployed ("waiting") are the platform's, so they are not counted (#890, #902).
 */
export const mine = (rows: StagedChange[]): StagedChange[] => rows.filter((r) => r.kind !== 'waiting')

/**
 * An app never deployed: every one of its parts is still a new part. Add an
 * app set them up, so they are not changes to count or undo (#951).
 */
export function neverDeployed(rows: StagedChange[], env: Environment | undefined): boolean {
	const parts = env?.services ?? []
	if (parts.length === 0) return false
	return parts.every((s) => rows.some((r) => r.kind === 'service' && r.serviceId === s.id))
}

/** The kinds of change on a tab's behalf: "Variables, Settings". */
export function kindsLine(rows: StagedChange[]): string {
	const kinds: string[] = []
	if (rows.some((r) => r.kind === 'variable')) kinds.push('Variables')
	if (rows.some((r) => r.kind !== 'variable')) kinds.push('Settings')
	return kinds.join(', ')
}

/** Which tabs of the app get a dot: Variables, Settings. */
export function tabMarks(rows: StagedChange[]): { variables: boolean; settings: boolean } {
	return {
		variables: rows.some((r) => r.kind === 'variable'),
		settings: rows.some((r) => r.kind !== 'variable'),
	}
}

/** A part's setting, as the Settings page words it (its key is what the server keeps). */
const SETTING_WORDS: Record<string, string> = {
	command: 'Start command',
	port: 'Listens on',
	user: 'Run as user',
	memoryBytes: 'Memory',
	shmBytes: 'Shared memory',
	replicas: 'Copies',
	cpu: 'CPU limit',
	health: 'Health check',
	stopGrace: 'Time to finish before stopping',
	oneCopyAtATime: 'No downtime',
	schedule: 'Run on a schedule',
	selfUpdate: 'This app may update itself',
	tag: 'Version (tag)',
	image: 'Image',
}

/** A setting's name as the Settings page words it; its key when it has none. */
export const settingWord = (key: string) => SETTING_WORDS[key] ?? key

/**
 * A change named for its part, as the changes bar and Review say it: "Web ·
 * Start command". A variable keeps its own name; a change with no part too.
 */
export function changeName(r: StagedChange): string {
	if (r.kind === 'variable' || !r.serviceName) return r.target
	return `${r.serviceName} · ${SETTING_WORDS[r.target] ?? r.target}`
}

/** "1 change" or "3 changes". */
export const changesWord = (n: number) => `${n} change${n === 1 ? '' : 's'}`

/** A list in words: "A", "A and B", "A, B and C". */
export function andList(items: string[]): string {
	if (items.length <= 1) return items.join('')
	return `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`
}

/** One part's effect when the changes deploy. */
export type PartEffect = { part: ServiceSummary; touched: boolean; text: string }

/**
 * What deploying does to each part of the app, part by part: restarts with
 * what, or not touched. A change to a shared variable reaches every app part;
 * a database is deployed only for a change of its own (#908). builds is the
 * set of parts that build from code first (the rest only restart).
 */
export function effects(
	env: Environment | undefined,
	rows: StagedChange[],
	builds: Set<string>,
): PartEffect[] {
	return (env?.services ?? []).map((part) => {
		const own = rows.filter((r) => r.serviceId === part.id)
		const shared = part.kind === 'database' ? [] : rows.filter((r) => r.serviceId === null)
		const hits = [...own, ...shared]
		if (hits.length === 0) return { part, touched: false, text: 'Not touched' }
		const image = own.find((r) => r.kind === 'image')
		const names = hits.filter((r) => r.kind !== 'image' && r.kind !== 'service').map((r) => r.target)
		const lead = builds.has(part.id) ? 'Builds again, then restarts' : 'Restarts'
		if (own.some((r) => r.kind === 'service'))
			return { part, touched: true, text: 'Starts for the first time' }
		const what = [
			image ? `the ${image.target === 'tag' ? 'tag' : 'image'} ${image.after ?? ''}`.trim() : '',
			names.length > 0 ? `the new ${names.length > 3 ? changesWord(names.length) : andList(names)}` : '',
		].filter(Boolean)
		return { part, touched: true, text: `${lead} with ${andList(what)}` }
	})
}

/** What was taken from the bar by a deploy it started, and how that deploy is going. */
export type Follow = {
	/** The deploy's id (one per deploy, as GET .../deploys lists it). */
	deployId: string
	/** The ids of the changes it took; they stay out of the list until it ends. */
	ids: string[]
	/** How many changes it took, for the words. */
	n: number
	/** The parts it deploys, by name. */
	names: string[]
	/** The app's first deploy: the words say so, not a count of changes. */
	first?: boolean
	/** The app's name, for the first deploy's words. */
	app?: string
	/** Set once the deploy ended without going live: the changes show again. */
	ended?: boolean
	/**
	 * When the deploy went live (ms). The server's list read after it holds
	 * only changes made since, the same setting changed again included: they
	 * count, and replace "live" (#1092).
	 */
	liveAt?: number
}

// One follow per environment, in memory: it lives across pages (the bar is the
// shell's), and a reload falls back to what the server says.
const follows = new Map<string, Follow>()
const listeners = new Set<() => void>()
let version = 0

const emit = () => {
	version++
	for (const l of listeners) l()
}

/** The bar starts following the deploy that took these changes. */
export function startFollow(envId: string, f: Follow) {
	follows.set(envId, f)
	emit()
}

/** The bar stops following (the result was shown, or dismissed); with deployId, only if it still follows that deploy. */
export function endFollow(envId: string, deployId?: string) {
	if (deployId && follows.get(envId)?.deployId !== deployId) return
	if (follows.delete(envId)) emit()
}

const subscribe = (l: () => void) => {
	listeners.add(l)
	return () => {
		listeners.delete(l)
	}
}

/** The deploy the bar follows for an environment, if any. */
export function useFollow(envId: string): Follow | undefined {
	useSyncExternalStore(subscribe, () => version)
	return follows.get(envId)
}

/**
 * Whether the bar follows a deploy in an environment. The shell keeps the bar
 * there while it does, even once the server lists no changes: otherwise the
 * bar went before it said "live", and the follow outlived it, so the next
 * change brought back an old "Your 4 changes are live" (#1092).
 */
export function useFollowing(): (envId: string) => boolean {
	useSyncExternalStore(subscribe, () => version)
	return (envId) => follows.has(envId)
}

/**
 * An environment's changes the person made and no deploy took: the staged
 * list without the platform's own, and without what a deploy the bar started
 * has taken (gone at once, so the count is always true: #890, #902).
 */
export function useChanges(ws: string, envId: string, enabled = true) {
	const staged = useQuery({ ...stagedQuery(ws, envId), enabled: enabled && !!envId })
	const follow = useFollow(envId)
	const all = staged.data
	const readAt = staged.dataUpdatedAt
	const rows = useMemo(() => {
		if (!all) return undefined
		const after = !!follow?.liveAt && readAt > follow.liveAt
		const taken = follow && !follow.ended && !after ? new Set(follow.ids) : undefined
		return mine(all).filter((r) => !taken?.has(r.id))
	}, [all, follow, readAt])
	// Every change of the person's, whatever a followed deploy took: an app never deployed is told by it.
	const everything = useMemo(() => (all ? mine(all) : undefined), [all])
	return { rows, everything, isPending: staged.isPending }
}
