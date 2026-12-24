// An app's Settings (redesign/v10 preferences.js; the split between the app and its parts is the
// owner's, 2026-11-29). One group a page, on the shared Settings page (settings-pane.tsx); the
// address carries the part and the group (?part=<name>&sec=<group>), and the frame's column lists
// the groups and the parts.
// - The app keeps only what every part shares: General, Code & build (one build for every part),
//   Copies & previews, Deploy behaviour, Backups (the plan it follows, with a link to change it),
//   Notifications, Manage parts, and one Delete in the Danger zone.
// - A part has only its own groups. One that runs code: How it runs, Health & restarts, Memory, CPU
//   & copies, Visitors, Danger zone. A database: Engine & version, Memory & CPU, Who reaches it,
//   Backups (a link), Danger zone. Plain data: Image, Backups, Danger zone.
// - One home per setting: addresses on Addresses, branch on Environments, backups on Backups, the
//   registry login in the workspace; here a line links there.
// - A line the server cannot do yet is not drawn (no "Coming soon").
// - The search and Changed only look at the app and every part at once, each hit named "Web /
//   Health & restarts"; a part's change that waits for a deploy is named for its part
//   ("Web · Start command").
// Each line saves by itself: lines that wait for a deploy are staged, and the bar over the page says
// how many wait and deploys them (issue 457). Each part's lines come from partLines (databaseLines
// for a database).

import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import {
	ActivityIcon,
	BellIcon,
	BoxIcon,
	CopyIcon,
	CpuIcon,
	DatabaseIcon,
	GitBranchIcon,
	GlobeIcon,
	LayersIcon,
	PlayIcon,
	RocketIcon,
	SettingsIcon,
	ShieldIcon,
	TriangleAlertIcon,
	UsersIcon,
} from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { appMapQuery, type MapPart } from '@/api/app-map'
import {
	type Environment,
	type GitSource,
	type HealthKind,
	type Project,
	type Service,
	type ServiceSettings,
	serviceQuery,
	workspaceDeploymentsQuery,
} from '@/api/apps'
import { coverageQuery, policiesQuery, type ServiceCoverage } from '@/api/backups'
import { api } from '@/api/client'
import { pitrQuery, windowLine } from '@/api/pitr'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import { Empty } from '@/components/empty'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Jump, Panel, StateBadge } from '@/components/panel'
import { orderParts } from '@/components/part-pick'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { deployVersion, isBuiltTag, versionLabel } from '@/lib/version'
import { AddEnvironmentDialog } from '@/routes/apps/AddEnvironment'
import { CopyNotice } from '@/routes/apps/AppTop'
import { LastBackup, Moments } from '@/routes/apps/app-backups'
import { LetterMark } from '@/routes/apps/app-header'
import { frontPart } from '@/routes/apps/app-state'
import { WhereItBuilds } from '@/routes/apps/build-where'
import { DeleteAppDialog, untilDay } from '@/routes/apps/DeleteAppDialog'
import { joinNames } from '@/routes/apps/deploy-words'
import { EnvSwitch, liveCommits } from '@/routes/apps/env-switch'
import { NewServiceDialog } from '@/routes/apps/NewServiceDialog'
import { partHref as partHrefOf } from '@/routes/apps/PartChoice'
import { databaseOf } from '@/routes/apps/part/database/Connect'
import { dangerLines, sizeLines, useStopDatabase } from '@/routes/apps/part/database/Control'
import {
	ConvertDialog,
	convertLine,
	convertRunQuery,
	releaseLine,
	sqlImage,
} from '@/routes/apps/part/database/Convert'
import { type DatabaseLines, databaseLines } from '@/routes/apps/part/database/Settings'
import { DeployBehaviour, splitCommand } from '@/routes/apps/part/settings/Behaviour'
import { imageFolderLines } from '@/routes/apps/part/settings/ImageFolders'
import { useAppNotify } from '@/routes/apps/part/settings/Notify'
import { SourceSection } from '@/routes/apps/part/settings/Source'
import { partState } from '@/routes/apps/parts-map'
import { usePreviewLines } from '@/routes/apps/preview-rules'
import { type StopTarget, useStop } from '@/routes/apps/stop-app'
import { BackUpNow } from '@/routes/backups/BackUpNow'
import { keepWords, scheduleWords } from '@/routes/backups/shared'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { InlineValue, type Line, SettingLine, type SettingsSection } from '@/routes/settings/engine'
import { useIconLine } from '@/routes/settings/IconEditor'
import type { NewToken } from '@/routes/settings/queries'
import { SettingsAside } from '@/routes/settings/settings-aside'
import { SettingsPane } from '@/routes/settings/settings-pane'
import { atLeast, type MyWorkspace, useCurrentWorkspace } from '@/workspace'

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
	['image', 'The image’s own check'],
	['stays-up', 'Stays up 10 seconds (weak)'],
]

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
	/** What deploys it, when not every push (#1843). */
	tags?: string
	branch?: string
	/** The name of the server the app runs on, for words such as "biokpo's memory". */
	server?: string
	/** The environment is the app's production: only it builds on GitHub (#1800). */
	production?: boolean
}

/**
 * One part's lines, by the group they belong to. code and deploys are the
 * app's (drawn once, from the part Stackstead builds); the rest are the
 * part's own. A part never repeats another's: the app's build is not listed
 * again under each part that shares it.
 */
export type PartLines = {
	/** The app's Code & build, when this part is the one that sets it. */
	code: Line[]
	/** The app's Deploy behaviour, from the same part (the deploy group is its own). */
	deploys: Line[]
	/** A part's How it runs, with its own image when it is not the app's build. */
	run: Line[]
	health: Line[]
	size: Line[]
	visitors: Line[]
}

/** Whether a part is built from its own Git repository (the rest run a ready-made image). */
export const fromGit = (s: Service, onGitHub = false) =>
	s.source?.active === 'git' || (onGitHub && !!s.source?.git?.fullName)

/**
 * Whether a part runs code (a web, worker or job) rather than keeping data.
 * A database is kind "database"; a plain data part is a database with no
 * engine settings.
 */
export type PartKind = 'code' | 'database' | 'data'
export function partKindOf(s: Service): PartKind {
	if (s.kind !== 'database') return 'code'
	return databaseOf(s) ? 'database' : 'data'
}

/**
 * The part that sets the app's Code & build and Deploy behaviour: the first
 * built from Git (one repository, one build for every part), else the part
 * visitors reach, else the first that runs code.
 */
export function buildPartOf(all: Service[], onGitHub = false): Service | undefined {
	const code = all.filter((x) => partKindOf(x) === 'code')
	return code.find((x) => fromGit(x, onGitHub)) ?? mainPart(code)
}

/**
 * Whether part s has a build of its own, apart from the app's: built from Git
 * with any build setting other than the build part's (repository, Dockerfile,
 * stage, folder, builder, watched paths, build arguments), or in another
 * deploy group. Its Code & build and Deploy behaviour are then on its own
 * settings, never hidden behind the app's. The app's Code & build saves to the
 * build part, so a part that then differs shows its own (#1028 review).
 */
export function ownBuild(s: Service, build: Service | undefined, onGitHub = false): boolean {
	if (!build || s.id === build.id || partKindOf(s) !== 'code' || !fromGit(s, onGitHub) || !s.source)
		return false
	if (!fromGit(build, onGitHub) || !build.source || s.groupId !== build.groupId) return true
	return sameGit(s.source.git) !== sameGit(build.source.git)
}

/** A Git source's build settings in one comparable string; empty and missing are the same. */
function sameGit(g: GitSource): string {
	// The name and the GitHub installation follow the repository (a rename or a
	// reinstall updates only the part saved), and waiting for checks is the
	// default unless it is off: none of them makes another build.
	const skip = new Set<keyof GitSource>(['fullName', 'installationId'])
	const keys = (Object.keys(g) as (keyof GitSource)[]).filter((k) => !skip.has(k)).sort()
	return JSON.stringify(
		keys.flatMap((k): [string, unknown][] => {
			const v = g[k]
			if (v === undefined || v === null || v === '' || (Array.isArray(v) && v.length === 0)) return []
			if (k === 'waitForChecks' && v === true) return []
			if (Array.isArray(v)) return [[k, [...v].sort()]]
			if (typeof v === 'object') {
				const e = Object.entries(v).sort(([x], [y]) => x.localeCompare(y))
				return e.length ? [[k, e]] : []
			}
			return [[k, v]]
		}),
	)
}

