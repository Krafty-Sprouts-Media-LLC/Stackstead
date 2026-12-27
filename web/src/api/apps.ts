// Shared types and queries for running apps (Phase 2): projects, their
// environments and services, and the staged changes of an environment.
// Shapes follow internal/api (project_handlers.go, staged_handlers.go).
// Screens add their own queries next to them; these are the ones several
// screens share.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'

/** A service in a project list: app, database or job. */
export type ServiceSummary = {
	id: string
	name: string
	kind: 'app' | 'database' | string
	status: string
	image: string
	tag: string
	groupId: string | null
	/** Its app is deleted only when the owner agrees to it by name (#1034, #2196). */
	protected?: boolean
}

/** An environment of a project: one server, its services. */
export type Environment = {
	id: string
	name: string
	serverId: string
	serverName: string
	/** The branch whose pushes deploy its Git-built services. */
	gitBranch?: string
	/** The pattern of the tags that deploy it (v*); empty when every push does (#1843). */
	deployTags?: string
	/** The app's production copy: its stored mark, not its name. */
	production?: boolean
	/** The pull request this copy is the preview of (#1306); absent for an ordinary copy. */
	pullRequest?: number | null
	/** When the version it runs now went live (#2483); null when none has. */
	liveSince?: string | null
	services: ServiceSummary[]
	/** Its deploy groups by name (#115), parts or not. */
	groups?: { id: string; name: string }[]
}

/** A project the person may see, with its environments. */
export type Project = {
	id: string
	name: string
	/** Its short name in the dashboard's addresses: /<workspace>/apps/<slug> (issue 453). */
	slug?: string
	/** The app's "what" line, one short sentence; empty when not given. Set with PUT .../projects/<id>/description. */
	description?: string
	createdAt: string
	environments: Environment[]
	/** Where its images are built (#1800): on GitHub or on its server. Older answers have none: the server. */
	buildWhere?: 'github' | 'server'
	/** Whether its repository is linked to Stackstead for the workflow (#1800). */
	buildWorkflowSetUp?: boolean
	/** The workflow's pull request, while there is one. */
	buildPullRequestUrl?: string | null
}

/** Health check kinds; "stays-up" is the weak fallback. */
export type HealthKind = 'http' | 'tcp' | 'exec' | 'image' | 'stays-up'

/** A service's settings (internal/services Settings). Durations are Go strings like "30s". */
export type ServiceSettings = {
	command?: string[]
	port?: number
	health: { kind: HealthKind; path?: string; port?: number; command?: string[]; timeout: string }
	replicas: number
	cpu?: number
	memoryBytes?: number
	/** Held stopped: a database stopped on its Settings (#1034); its server runs none of it. */
	paused?: boolean
	// /dev/shm in bytes; absent is Docker's 64 MB (#761).
	shmBytes?: number
	// Runs as this user (name or uid, with :group), not the image's (#731).
	user?: string
	stopGrace: string
	oneCopyAtATime?: boolean
	/** The parts whose new copies must be healthy before this one starts (#881). */
	waitFor?: string[]
	/** This part updates its app, and reads its deploy token from variable (#2473). */
	selfUpdate?: { variable: string }
	/** image: made for a folder the image keeps; adopted: an existing volume that held its data (#227). */
	volumes?: { name: string; path: string; readOnly?: boolean; image?: boolean; adopted?: boolean }[]
	/** The folders the image keeps that no part volume covers, as the last deploy found them (#227). */
	imageFolders?: ImageFolder[]
	ports?: { host: number; container: number; proto?: string }[]
	schedule?: string
	requiredVars?: string[]
	database?: unknown
}

/** A folder the image keeps (a VOLUME line). use answers the deploy's question: a volume's name, or "empty". */
export type ImageFolder = {
	path: string
	inside?: boolean
	keep: boolean
	ask?: { name: string; size: number; guess: string; changed?: string; own?: boolean }[]
	use?: string
}

