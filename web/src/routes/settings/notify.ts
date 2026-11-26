// Who hears about which alert (alert routing, issue 426): the shapes of
// GET /notifications, /me/notifications and an app's /notifications, and
// the words the screens use for levels, choices and channel states. A
// secret never comes back.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { Channel } from '@/routes/settings/NotificationsSettings'

/** How loud an alert is: Wake me, Tell me today, Just keep it. */
export type Level = 'wake' | 'today' | 'keep'

/** The three levels in order, with their words on screen. */
export const LEVELS: [Level, string][] = [
	['wake', 'Wake me'],
	['today', 'Tell me today'],
	['keep', 'Just keep it'],
]

/** How much a person hears by email. */
export type Choice = 'all' | 'wake' | 'mine' | 'none'

/** The four choices in order, with their words on screen. */
export const CHOICES: [Choice, string][] = [
	['all', 'Everything'],
	['wake', 'Only what wakes me'],
	['mine', 'Only what is mine'],
	['none', 'None'],
]

/** A channel's state in words, with its tone. */
export const CHANNEL_STATE: Record<Channel['status'], ['ok' | 'off' | 'err', string]> = {
	on: ['ok', 'Tested'],
	off: ['off', 'Waiting for a test'],
	paused: ['err', 'Paused'],
	'not-delivering': ['err', 'Not delivering'],
}

/** Quiet hours, and whether it is quiet now. */
export type Quiet = {
	on: boolean
	from: string
	until: string
	zone: string
	now: boolean
	next: string | null
	/** "Quiet now until 07:00." */
	says: string
}

/** Where an outage goes right now. */
export type OutageReach = {
	nobody: boolean
	sentence: string
	channels?: { id: string; name: string; kind: string }[]
	people?: { userId: string; email: string }[]
	others?: string
}

/** GET /workspaces/{ws}/notifications (or the installation's). */
export type NotifySettings = {
	outage: OutageReach
	quiet: Quiet
	roleDefaults: Record<string, Choice>
	admin: boolean
	/** Admins only. */
	channels?: Channel[]
	mail?: {
		configured: boolean
		host?: string
		port?: number
		tls?: string
		username?: string
		from?: string
		hasSecret?: boolean
		status?: Channel['status']
		lastError?: string
		channelId?: string
		/** The provider as people say it ("ZeptoMail"), else its host. */
		provider?: string
		/** The separate key apps send with; never its password. */
		apps?: { configured: boolean; username: string; from: string }
		records?: MailRecords
		/** Apps that send through it; redeployed is false when it changed since their last deploy. */
		appsUsing?: { id: string; name: string; redeployed: boolean }[]
	}
}

/** The sending domain's records as last looked up: each ok, missing or not-checked. */
export type MailRecords = {
	returnPath: string
	selector: string
	spf: RecordState
	dkim: RecordState
	dmarc: RecordState
	checkedAt: string | null
}
export type RecordState = 'ok' | 'missing' | 'not-checked'

/** The workspace's notification settings. */
export const notifyQuery = (ws: string) =>
	queryOptions({
		queryKey: ['notifications', ws],
		queryFn: () => api<NotifySettings>(`/api/v1/workspaces/${ws}/notifications`),
	})

/** A person's own choice in one of their workspaces. */
export type MyChoice = {
	workspaceId: string | null
	name: string
	role: string
	choice: Choice
	default: Choice
}

/** GET /me/notifications. */
export const myNotifyQuery = queryOptions({
	queryKey: ['notifications', 'me'],
	queryFn: () => api<{ workspaces: MyChoice[] }>('/api/v1/me/notifications').then((r) => r.workspaces),
})

/** What an app hears. */
export type AppNotify = {
	mattersLess: boolean
	people: { userId: string; email: string }[]
	productionEnvId: string | null
	environments: { id: string; name: string; loud: boolean; quiet: boolean }[]
	outageSentence: string
}

/** GET /workspaces/{ws}/projects/{id}/notifications. */
export const appNotifyQuery = (ws: string, project: string) =>
	queryOptions({
		queryKey: ['notifications', ws, 'app', project],
		queryFn: () => api<AppNotify>(`/api/v1/workspaces/${ws}/projects/${project}/notifications`),
	})

/** The browser's time zone, the suggested one for quiet hours. */
export function browserZone(): string {
	try {
		return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
	} catch {
		return 'UTC'
	}
}
