// Data for the service page: deployments, the trigger log, scheduled runs,
// variables, addresses and the pre-deploy check, plus small helpers shared
// by its tabs (live Server-Sent Events, durations, status words). Shapes
// follow internal/api (staged_handlers.go, deploy_handlers.go,
// variable_handlers.go, domain_handlers.go, logs_handlers.go).
import { queryOptions, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import type { Service } from '@/api/apps'
import { api } from '@/api/client'
import type { Tone } from '@/lib/tone'

const base = (ws: string) => `/api/v1/workspaces/${ws}`

/* ---------- Types ---------- */

/** Where a deployment is (internal/deploys Status). */
export type DeploymentStatus = 'queued' | 'running' | 'waiting' | 'succeeded' | 'failed' | 'cancelled'

/** What started a deployment (internal/deploys Trigger). */
export type DeployTrigger = 'dashboard' | 'ci' | 'registry' | 'rollback' | 'promote' | 'refresh'

/** One deployment in a service's list. */
export type Deployment = {
	id: string
	trigger: DeployTrigger | string
	tag: string
	status: DeploymentStatus
	failedStep: string | null
	reason: string | null
	startedBy: string
	createdAt: string
	startedAt: string | null
	finishedAt: string | null
	/** Where its image came from: registry or git. */
	source?: string
	/** The commit built, when built from Git. */
	commit?: string
	/** The first line of the pushed commit's message, when made from a push. */
	commitMessage?: string
	/** What it is when its tag does not say ("Rebuilt 1e77b03 (not the original image)"). */
	label?: string
}

/** One deployment with its masked log (GET /deployments/{id}). */
export type DeploymentDetail = Deployment & {
	groupId: string | null
	serviceId: string | null
	serviceIds: string[]
	log: string
	/** "github" when GitHub built the images (#1800), and the link to its run. */
	builtOn?: string
	ciRun?: string
}

/** One request to deploy and what happened to it (internal/deploys TriggerEvent). */
export type TriggerEvent = {
	id: string
	groupId: string | null
	serviceId: string | null
	at: string
	/** dashboard, ci, registry, rollback or promote. */
	source: string
	/** deployed, nothing new, ignored, failed or queued. */
	outcome: string
	reason: string
	deploymentId: string | null
}

/** One run of a scheduled service (internal/deploys Run). */
export type JobRun = {
	id: string
	startedAt: string
	finishedAt: string
	exitCode: number | null
	/** succeeded, failed, skipped or timed out. */
	outcome: string
	output: string
}

/** A setup mistake a deploy would hit (internal/deploys Problem). */
export type Problem = {
	what: string
	matters: string
	todo: string
	warning?: boolean
	/** The part the problem is about; empty for the whole deploy (#1906). */
	part?: string
	/** A problem the dashboard words itself: first_deploy_on_github (#1906). */
	code?: string
}

/**
 * The problems of each deploy unit, each headed with what it is about: its own
 * part when it names one, else the unit when several units deploy together
 * (#1906: not the deploy group's first part for every card).
 */
export function headProblems(perUnit: Problem[][], units: { name: string }[]): Problem[] {
	return perUnit.flatMap((ps, i) =>
		ps.map((p) => {
			if (p.part) return p.what.startsWith(p.part) ? p : { ...p, what: `${p.part}: ${p.what}` }
			return units.length > 1 ? { ...p, what: `${units[i].name}: ${p.what}` } : p
		}),
	)
}

/** True when what blocks the deploy is only parts whose first deploy comes from GitHub (#1906). */
export function waitsOnGitHub(problems: Problem[]): boolean {
	const blocking = problems.filter((p) => !p.warning)
	return blocking.length > 0 && blocking.every((p) => p.code === 'first_deploy_on_github')
}

/** Where a variable's value comes from (internal/variables Source). */
export type VarSource = 'automatic' | 'environment' | 'service'

/** A variable as the service gets it on its next deploy. Secret values are left out. */
export type ResolvedVar = {
	name: string
	source: VarSource
	value?: string
	secret?: boolean
	asFile?: boolean
}

/** A variable of the environment, shared or per service (internal/variables Entry). */
export type VarEntry = {
	id: string
	name: string
	/** null for a variable shared by the environment. */
	serviceId: string | null
	secret: boolean
	set: boolean
	/** Only for variables that are not secret. */
	value?: string
	asFile?: string
	limitedTo?: string[]
	/** Which parts reach it: every part, some named parts, one part (#900), or none (its parts were removed). */
	scope?: 'all' | 'parts' | 'part' | 'none'
	/** Copied from the repository's example file (Add an app). */
	fromExample?: boolean
	/** Why a secret is a poor one: one of the app's own names (not hidden in logs), under 4 characters (never hidden in logs, #1173), or short (#1158). */
	weak?: 'name' | 'unmasked' | 'short'
	version: number
	/** What the next deploy changes. */
	pending?: 'added' | 'changed' | 'deleted'
}

/** What DNS says about a domain (internal/domains Result). */
export type DnsState = {
	state: 'points-here' | 'proxied-cloudflare' | 'elsewhere' | 'missing' | string
	records: string[]
	/** The records that are not this server's, checked against every address it has (#858). */
	elsewhere?: string[]
	fix?: string
}

/** A domain's HTTPS certificate (proto CertState). */
export type CertState = { host: string; issuer?: string; notAfter: string; lastError?: string }

/** A web address of a service: its temporary address or an own domain. */
/** What an address does (#1089): visitors land on the main one; the others send them there or serve the app too. */
export type AddressRole = 'main' | 'redirect' | 'serves'

/** Where a redirect address sends visitors now, or the main address it waits for until that works over HTTPS. */
type Roled = { role?: AddressRole; redirectsTo?: string; waitingFor?: string }

export type Address =
	| ({
			kind: 'temporary'
			host: string
			note: string
			/** The app-domain name whose DNS record the owner removed at Cloudflare, to add back (#1249). */
			addBack?: string
	  } & Roled)
	| ({
			/** The part's address before its bare one followed production, kept answering until the owner removes it (#1351). */
			kind: 'kept'
			host: string
			note?: undefined
			addBack?: undefined
	  } & Roled)
	| ({
			kind: 'own'
			id: string
			/** Which password it asks for: its own, the app's, or none (#1181). */
			password?: 'own' | 'app' | 'none'
			/** The switch "No password on this address": public on purpose while the app has a password. */
			noPassword?: boolean
			host: string
			forceHttps: boolean
			wwwRedirect: boolean
			basicAuthUser?: string
			pathPrefix?: string
			// Its upload limit in bytes; absent is the standard 100 MB (#726).
			maxBodyBytes?: number
			dns: DnsState
			cert?: CertState
			/** Why its DNS record in Cloudflare is not Stackstead's, such as one changed there by hand. */
			note?: string
			/** The record it needs to reach the app, said by the server; none while the server's address is not known (#858). */
			record?: { type: string; value: string }
			/** Stackstead makes its record in Cloudflare, so there is none to add by hand (#858). */
			managed?: boolean
			/** What the record waits for while there is none: the server's address, or the app's Stackstead address (#858). */
			recordWait?: 'server' | 'stackstead'
			/** Its own name, when the owner removed its DNS record at Cloudflare, to add back (#1249). */
			addBack?: string
	  } & Roled)

/** One line of a service's output (proto LogLine). */
export type LogLine = {
	at: string
	stream: 'stdout' | 'stderr' | string
	text: string
	container: string
	/** debug, info, warn or error, as the control server reads it. */
	level?: 'debug' | 'info' | 'warn' | 'error' | string
}

/* ---------- Queries ---------- */

/** GET /services/{id}/deployments: the last 50, newest first. */
export const deploymentsQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'deployments'],
		queryFn: () =>
			api<{ deployments: Deployment[] }>(`${base(ws)}/services/${id}/deployments`).then((r) => r.deployments),
		refetchInterval: 10_000,
	})