/** The settings lines of one app part that runs code, by group. */
export function partLines(c: PartCtx, s: Service, owns: boolean): PartLines {
	const { w, base, navigate, refresh } = c
	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const setSheet = (kind: 'source' | 'group') => c.openSheet(kind, s)
	const setCi = () => c.openCi(s)

	const v = s.settings
	const live = s.liveSettings
	// On GitHub a part runs a registry image GitHub built: its Git source is still its own code.
	const onGitHub = c.p.buildWhere === 'github' && !!c.production && fromGit(s, true)
	const image = !fromGit(s, onGitHub)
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

	const ciLine: Line = {
		k: 'ci',
		label: 'Deploy from CI',
		type: 'action',
		cta: 'Show the step',
		readonly: notDev,
		run: setCi,
		tip: 'For a repository that builds its own image in GitHub Actions: one secret and one step. No id to copy from the address bar.',
	}

	/** Where its code comes from: Git, or a ready-made image someone else publishes. */
	const sourceLine: Line = {
		k: 'source',
		label: 'Comes from',
		type: 'custom',
		tip: 'Its own code, built by Stackstead from GitHub; or an image someone else publishes, such as nginx or Uptime Kuma, run as it is.',
		render: () => (
			<InlineValue
				text={image ? 'A ready-made image' : onGitHub ? 'Built on GitHub' : 'Its GitHub repository'}
				label="Comes from"
				onChange={dev ? () => setSheet('source') : undefined}
			/>
		),
	}
	const imageLines: Line[] = [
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
			// A built part's tag is its sha and a digest: the sha's first 7 characters, the whole one in the title (#1800).
			shown: (t) => (isBuiltTag(t) ? versionLabel(t) : t),
			// A pinned tag carries a long digest: say it short beside the full value (#812).
			after: () =>
				(s.tag ?? '').includes('@') && !isBuiltTag(s.tag ?? '') ? (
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
			text: (
				<span className="flex min-w-0 items-center gap-2">
					<span className="font-mono text-ui">{registryOf(s.image)}</span>
					<span className="text-note text-ink-3">From the workspace</span>
				</span>
			),
		} satisfies Line,
	]
	const gitLines: Line[] = [
		{
			k: 'repo',
			label: 'Repository',
			type: 'custom',
			tip: 'The GitHub repository Stackstead builds it from. Change also sets how it is built (Dockerfile or none), the build folder, watch paths and build arguments.',
			render: () => (
				<InlineValue
					mono
					text={s.source?.git.fullName ?? ''}
					label="Repository"
					onChange={dev ? () => setSheet('source') : undefined}
				/>
			),
		},
		{
			k: 'branch',
			label: 'Branch',
			type: 'custom',
			tip: c.tags
				? 'A tagged version is deployed when its commit is on this branch. Branches and previews live on Environments, one per environment.'
				: 'Pushes to this branch are what get deployed. Branches and previews live on Environments, one per environment.',
			render: () => (
				<InlineValue
					mono
					text={c.branch ?? 'main'}
					label="Branch"
					onChange={() => navigate({ href: `${base}/environments` })}
				/>
			),
		},
		{
			k: 'tags',
			label: 'Deploy only tagged versions',
			type: 'text',
			mono: true,
			value: c.tags ?? '',
			empty: `Off: every push to ${c.branch ?? 'main'} deploys`,
			readonly: notAdmin,
			apply: 'now',
			tip: 'A pattern such as v*. Then only a tag that matches it, v1.4.0 for example, builds and deploys, and a push alone does nothing. Leave empty to deploy on every push.',
			save: async (x) => {
				const r = await api<{ tags: string; setUpAgain?: boolean }>(
					`${wsPath(w.id)}/environments/${s.environmentId}/deploy-tags`,
					{ method: 'PUT', body: { tags: String(x) } },
				)
				await refresh(w.id, s.id, s.environmentId)
				if (r.setUpAgain)
					toast.warning('One more step: set Build on GitHub up again', {
						description:
							'Its workflow still runs as before until you do, and Stackstead turns those runs away. Under Where it builds, choose Open the pull request again, then merge it.',
						duration: 15_000,
					})
			},
		},
		{
			k: 'where',
			label: 'Where it builds',
			type: 'custom',
			tip: 'On GitHub, the images are built there and this server only runs them. On this server, it builds them itself on every push.',
			render: () => (
				<WhereItBuilds
					ws={w.id}
					projectId={c.p.id}
					where={c.p.buildWhere ?? 'server'}
					pullRequestUrl={c.p.buildPullRequestUrl}
					setUp={c.p.buildWorkflowSetUp}
					can={dev}
					onChanged={() => refresh(w.id, s.id, s.environmentId)}
				/>
			),
		},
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
		},
	]

	// The app's Code & build: one build for every part, from the part that sets it.
	const code: Line[] = owns
		? [
				sourceLine,
				// Pushes deploy when the workflow calls, so its checks are GitHub's own business.
				...(image
					? imageLines
					: gitLines.filter((l) => !(onGitHub && l.k === 'checks') && !(l.k === 'where' && !c.production))),
				// Its workflow deploys it: a deploy token cannot (#1800).
				onGitHub
					? ({
							k: 'ci',
							label: 'Deploy from CI',
							type: 'info',
							text: <span className="text-ink-2">This app’s GitHub workflow deploys it.</span>,
							tip: 'The workflow signs in with GitHub itself, so no token is kept in the repository.',
						} satisfies Line)
					: ciLine,
			]
		: []

	// The app's Deploy behaviour: the release command and the deploy group, which
	// are the build part's (parts built from one image deploy together).
	const deploys: Line[] = owns
		? [
				s.groupId
					? ({
							k: 'release',
							label: 'Release command',
							type: 'text',
							mono: true,
							value: (s.group?.releaseCommand ?? []).join(' '),
							empty: 'None',
							readonly: notDev,
							apply: 'deploy',
							tip: 'Runs once per deploy, before visitors move over. The place for database changes (migrations).',
							save: async (x) => {
								await api(`${wsPath(w.id)}/groups/${s.groupId}/release`, {
									method: 'PUT',
									body: { command: splitCommand(String(x)) },
								})
								await refresh(w.id, s.id, s.environmentId)
							},
						} satisfies Line)
					: ({
							// A release command belongs to a deploy group: Change makes one first.
							k: 'release',
							label: 'Release command',
							type: 'custom',
							tip: 'Runs once per deploy, before visitors move over. The place for database changes (migrations). It belongs to the deploy group, so Change puts this part in one first.',
							render: () => (
								<InlineValue
									mono
									text=""
									empty="None"
									label="Release command"
									onChange={dev ? () => setSheet('group') : undefined}
								/>
							),
						} satisfies Line),
				staged({
					k: 'zero',
					label: 'No downtime',
					type: 'switch',
					value: !v.oneCopyAtATime,
					def: live ? !live.oneCopyAtATime : undefined,
					tip: 'The new version starts beside the old one; visitors move once it is healthy. Turn off for an app that must never run twice, such as one using a SQLite file.',
					save: (x) => stage({ settings: { oneCopyAtATime: !x } }),
				}),
				{
					k: 'group',
					label: 'Deploy group',
					type: 'action',
					cta: 'Change',
					hint: s.group ? `In ${s.group.name}` : 'Not in a group',
					readonly: notDev,
					run: () => setSheet('group'),
					tip: 'Parts built from one image deploy together, with one release step (migrations) and, if you like, watching the registry for new tags.',
				},
			]
		: []

	const run: Line[] = [
		{
			k: 'partName',
			label: 'Name',
			type: 'text',
			mono: true,
			value: s.name,
			readonly: notAdmin,
			apply: 'deploy',
			tip: 'Other parts reach it by this name on the private network, after its next deploy.',
			save: async (x) => {
				await api(`${wsPath(w.id)}/services/${s.id}`, { method: 'PATCH', body: { name: String(x) } })
				await refresh(w.id, s.id, s.environmentId)
				// The address names the part open (?part=<name>): follow the rename, so the page
				// stays on this part instead of falling back to the app (#1920).
				const now = String(x).trim().toLowerCase()
				await navigate({
					to: '.',
					search: (prev: Record<string, unknown>) => (prev.part === s.name ? { ...prev, part: now } : prev),
					replace: true,
				})
			},
		},
		// A ready-made image that is not the app's build is this part's own.
		...(!owns && image ? [sourceLine, ...imageLines] : []),
		staged({
			k: 'command',
			label: 'Start command',
			type: 'text',
			mono: true,
			value: (v.command ?? []).join(' '),
			empty: 'The image’s own',
			tip: "Leave empty to run the image's own command. Parts built from the same code differ here.",
			save: (x) => stage({ settings: { command: splitCommand(String(x)) } }),
		}),
		staged({
			k: 'port',
			label: 'Listens on',
			type: 'text',
			mono: true,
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
			k: 'user',
			label: 'Run as user',
			type: 'text',
			mono: true,
			value: v.user ?? '',
			empty: 'The image’s own',
			tip: 'A user name or number, with an optional :group, for example 9990 or app:app. Leave empty for the image’s USER.',
			save: (x) => stage({ settings: { user: String(x).trim() } }),
		}),
		staged({
			k: 'schedule',
			label: 'Run on a schedule',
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
			opts: secs(timeout, 60, 300, 900),
			save: (x) => stage({ settings: { health: { ...v.health, timeout: `${x}s` } } }),
		}),
		// Compose's depends_on with condition: service_healthy, set by hand (#881).
		staged({
			k: 'after',
			label: 'Start after',
			type: 'text',
			mono: true,
			value: (v.waitFor ?? []).join(', '),
			def: live ? (live.waitFor ?? []).join(', ') : undefined,
			empty: 'Nothing: it starts with the others',
			tip: 'Parts whose new version must be healthy before this one starts, when they deploy together. Names, separated by commas. If one never gets healthy, this part does not start, and the deploy says why.',
			save: (x) =>
				stage({
					settings: {
						waitFor: String(x)
							.toLowerCase()
							.split(/[\s,]+/)
							.filter(Boolean),
					},
				}),
		}),
		// The build part says it under Deploy behaviour, as drawn.
		...(owns
			? []
			: [
					staged({
						k: 'zero',
						label: 'No downtime',
						type: 'switch',
						value: !v.oneCopyAtATime,
						def: live ? !live.oneCopyAtATime : undefined,
						tip: 'The new version starts beside the old one, and visitors move only once it is healthy. Turn off for an app that must never run twice, such as one using a SQLite file.',
						save: (x) => stage({ settings: { oneCopyAtATime: !x } }),
					}),
				]),
	]

	const size: Line[] = [
		staged({
			k: 'memory',
			label: 'Memory',
			type: 'pick',
			value: mem,
			def: live ? Math.round((live.memoryBytes ?? 0) / MB) : undefined,
			opts: [...new Set([...SIZES, mem])].sort((a, b) => a - b).map((m) => [m, m ? fmtMb(m) : 'No limit']),
			tip: `The most memory ${s.name} may use; above it, it is restarted.`,
			save: (x) => stage({ settings: { memoryBytes: Number(x) * MB } }),
		}),
		staged({
			k: 'cpu',
			label: 'CPU limit',
			type: 'pick',
			value: v.cpu ?? 0,
			def: live ? (live.cpu ?? 0) : undefined,
			opts: [...new Set([0, 0.5, 1, 2, 4, v.cpu ?? 0])]
				.sort((a, b) => a - b)
				.map((c) => [c, c === 0 ? 'No limit' : c === 0.5 ? 'Half a CPU' : c === 1 ? '1 CPU' : `${c} CPUs`]),
			tip: 'The most CPU it may use, so one busy part cannot slow its neighbours.',
			save: (x) => stage({ settings: { cpu: Number(x) } }),
		}),
		staged({
			k: 'copies',
			label: 'Copies',
			type: 'number',
			value: v.replicas,
			def: live?.replicas,
			min: 0,
			max: 20,
			tip: 'More copies share the visitors and keep it up if one stops. Each copy uses its memory limit. Up to 20.',
			save: (x) => stage({ settings: { replicas: Number(x) } }),
		}),
		staged({
			k: 'shm',
			label: 'Shared memory',
			type: 'pick',
			value: shm,
			def: live ? Math.round((live.shmBytes ?? 0) / MB) : undefined,
			opts: [...new Set([0, 256, 512, 1024, 2048, shm])]
				.sort((a, b) => a - b)
				.map((m) => [m, m ? fmtMb(m) : '64 MB (the usual)']),
			tip: 'The size of /dev/shm. Headless Chrome (Puppeteer, Playwright) needs more than 64 MB. It counts toward the memory limit.',
			save: (x) => stage({ settings: { shmBytes: Number(x) * MB } }),
		}),
		// A volume made or found for a folder the image keeps is said on that folder's line.
		...((v.volumes ?? []).some((x) => !x.image)
			? [
					{
						k: 'volumes',
						label: 'Volumes',
						type: 'info' as const,
						...volumesLine((v.volumes ?? []).filter((x) => !x.image)),
						tip: 'Kept across deploys. Parts of one environment that name the same volume share it; a read-only mount lets this part only read it.',
					},
				]
			: []),
		...imageFolderLines(s.name, v, live, staged, stage),
	]

	// Only the part that listens has visitors; addresses are added and checked on Addresses.
	const visitors: Line[] =
		(v.port ?? 0) > 0
			? [
					{
						k: 'domains',
						label: 'Its addresses',
						type: 'action',
						cta: 'Open Addresses',
						run: () => navigate({ href: partHrefOf([c.p], w.id, s.id, 'domains') ?? `${base}/domains` }),
						tip: 'Add, remove and check addresses on the Addresses tab.',
					},
					{
						k: 'ports',
						label: 'Published ports',
						type: 'info',
						...portsLine(v.ports ?? []),
						tip: 'A port opened on the server straight to the part, around the web proxy, for traffic that is not web (SMTP, MQTT).',
					},
				]
			: [
					{
						k: 'private',
						label: 'Visitors',
						type: 'info',
						text: 'None',
						note: `Only ${c.p.name}’s other parts reach it.`,
						tip: 'A part gets visitors when it listens on a port and an address is sent to it.',
					},
				]

	return { code, deploys, run, health, size, visitors }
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

