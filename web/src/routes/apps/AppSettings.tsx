// An app's Settings on the v6 settings engine (redesign/v6 settings.js,
// SETTINGS.app): one page for the whole app, with Code & build, Parts &
// resources, Health & restarts, Addresses, Previews, Deploy behaviour,
// Scheduled jobs, Notifications and Danger zone. Each line saves by itself:
// lines that wait for a deploy are staged, and the bar above the sections says
// how many wait and deploys them (issue 457). Each part's lines come from
// partLines (databaseLines for a database) and are merged into the sections by
// AppSettingsPane. Lines the server cannot do yet are marked Coming soon.
import { useQueries, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import {
	ActivityIcon,
	BellIcon,
	ClockIcon,
	GitBranchIcon,
	GitPullRequestIcon,
	GlobeIcon,
	LaptopIcon,
	LayersIcon,
	LinkIcon,
	RocketIcon,
	TriangleAlertIcon,
	UserIcon,
} from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import {
	type Environment,
	type HealthKind,
	type Project,
	type Service,
	type ServiceSettings,
	serviceQuery,
} from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import { Empty } from '@/components/empty'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { cn } from '@/lib/utils'
import { versionLabel } from '@/lib/version'
import { NewDatabaseDialog } from '@/routes/apps/part/database/NewDatabaseDialog'
import { type DatabaseLines, databaseLines } from '@/routes/apps/part/database/Settings'
import { DeployBehaviour, splitCommand } from '@/routes/apps/part/settings/Behaviour'
import { useAppNotify } from '@/routes/apps/part/settings/Notify'
import { SourceSection } from '@/routes/apps/part/settings/Source'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { type Line, SettingsPane, type SettingsSection } from '@/routes/settings/engine'
import type { NewToken } from '@/routes/settings/queries'
import { atLeast, type MyWorkspace, useCurrentWorkspace } from '@/workspace'

/** The sections, in the drawing's order. */
export const APP_SETTINGS = [
	'code',
	'parts',
	'health',
	'addresses',
	'previews',
	'deploys',
	'jobs',
	'notify',
	'danger',
] as const

/** "5m0s", "300s", "1h" → seconds. */
export function secondsOf(go: string | undefined): number {
	const m = (go ?? '').match(/^(?:(\d+)h)?(?:(\d+)m)?(?:([\d.]+)s)?$/)
	if (!m) return 0
	return Number(m[1] ?? 0) * 3600 + Number(m[2] ?? 0) * 60 + Math.round(Number(m[3] ?? 0))
}

const words = (n: number) =>
	n < 60 ? `${n} s` : n % 60 ? `${Math.floor(n / 60)} min ${n % 60} s` : `${n / 60} min`
/** Pick options for durations, keeping the value now when it is not one of them. */
const secs = (now: number, ...n: number[]): [number, string][] =>
	[...new Set([...n, now])]
		.filter((x) => x > 0)
		.sort((a, b) => a - b)
		.map((x) => [x, words(x)])

const MB = 1024 ** 2
const SIZES = [0, 128, 256, 384, 512, 768, 1024, 1536, 2048, 3072, 4096]

const HEALTH: [HealthKind, string][] = [
	['http', 'A path answers (http)'],
	['tcp', 'The port takes connections'],
	['exec', 'A command exits with 0'],
	['image', "The image's own check"],
	['stays-up', 'Stays up 10 seconds (weak)'],
]

/** Coming soon, for a line the server has no setting for yet. */
const SOON = 'the server does not keep this setting yet.'

/** The Settings tab of one app, for one of its parts. */
/** What every part's lines share: who is looking, and the app-level dialogs they open. */
export type PartCtx = {
	w: MyWorkspace
	p: Project
	/** The app's address, /<ws>/apps/<slug>. */
	base: string
	navigate: ReturnType<typeof useNavigate>
	refresh: ReturnType<typeof useRefreshService>
	openSheet: (kind: 'source' | 'group', s: Service) => void
	openCi: (s: Service) => void
	deletePart: (s: Service) => void
	/** The environment's branch, whose pushes deploy its Git-built parts. */
	branch?: string
}

/** One part's lines, by the section they belong to. */
export type PartLines = Record<
	'code' | 'parts' | 'health' | 'addresses' | 'previews' | 'deploys' | 'jobs' | 'danger',
	Line[]
>

/** The settings lines of one app part (not a database), as the v6 sections hold them. */
export function partLines(c: PartCtx, s: Service): PartLines {
	const { w, base, navigate, refresh } = c
	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const setSheet = (kind: 'source' | 'group') => c.openSheet(kind, s)
	const setCi = () => c.openCi(s)
	const setDeletingPart = () => c.deletePart(s)

	const v = s.settings
	const live = s.liveSettings
	const image = s.source?.active !== 'git'
	const notDev = dev ? undefined : 'Developers and above change it.'
	const notAdmin = admin ? undefined : 'Owners and admins change it.'
	const stage = async (body: { settings?: Partial<ServiceSettings>; image?: string; tag?: string }) => {
		await api(`${wsPath(w.id)}/services/${s.id}/settings`, { method: 'PATCH', body })
		await refresh(w.id, s.id, s.environmentId)
	}
	/** A staged line: its default is what runs now, so a staged change shows a dot and Reset. */
	const staged = (l: Line): Line => ({ ...l, apply: 'deploy', readonly: l.readonly ?? notDev })

	const timeout = secondsOf(v.health.timeout)
	const grace = secondsOf(v.stopGrace)
	const mem = Math.round((v.memoryBytes ?? 0) / MB)
	const shm = Math.round((v.shmBytes ?? 0) / MB)

	const newer: Line = {
		k: 'newer',
		label: 'When a new version is out',
		type: 'pick',
		value: 'tell',
		opts: [['tell', 'Tell me, I deploy']],
		soon: 'watching a registry is set on a deploy group today, under Deploy behaviour.',
	}
	const ciLine: Line = {
		k: 'ci',
		label: 'Deploy from CI',
		type: 'action',
		cta: 'Show the step',
		readonly: notDev,
		run: setCi,
		tip: 'For a repository that builds its own image in GitHub Actions: one secret and one step. No id to copy from the address bar.',
	}

	const code: Line[] = [
		{
			k: 'source',
			label: 'Comes from',
			type: 'custom',
			tip: 'Its own code, built by Stackstead from GitHub; or an image someone else publishes, such as nginx or Uptime Kuma, run as it is.',
			render: () => (
				<ValueChange
					text={image ? 'A ready-made image' : 'Its GitHub repository'}
					label="Comes from"
					onChange={dev ? () => setSheet('source') : undefined}
				/>
			),
		},
		...(image
			? [
					staged({
						k: 'image',
						label: 'Image',
						type: 'text',
						mono: true,
						value: s.image,
						tip: 'Its name as the registry gives it, without the tag: nginx or louislam/uptime-kuma on Docker Hub, ghcr.io/owner/app on GitHub.',
						save: (x) => stage({ image: String(x) }),
					}),
					staged({
						k: 'tag',
						label: 'Version (tag)',
						type: 'text',
						mono: true,
						value: s.tag,
						tip: 'A version you name, such as 1 or 2.3.1, changes only when you change it. "latest" moves whenever the publisher pushes.',
						// A pinned tag carries a long digest: say it short beside the full value (#812).
						after: () =>
							(s.tag ?? '').includes('@') ? (
								<span className="font-mono text-note text-ink-3" title={s.tag}>
									{versionLabel(s.tag)}
								</span>
							) : null,
						save: (x) => stage({ tag: String(x) }),
					}),
					{
						k: 'login',
						label: 'Registry login',
						type: 'info',
						tip: 'Only a private image needs one. A login saved for its registry in Settings, General is used by itself.',
						text: <span className="font-mono text-ui">{registryOf(s.image)}</span>,
					} satisfies Line,
				]
			: [
					{
						k: 'repo',
						label: 'Repository',
						type: 'custom',
						tip: 'The GitHub repository Stackstead builds it from. Change also sets how it is built (Dockerfile or none), the build folder, watch paths and build arguments.',
						render: () => (
							<ValueChange
								mono
								text={s.source?.git.fullName ?? ''}
								label="Repository"
								onChange={dev ? () => setSheet('source') : undefined}
							/>
						),
					} satisfies Line,
					{
						k: 'branch',
						label: 'Branch',
						type: 'custom',
						tip: 'Pushes to this branch are what get deployed. It is set per environment, on Environments.',
						render: () => (
							<ValueChange
								mono
								text={c.branch ?? 'main'}
								label="Branch"
								onChange={() => navigate({ href: `${base}/environments` })}
							/>
						),
					} satisfies Line,
					{
						k: 'auto',
						label: 'Deploy on every push',
						type: 'switch',
						value: true,
						soon: SOON,
						tip: 'Every push to its branch deploys by itself. The branch is set per environment, on Environments.',
					} satisfies Line,
					{
						k: 'checks',
						label: "Wait for GitHub's checks",
						type: 'switch',
						value: s.source?.git.waitForChecks !== false,
						def: true,
						apply: 'now',
						readonly: notDev,
						tip: 'If the repository runs tests on GitHub, deploy only once they pass.',
						save: async (x) => {
							await api(`${wsPath(w.id)}/services/${s.id}/source`, {
								method: 'PUT',
								body: { ...s.source?.git, waitForChecks: !!x },
							})
							await refresh(w.id, s.id, s.environmentId)
						},
					} satisfies Line,
					{
						k: 'release',
						label: 'Release command',
						type: 'custom',
						tip: 'Runs once per deploy, before visitors move over. The place for database changes (migrations). It belongs to the deploy group, so parts built from one image run it once.',
						render: () => (
							<ValueChange
								mono
								text={(s.group?.releaseCommand ?? []).join(' ')}
								empty="None"
								label="Release command"
								onChange={dev ? () => setSheet('group') : undefined}
							/>
						),
					} satisfies Line,
					{
						k: 'buildOn',
						label: 'Builds run on',
						type: 'pick',
						value: 'here',
						opts: [['here', 'Its own server']],
						soon: SOON,
					} satisfies Line,
					{ k: 'cache', label: 'Build cache', type: 'action', cta: 'Clear', soon: SOON } satisfies Line,
				]),
		staged({
			k: 'port',
			label: 'Listens on',
			type: 'text',
			value: v.port ? String(v.port) : '',
			empty: 'No port: not reached from the web',
			def: live?.port ? String(live.port) : undefined,
			tip: 'The port inside the app that visitors are sent to. nginx and most images say 80; Node apps often 3000. Empty for a part with no web side.',
			save: (x) => {
				const n = Number(x || 0)
				if (!Number.isInteger(n) || n < 0 || n > 65535) throw new Error('A port is a number from 1 to 65535.')
				return stage({ settings: { port: n } })
			},
		}),
		staged({
			k: 'command',
			label: 'Start command',
			type: 'text',
			mono: true,
			value: (v.command ?? []).join(' '),
			empty: "The image's own",
			tip: "Leave empty to run the image's own command.",
			save: (x) => stage({ settings: { command: splitCommand(String(x)) } }),
		}),
		staged({
			k: 'user',
			label: 'Run as user',
			type: 'text',
			mono: true,
			value: v.user ?? '',
			empty: "The image's own",
			tip: 'A user name or number, with an optional :group, for example 9990 or app:app. Leave empty for the image’s USER.',
			save: (x) => stage({ settings: { user: String(x).trim() } }),
		}),
		...(image ? [newer] : []),
		ciLine,
	]

	const parts: Line[] = [
		staged({
			k: 'memory',
			label: `${s.name}: memory`,
			type: 'pick',
			value: mem,
			def: live ? Math.round((live.memoryBytes ?? 0) / MB) : undefined,
			opts: [...new Set([...SIZES, mem])].sort((a, b) => a - b).map((m) => [m, m ? fmtMb(m) : 'No limit']),
			tip: `The most memory ${s.name} may use; above it, it is restarted.`,
			save: (x) => stage({ settings: { memoryBytes: Number(x) * MB } }),
		}),
		staged({
			k: 'shm',
			label: `${s.name}: shared memory`,
			type: 'pick',
			value: shm,
			def: live ? Math.round((live.shmBytes ?? 0) / MB) : undefined,
			opts: [...new Set([0, 256, 512, 1024, 2048, shm])]
				.sort((a, b) => a - b)
				.map((m) => [m, m ? fmtMb(m) : 'Docker’s 64 MB']),
			tip: 'The size of /dev/shm. Headless Chrome (Puppeteer, Playwright) needs more than 64 MB. It counts toward the memory limit.',
			save: (x) => stage({ settings: { shmBytes: Number(x) * MB } }),
		}),
		...((v.volumes ?? []).length
			? [
					{
						k: 'volumes',
						label: `${s.name}: volumes`,
						type: 'info' as const,
						text: (v.volumes ?? [])
							.map((x) => `${x.name} at ${x.path}${x.readOnly ? ' (read-only)' : ''}`)
							.join(', '),
						tip: 'Kept across deploys. Parts of one environment that name the same volume share it; a read-only mount lets this part only read it.',
					},
				]
			: []),
		staged({
			k: 'copies',
			label: `${s.name}: copies`,
			type: 'number',
			value: v.replicas,
			def: live?.replicas,
			min: 0,
			max: 20,
			tip: 'More copies share the visitors and keep it up if one stops. Each copy uses its memory limit. Up to 20.',
			save: (x) => stage({ settings: { replicas: Number(x) } }),
		}),
		staged({
			k: 'cpu',
			label: `${s.name}: CPU limit`,
			type: 'pick',
			value: v.cpu ?? 0,
			def: live ? (live.cpu ?? 0) : undefined,
			opts: [...new Set([0, 0.5, 1, 2, 4, v.cpu ?? 0])]
				.sort((a, b) => a - b)
				.map((c) => [c, c === 0 ? 'No limit' : c === 0.5 ? 'Half a CPU' : c === 1 ? '1 CPU' : `${c} CPUs`]),
			tip: 'The most CPU it may use, so one busy part cannot slow its neighbours.',
			save: (x) => stage({ settings: { cpu: Number(x) } }),
		}),
	]

	const health: Line[] = [
		staged({
			k: 'check',
			label: 'Health check',
			type: 'pick',
			value: v.health.kind,
			def: live?.health.kind,
			opts: HEALTH,
			tip: 'Decides when a new version is ready. Visitors move to it only once it passes.',
			save: (x) => stage({ settings: { health: { ...v.health, kind: x as HealthKind } } }),
		}),
		...(v.health.kind === 'http'
			? [
					staged({
						k: 'path',
						label: 'Health check path',
						type: 'text',
						mono: true,
						value: v.health.path ?? '/',
						def: live?.health.path,
						tip: 'A path that answers 200 quickly when the app can serve.',
						save: (x) => stage({ settings: { health: { ...v.health, path: String(x) || '/' } } }),
					}),
				]
			: []),
		staged({
			k: 'wait',
			label: 'Wait for a new version at most',
			type: 'pick',
			value: timeout,
			def: live ? secondsOf(live.health.timeout) : undefined,
			opts: secs(timeout, 60, 300, 900, 1800),
			tip: 'If the new version is not healthy by then, the deploy stops and the version before stays.',
			save: (x) => stage({ settings: { health: { ...v.health, timeout: `${x}s` } } }),
		}),
		{
			k: 'later',
			label: 'If it stops answering later',
			type: 'pick',
			value: 'restart',
			opts: [['restart', 'Restart it']],
			soon: SOON,
		},
		staged({
			k: 'grace',
			label: 'Time to finish before stopping',
			type: 'pick',
			value: grace,
			def: live ? secondsOf(live.stopGrace) : undefined,
			opts: secs(grace, 10, 30, 60, 300),
			tip: 'On SIGTERM a part gets this long to finish what it is doing and close connections.',
			save: (x) => stage({ settings: { stopGrace: `${x}s` } }),
		}),
	]

	const addresses: Line[] = [
		{
			k: 'domains',
			label: 'Its addresses',
			type: 'action',
			cta: 'Open Domains',
			run: () => navigate({ href: `${base}/domains?part=${encodeURIComponent(s.name)}` }),
			tip: 'Add, remove and check addresses on the Domains tab.',
		},
		{
			k: 'ports',
			label: 'Published ports',
			type: 'info',
			text: (v.ports ?? []).length
				? (v.ports ?? []).map((x) => `${x.host} → ${x.container}/${x.proto ?? 'tcp'}`).join(', ')
				: 'None',
			tip: 'A port opened on the server straight to the part, around the web proxy, for traffic that is not web (SMTP, MQTT).',
		},
		{ k: 'https', label: 'Send http to https', type: 'switch', value: true, soon: 'it is always on today.' },
		{ k: 'upload', label: 'Largest upload', type: 'pick', value: 0, opts: [[0, 'No limit']], soon: SOON },
		{
			k: 'timeout',
			label: 'Give up on a request after',
			type: 'pick',
			value: 0,
			opts: [[0, 'Never']],
			soon: SOON,
		},
		{ k: 'cf', label: 'Behind Cloudflare', type: 'switch', value: false, soon: SOON },
		{ k: 'lock', label: 'Password on the whole site', type: 'switch', value: false, soon: SOON },
	]

	const deploys: Line[] = [
		staged({
			k: 'zero',
			label: 'No downtime',
			type: 'switch',
			value: !v.oneCopyAtATime,
			def: live ? !live.oneCopyAtATime : undefined,
			tip: 'The new version starts beside the old one, and visitors move only once it is healthy. Turn off for an app that must never run twice, such as one using a SQLite file.',
			save: (x) => stage({ settings: { oneCopyAtATime: !x } }),
		}),
		{
			k: 'group',
			label: 'Deploy group, release step, registry watching',
			type: 'action',
			cta: s.group ? `In ${s.group.name}` : 'Not in a group',
			readonly: notDev,
			run: () => setSheet('group'),
			tip: 'Parts built from one image deploy together, with one release step (migrations) and, if you like, watching the registry for new tags.',
		},
		{ k: 'snap', label: 'Back up its databases first', type: 'switch', value: false, soon: SOON },
		{
			k: 'bad',
			label: 'If it turns bad after going live',
			type: 'pick',
			value: 'tell',
			opts: [['tell', 'Tell me only']],
			soon: SOON,
		},
		{
			k: 'kept',
			label: 'Versions kept to roll back to',
			type: 'pick',
			value: 5,
			opts: [[5, '5']],
			soon: SOON,
		},
		{
			k: 'replace',
			label: 'A newer push replaces an older one',
			type: 'switch',
			value: true,
			tip: 'If you push twice quickly, only the newest is deployed.',
			soon: SOON,
		},
		{ k: 'hold', label: 'Hold deploys', type: 'pick', value: 'no', opts: [['no', 'Not held']], soon: SOON },
	]

	const previews: Line[] = [
		{
			k: 'pvOn',
			label: 'A preview for each pull request',
			type: 'switch',
			value: false,
			soon: 'previews are the next piece of environments.',
			tip: 'Each pull request gets its own copy at its own address, kept up to date as it changes. The pull request gets one comment with its address and state.',
		},
	]

	const jobs: Line[] = [
		staged({
			k: 'schedule',
			label: `Run ${s.name} on a schedule`,
			type: 'text',
			mono: true,
			value: v.schedule ?? '',
			def: live ? (live.schedule ?? '') : undefined,
			empty: 'Not scheduled: kept running',
			tip: 'Five-field cron, read in UTC: 0 3 * * * is every day at 03:00. A scheduled part is not kept running; it starts for each run. If a run is still going when the next is due, the next is skipped.',
			save: (x) => {
				const t = String(x).trim()
				if (t && !/^(\S+\s+){4}\S+$/.test(t))
					throw new Error('Write five fields, like 0 3 * * * or */15 * * * *.')
				return stage({ settings: { schedule: t } })
			},
		}),
		{
			k: 'addJob',
			label: 'Add a scheduled job',
			type: 'action',
			cta: 'Add a job',
			soon: 'today a scheduled job is its own part, made from the Overview.',
		},
		{
			k: 'overlap',
			label: 'If a job is still running when the next is due',
			type: 'pick',
			value: 'skip',
			opts: [['skip', 'Skip the new run']],
			tip: 'What happens when a run takes longer than the gap between runs.',
			soon: SOON,
		},
		{
			k: 'zone',
			label: 'Job times are in',
			type: 'pick',
			value: 'UTC',
			opts: [['UTC', 'UTC']],
			soon: 'your own time zone is not offered yet.',
		},
	]

	const danger: Line[] = [
		{
			k: 'partName',
			label: `${s.name}: name`,
			type: 'text',
			mono: true,
			value: s.name,
			readonly: notAdmin,
			apply: 'deploy',
			tip: 'Other parts reach it by this name on the private network, after its next deploy.',
			save: async (x) => {
				await api(`${wsPath(w.id)}/services/${s.id}`, { method: 'PATCH', body: { name: String(x) } })
				await refresh(w.id, s.id, s.environmentId)
			},
		},
		{
			k: 'deletePart',
			label: `Delete ${s.name}`,
			type: 'action',
			cta: 'Delete',
			danger: true,
			readonly: notAdmin,
			run: admin ? setDeletingPart : undefined,
			tip: 'Its copies stop on the server and its addresses stop answering. Its volumes are kept.',
		},
	]

	return { code, parts, health, addresses, previews, deploys, jobs, danger }
}

/**
 * The part whose Code & build, health and addresses are the app's own: the part
 * visitors reach, else the first that is not a database, else the first.
 */
export function mainPart<T extends { kind: string; settings?: { port?: number } }>(
	parts: T[],
): T | undefined {
	const apps = parts.filter((x) => x.kind !== 'database')
	return apps.find((x) => (x.settings?.port ?? 0) > 0) ?? apps[0] ?? parts[0]
}

/** Another part's line, named for its part so it reads apart from the app's own. */
function named(s: Service, l: Line): Line {
	return {
		...l,
		k: `${s.id}.${l.k}`,
		label: l.label.startsWith(`${s.name}: `) ? l.label : `${s.name}: ${l.label}`,
	}
}

/** A part's line with a key of its own, its label as it is (it already names the part). */
function keyed(s: Service, l: Line): Line {
	return { ...l, k: `${s.id}.${l.k}` }
}

/**
 * An app's Settings, v6 (redesign/v6 settings.js SETTINGS.app): one page for the
 * whole app. Code & build, Health & restarts and Addresses are the main part's
 * (the one visitors reach); another part's lines follow, named for it. Parts &
 * resources lists every part, databases with their engine and version. A
 * database's linked parts, users and tunnel sit after it, as the drawing has
 * nowhere else for them. Variables and Domains are the app's own tabs.
 */
export function AppSettingsPane({ p, env, sec }: { p: Project; env: Environment; sec?: string }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const refresh = useRefreshService()
	const admin = atLeast(w.role, 'admin')
	const owner = w.role === 'owner'
	const notAdmin = admin ? undefined : 'Owners and admins change it.'
	const [sheet, setSheet] = useState<{ kind: 'source' | 'group'; s: Service } | null>(null)
	const [ci, setCi] = useState<{ s: Service; token: string | null } | null>(null)
	const [deletingPart, setDeletingPart] = useState<Service | null>(null)
	const [deletingApp, setDeletingApp] = useState(false)
	const [addingDb, setAddingDb] = useState(false)
	const notify = useAppNotify(p)
	const qs = useQueries({ queries: env.services.map((x) => serviceQuery(w.id, x.id)) })
	const base = `/${w.id}/apps/${p.slug ?? p.id}`

	// Every part of the app, in every environment: what Delete app takes with it.
	const everyPart = p.environments.flatMap((e) => e.services)
	// The app's own lines, which never depend on its parts, so an app with
	// none left (or whose parts cannot be read) can still be renamed and deleted (#627).
	const appLines: Line[] = [
		{
			k: 'appName',
			label: 'Name of the app',
			type: 'text',
			value: p.name,
			readonly: notAdmin,
			apply: 'now',
			tip: 'Renaming changes nothing that runs.',
			save: async (x) => {
				await api(`/api/v1/workspaces/${w.id}/projects/${p.id}`, {
					method: 'PATCH',
					body: { name: String(x) },
				})
				await qc.invalidateQueries({ queryKey: ['projects', w.id] })
			},
		},
	]
	const deleteLine: Line = {
		k: 'deleteApp',
		label: `Delete ${p.name}`,
		type: 'action',
		cta: 'Delete',
		danger: true,
		readonly: owner ? undefined : 'Only an owner deletes an app.',
		run: owner ? () => setDeletingApp(true) : undefined,
		tip: 'Asks you to type its name first. Its volumes are kept. Activity keeps the record.',
	}
	const where0 = env.name && p.environments.length > 1 ? `env=${encodeURIComponent(env.name)}&` : ''
	const deleteConfirm = (
		<Confirm
			open={deletingApp}
			onOpenChange={setDeletingApp}
			title={`Delete ${p.name}?`}
			desc={deleteWords(p, everyPart)}
			action={`Delete ${p.name}`}
			typed={p.name}
			onConfirm={async () => {
				// The app and all its parts go in one step on the server: a failure
				// part way leaves everything as it was, never half an app (#1007 review).
				await api(`/api/v1/workspaces/${w.id}/projects/${p.id}`, {
					method: 'DELETE',
					body: { withParts: true },
				})
				await navigate({ to: '/$ws/apps', params: { ws: w.id } })
				await qc.invalidateQueries({ queryKey: ['projects', w.id] })
				toast.success(`Deleted ${p.name}.`)
			}}
		/>
	)
	/** Only the app's own Settings: its name and Delete, whatever its parts are. */
	const ownOnly = (head: ReactNode) => (
		<>
			{head}
			<SettingsPane
				sections={[
					{
						id: 'danger',
						name: 'Danger zone',
						icon: TriangleAlertIcon,
						lines: [...appLines, deleteLine],
						danger: true,
					},
				]}
				current="danger"
				hrefFor={(id) => `${base}/settings?${where0}sec=${id}`}
			/>
			{deleteConfirm}
		</>
	)
	if (env.services.length === 0)
		return ownOnly(
			<Empty title="No parts yet" text="Add a part on the app's Overview, or delete the app below." />,
		)
	if (qs.some((q) => q.isPending))
		return (
			<p role="status" className="text-ink-2">
				Reading its settings…
			</p>
		)
	// A part whose settings cannot be read is named; the others stay usable.
	const failed = env.services.flatMap((x, i) =>
		qs[i].isError ? [`${x.name}: ${qs[i].error?.message ?? 'its settings could not be read.'}`] : [],
	)
	const all = qs.flatMap((q) => (q.data ? [q.data] : []))
	if (all.length === 0) return ownOnly(<FormError>{failed.join(' ')}</FormError>)
	const main = mainPart(all)
	const ctx: PartCtx = {
		w,
		p,
		base,
		navigate,
		refresh,
		openSheet: (kind, s) => setSheet({ kind, s }),
		openCi: (s) => setCi({ s, token: '' }),
		deletePart: setDeletingPart,
		branch: env.gitBranch,
	}
	const apps = all.filter((x) => x.kind !== 'database')
	const dbs = all.filter((x) => x.kind === 'database')
	const lines = new Map(apps.map((s) => [s.id, partLines(ctx, s)]))
	const dbLines = dbs.map((s) => ({ s, l: databaseLines({ w, p, s, refresh }) }))
	const own = (k: keyof PartLines) => (main && lines.get(main.id)?.[k]) ?? []
	const others = (k: keyof PartLines) =>
		apps
			.filter((s) => s.id !== main?.id)
			.flatMap((s) => (lines.get(s.id)?.[k] ?? []).filter((l) => !l.soon).map((l) => named(s, l)))
	const every = (k: keyof PartLines) =>
		apps.flatMap((s) => (lines.get(s.id)?.[k] ?? []).map((l) => keyed(s, l)))

	const parts: Line[] = [
		...apps.flatMap((s) => (lines.get(s.id)?.parts ?? []).map((l) => keyed(s, l))),
		...dbLines.flatMap(({ s, l }) => (l?.parts ?? []).map((x) => keyed(s, x))),
		{
			k: 'addDb',
			label: `Add a database to ${p.name}`,
			type: 'action',
			cta: 'Add PostgreSQL or Redis',
			readonly: notAdmin,
			run: admin ? () => setAddingDb(true) : undefined,
			tip: 'The new part starts with the next deploy, new and empty. Link it to the parts that use it.',
		},
	]

	const danger: Line[] = [
		...appLines,
		...every('danger').filter((l) => l.k.endsWith('.partName')),
		{ k: 'protect', label: 'Protect from deletion', type: 'switch', value: false, soon: SOON },
		{
			k: 'stopAll',
			label: 'Stop every part',
			type: 'action',
			cta: 'Stop',
			tip: 'Keeps its data and settings.',
			soon: 'each part is stopped from its panel on the Overview for now.',
		},
		...every('danger').filter((l) => l.k.endsWith('.deletePart')),
		deleteLine,
	]

	/** One database section's piece per database, headed by its name when there are several. */
	const perDb = (pick: (l: DatabaseLines) => ReactNode) => (
		<div className="grid gap-6">
			{dbLines.map(({ s, l }) =>
				l ? (
					<div key={s.id}>
						{dbLines.length > 1 && <h3 className="mb-1 text-ui font-medium text-ink-2">{s.name}</h3>}
						{pick(l)}
					</div>
				) : null,
			)}
		</div>
	)

	const sections: SettingsSection[] = [
		{ id: 'code', name: 'Code & build', icon: GitBranchIcon, lines: [...own('code'), ...others('code')] },
		{ id: 'parts', name: 'Parts & resources', icon: LayersIcon, lines: parts },
		...(dbs.length
			? ([
					{ id: 'links', name: 'Linked parts', icon: LinkIcon, custom: perDb((l) => l.links), bare: true },
					{ id: 'users', name: 'Database users', icon: UserIcon, custom: perDb((l) => l.users), bare: true },
					{
						id: 'connect',
						name: 'Database tunnel',
						icon: LaptopIcon,
						lines: dbLines.flatMap(({ s, l }) => (l?.connect ?? []).map((x) => keyed(s, x))),
					},
				] satisfies SettingsSection[])
			: []),
		{
			id: 'health',
			name: 'Health & restarts',
			icon: ActivityIcon,
			lines: [...own('health'), ...others('health')],
		},
		{
			id: 'addresses',
			name: 'Addresses',
			icon: GlobeIcon,
			lines: [...own('addresses'), ...others('addresses')],
		},
		{ id: 'previews', name: 'Previews', icon: GitPullRequestIcon, lines: own('previews') },
		{
			id: 'deploys',
			name: 'Deploy behaviour',
			icon: RocketIcon,
			lines: [...own('deploys'), ...others('deploys')],
		},
		{ id: 'jobs', name: 'Scheduled jobs', icon: ClockIcon, lines: [...own('jobs'), ...others('jobs')] },
		{ id: 'notify', name: 'Notifications', icon: BellIcon, lines: notify },
		{ id: 'danger', name: 'Danger zone', icon: TriangleAlertIcon, lines: danger, danger: true },
	]

	const where = where0
	return (
		<>
			{failed.length > 0 && (
				<div className="mb-4">
					<FormError>{failed.join(' ')}</FormError>
				</div>
			)}
			<SettingsPane
				sections={sections}
				current={sections.some((x) => x.id === sec) ? (sec as string) : 'code'}
				hrefFor={(id) => `${base}/settings?${where}sec=${id}`}
			/>
			<Sheet open={!!sheet} onOpenChange={(o) => !o && setSheet(null)}>
				<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
					<SheetHeader>
						<SheetTitle>
							{sheet?.kind === 'source'
								? `Where ${sheet.s.name} comes from`
								: `${sheet?.s.group?.name ?? sheet?.s.name}: deploy group`}
						</SheetTitle>
					</SheetHeader>
					<div className="px-4 pb-6">
						{sheet?.kind === 'source' && <SourceSection s={sheet.s} />}
						{sheet?.kind === 'group' && <DeployBehaviour s={sheet.s} />}
					</div>
				</SheetContent>
			</Sheet>
			{ci && (
				<CiDialog
					s={ci.s}
					token={ci.token}
					setToken={(t) => setCi(t === null ? null : { s: ci.s, token: t })}
				/>
			)}
			<Confirm
				open={!!deletingPart}
				onOpenChange={(o) => !o && setDeletingPart(null)}
				title={`Delete ${deletingPart?.name ?? 'the part'}?`}
				desc="Its copies stop on the server and its addresses stop answering. Its volumes are kept, and Activity keeps the record of what happened."
				typed={deletingPart?.name}
				action={`Delete ${deletingPart?.name ?? 'the part'}`}
				onConfirm={async () => {
					if (!deletingPart) return
					await api(`${wsPath(w.id)}/services/${deletingPart.id}`, { method: 'DELETE' })
					toast.success(`Deleted ${deletingPart.name}. Its volumes are kept.`)
					await refresh(w.id)
					navigate({ href: base })
				}}
			/>
			{deleteConfirm}
			{admin && <NewDatabaseDialog envId={env.id} open={addingDb} onOpenChange={setAddingDb} />}
		</>
	)
}

function fmtMb(m: number) {
	return m >= 1024 ? `${m / 1024} GB` : `${m} MB`
}

/** The registry an image is pulled from. */
export function registryOf(image: string) {
	const first = image.split('/')[0]
	return image.includes('/') && (first.includes('.') || first.includes(':'))
		? first
		: 'docker.io (Docker Hub)'
}

/** Deploy from CI: makes a deploy token for this part and shows the GitHub Actions step. */
function CiDialog({
	s,
	token,
	setToken,
}: {
	s: Service
	token: string | null
	setToken: (t: string | null) => void
}) {
	const w = useCurrentWorkspace()
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const origin = typeof window === 'undefined' ? '' : window.location.origin
	const step = `- name: Deploy to Stackstead
  run: >
    curl -fsS -X POST ${origin}/api/v1/deploy
    -H "Authorization: Bearer \${{ secrets.STACKSTEAD_TOKEN }}"
    -d '{"tag":"\${{ github.sha }}"}'`
	const make = async () => {
		setBusy(true)
		setError('')
		try {
			const r = await api<NewToken>(`/api/v1/workspaces/${w.id}/tokens`, {
				method: 'POST',
				body: { name: `CI: ${s.name}`, scope: 'deploy', targetId: s.groupId ?? s.id, expiresInDays: 365 },
			})
			setToken(r.token)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'No token was made. Try again.')
		} finally {
			setBusy(false)
		}
	}
	const body: ReactNode = (
		<div className="grid gap-4 text-ui">
			<p className="text-ink-2">
				Put a deploy token in the repository’s secrets as <b>STACKSTEAD_TOKEN</b>. It may deploy {s.name} and
				nothing else, and lasts a year. Then add this step after your image is pushed:
			</p>
			<CopyField label="The GitHub Actions step" value={step} />
			<p className="text-ink-2">The step waits for the deploy and fails the run if it fails.</p>
			<CopyField
				label={
					s.groupId
						? 'Only for a tool that can do nothing but call an address: the deploy group’s webhook'
						: 'Only for a tool that can do nothing but call an address: the webhook'
				}
				value={`${origin}/hooks/deploy/${s.groupId ?? s.id}?t=<the token>`}
			/>
			<p className="text-note text-ink-3">
				Less safe than the step above: the token is part of the address, so it can end up in logs along the
				way. Use the step when you can.
			</p>
			{token ? (
				<CopyField label="The token: shown once" value={token} />
			) : (
				<div>
					<Button size="sm" disabled={busy} onClick={make}>
						Make the token
					</Button>
					{error && <p className="mt-2 text-note text-destructive">{error}</p>}
				</div>
			)}
		</div>
	)
	return (
		<Sheet open={token !== null} onOpenChange={(o) => !o && setToken(null)}>
			<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
				<SheetHeader>
					<SheetTitle>Deploy {s.name} from GitHub Actions</SheetTitle>
				</SheetHeader>
				<div className="px-4 pb-6">{body}</div>
			</SheetContent>
		</Sheet>
	)
}