/** GET /deployments/{id}, with its log. */
export const deploymentQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['deployments', ws, id],
		queryFn: () => api<DeploymentDetail>(`${base(ws)}/deployments/${id}`),
	})

/** GET /services/{id}/runs: the last 100 runs of a scheduled service. */
export const runsQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'runs'],
		queryFn: () => api<{ runs: JobRun[] }>(`${base(ws)}/services/${id}/runs`).then((r) => r.runs),
		refetchInterval: 30_000,
	})

/** GET /services/{id}/variables: the final list, with each value's source. */
export const serviceVarsQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'variables'],
		queryFn: () =>
			api<{ variables: ResolvedVar[] }>(`${base(ws)}/services/${id}/variables`).then((r) =>
				[...r.variables].sort((a, b) => a.name.localeCompare(b.name)),
			),
	})

/** GET /environments/{id}/variables: shared and per-service entries, with ids. */
export const envVarsQuery = (ws: string, envId: string) =>
	queryOptions({
		queryKey: ['environments', ws, envId, 'variables'],
		queryFn: () =>
			api<{ variables: VarEntry[] }>(`${base(ws)}/environments/${envId}/variables`).then((r) => r.variables),
	})

/** GET /services/{id}/addresses, with DNS and certificate state. */
export const addressesQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'addresses'],
		queryFn: () =>
			api<{ addresses: Address[] }>(`${base(ws)}/services/${id}/addresses`).then((r) => r.addresses),
		refetchInterval: 60_000,
	})

