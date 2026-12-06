// An app's pull request previews (#1306, decision 0019): its rules, the
// previews themselves, and an outside pull request's commit allowed or
// declined. Changing the rules and reading the password are owner or admin
// actions, each in Activity.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'

/** What happens to a pull request from outside (a fork, a bot, someone not a member). */
export type Outside = 'ask' | 'never'

/** An app's preview rules, as Copies & previews shows them. */
export type PreviewRules = {
	projectId: string
	on: boolean
	/** The copy previews are made from; null when the app has none. */
	fromEnvironmentId: string | null
	/** 0: deleted when the pull request closes; 3: three days after. */
	keepDays: number
	/** Password on every preview (always for one from outside). */
	password: boolean
	hasPassword: boolean
	maxOpen: number
	outside: Outside
}

/** Where a preview is: the previews engine's states (internal/previews). */
export type PreviewState =
	| 'waiting_approval'
	| 'not_approved'
	| 'declined'
	| 'never'
	| 'waiting'
	| 'ready'
	| 'making'
	| 'building'
	| 'running'
	| 'failed'
	| 'closed'

/** One pull request's preview. */
export type Preview = {
	id: string
	number: number
	/** owner/name on GitHub. */
	repo: string
	title: string
	author: string
	headSha: string
	outside: boolean
	outsideReason?: string
	state: PreviewState
	reason?: string
	environmentId: string | null
	openedAt: string
	removeAt: string | null
	note?: string
	/** Why GitHub refused the pull request's comment, until it is written. */
	commentProblem?: string
	/** Where its copy answers, once it has one. */
	address?: string
}

const base = (ws: string, project: string) => `/api/v1/workspaces/${ws}/projects/${project}/previews`

/** The app's preview rules. */
export const previewRulesQuery = (ws: string, project: string) =>
	queryOptions({
		queryKey: ['previews', ws, project, 'rules'],
		queryFn: () => api<PreviewRules>(base(ws, project)),
	})

/** The app's previews, newest pull request first. */
export const previewListQuery = (ws: string, project: string) =>
	queryOptions({
		queryKey: ['previews', ws, project, 'list'],
		queryFn: () => api<{ previews: Preview[] }>(`${base(ws, project)}/list`).then((r) => r.previews),
		refetchInterval: 15_000,
	})

/** A change to the rules; the answer has the new password when one was made. */
export type RulesChange = Partial<{
	on: boolean
	fromEnvironmentId: string
	keepDays: number
	password: boolean
	newPassword: boolean
	maxOpen: number
	outside: Outside
}>

/** The preview password, shown to an owner or admin. */
export type PreviewLogin = { username: string; password: string }

/** Saves a change to the rules. */
export const setPreviewRules = (ws: string, project: string, change: RulesChange) =>
	api<Partial<PreviewLogin> & { ok: boolean }>(base(ws, project), { method: 'PUT', body: change })

/** Reads the preview password (an Activity line says who). */
export const revealPreviewPassword = (ws: string, project: string) =>
	api<PreviewLogin>(`${base(ws, project)}/password`, { method: 'POST' })

/** Allows or declines the commit an owner or admin looked at, of a pull request from outside. */
export const answerPreview = (ws: string, preview: string, allow: boolean, sha: string) =>
	api<{ state: PreviewState }>(
		`/api/v1/workspaces/${ws}/previews/${preview}/${allow ? 'allow' : 'decline'}`,
		{
			method: 'POST',
			body: { sha },
		},
	)