/** "engine" → "Engine": a database's label without its "name: " prefix. */
function bare(s: Service, l: Line): Line {
	const x = l.label.startsWith(`${s.name}: `) ? l.label.slice(s.name.length + 2) : l.label
	// A name in code (a database user, shop_web) keeps its own case.
	return { ...l, label: l.mono ? x : x.charAt(0).toUpperCase() + x.slice(1) }
}

/** A section, dropped when nothing in it is built (no "Coming soon", ruling 2026-11-29). */
function group(
	id: string,
	name: string,
	icon: SettingsSection['icon'],
	lines: Line[],
	extra: Partial<SettingsSection> = {},
): SettingsSection[] {
	const ls = lines.filter((l) => !l.soon)
	return ls.length > 0 || extra.custom ? [{ id, name, icon, glyph: GLYPH[id], lines: ls, ...extra }] : []
}

/** Each group's icon (redesign/v10 preferences.js icons82). */
const GLYPH: Record<string, GlyphName> = {
	general: 'sliders',
	code: 'branch',
	copies: 'copy',
	deploys: 'rocket',
	backups: 'shield',
	notify: 'bell',
	parts: 'layers',
	danger: 'alert',
	run: 'play',
	manage: 'database',
	health: 'pulse',
	size: 'cpu',
	visitors: 'globe',
	engine: 'database',
	users: 'users',
	image: 'box',
}