/** GET /services/{id}/addresses with whether the app has a password, for the Addresses tab. */
export const addressListQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'addresses', 'list'],
		queryFn: () =>
			api<{ addresses: Address[]; appHasPassword?: boolean }>(`${base(ws)}/services/${id}/addresses`),
		refetchInterval: 60_000,
	})

/**
 * What a deploy targets: one service, or the deploy group it belongs to.
 * serviceIds are a group's parts, so the dialog counts parts, not groups,
 * and knows when every one is new (#130).
 */
export type DeployUnit = { kind: 'services' | 'groups'; id: string; name: string; serviceIds?: string[] }

/** The deploy units of some services: each on its own, or its deploy group with its parts. */
export function unitsOf(
	svcs: { id: string; name: string; groupId?: string | null }[],
	all = svcs,
): DeployUnit[] {
	const units: DeployUnit[] = []
	for (const s of svcs) {
		if (!s.groupId) {
			units.push({ kind: 'services', id: s.id, name: s.name })
			continue
		}
		if (units.some((u) => u.kind === 'groups' && u.id === s.groupId)) continue
		units.push({
			kind: 'groups',
			id: s.groupId,
			name: `${s.name} and its deploy group`,
			serviceIds: all.filter((x) => x.groupId === s.groupId).map((x) => x.id),
		})
	}
	return units
}

/** GET /services/{id}/deploy-check or /groups/{id}/deploy-check, optionally for a tag. */
export const deployCheckQuery = (ws: string, unit: DeployUnit, tag: string) =>
	queryOptions({
		queryKey: ['deploy-check', ws, unit.kind, unit.id, tag],
		queryFn: () =>
			api<{ problems: Problem[]; also?: string[] }>(
				`${base(ws)}/${unit.kind}/${unit.id}/deploy-check${tag ? `?tag=${encodeURIComponent(tag)}` : ''}`,
			).then((r) => ({ problems: r.problems, also: r.also ?? [] })),
		staleTime: 0,
		gcTime: 0,
	})

/** The API path of a workspace, for mutations. */
export const wsPath = base