/** A deploy group, as a grouped service's page sees it. watchEvery is a Go duration ("5m0s"); empty when not watching. */
export type ServiceGroup = {
	id: string
	name: string
	/** The image the group's parts run, without a tag (for registry watching). */
	imageRepo?: string
	releaseCommand: string[] | null
	beforeRelease?: string[] | null
	afterDeploy?: string[] | null
	watchPattern: string
	watchEvery: string
	/** The part whose image the release step runs in; empty for the first part built from the repository (#947). */
	releasePart?: string
	/** When registry watching last asked the registry; null before its first check (#947). */
	watchChecked?: string | null
}

/** One service, as GET /services/{id} returns it. */
export type Service = ServiceSummary & {
	/** The deploy group, when the service is in one. */
	group?: ServiceGroup
	environmentId: string
	projectId: string
	settings: ServiceSettings
	/** What runs now; null before the first deploy. */
	liveSettings: ServiceSettings | null
	createdAt: string
	/** Where the next deploy's image comes from (internal/services Source). */
	source?: ServiceSource
	/** GitHub no longer lets Stackstead read the service's repository. */
	sourceAccessLost?: boolean
	/** Its app cannot be deleted while this is on; a database starts protected (#1034). */
	protected?: boolean
	/** A database's least memory limit, as the server takes it (#1034). */
	minMemoryBytes?: number
}

/** A repository to build (internal/services GitSource). */
export type GitSource = {
	/** "railpack" builds without a Dockerfile; absent uses the Dockerfile. */
	builder?: 'railpack' | ''
	installationId?: number
	repoId?: number
	fullName?: string
	dockerfile?: string
	/** The Dockerfile stage this part builds; empty builds the last (#714). */
	target?: string
	context?: string
	watchPaths?: string[]
	buildArgs?: Record<string, string>
	secretBuildArgs?: string[]
	/** null or absent: wait when the repository has checks. */
	waitForChecks?: boolean | null
}

/** A service's two sources, side by side, and which one is active. */
export type ServiceSource = { active: 'registry' | 'git'; git: GitSource }

/** A repository the workspace's GitHub accounts share (GET .../github/repositories). */
export type Repository = {
	installationId: number
	repoId: number
	fullName: string
	defaultBranch: string
	private: boolean
}

/** GET /workspaces/{ws}/github/repositories */
export const repositoriesQuery = (ws: string) =>
	queryOptions({
		queryKey: ['github', ws, 'repositories'],
		queryFn: async () =>
			(await api<{ repositories: Repository[] }>(`${base(ws)}/github/repositories`)).repositories,
	})

/** An image a GitHub workflow of the part's repository pushes (internal/apps PushedImage, #887). */
export type PushedImage = {
	image: string
	tags?: string[]
	otherTags?: boolean
	workflow: string
	context?: string
	likely?: boolean
}

/** GET services/{id}/pushed-images: the images its repository's workflows push, the part's own first. */
export const pushedImagesQuery = (ws: string, service: string) =>
	queryOptions({
		queryKey: ['services', ws, service, 'pushed-images'],
		queryFn: () =>
			api<{ images: PushedImage[]; repo?: string; note?: string }>(
				`${base(ws)}/services/${service}/pushed-images`,
			),
		staleTime: 60_000,
	})

/** One change waiting for a deploy (internal/deploys StagedChange). */
export type StagedChange = {
	id: string
	kind: string
	/** null for a change to the environment's shared variables. */
	serviceId: string | null
	serviceName?: string
	/** The setting or variable name. */
	target: string
	change: 'added' | 'changed' | 'deleted'
	/** Secret changes never carry values. */
	secret?: boolean
	before?: string
	after?: string
	/** A part never deployed successfully, but a deploy of it ran and failed. */
	tried?: boolean
	/** Why this change cannot be undone, when it cannot (the switch to GitHub's image). */
	locked?: string
}

const base = (ws: string) => `/api/v1/workspaces/${ws}`

/** GET /workspaces/{ws}/projects: projects with environments and services. */
export const projectsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['projects', ws],
		queryFn: () => api<{ projects: Project[] }>(`${base(ws)}/projects`).then((r) => r.projects),
		refetchInterval: 15_000,
	})