/** The group ids an older address used, mapped to where each setting lives now. */
const LEGACY: Record<string, Record<string, string>> = {
	app: {
		notifications: 'notify',
		health: 'parts',
		addresses: 'parts',
		previews: 'copies',
		jobs: 'parts',
		links: 'parts',
		users: 'parts',
		connect: 'parts',
	},
	part: {
		parts: 'size',
		code: 'run',
		jobs: 'run',
		addresses: 'visitors',
		deploys: 'health',
		links: 'users',
		connect: 'users',
	},
}

/** The backups of this app's parts, read once for its Backups lines. */
function useBackupFacts(p: Project, env: Environment) {
	const w = useCurrentWorkspace()
	const coverage = useQuery(coverageQuery(w.id))
	const policies = useQuery(policiesQuery(w.id))
	const mine = (coverage.data ?? []).filter((c) => c.projectId === p.id && c.env === env.name)
	const pg = mine.filter((c) => c.kind === 'database' && c.engine === 'postgres')
	const pitr = useQueries({ queries: pg.map((c) => pitrQuery(w.id, c.serviceId)) })
	return {
		mine,
		policies: policies.data ?? [],
		loading: coverage.isPending,
		failed: coverage.isError,
		pg,
		pitr,
	}
}

/** A plan in words: "Nightly: Every day at 03:00 UTC, keeps 7 daily". */
function planWords(c: ServiceCoverage | undefined, policies: ReturnType<typeof useBackupFacts>['policies']) {
	if (!c?.policyId) return 'No plan yet'
	const pol = policies.find((x) => x.id === c.policyId)
	return pol ? `${pol.name}: ${scheduleWords(pol)}, keeps ${keepWords(pol)}` : c.policy
}

/** Each group in one line, said of a group a search finds by its name. */
const SAYS: Record<'app' | PartKind, Record<string, string>> = {
	app: {
		general: 'What everyone sees, and where it runs.',
		code: 'Where its code comes from. One build serves every part.',
		copies: 'Other copies of the app, and a preview for each pull request.',
		deploys: 'What happens each time it deploys, and when it goes back.',
		backups: 'The plan it follows. Plans are made on Backups.',
		notify: 'Who hears when it goes down.',
		parts: 'Each part keeps its own settings.',
		danger: 'Stop or delete the whole app.',
	},
	code: {
		code: 'Where its code comes from. It builds on its own.',
		deploys: 'What happens each time it deploys, and when it goes back.',
		run: 'How it starts and stops.',
		health: 'How Stackstead knows it is working.',
		size: 'What it may use on its server.',
		visitors: 'How the internet reaches it.',
		manage: 'Stackstead can run its database for it.',
		danger: 'Stop or delete this part only.',
	},
	database: {
		engine: 'What runs, and moving to a newer version.',
		size: 'What it may use on its server.',
		users: 'The parts that reach it, each as its own user, and who may connect from a computer.',
		backups: 'Copied with the rest of the app.',
		danger: 'Protected by default: its data goes with it.',
	},
	data: {
		image: 'What runs.',
		size: 'What it may use on its server.',
		backups: 'Copied with the rest of the app.',
		danger: 'Its data goes with it.',
	},
}
const said = (kind: 'app' | PartKind, secs: SettingsSection[]): SettingsSection[] =>
	secs.map((x) => (SAYS[kind][x.id] ? { ...x, tip: SAYS[kind][x.id] } : x))