/** Refreshes everything a deploy or a staged change touches. */
export function useRefreshService() {
	const qc = useQueryClient()
	return (ws: string, serviceId?: string, envId?: string) =>
		Promise.all([
			qc.invalidateQueries({ queryKey: ['projects', ws] }),
			serviceId && qc.invalidateQueries({ queryKey: ['services', ws, serviceId] }),
			envId && qc.invalidateQueries({ queryKey: ['staged', ws, envId] }),
			envId && qc.invalidateQueries({ queryKey: ['environments', ws, envId] }),
		])
}

/* ---------- Live events ---------- */

/** True where the browser can follow Server-Sent Events (not in tests). */
export const canStream = () => typeof EventSource !== 'undefined'

/**
 * Follows a Server-Sent Events URL while enabled: on(event, data) gets each
 * named event's parsed JSON. Returns whether the stream is open now.
 */
export function useEventStream(
	url: string | null,
	events: string[],
	on: (event: string, data: unknown) => void,
): 'off' | 'connecting' | 'open' | 'closed' {
	const [state, setState] = useState<'off' | 'connecting' | 'open' | 'closed'>('off')
	const handler = useRef(on)
	handler.current = on
	const names = events.join(',')
	useEffect(() => {
		if (!url || !canStream()) {
			setState('off')
			return
		}
		setState('connecting')
		const es = new EventSource(url, { withCredentials: true })
		es.onopen = () => setState('open')
		es.onerror = () => setState(es.readyState === EventSource.CLOSED ? 'closed' : 'connecting')
		const fns = names.split(',').map((name) => {
			const fn = (e: MessageEvent) => {
				try {
					handler.current(name, JSON.parse(e.data))
				} catch {
					// A line that is not JSON is skipped; the next one still arrives.
				}
			}
			es.addEventListener(name, fn)
			return [name, fn] as const
		})
		return () => {
			for (const [name, fn] of fns) es.removeEventListener(name, fn)
			es.close()
		}
	}, [url, names])
	return state
}

/* ---------- Words ---------- */

/** "5m0s" or "30s" (Go durations) shown as "5 min" or "30 s". */
export function dur(go: string | undefined): string {
	if (!go) return 'n/a'
	const m = go.match(/^(?:(\d+)h)?(?:(\d+)m)?(?:([\d.]+)s)?$/)
	if (!m) return go
	const [h, min, s] = [Number(m[1] ?? 0), Number(m[2] ?? 0), Number(m[3] ?? 0)]
	const parts = [h && `${h} h`, min && `${min} min`, s && `${s} s`].filter(Boolean)
	return parts.length ? parts.join(' ') : '0 s'
}

/** "30 s", "2 min", "1h", "90" (seconds) as a Go duration, or null. */
export function toGo(text: string): string | null {
	const m = text
		.trim()
		.toLowerCase()
		.match(/^(\d+(?:\.\d+)?)\s*(s|sec|secs|seconds?|m|min|mins|minutes?|h|hours?)?$/)
	if (!m) return null
	const unit = m[2]?.startsWith('h') ? 'h' : m[2]?.startsWith('m') ? 'm' : 's'
	return `${m[1]}${unit}`
}

/** A duration between two times: "1 min 4 s". */
export function took(from: string | null, to: string | null): string {
	if (!from || !to) return ''
	const s = Math.max(0, Math.round((Date.parse(to) - Date.parse(from)) / 1000))
	return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${s % 60} s`
}

/** A service's status as a tone and a word. */
export function serviceStatus(s: Pick<Service, 'status'>, deploying: boolean): [Tone, string] {
	if (deploying) return ['run', 'Deploying']
	switch (s.status) {
		case 'new':
			return ['idle', 'Not deployed yet']
		case 'running':
			return ['ok', 'Running']
		case 'failed':
		case 'crashed':
			return ['err', 'Not running']
		case 'stopped':
			return ['idle', 'Stopped']
		default:
			return ['idle', s.status ? s.status.charAt(0).toUpperCase() + s.status.slice(1) : 'Unknown']
	}
}

/** True for a scheduled service: it runs on a schedule and is not kept running. */
export const isScheduled = (s: Pick<Service, 'settings'>) => !!s.settings.schedule