/** A deployment in the workspace's list (GET /workspaces/{ws}/deployments). */
export interface WorkspaceDeployment {
	id: string
	serviceIds: string[]
	serviceNames: string[]
	/** A database part's engine for people ("PostgreSQL"); an app part has "". */
	serviceEngines?: string[]
	projectId: string
	projectName: string
	environmentId: string
	environmentName: string
	/** The deploy was of the app's production copy (its stored mark). */
	environmentProduction?: boolean
	trigger: string
	tag: string
	status: 'queued' | 'running' | 'waiting' | 'succeeded' | 'failed' | 'cancelled'
	failedStep?: string
	reason?: string
	startedBy: string
	createdAt: string
	startedAt?: string | null
	finishedAt?: string | null
	source: string
	commit: string
	commitMessage: string
	label: string
	/**
	 * For a failed deployment, the parts in trouble because of it: `failed`
	 * when the part's own start failed, `notStarted` when it failed elsewhere
	 * and the part runs nothing now. A part left out started, or runs a
	 * version (#1199).
	 */
	partStates?: Record<string, 'failed' | 'notStarted'>
}

/**
 * GET /workspaces/{ws}/deployments with a query string ("status=running",
 * "limit=10"): every deployment in the projects the person is in, newest first.
 */
export const workspaceDeploymentsQuery = (ws: string, query: string) =>
	queryOptions({
		queryKey: ['deployments', ws, query],
		queryFn: () =>
			api<{ deployments: WorkspaceDeployment[] }>(`${base(ws)}/deployments?${query}`).then(
				(r) => r.deployments,
			),
		refetchInterval: 10_000,
	})

/** GET /workspaces/{ws}/services/{id}. */
export const serviceQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id],
		queryFn: () => api<Service>(`${base(ws)}/services/${id}`),
		refetchInterval: 15_000,
	})

/** GET /workspaces/{ws}/environments/{id}/staged. */
export const stagedQuery = (ws: string, envId: string) =>
	queryOptions({
		queryKey: ['staged', ws, envId],
		queryFn: () =>
			api<{ changes: StagedChange[] }>(`${base(ws)}/environments/${envId}/staged`).then((r) => r.changes),
		// A deploy started elsewhere (CI, another person) takes changes live too.
		refetchInterval: 15_000,
	})

/** The copy an app is shown in by default: production, else the first. */
export function mainEnv<E extends { production?: boolean }>(p: { environments: E[] }): E | undefined {
	return p.environments.find((e) => e.production) ?? p.environments[0]
}

/**
 * The copy an address names (?env=), else the app's main one. Copies come sorted by name, so taking
 * the first showed `develop`, or a pull request's preview, in place of production (#2219).
 */
export function copyNamed<E extends { name: string; production?: boolean }>(
	p: { environments: E[] },
	name: string | undefined,
): E | undefined {
	return p.environments.find((e) => e.name === name) ?? mainEnv(p)
}

/** What a link to one of the app's pages needs to stay on this copy: `env=develop`, or nothing on the main one (#2223). */
export function copyQuery<E extends { id: string; name: string; production?: boolean }>(
	p: { environments: E[] },
	env: { id: string; name: string } | undefined,
): string {
	return env && mainEnv(p)?.id !== env.id ? `env=${encodeURIComponent(env.name)}` : ''
}

/** Finds a service's project and environment in the project list. */
export function locate(projects: Project[] | undefined, serviceId: string) {
	for (const p of projects ?? [])
		for (const e of p.environments)
			for (const s of e.services) if (s.id === serviceId) return { project: p, environment: e, service: s }
	return undefined
}

/** One line of an app's Stackstead way: a To do to tick off, or an exception it keeps. */
export type ProjectNote = { id: string; kind: 'todo' | 'exception'; text: string; doneAt: string | null }

/** GET /workspaces/{ws}/projects/{id}/notes: an app's To do and exceptions. */
export const projectNotesQuery = (ws: string, projectId: string) =>
	queryOptions({
		queryKey: ['projects', ws, projectId, 'notes'],
		queryFn: () =>
			api<{ notes: ProjectNote[] }>(`${base(ws)}/projects/${projectId}/notes`).then((r) => r.notes),
	})