/** A value to copy, with its Copy button. */
function CopyField({ label, value }: { label: string; value: string }) {
	return (
		<div className="grid gap-1.5">
			<span className="flex items-center justify-between gap-3 font-medium">
				{label}
				<Button size="xs" variant="outline" onClick={() => copy(value)} aria-label={`Copy: ${label}`}>
					Copy
				</Button>
			</span>
			<pre className="overflow-x-auto rounded-lg bg-sunken px-3 py-2.5 font-mono text-note whitespace-pre-wrap break-all">
				{value}
			</pre>
		</div>
	)
}

/** A value with Change beside it, as v6 draws a setting changed elsewhere (a sheet, another tab). */
function ValueChange({
	text,
	label,
	mono,
	empty = 'Empty',
	onChange,
}: {
	text: string
	label: string
	mono?: boolean
	empty?: string
	onChange?: () => void
}) {
	return (
		<span className="flex min-w-0 items-center gap-3">
			<span
				className={cn(
					'min-w-0 max-w-85 truncate font-medium',
					mono && text && 'font-mono text-more',
					!text && 'text-ink-3',
				)}
			>
				{text || empty}
			</span>
			{onChange && (
				<button
					type="button"
					className="shrink-0 text-note font-medium text-brand underline-offset-3 hover:underline"
					aria-label={`Change ${label}`}
					onClick={onChange}
				>
					Change
				</button>
			)}
		</span>
	)
}

/**
 * What Delete app says goes with the app: its parts, by name, in every
 * environment, and that their volumes are kept (the same as deleting a part).
 */
export function deleteWords(p: Project, parts: { name: string }[]): string {
	const envs = p.environments.length
	const names = [...new Set(parts.map((x) => x.name))]
	const what =
		parts.length === 0
			? `The app has no parts. It and its ${envs === 1 ? 'environment' : `${envs} environments`} are removed.`
			: `It and its ${envs === 1 ? 'environment' : `${envs} environments`} are removed, with ${parts.length === 1 ? 'its part' : `its ${parts.length} parts`}: ${names.join(', ')}. Their copies stop on the server and their addresses stop answering.`
	return `${what} Volumes are kept. Activity keeps the record.`
}