/** An app's Settings, on the app or on one of its parts. */
export function AppSettingsPane({
	p,
	env,
	sec,
	part,
}: {
	p: Project
	env: Environment
	/** The group open, from the address (?sec=). */
	sec?: string
	/** The part chosen, by name or id, from the address (?part=); none is The app. */
	part?: string
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const refresh = useRefreshService()
	const admin = atLeast(w.role, 'admin')
	const dev = atLeast(w.role, 'developer')
	const owner = w.role === 'owner'
	const notAdmin = admin ? undefined : 'Owners and admins change it.'
	const [sheet, setSheet] = useState<{ kind: 'source' | 'group'; s: Service } | null>(null)
	const [ci, setCi] = useState<{ s: Service; token: string | null } | null>(null)
	const [deletingPart, setDeletingPart] = useState<Service | null>(null)
	const stop = useStop()
	/** Stop, or Start once it is stopped (#2192): of this copy of the app, or of one part. */
	const stopLine = (t: StopTarget, stopped: boolean, tip: string): Line => ({
		k: `stop-${t.id}`,
		label: stopped ? `Start ${t.name}` : `Stop ${t.name}`,
		type: 'action',
		cta: stopped ? 'Start' : 'Stop',
		readonly: admin ? undefined : 'Owners and admins stop and start it.',
		tip: stopped ? 'It is stopped. Everything it has was kept; it starts as it ran before.' : tip,
		run: admin ? () => (stopped ? void stop.start(t) : stop.ask(t)) : undefined,
	})
	const stopDb = useStopDatabase(w.id, p.name, () => refresh(w.id, undefined, env.id))
	const [deletingApp, setDeletingApp] = useState(false)
	const [addingCopy, setAddingCopy] = useState(false)
	const previews = usePreviewLines(w.id, p, admin)
	const [addingPart, setAddingPart] = useState(false)
	const iconLine = useIconLine(
		{ kind: 'app', id: p.id, name: p.name },
		(cls) => <LetterMark name={p.name} className={cls} />,
		notAdmin,
	)
	const notify = useAppNotify(p)
	const backups = useBackupFacts(p, env)
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const map = useQuery(appMapQuery(w.id, p.id, env.id))
	const qs = useQueries({ queries: env.services.map((x) => serviceQuery(w.id, x.id)) })
	// Make it a managed database (#1567): each MariaDB or MySQL app part's latest conversion.
	const sqlParts = env.services.filter((x) => x.kind !== 'database' && sqlImage(x.image))
	const convertRuns = useQueries({ queries: sqlParts.map((x) => convertRunQuery(w.id, x.id)) })
	const [converting, setConverting] = useState<{ id: string; name: string } | null>(null)
	const [writableAgain, setWritableAgain] = useState<{ id: string; name: string } | null>(null)
	const [releasing, setReleasing] = useState<{ id: string; name: string } | null>(null)
	const convertOf = (id: string) => convertRuns[sqlParts.findIndex((x) => x.id === id)]?.data?.run
	const slug = p.slug ?? p.id
	const base = `/${w.id}/apps/${slug}`

	// Every part of the app, in every environment: what Delete app takes with it.
	const everyPart = p.environments.flatMap((e) => e.services)
	// The app's own lines, which never depend on its parts, so an app with
	// none left (or whose parts cannot be read) can still be renamed and deleted (#627).
	const generalLines: Line[] = [
		{
			k: 'appName',
			label: 'App name',
			type: 'text',
			required: true,
			value: p.name,
			readonly: notAdmin,
			apply: 'now',
			tip: 'What everyone sees. Renaming changes nothing that runs. Its page here moves to the new name.',
			save: async (x) => {
				const now = await api<{ slug?: string }>(`/api/v1/workspaces/${w.id}/projects/${p.id}`, {
					method: 'PATCH',
					body: { name: String(x) },
				})
				await Promise.all([
					qc.invalidateQueries({ queryKey: ['projects', w.id] }),
					// Its chosen icon is found by its name.
					qc.invalidateQueries({ queryKey: ['icons', w.id] }),
				])
				// The address carries the short name (#2184): move to the new one, replacing the dead
				// address so Back does not return to it, on the section and the copy that were open.
				if (now.slug && now.slug !== p.slug)
					await navigate({
						to: '/$ws/apps/$id/$section',
						params: { ws: w.id, id: now.slug, section: 'settings' },
						search: (prev: Record<string, unknown>) => prev,
						replace: true,
					})
			},
		},
		{
			k: 'what',
			label: 'Description',
			type: 'text',
			value: p.description ?? '',
			empty: 'Not said',
			readonly: notAdmin,
			apply: 'now',
			tip: 'One line, shown under its name on Apps.',
			save: async (x) => {
				await api(`/api/v1/workspaces/${w.id}/projects/${p.id}/description`, {
					method: 'PUT',
					body: { description: String(x) },
				})
				await qc.invalidateQueries({ queryKey: ['projects', w.id] })
			},
		},
		{
			k: 'server',
			label: 'Runs on',
			type: 'info',
			text: env.serverName,
			tip: 'Moving an app to another server is on its server’s page, under Move an app here.',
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
		tip: 'Removes the app and all its parts in one step, after you type its name. It asks whether to keep its backups for 30 days or delete them now. Volumes are kept. To remove one part, choose it in the menu.',
	}
	generalLines.splice(1, 0, iconLine.line)
	const envQ = env.name && p.environments.length > 1 ? `?env=${encodeURIComponent(env.name)}` : ''
	const where0 = env.name && p.environments.length > 1 ? `env=${encodeURIComponent(env.name)}&` : ''
	const deleteConfirm = (
		<>
			{iconLine.panel}
			<DeleteAppDialog
				ws={w.id}
				p={p}
				open={deletingApp}
				onOpenChange={setDeletingApp}
				desc={deleteWords(p, everyPart)}
				onDelete={async (deleteBackups, unprotect) => {
					// The app and all its parts go in one step on the server: a failure
					// part way leaves everything as it was, never half an app (#1007 review).
					// Its backups are kept for 30 days unless deleteBackups (#1031).
					const out = await api<{ backupsKeptUntil?: string }>(
						`/api/v1/workspaces/${w.id}/projects/${p.id}`,
						{
							method: 'DELETE',
							body: { withParts: true, deleteBackups, ...(unprotect.length > 0 ? { unprotect } : {}) },
						},
					)
					await navigate({ to: '/$ws/apps', params: { ws: w.id } })
					await qc.invalidateQueries({ queryKey: ['projects', w.id] })
					await qc.invalidateQueries({ queryKey: ['backups', w.id] })
					toast.success(
						out?.backupsKeptUntil
							? `Deleted ${p.name}. Its backups are kept until ${untilDay(out.backupsKeptUntil)}, in Backups.`
							: `Deleted ${p.name}.`,
					)
				}}
			/>
		</>
	)
	const ran = env.services.filter((x) => x.status !== 'new')
	const appStop = stopLine(
		{ of: 'environments', id: env.id, name: p.environments.length > 1 ? `${p.name} (${env.name})` : p.name },
		ran.length > 0 && ran.every((x) => x.status === 'stopped'),
		'Every part stops and visitors are told the site is not running. Settings, files, databases, addresses and backups are kept.',
	)
	const dangerGroup = group(
		'danger',
		ran.length > 0 ? `Stop or delete ${p.name}` : `Delete ${p.name}`,
		TriangleAlertIcon,
		ran.length > 0 ? [appStop, deleteLine] : [deleteLine],
		{
			danger: true,
			alias: ['Danger zone'],
			caution: (
				<>
					This is about all of <b>{p.name}</b>
					{env.services.length > 0 && `: ${joinNames(env.services.map((x) => x.name))}`}.
				</>
			),
		},
	)
	const general = () =>
		group('general', 'General', SettingsIcon, generalLines, {
			form: true,
			heading: 'App identity',
			headGlyph: 'box',
		})
	const sectionHref = (id: string, s?: { name: string }) =>
		`${base}/settings?${where0}${s ? `part=${encodeURIComponent(s.name)}&` : ''}sec=${id}`
	const of = {
		title: 'App settings',
		name: p.name,
		heading: 'App settings',
		own: { name: `All of ${p.name}`, sub: 'Settings of the whole app', app: p.name },
		back: { name: `Back to ${p.name}`, href: `${base}${envQ}` },
	}
	const switcher = p.environments.length > 1 && (
		<EnvSwitch
			envs={p.environments}
			current={env}
			appName={p.name}
			onPick={(e) => navigate({ href: `${base}/settings?env=${encodeURIComponent(e.name)}` })}
			live={liveCommits(deps.data ?? [], p.id)}
			onAdd={admin ? () => setAddingCopy(true) : undefined}
		/>
	)
	const copyNotice = (
		<CopyNotice
			envs={p.environments}
			current={env}
			hrefFor={(e) => `${base}/settings?env=${encodeURIComponent(e.name)}`}
			className="mb-5"
		/>
	)
	/** Only the app's own Settings: its name and Delete, whatever its parts are. */
	const ownOnly = (head: ReactNode) => (
		<>
			<SettingsPane
				of={of}
				sections={[...general(), ...dangerGroup]}
				current={sec}
				hrefFor={(id) => sectionHref(id)}
				switcher={switcher}
				notice={
					<>
						{copyNotice}
						<div className="mb-5">{head}</div>
					</>
				}
			/>
			{deleteConfirm}
			{admin && (
				<AddEnvironmentDialog ws={w.id} p={p} from={env} open={addingCopy} onOpenChange={setAddingCopy} />
			)}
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
	const onGH = p.buildWhere === 'github' && !!env.production
	const build = buildPartOf(all, onGH)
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
		tags: env.deployTags,
		server: env.serverName,
		production: !!env.production,
	}
	const partHref = (s: Service) => `${base}/settings?${where0}part=${encodeURIComponent(s.name)}`
	const backupsHref = (s?: Service) =>
		`/${w.id}/backups?app=${encodeURIComponent(slug)}${s ? `&part=${encodeURIComponent(s.name)}` : ''}`

	// --- The app's groups ---------------------------------------------------
	const codeOf = new Map(
		all
			.filter((s) => partKindOf(s) === 'code')
			.map((s) => [s.id, partLines(ctx, s, s.id === build?.id || ownBuild(s, build, onGH))]),
	)
	const buildLines = build ? codeOf.get(build.id) : undefined
	const kept = backups.mine.filter((c) => c.policyId && c.kind !== 'platform')
	const plans = [...new Set(kept.map((c) => planWords(c, backups.policies)))]
	/** Back up now, for the app's data parts or one part (the same button as Overview's). */
	const nowLine = (name: string, parts: typeof backups.mine): Line => ({
		k: 'now',
		label: 'Back up now',
		type: 'custom',
		tip: 'A backup of its data now, beside the plan’s own. It is kept as the plan says.',
		render: () => (
			<BackUpNow
				ws={w.id}
				parts={parts}
				name={name}
				seeHref={backupsHref()}
				button={(b) => (
					<Button size="sm" variant="outline" disabled={b.disabled} onClick={b.onClick}>
						{b.label}
					</Button>
				)}
			/>
		),
	})
	const backupLines: Line[] = [
		{
			k: 'plan',
			label: 'Follows',
			type: 'action',
			cta: 'Change on Backups',
			hint: backups.loading
				? 'Reading its plan…'
				: backups.failed
					? 'Could not read its plan'
					: plans.length === 0
						? 'No plan yet'
						: plans.length === 1
							? plans[0]
							: `${plans.length} plans, one per part`,
			tip: 'Plans are made once for the workspace, on Backups. Each app follows one.',
			run: () => navigate({ href: backupsHref() }),
		},
		{
			k: 'incl',
			label: 'Includes',
			type: 'info',
			text: kept.length ? kept.map((c) => c.name).join(', ') : 'Nothing is backed up yet',
			tip: 'Parts that keep data. Which ones are chosen on Backups, with the plan.',
		},
		...backups.pg.flatMap((c, i) => {
			const line = backups.pitr[i]?.data && windowLine(backups.pitr[i].data)
			return line
				? [
						{
							k: `pitr-${c.serviceId}`,
							label: 'Every change',
							type: 'info',
							text: line.text,
							tip: 'Alongside the plan, PostgreSQL saves every change as it happens, so it can go back to any second.',
						} satisfies Line,
					]
				: []
		}),
		...(kept.length > 0 ? [nowLine(p.name, kept)] : []),
		// Each part's newest backup, with Restore at its part (#1096).
		...kept.flatMap((c): Line[] => {
			const x = all.find((y) => y.id === c.serviceId)
			return x
				? [
						{
							k: `last-${x.id}`,
							label: kept.length > 1 ? `${x.name}: last backup` : 'Last backup',
							type: 'custom',
							tip: 'Its newest backup: when, its size, where it is kept and how it went. Restore opens its moments.',
							render: () => <LastBackup service={x.id} restoreHref={`${partHref(x)}&sec=backups`} />,
						},
					]
				: []
		}),
	]
	// The app's parts, each opening its own settings (redesign/v10 inventoryPrefs82, .paths82).
	const partRows = orderParts(
		all.map((x) => ({ id: x.id, name: x.name, runsCode: x.kind !== 'database' })),
	).map((o) => {
		const s = all.find((x) => x.id === o.id) as Service
		const st = partState({ status: s.status } as MapPart)
		const limit = Math.round((s.settings.memoryBytes ?? 0) / MB)
		return (
			<Go
				key={s.id}
				href={partHref(s)}
				data-match="paths-row"
				className="grid min-h-14 grid-cols-paths items-center gap-3 px-5.5 py-3.5 text-more transition-colors not-first:border-t not-first:border-line hover:bg-fill hover:text-brand @max-tool:grid-cols-paths-s @max-tool:gap-2 max-page:px-4"
			>
				<Glyph name={partGlyph(s)} className="size-4.5 text-brand" />
				<span className="grid min-w-0 gap-0.5">
					<b className="font-medium wrap-anywhere">{s.name}</b>
					<small className="text-fine text-ink-3">{PART_WHAT[partKindOf(s)]}</small>
				</span>
				<span className="text-fine text-ink-3 tabular-nums @max-tool:hidden">
					{limit > 0 ? `${fmtMb(limit)} limit` : 'No limit'}
				</span>
				<StateBadge tone={st.tone}>{st.word}</StateBadge>
				<Glyph name="right" size="sm" className="text-ink-3" />
			</Go>
		)
	})
	const partsList = (
		<div className="-mx-5.5 max-page:-mx-4">
			{dev && (
				<div
					data-match="parts-add"
					className="flex flex-wrap items-center justify-between gap-3 border-b border-line bg-sunken px-5.5 py-4 max-page:px-4"
				>
					<span className="grid gap-0.5 text-more">
						<b className="font-medium">{env.serverName}</b>
						<small className="text-fine text-ink-3">{env.name}</small>
					</span>
					<Button size="sm" onClick={() => setAddingPart(true)}>
						<Glyph name="plus" size="sm" />
						Add a part
					</Button>
				</div>
			)}
			{partRows}
		</div>
	)
	// Other copies of the app, like staging, then the preview rules (the v7 drawing envs7.js
	// "Copies & previews"). A pull request's preview is not counted as a copy.
	const ownCopies = p.environments.filter((e) => e.pullRequest == null)
	const copiesLine: Line = {
		k: 'copies',
		label: 'Copies',
		type: 'action',
		cta: 'Add a copy',
		hint: `${ownCopies.length} ${ownCopies.length === 1 ? 'copy' : 'copies'}: ${ownCopies.map((e) => e.name).join(', ')}`,
		tip: 'A copy, like staging, follows its own branch with its own parts, data and address. Switch between them beside the app’s name.',
		readonly: admin ? undefined : 'Only an owner or admin adds a copy.',
		run: admin ? () => setAddingCopy(true) : undefined,
	}
	const appSections: SettingsSection[] = [
		...general(),
		...group('code', 'Code & build', GitBranchIcon, buildLines?.code ?? []),
		...group('copies', 'Copies & previews', CopyIcon, [copiesLine, ...previews.lines]),
		...group('deploys', 'Deploy behaviour', RocketIcon, buildLines?.deploys ?? []),
		...group('backups', 'Backups', ShieldIcon, backupLines),
		...group('notify', 'Notifications', BellIcon, notify),
		...group('parts', 'Manage parts', LayersIcon, [], { custom: partsList }),
		...dangerGroup,
	]

	// --- A part's own groups ------------------------------------------------
	const deletePartLine = (s: Service): Line => ({
		k: 'deletePart',
		label: `Delete ${s.name}`,
		type: 'action',
		cta: 'Delete',
		danger: true,
		readonly: notAdmin,
		run: admin ? () => setDeletingPart(s) : undefined,
	})
	const partSections = (s: Service): SettingsSection[] => {
		const kind = partKindOf(s)
		// A part that keeps data is deleted only with its app: deleting it alone
		// would also delete its backup records and plan, so its backups could no
		// longer be listed or restored (#1028 review).
		const keepsData: Line = {
			k: 'deletePart',
			label: `Delete ${s.name}`,
			type: 'info',
			text: 'Only with the app',
			tip: 'A part that keeps data goes only with its app: deleting it alone would remove its backups from Stackstead.',
		}
		// What it is about is said by name: the app's own looks the same (#2196).
		const canGo = kind === 'code' && !s.settings.volumes?.length && !s.liveSettings?.volumes?.length
		const only = {
			danger: true,
			alias: ['Danger zone'],
			caution: (
				<>
					This is about <b>{s.name}</b> only. The rest of {p.name} is not touched.
				</>
			),
		}
		const danger = group(
			'danger',
			canGo ? (s.status === 'new' ? `Delete ${s.name}` : `Stop or delete ${s.name}`) : `Stop ${s.name}`,
			TriangleAlertIcon,
			[
				...(s.kind !== 'database' && s.status !== 'new'
					? [
							stopLine(
								{ of: 'services', id: s.id, name: s.name },
								env.services.find((x) => x.id === s.id)?.status === 'stopped',
								'Only this part stops; its settings, files and addresses are kept.',
							),
						]
					: []),
				canGo ? deletePartLine(s) : keepsData,
			],
			only,
		)
		const plan = planWords(
			backups.mine.find((c) => c.serviceId === s.id),
			backups.policies,
		)
		const pitrAt = backups.pg.findIndex((c) => c.serviceId === s.id)
		const pitrLine = pitrAt >= 0 && backups.pitr[pitrAt]?.data ? windowLine(backups.pitr[pitrAt].data) : null
		const backupLine: Line = {
			k: 'bk',
			label: 'Backed up',
			type: 'custom',
			tip: 'Copied with the rest of the app, as its plan says. Plans and restores are on Backups.',
			render: () => (
				<InlineValue
					text={`In ${p.name}’s plan. ${plan}${pitrLine ? `. ${pitrLine.text}` : ''}`}
					label="Backed up"
					cta="Open Backups"
					onChange={() => navigate({ href: backupsHref(s) })}
				/>
			),
		}
		const mineOf = backups.mine.filter((c) => c.serviceId === s.id)
		const partBackupLines = [backupLine, ...(mineOf.length > 0 ? [nowLine(s.name, mineOf)] : [])]
		const backupGroup = group('backups', 'Backups', ShieldIcon, partBackupLines, {
			// Its newest moments under its lines, each with Restore (#1096).
			custom:
				mineOf.length > 0 ? (
					<>
						{partBackupLines.map((l) => (
							<SettingLine key={l.k} l={{ ...l, scope: s.name }} />
						))}
						<Moments
							service={{ id: s.id, name: s.name }}
							kind={s.kind}
							postgres={backups.pg.some((c) => c.serviceId === s.id)}
							seeAll={backupsHref(s)}
						/>
					</>
				) : undefined,
		})
		if (kind === 'code') {
			const l = codeOf.get(s.id)
			if (!l) return danger
			return [
				...(ownBuild(s, build, onGH)
					? [
							...group('code', 'Code & build', GitBranchIcon, l.code),
							...group('deploys', 'Deploy behaviour', RocketIcon, l.deploys),
						]
					: []),
				...group('run', 'How it runs', PlayIcon, l.run),
				...(sqlImage(s.image)
					? group('manage', 'Managed database', DatabaseIcon, [
							convertLine({
								run: convertOf(s.id),
								admin,
								owner,
								open: () => setConverting({ id: s.id, name: s.name }),
								writable: () => setWritableAgain({ id: s.id, name: s.name }),
							}),
							...(() => {
								const rel = releaseLine({
									run: convertOf(s.id),
									owner,
									release: () => setReleasing({ id: s.id, name: s.name }),
								})
								return rel ? [rel] : []
							})(),
						])
					: []),
				...group('health', 'Health & restarts', ActivityIcon, l.health),
				...group('size', 'Memory, CPU & copies', CpuIcon, l.size),
				...group('visitors', 'Visitors', GlobeIcon, l.visitors),
				...danger,
			]
		}
		if (kind === 'database') {
			const dl = databaseLines({ w, p, s, refresh })
			// Memory & CPU, Stop and Protect (#1034), as drawn: Delete is hidden while protected.
			const control = {
				ws: w.id,
				app: p.name,
				admin,
				owner,
				refresh: () => refresh(w.id, s.id, env.id),
				askStop: stopDb.ask,
			}
			return [
				...group(
					'engine',
					'Engine & version',
					DatabaseIcon,
					(dl?.parts ?? []).map((l) => bare(s, l)),
				),
				...group('size', 'Memory & CPU', CpuIcon, sizeLines(s, control)),
				...(dl ? [reachGroup(s, dl)] : []),
				...backupGroup,
				...group(
					'danger',
					`Stop or protect ${s.name}`,
					TriangleAlertIcon,
					[...dangerLines(s, control), ...(s.protected !== false ? [] : [keepsData])],
					only,
				),
			]
		}
		return [
			...group('image', 'Image', BoxIcon, [
				{
					k: 'img',
					label: 'Runs',
					type: 'info',
					text: `${s.image}${s.tag ? `:${versionLabel(s.tag)}` : ''}`,
				},
			]),
			...backupGroup,
			...danger,
		]
	}
	/** Who reaches a database: the parts that use it, each one's user, and the tunnel. */
	const reachGroup = (s: Service, dl: DatabaseLines): SettingsSection => ({
		id: 'users',
		name: 'Who reaches it',
		icon: UsersIcon,
		custom: (
			<div className="grid gap-6">
				{dl.databases}
				{/* #837: one line per part, then each linked part's user, then from a computer (the v7 drawing reach837.js). */}
				<div>
					{dl.reach((l) => (
						<SettingLine key={l.k} l={bare(s, l)} />
					))}
					{dl.connect.map((l) => (
						<SettingLine key={l.k} l={bare(s, l)} />
					))}
				</div>
			</div>
		),
		bare: false,
	})

	// --- What is open -------------------------------------------------------
	// A part by its name or id; an old address that names a part's code (a link
	// from an alert) opens the app's Code & build, where the build now is.
	const chosen = part ? all.find((x) => x.name === part || x.id === part) : undefined
	const sel =
		chosen && !(sec === 'code' && partKindOf(chosen) === 'code' && !ownBuild(chosen, build, onGH))
			? chosen
			: undefined
	const shown = sel ? partSections(sel) : appSections
	// A part with its own build keeps its own Code & build and Deploy behaviour.
	const ownGroups = sel && ownBuild(sel, build, onGH) && (sec === 'code' || sec === 'deploys')
	const wanted = ownGroups ? sec : ((sel ? LEGACY.part : LEGACY.app)[sec ?? ''] ?? sec)
	const current = shown.some((x) => x.id === wanted) ? (wanted as string) : (shown[0]?.id ?? 'general')

	// The search and Changed only look at the app and every part, each hit named for whose it is.
	const named = (owner: Service | undefined, secs: SettingsSection[]) =>
		said(owner ? partKindOf(owner) : 'app', secs).map((x) => ({
			...x,
			id: `${owner?.id ?? 'app'}:${x.id}`,
			whose: owner?.name ?? p.name,
			lines: (x.lines ?? []).map((l) => (owner ? { ...l, scope: owner.name } : l)),
			href: sectionHref(x.id, owner),
		}))
	const everywhere = [...named(undefined, appSections), ...all.flatMap((s) => named(s, partSections(s)))]
	const parts = orderParts(
		env.services.map((x) => ({ id: x.id, name: x.name, runsCode: x.kind !== 'database' })),
	).flatMap((o) => {
		const x = env.services.find((y) => y.id === o.id)
		const read = all.find((y) => y.id === o.id)
		if (!x) return []
		const st = partState({ status: x.status } as MapPart)
		return [
			{
				id: x.id,
				name: x.name,
				href: `${base}/settings?${where0}part=${encodeURIComponent(x.name)}`,
				icon: read ? partGlyph(read) : ('box' as const),
				tone: st.tone,
				word: st.word,
				current: x.id === sel?.id,
			},
		]
	})
	// A part's lines are named for it, so a change says "Web · Start command".
	const sections = sel
		? shown.map((x) => ({ ...x, lines: (x.lines ?? []).map((l) => ({ ...l, scope: sel.name })) }))
		: shown

	// What these settings belong to, beside them (redesign/v10 context82).
	const partMap = sel && map.data?.parts.find((x) => x.id === sel.id)
	const address = frontPart(map.data?.parts ?? [])?.domains[0]
	const live = (deps.data ?? []).find(
		(d) => d.projectId === p.id && d.environmentId === env.id && d.status === 'succeeded',
	)
	const repo = build && fromGit(build, onGH) ? build.source?.git.fullName : undefined
	const aside = sel ? (
		<SettingsAside
			title={sel.name}
			icon={partGlyph(sel)}
			links={[
				...(partKindOf(sel) === 'database'
					? [
							{
								name: 'Look inside',
								value: 'Browse its data',
								href: `${base}/database?${where0}part=${encodeURIComponent(sel.name)}`,
								icon: 'database' as const,
							},
						]
					: []),
				{
					value: 'View logs',
					href: `${base}/logs?${where0}part=${encodeURIComponent(sel.name)}`,
					icon: 'logs',
				},
				{ name: 'App', value: p.name, href: `${base}/settings${envQ}`, icon: 'gear' },
			]}
		>
			<div className="grid gap-2 border-b border-line px-5.5 py-4.5 text-fine text-ink-3 max-page:px-4">
				<StateBadge tone={partState({ status: sel.status } as MapPart).tone}>
					{partState({ status: sel.status } as MapPart).word}
				</StateBadge>
				<p className="wrap-anywhere">{partWords(sel)}</p>
				{!!partMap?.memBytes && !!sel.settings.memoryBytes && (
					<p>
						{memWords(partMap.memBytes)} of {memWords(sel.settings.memoryBytes)} memory
					</p>
				)}
			</div>
		</SettingsAside>
	) : (
		<SettingsAside
			title="Environment"
			icon="layers"
			links={[
				{
					name: 'Server',
					value: env.serverName ?? 'Not chosen',
					href: env.serverName
						? `/${w.id}/servers/${encodeURIComponent(env.serverName)}`
						: `/${w.id}/servers`,
					icon: 'server',
				},
				// Until its parts are read, no address is said to be missing.
				...(map.data
					? [
							{
								name: 'Primary address',
								value: address ?? 'Private',
								href: `${base}/domains${envQ}`,
								icon: 'globe' as const,
							},
						]
					: []),
				...(build
					? [
							{
								name: repo ? 'Repository' : 'Image',
								value: repo ?? build.image,
								href: sectionHref('code'),
								icon: repo ? ('github' as const) : ('box' as const),
							},
						]
					: []),
				...(live
					? [
							{
								name: 'Live deployment',
								value: `${deployVersion(live)} · ${ago(live.createdAt)}`,
								href: `/${w.id}/deployments/${live.id}`,
								icon: 'rocket' as const,
							},
						]
					: []),
				...(backups.loading || backups.failed
					? []
					: [
							{
								name: 'Backups',
								value: kept.length
									? `${kept.length} ${kept.length === 1 ? 'part' : 'parts'} protected`
									: 'No plan yet',
								href: sectionHref('backups'),
								icon: 'database' as const,
							},
						]),
			]}
		/>
	)

	return (
		<>
			<SettingsPane
				of={
					sel
						? {
								title: `${sel.name} settings`,
								name: sel.name,
								heading: sel.name,
								own: { name: sel.name, sub: `One part of ${p.name}`, icon: partGlyph(sel) },
								back: of.back,
								up: { name: `All of ${p.name}`, href: `${base}/settings${envQ}` },
							}
						: of
				}
				sections={sections}
				current={sec ? current : undefined}
				hrefFor={(id) => sectionHref(id, sel)}
				parts={parts}
				everywhere={everywhere}
				switcher={switcher}
				notice={
					<>
						{copyNotice}
						{sel && (
							// Which of the two these settings are of: the app's look the same (#2196).
							<p className="mb-4 text-ui text-ink-2">
								These settings are for <b className="font-semibold text-ink">{sel.name}</b> only. For the
								whole app, open{' '}
								<Go href={`${base}/settings${envQ}`} className="font-medium text-brand hover:underline">
									App settings
								</Go>
								.
							</p>
						)}
						{failed.length > 0 && (
							<div className="mb-5">
								<FormError>{failed.join(' ')}</FormError>
							</div>
						)}
					</>
				}
				aside={aside}
				more={
					!sel && (
						<Panel
							match="paths"
							label="App parts"
							count={all.length}
							title={
								<>
									<Glyph name="layers" className="size-4.5 shrink-0 text-brand" />
									App parts
								</>
							}
							action={<Jump href={sectionHref('parts')}>Manage parts</Jump>}
						>
							<div className="border-t border-line">{partRows}</div>
						</Panel>
					)
				}
			/>
			<SidePanel
				open={!!sheet}
				onOpenChange={(o) => !o && setSheet(null)}
				icon="sliders"
				context="App settings"
				title={
					sheet?.kind === 'source'
						? `Where ${sheet.s.name} comes from`
						: `${(all.find((x) => x.id === sheet?.s.id) ?? sheet?.s)?.group?.name ?? sheet?.s.name}: deploy group`
				}
			>
				{sheet?.kind === 'source' && <SourceSection s={sheet.s} />}
				{sheet?.kind === 'group' && (
					<DeployBehaviour
						// A fresh panel when the part joins or leaves a group: its fields start from the group's saved values.
						key={`${sheet.s.id}:${all.find((x) => x.id === sheet.s.id)?.groupId ?? sheet.s.groupId ?? ''}`}
						// The part as it is now, not as it was when the panel opened, so what it says never goes stale.
						s={all.find((x) => x.id === sheet.s.id) ?? sheet.s}
						onClose={() => setSheet(null)}
					/>
				)}
			</SidePanel>
			{ci && (
				<CiDialog
					s={ci.s}
					token={ci.token}
					setToken={(t) => setCi(t === null ? null : { s: ci.s, token: t })}
				/>
			)}
			{stopDb.dialog}
			{stop.dialog}
			<Confirm
				open={!!deletingPart}
				onOpenChange={(o) => !o && setDeletingPart(null)}
				title={`Delete the part ${deletingPart?.name ?? 'you chose'}?`}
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
			<Confirm
				open={!!writableAgain}
				onOpenChange={(o) => !o && setWritableAgain(null)}
				title={`Is ${writableAgain?.name ?? 'it'} writable again?`}
				desc="Say so only when it runs and its apps can write to it. Stackstead stops trying to make it writable, and it can be made a managed database again. Activity keeps the record."
				action="It is writable again"
				destructive={false}
				onConfirm={async () => {
					if (!writableAgain) return
					await api(`${wsPath(w.id)}/services/${writableAgain.id}/convert/writable`, { method: 'POST' })
					await qc.invalidateQueries({ queryKey: ['convert-run', w.id, writableAgain.id] })
				}}
			/>
			<Confirm
				open={!!releasing}
				onOpenChange={(o) => !o && setReleasing(null)}
				title={`Ask the helper to let go of ${releasing?.name ?? 'it'}?`}
				desc="After an undone conversion, the helper keeps the old part stopped. This lets it go, so the part runs again if it is meant to run. Its apps are not started. Activity keeps the record."
				action="Let the helper start it"
				destructive={false}
				onConfirm={async () => {
					if (!releasing) return
					await api(`${wsPath(w.id)}/services/${releasing.id}/convert/release`, { method: 'POST' })
					await qc.invalidateQueries({ queryKey: ['convert-run', w.id, releasing.id] })
				}}
			/>
			{converting && (
				<ConvertDialog
					ws={w.id}
					part={converting}
					others={env.services.filter((x) => x.kind !== 'database')}
					open={!!converting}
					onOpenChange={(o) => !o && setConverting(null)}
				/>
			)}
			{admin && (
				<AddEnvironmentDialog ws={w.id} p={p} from={env} open={addingCopy} onOpenChange={setAddingCopy} />
			)}
			{previews.dialog}
			{dev && <NewServiceDialog envId={env.id} open={addingPart} onOpenChange={setAddingPart} />}
		</>
	)
}

/** A part's icon (the v7 drawing partIcon): a cache, a database, one that answers visitors, or one that works. */
function partGlyph(s: Service): GlyphName {
	if (partKindOf(s) === 'database') return /redis|valkey/i.test(s.image) ? 'zap' : 'database'
	return (s.settings.port ?? 0) > 0 ? 'globe' : 'cog'
}

/** What a part does, under its name in the list of the app's parts. */
const PART_WHAT: Record<PartKind, string> = {
	code: 'Runs its code',
	database: 'Keeps its data',
	data: 'Plain data',
}

/** What a part is, in a few words, for the list of the app's parts. */
function partWords(s: Service): string {
	const k = partKindOf(s)
	if (k === 'database') return 'Keeps its data'
	if (k === 'data') return 'Plain data'
	const mem = Math.round((s.settings.memoryBytes ?? 0) / MB)
	return mem ? `Runs its code · ${fmtMb(mem)}` : 'Runs its code'
}

/** Its published ports: a short count, with each as a note under the label (#1808). */
export function portsLine(ports: { host: number; container: number; proto?: string }[]): {
	text: string
	note?: string
} {
	if (ports.length === 0) return { text: 'None' }
	const each = ports.map((x) => `${x.host} → ${x.container}/${x.proto ?? 'tcp'}`).join(', ')
	return { text: ports.length === 1 ? '1 port' : `${ports.length} ports`, note: each }
}

/** Its volumes: a short count, with where each is kept as a note under the label (#1808). */
export function volumesLine(vols: { name: string; path: string; readOnly?: boolean }[]): {
	text: string
	note?: string
} {
	if (vols.length === 0) return { text: 'None' }
	const where = vols.map((x) => `${x.name} at ${x.path}${x.readOnly ? ' (read-only)' : ''}`).join(', ')
	return vols.length === 1
		? { text: '1 volume', note: where }
		: { text: `${vols.length} volumes`, note: where }
}

/** Bytes in use or allowed: "410 MB", "1.5 GB". */
const memWords = (bytes: number) => {
	const m = Math.round(bytes / MB)
	return m >= 1024 ? `${Math.round((m / 1024) * 10) / 10} GB` : `${m} MB`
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
						? 'For a GitHub or GitLab webhook: the deploy group’s webhook address'
						: 'For a GitHub or GitLab webhook: the webhook address'
				}
				value={`${origin}/hooks/deploy/${s.groupId ?? s.id}`}
			/>
			<p className="text-note text-ink-3">
				The webhook signs its deliveries with a webhook secret, made beside the token in Settings, API tokens:
				no token goes in the address. A published release, a pushed tag or a published image deploys its tag.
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
		<SidePanel
			open={token !== null}
			onOpenChange={(o) => !o && setToken(null)}
			icon="sliders"
			context="App settings"
			title={<>Deploy {s.name} from GitHub Actions</>}
		>
			{body}
		</SidePanel>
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
