// Home, v7 (redesign/v7/views/home7.js): the whole installation as a control
// system. The headline is the state; live figures and the traffic line; what
// needs you, each with its cause and where to fix it, beside what is happening
// now; where everything runs, each server a lane of app blocks; then the
// Stackstead way, backups and Stackstead itself. No number is made up: no data
// says so. A workspace whose first app has not deployed yet gets the first-run guide.
import { useQueries, useQuery } from '@tanstack/react-query'
import { ArrowRightIcon, CheckIcon, PlusIcon, ServerIcon, SparklesIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { type Alert, alertCountQuery, alertsQuery, type AlertFix as Fix } from '@/api/alerts'
import {
	type Project,
	projectsQuery,
	stagedQuery,
	type WorkspaceDeployment,
	workspaceDeploymentsQuery,
} from '@/api/apps'
import { coverageQuery, runsQuery } from '@/api/backups'
import { api } from '@/api/client'
import { type Overview, overviewQuery } from '@/api/overview'
import type { ActivityItem, Server } from '@/api/types'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { uptimeQuery } from '@/api/uptime'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { useMe } from '@/auth/session'
import { CHART_RANGES, ChartCard, ChartRow, compareWithBefore, meanOf } from '@/components/chart-card'
import { Dot } from '@/components/dot'
import { FactCell, FactsStrip } from '@/components/facts-strip'
import { appHue, hueStyle, Lane, type LaneApp } from '@/components/lane'
import { LineChart } from '@/components/line-chart'
import { Go } from '@/components/link'
import { StacksteadTile } from '@/components/mark'
import { Meter } from '@/components/meter'
import { ProblemStrip } from '@/components/problem-strip'
import { MORE, Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { buttonVariants } from '@/components/ui/button'
import { clock, day } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion, isUpdatingWords } from '@/lib/version'
import { AlertFix, fixOf } from '@/routes/alerts/alert-fix'
import { useAppKey } from '@/routes/apps/PartChoice'
import { STEP_LABEL, stepsQuery } from '@/routes/deployments/model'
import { attention, type Waiting } from '@/routes/home/attention'
import { FirstRun } from '@/routes/home/FirstRun'
import { serversQuery } from '@/routes/servers/queries'
import { notifyQuery } from '@/routes/settings/notify'
import { updateShare } from '@/shell/side-lists'
import { useCurrentWorkspace } from '@/workspace'

type Range = Overview['range']
const GB = 1024 ** 3
const fmtBytes = (b: number) => (b >= GB ? `${+(b / GB).toFixed(1)} GB` : `${Math.round(b / 1024 ** 2)} MB`)
const ASK = cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-brand')
/** "38 min ago", "3 h ago", "2 days ago". */
function ago(iso: string) {
	const m = Math.max(1, Math.round((Date.now() - Date.parse(iso)) / 60_000))
	if (m < 60) return `${m} min ago`
	if (m < 2880) return `${Math.round(m / 60)} h ago`
	return `${Math.round(m / 1440)} days ago`
}
const OUTLINE = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')

/** The headline: the state in a few words; never an all-clear before everything was read. */
export function headline(needs: number, unread: boolean, looking = false, apps = 0) {
	if (needs === 0 && looking) return 'Looking at everything…'
	if (needs === 0 && unread) return 'Running. Some of it could not be read.'
	if (needs === 0) return 'Everything is running. Nothing needs you.'
	const running = apps > 0 ? `${apps} ${apps === 1 ? 'app is' : 'apps are'} running.` : 'Running.'
	return `${running} ${needs === 1 ? 'One thing needs' : `${needs} things need`} you.`
}

/** The activity of the workspace, newest first. */
const recentActivity = (ws: string) => ({
	queryKey: ['activity', ws, 'home'],
	queryFn: () =>
		api<{ items: ActivityItem[] }>(`/api/v1/workspaces/${ws}/activity?limit=6`).then((r) => r.items),
	refetchInterval: 30_000,
})

/** One running deployment with its step. */
function Running({ ws, d }: { ws: string; d: WorkspaceDeployment }) {
	const steps = useQuery(stepsQuery(ws, d.id, true)).data ?? []
	const at = steps.findIndex((s) => s.state === 'running')
	const step = at >= 0 ? steps[at] : undefined
	const since = Date.parse(d.startedAt ?? d.createdAt)
	const [now, setNow] = useState(() => Date.now())
	useEffect(() => {
		const t = setInterval(() => setNow(Date.now()), 1000)
		return () => clearInterval(t)
	}, [])
	const secs = Math.max(0, Math.round((now - since) / 1000))
	return (
		<div className="mb-1 border-line border-b pt-3 pb-3.5">
			<Go
				href={`/${ws}/deployments/${d.id}`}
				className="flex items-baseline justify-between gap-3 hover:text-brand"
			>
				<span>
					<b className="font-semibold">{d.projectName}</b>{' '}
					<span className="text-ink-3">{isUpdatingWords(d.label) ?? `is deploying ${deployVersion(d)}`}</span>
				</span>
				<span className="shrink-0 text-note text-ink-3 tabular-nums">
					{secs >= 60 ? `${Math.floor(secs / 60)} min ${secs % 60} s` : `${secs} s`}
				</span>
			</Go>
			{steps.length > 0 && (
				<>
					<div className="mt-2.5 flex gap-1" aria-hidden="true">
						{steps.map((s, i) => (
							<i
								key={s.key}
								className={cn(
									'h-1 flex-1 rounded-full',
									i < at || s.state === 'succeeded'
										? 'bg-brand'
										: i === at
											? 'pulse-dot bg-brand'
											: 'bg-fill-2',
								)}
							/>
						))}
					</div>
					{step && (
						<p className="mt-1.5 text-note text-ink-3">
							{STEP_LABEL[step.key.split(':')[0]] ?? step.key}, step {at + 1} of {steps.length}
						</p>
					)}
				</>
			)}
		</div>
	)
}

/** A server's row: its name, its lane of app blocks, its meters. */
function Host({
	ws,
	s,
	apps,
	deploying,
	unread,
}: {
	ws: string
	s: Server
	apps: Overview['servers'][number]['apps']
	deploying: Set<string>
	/** Said in place of the lane when the overview could not be read, or is not read yet. */
	unread?: string
}) {
	const appKey = useAppKey()
	const laneApps: LaneApp[] = apps.map((a) => ({
		id: a.projectId,
		name: a.name,
		href: `/${ws}/apps/${appKey(a.projectId)}`,
		hue: appHue(a.name),
		parts: a.parts.map((p) => ({
			name: p.name,
			bytes: p.limitBytes || p.memBytes,
			data: p.kind === 'database',
			bad: p.status === 'failed' || p.status === 'crashed',
			live: deploying.has(p.serviceId),
		})),
	}))
	const used = s.latest?.memUsedBytes ?? 0
	const system = Math.max(0, used - apps.reduce((t, a) => t + a.parts.reduce((u, p) => u + p.memBytes, 0), 0))
	// Room for new apps, as the server page says it (#2050): measured, not the sum of the limits.
	const free = s.roomBytes ?? Math.max(0, s.memTotalBytes - used - Math.max(1024 ** 3, s.memTotalBytes / 10))
	const pct = (v: number, of: number) => (of > 0 ? (v / of) * 100 : 0)
	const online = s.status === 'online'
	return (
		<div className="grid gap-x-5.5 gap-y-2 border-line py-4 not-first:border-t md:flex md:items-start">
			<Go
				href={`/${ws}/servers/${s.name}`}
				className="flex min-w-0 items-center gap-2.5 md:w-42.5 md:shrink-0"
			>
				<Dot tone={online ? 'ok' : s.status === 'reconnecting' ? 'warn' : 'err'} />
				<span className="min-w-0 text-xs">
					<b className="block truncate leading-name font-semibold">{s.name}</b>
					<span className="block leading-normal text-ink-3">
						{s.cpuCount} vCPU, {fmtBytes(s.memTotalBytes)}
					</span>
				</span>
			</Go>
			<div className="min-w-0 flex-1">
				{unread ? (
					<p className="flex h-9.5 items-center rounded-xl bg-sunken px-3 text-note text-ink-3">{unread}</p>
				) : (
					<Lane totalBytes={s.memTotalBytes} systemBytes={system} apps={laneApps} />
				)}
				<p className="mt-2 flex flex-wrap gap-x-3.5 gap-y-0.75 text-note">
					{laneApps.map((a) => (
						<Go
							key={a.id}
							href={a.href}
							className="inline-flex items-center gap-1.5 text-ink-2 hover:text-brand"
						>
							{/* Its block's colour, so a block too narrow for its name is known (#1954). */}
							<i
								data-swatch
								aria-hidden
								className="lane-part size-2.5 shrink-0 rounded-xs"
								style={hueStyle(a.hue)}
							/>
							{a.parts.some((p) => p.bad) && <Dot tone="err" />}
							{a.parts.some((p) => p.live) && <Dot tone="run" />}
							{a.name} <span className="text-tag text-ink-3">{a.parts.length}</span>
						</Go>
					))}
					{!unread && laneApps.length === 0 && (
						<Go href={`/${ws}/new/app`} className="text-brand hover:underline">
							Empty. Add its first app
						</Go>
					)}
					{!unread && <span className="text-ink-3">{fmtBytes(free)} room left</span>}
				</p>
			</div>
			<div className="grid gap-1 text-note text-ink-3 md:w-37.5 md:shrink-0">
				{s.latest && online ? (
					(
						[
							['CPU', s.latest.cpuPct],
							['Memory', pct(s.latest.memUsedBytes, s.memTotalBytes)],
							['Disk', pct(s.latest.diskUsedBytes, s.diskTotalBytes)],
						] as const
					).map(([label, v]) => (
						<div key={label} className="flex items-center gap-1.5">
							<span className="w-11 shrink-0">{label}</span>
							<Meter pct={v} label={`${s.name} ${label}`} className="flex-1" />
							<b className="w-9.5 text-right font-medium text-ink tabular-nums">{Math.round(v)}%</b>
						</div>
					))
				) : (
					<span>{s.statusSentence}</span>
				)}
			</div>
		</div>
	)
}

/** The control server's line in Where everything runs (v6 home.js): Stackstead itself, on its own machine. */
function ControlHost({ ws }: { ws: string }) {
	const info = useQuery(controlInfoQuery)
	const admin = !!useMe().data?.user.instanceAdmin
	if (!info.data) return null
	const look = 'flex min-w-0 items-center gap-2.5 md:w-42.5 md:shrink-0'
	const name = (
		<>
			<StacksteadTile />
			<span className="min-w-0 text-xs">
				<b className="block truncate leading-name font-semibold">{info.data.name}</b>
				<span className="block leading-normal text-ink-3">Runs Stackstead</span>
			</span>
		</>
	)
	return (
		<div className="grid gap-x-5.5 gap-y-2 py-4 md:flex md:items-start">
			{/* The control server's page is for instance admins (#1742): to anyone else, its name alone. */}
			{admin ? (
				<Go href={`/${ws}/control`} className={look}>
					{name}
				</Go>
			) : (
				<div className={look}>{name}</div>
			)}
			<div className="min-w-0 flex-1">
				<div className="h-3.5 rounded-md bg-fill p-0.5" aria-hidden="true">
					<span className="block h-full w-1/3 rounded-sm bg-fill-2" />
				</div>
				<p className="mt-2 text-note text-ink-3">
					Stackstead {info.data.running}, its database, the dashboard
				</p>
			</div>
			<div className="md:w-37.5 md:shrink-0" />
		</div>
	)
}

/** The workspace's Home. */
export function HomePage() {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const [range, setRange] = useState<Range>('1h')
	const admin = !!useMe().data?.user.instanceAdmin
	const servers = useQuery(serversQuery(w.id))
	const projects = useQuery(projectsQuery(w.id))
	const recent = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const coverage = useQuery(coverageQuery(w.id))
	const open = useQuery(alertsQuery(w.id))
	const count = useQuery(alertCountQuery(w.id))
	const overview = useQuery(overviewQuery(w.id, range, range === '7d' ? 'week' : 'day'))
	const activity = useQuery(recentActivity(w.id))
	const uptime = useQuery(uptimeQuery(w.id))
	const runs = useQuery(runsQuery(w.id, { limit: 300 }))
	const updates = useQuery({
		...updatesQuery,
		enabled: admin,
		// While an update runs the fact follows it, as the sidebar does.
		refetchInterval: (q) => (q.state.data?.progress?.step ? 3000 : false),
	})
	const updatingShare = admin ? updateShare(updates.data?.progress) : undefined
	const notify = useQuery(notifyQuery(w.id))
	const list: Project[] = projects.data ?? []
	const notes = useQueries({
		queries: list.map((p) => ({
			queryKey: ['projects', w.id, p.id, 'notes'],
			queryFn: () =>
				api<{ notes: { kind: 'todo' | 'exception'; text: string; doneAt: string | null }[] }>(
					`/api/v1/workspaces/${w.id}/projects/${p.id}/notes`,
				).then((r) => r.notes),
		})),
	})
	const envs = list.flatMap((p) =>
		p.environments.map((e) => ({ env: e, where: `${p.name} · ${e.name}`, projectId: p.id })),
	)
	const staged = useQueries({ queries: envs.map((e) => stagedQuery(w.id, e.env.id)) })
	const waiting: Waiting[] = envs.map((e, i) => ({
		envId: e.env.id,
		where: e.where,
		projectId: e.projectId,
		count: staged[i]?.data?.length ?? 0,
	}))
	const deps = recent.data ?? []
	const items = attention(
		servers.data ?? [],
		deps,
		waiting,
		coverage.data ?? [],
		open.data ?? [],
		count.data,
		notify.data?.outage.nobody ? notify.data.outage.sentence : undefined,
	)
	const unread = [
		servers.isError && 'the servers',
		recent.isError && 'the deployments',
		projects.isError && 'the apps',
		staged.some((s) => s.isError) && 'the changes waiting',
		coverage.isError && 'the backups',
		open.isError && 'the alerts',
		overview.isError && 'the traffic and memory',
	].filter((x): x is string => !!x)
	const looking =
		servers.isPending ||
		recent.isPending ||
		projects.isPending ||
		open.isPending ||
		staged.some((s) => s.isPending)
	const running = deps.filter((d) => d.status === 'running')
	const deploying = new Set(running.flatMap((d) => d.serviceIds))
	const parts = list.reduce((t, p) => t + p.environments.reduce((u, e) => u + e.services.length, 0), 0)
	const ov = overview.data
	const lm = ov?.lastMinute
	const certFact = certificatesFact(ov?.certificates, w.id)
	const hasTraffic = !!ov && ov.traffic.requests.some((v) => v != null)
	const noTraffic = overview.isError ? 'Could not be read' : ov ? 'No traffic yet' : 'Looking…'

	// The first-run guide (#414, #1801): until an app has been deployed. Any deploy ends it, even a
	// failed one: its failure is what needs you, and the main Home says so. The deploys are read
	// before the guide replaces the main Home, so a normal workspace never flashes it.
	const hasProject = list.length > 0
	const ofApps = deps.filter((d) => list.some((p) => p.id === d.projectId))
	const deployed = hasProject && ofApps.some((d) => d.status === 'succeeded')
	if (projects.isSuccess && (!hasProject || (recent.isSuccess && ofApps.length === 0))) {
		return (
			<FirstRun
				ws={w.id}
				role={w.role}
				servers={servers.isError ? 'error' : servers.isSuccess ? 'ready' : 'loading'}
				hasServer={(servers.data?.length ?? 0) > 0}
				hasProject={hasProject}
				hasDeploy={deployed}
				appHref={hasProject ? `/${w.id}/apps/${list[0].id}` : undefined}
			/>
		)
	}

	// Up, last 30 days: the mean of the checked days across every address.
	const days = (uptime.data ?? []).flatMap((c) => c.days.slice(-30).filter((d) => d.upShare != null))
	const up = days.length ? (days.reduce((t, d) => t + (d.upShare ?? 0), 0) / days.length) * 100 : null
	const worst = (uptime.data ?? [])
		.flatMap((c) => c.days.slice(-30).map((d) => ({ c, d })))
		.filter((x) => x.d.upShare != null && x.d.upShare < 1)
		.sort((a, b) => b.d.day.localeCompare(a.d.day))[0]

	// The Stackstead way: apps with no open To do and no exception.
	// Only notes that were read count; an app not read yet follows nothing.
	const notesUnread = notes.some((q) => q.isError)
	const notesRead = notes.length > 0 && notes.every((q) => q.isSuccess)
	const open_ = notes.map((q) => (q.data ?? []).filter((n) => !n.doneAt))
	const following = notes.filter((q, i) => q.isSuccess && open_[i].length === 0).length
	const todoLeft = open_.reduce((t, ns) => t + ns.filter((n) => n.kind === 'todo').length, 0)
	const exceptions = list.flatMap(
		(p, i) => open_[i]?.filter((n) => n.kind === 'exception').map((n) => ({ p, n })) ?? [],
	)

	// Backups: what the last 24 hours did.
	// "Last night" is the last 24 hours, whatever time it is now and wherever the viewer is.
	const lastDay = (runs.data ?? []).filter((r) => Date.now() - Date.parse(r.queuedAt) < 86_400_000)
	const backedUp = (coverage.data ?? []).filter((c) => c.kind !== 'platform')

	// The charts: the period's requests a minute, the share that failed and the median answer
	// time, each against the same hours a day (a week on the 7 day range) earlier.
	const perMinute = ov ? ov.stepSeconds / 60 : 1
	const per = (v: (number | null)[] | undefined) => v?.map((x) => (x == null ? null : x / perMinute))
	const req = per(ov?.traffic.requests)
	const reqBefore = per(ov?.before?.requests)
	const share = (f: (number | null)[] | undefined, all: (number | null)[] | undefined) => {
		const n = (all ?? []).reduce<number>((t, v) => t + (v ?? 0), 0)
		return n > 0 ? ((f ?? []).reduce<number>((t, v) => t + (v ?? 0), 0) / n) * 100 : undefined
	}
	const failedNow = share(ov?.traffic.r5xx, ov?.traffic.requests)
	const failedBefore = share(ov?.before?.r5xx, ov?.before?.requests)
	const failing = failedNow != null && failedNow >= 1
	const failedLine = (ov?.traffic.requests ?? []).map((n, i) => {
		const f = ov?.traffic.r5xx[i]
		return n == null || f == null || n === 0 ? null : (f / n) * 100
	})
	const when = range === '7d' ? 'last week' : 'yesterday'
	const none = hasTraffic ? undefined : { text: noTraffic }
	const upDays = new Map<string, number[]>()
	for (const c of uptime.data ?? [])
		for (const d of c.days.slice(-30))
			if (d.upShare != null) upDays.set(d.day, [...(upDays.get(d.day) ?? []), d.upShare * 100])
	const upLine = [...upDays.entries()]
		.sort(([a], [b]) => a.localeCompare(b))
		.map(([, v]) => v.reduce((t, x) => t + x, 0) / v.length)

	const lastBackup = (runs.data ?? [])
		.filter((r) => r.status === 'succeeded' && r.finishedAt)
		.map((r) => r.finishedAt as string)
		.sort()
		.at(-1)
	const backupFact =
		runs.isError || coverage.isError
			? {
					value: 'Could not be read',
					note: (
						<Go href={`/${w.id}/backups`} className="text-brand">
							Backups
						</Go>
					),
				}
			: coverage.isSuccess && backedUp.length === 0
				? {
						value: 'Not set up yet',
						note: (
							<>
								No backups are set up yet ·{' '}
								<Go href={`/${w.id}/backups`} className="text-brand">
									Backups
								</Go>
							</>
						),
					}
				: lastDay.some((r) => r.status === 'failed')
					? {
							value: 'Something failed',
							note: (
								<>
									In the last 24 hours ·{' '}
									<Go href={`/${w.id}/backups`} className="text-brand">
										Backups
									</Go>
								</>
							),
						}
					: lastDay.some((r) => r.status === 'succeeded')
						? {
								value: 'Every night finished',
								note: (
									<>
										Last {lastBackup ? clock(lastBackup) : ''} ·{' '}
										<Go href={`/${w.id}/backups`} className="text-brand">
											Backups
										</Go>
									</>
								),
							}
						: lastDay.length
							? {
									value: 'Backing up now',
									note: (
										<Go href={`/${w.id}/backups`} className="text-brand">
											Backups
										</Go>
									),
								}
							: {
									value: 'Nothing backed up in the last 24 hours',
									note: (
										<Go href={`/${w.id}/backups`} className="text-brand">
											Backups
										</Go>
									),
								}

	// What an open alert can fix in place, for the people who may apply it (#850).
	const fixes = new Map<string, Fix>()
	for (const i of items) {
		const f = i.alert ? fixOf(i.alert, w.role) : null
		if (f) fixes.set(i.key, f)
	}
	const servers_ = servers.data ?? []
	const sentence = headline(items.length, unread.length > 0, looking && !items.length, list.length)
	const [first, ...restOf] = sentence.split('. ')
	const say = restOf.length ? [`${first}.`, restOf.join('. ')] : [sentence, '']

	return (
		<div className="@container mt-1.5 grid gap-8.5">
			<header className="grid gap-1">
				<h1 className="text-say font-semibold tracking-say">
					{say[0]} {say[1] && <span className="font-medium text-ink-2">{say[1]}</span>}
				</h1>
				<p className="mt-1.5 text-ink-2">
					Their {parts} {parts === 1 ? 'part' : 'parts'} on {servers_.length}{' '}
					{servers_.length === 1 ? 'server' : 'servers'}
					{hasTraffic && lm ? (
						<>
							{' '}
							answered <b className="font-semibold tabular-nums">{lm.requests.toLocaleString('en-US')}</b>{' '}
							requests in the last minute.
						</>
					) : (
						'.'
					)}
				</p>
			</header>

			{(items.length > 0 ||
				unread.length > 0 ||
				(ov &&
					servers_.some(
						(s) => s.status === 'online' && !(ov.servers.find((x) => x.id === s.id)?.apps.length ?? 0),
					))) && (
				<div className="grid gap-2.5">
					{unread.length > 0 && (
						<p className="text-ui text-warn-ink">
							What needs you could not all be read: {unread.join(', ')} did not answer, so something may be
							missing.
						</p>
					)}
					{items.slice(0, 6).map((i) => (
						<ProblemStrip key={i.key} tone={i.tone === 'err' ? 'err' : 'warn'} title={i.title} cause={i.body}>
							{fixes.get(i.key) ? (
								<AlertFix ws={w.id} alert={i.alert as Alert} fix={fixes.get(i.key) as Fix} />
							) : (
								<Go href={i.to ?? `/${w.id}${i.href}`} className={OUTLINE}>
									{i.action}
								</Go>
							)}
							{i.about && assistant && (
								<button
									type="button"
									className={ASK}
									onClick={() =>
										i.about && assistant.shortcut({ label: i.title, context: i.about }, `Why: ${i.title}?`)
									}
								>
									<SparklesIcon className="size-3.5" aria-hidden="true" />
									Ask why
								</button>
							)}
						</ProblemStrip>
					))}
					{ov &&
						servers_
							.filter(
								(s) => s.status === 'online' && !(ov.servers.find((x) => x.id === s.id)?.apps.length ?? 0),
							)
							.map((s) => (
								<div
									key={`empty-${s.id}`}
									className="flex flex-wrap items-center gap-2.5 rounded-note bg-side px-3.5 py-2.5 text-ui"
								>
									<ServerIcon className="size-3.75 flex-none text-ink-3" aria-hidden="true" />
									<p className="min-w-0 flex-1 basis-90">
										<b className="font-semibold">
											{s.name} joined {ago(s.createdAt)} and has nothing on it
										</b>
										<span className="text-ink-3">
											{' '}
											· {s.cpuCount} vCPU and {fmtBytes(s.memTotalBytes)}: room for a small app.
										</span>
									</p>
									<Go href={`/${w.id}/new/app`} className={OUTLINE}>
										<PlusIcon aria-hidden="true" />
										Add its first app
									</Go>
								</div>
							))}
				</div>
			)}

			<section aria-label="How everything is doing" className="min-w-0">
				<div className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
					<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">
						How everything is doing
					</h2>
					<Seg
						label="Time range"
						value={range}
						options={CHART_RANGES}
						onChange={(r) => (r === '1h' || r === '24h' || r === '7d') && setRange(r)}
						small
					/>
				</div>
				<ChartRow>
					<ChartCard
						label="Requests a minute, every app"
						value={hasTraffic && lm ? lm.requests.toLocaleString('en-US') : '—'}
						compare={
							none ?? compareWithBefore({ now: meanOf(req), before: meanOf(reqBefore), kind: 'count', when })
						}
						chart={
							hasTraffic &&
							req && (
								<LineChart
									name={`Requests a minute, ${CHART_RANGES.find((r) => r[0] === range)?.[1]}`}
									values={req}
									height={64}
								/>
							)
						}
					/>
					<ChartCard
						label="Failed"
						value={hasTraffic && lm ? String(lm.failedPct) : '—'}
						unit={hasTraffic ? '%' : undefined}
						bad={failing}
						compare={none ?? compareWithBefore({ now: failedNow, before: failedBefore, kind: 'pct', when })}
						chart={
							hasTraffic && (
								<LineChart
									name="Share of answers that failed"
									values={failedLine}
									height={64}
									tone={failing ? 'bad' : 'quiet'}
								/>
							)
						}
					/>
					<ChartCard
						label="Half answer within"
						value={lm?.p50Ms != null ? String(lm.p50Ms) : '—'}
						unit={lm?.p50Ms != null ? 'ms' : undefined}
						compare={
							none ??
							compareWithBefore({
								now: meanOf(ov?.traffic.p50Ms),
								before: meanOf(ov?.before?.p50Ms),
								kind: 'ms',
								when,
							})
						}
						chart={
							hasTraffic &&
							ov && (
								<LineChart
									name="Half of the answers within, in ms"
									values={ov.traffic.p50Ms}
									height={64}
									tone="quiet"
								/>
							)
						}
					/>
					<ChartCard
						label="Up, last 30 days"
						value={up == null ? '—' : up >= 99.995 ? '100' : up.toFixed(2)}
						unit={up == null ? undefined : '%'}
						compare={{
							text:
								up == null
									? 'No address is checked yet'
									: worst
										? `${worst.c.address}, ${day(new Date(worst.d.day).toISOString())}`
										: 'Not once down',
						}}
						chart={
							upLine.length > 1 && (
								<LineChart
									name="Share of time up, per day"
									values={upLine}
									height={64}
									tone="quiet"
									max={100.4}
								/>
							)
						}
					/>
				</ChartRow>
			</section>

			<div className="grid grid-cols-1 gap-x-12 gap-y-9 @split:grid-cols-map">
				<Section
					title="Where everything runs"
					count={`${servers_.length + 1} servers`}
					hint="Each server, with one block per app sized by its parts' memory limits (or what they use, when no limit is set). The stripes inside a block are its parts; databases are darker. Click a block to open the app."
					action={
						w.role === 'owner' || w.role === 'admin' ? (
							<Go
								href={`/${w.id}/new/server`}
								className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}
							>
								<PlusIcon className="size-3.5" aria-hidden="true" />
								Add a server
							</Go>
						) : undefined
					}
				>
					{servers.isError && (
						<p className="text-ink-2">The servers could not be read. {servers.error.message}</p>
					)}
					<ControlHost ws={w.id} />
					{servers_.map((s) => (
						<Host
							key={s.id}
							ws={w.id}
							s={s}
							apps={ov?.servers.find((x) => x.id === s.id)?.apps ?? []}
							deploying={deploying}
							unread={overview.isError ? 'What runs here could not be read.' : !ov ? 'Looking…' : undefined}
						/>
					))}
				</Section>
				<Section
					title="Now"
					action={
						<Go href={`/${w.id}/activity`} className={MORE}>
							All activity
							<ArrowRightIcon className="size-3.5" aria-hidden="true" />
						</Go>
					}
				>
					{running.map((d) => (
						<Running key={d.id} ws={w.id} d={d} />
					))}
					<ol className="relative m-0 mt-1.5 list-none p-0 before:absolute before:top-3 before:bottom-3 before:left-2.25 before:w-px before:bg-line">
						{(activity.data ?? []).slice(0, 7).map((e) => (
							<li key={e.id} className="relative grid grid-cols-moment items-start gap-3 py-2.25">
								<span className="relative grid size-5 place-items-center rounded-full bg-surface">
									<CheckIcon className="size-3.5 text-ink-3" aria-hidden="true" />
								</span>
								<Go href={`/${w.id}/activity`} className="group grid min-w-0">
									<b className="truncate font-medium group-hover:underline group-hover:underline-offset-3">
										{e.summary}
									</b>
									<span className="text-note text-ink-3">{e.actorLabel}</span>
								</Go>
								<time dateTime={e.at} className="pt-px text-note whitespace-nowrap text-ink-3">
									{clock(e.at)}
								</time>
							</li>
						))}
					</ol>
					{activity.data?.length === 0 && running.length === 0 && (
						<p className="text-ink-2">Nothing has happened yet.</p>
					)}
				</Section>
			</div>

			<section>
				<h2 className="mb-3 flex items-center gap-1.75 text-h2 font-semibold tracking-h2">And the rest</h2>
				<FactsStrip label="And the rest">
					<FactCell label="Backups" value={backupFact.value} note={backupFact.note} />
					<FactCell
						label="The Stackstead way"
						value={
							notesUnread
								? 'Could not be read'
								: notesRead
									? `${following} of ${list.length} apps follow it`
									: 'Looking…'
						}
						note={
							notesRead
								? `${todoLeft} To do left${exceptions.length ? `, ${exceptions.length} ${exceptions.length === 1 ? 'exception' : 'exceptions'}` : ''}`
								: notesUnread
									? 'The apps’ notes could not be read.'
									: undefined
						}
					/>
					{admin && updates.data && (
						<FactCell
							label="Stackstead"
							value={updates.data.running}
							note={
								updatingShare !== undefined ? (
									`Updating, ${updatingShare}%`
								) : updates.data.offer ? (
									<>
										{updates.data.offer.version} is ready ·{' '}
										<Go href={`/${w.id}/control/settings?sec=updates`} className="text-brand">
											Update now
										</Go>
									</>
								) : (
									'Up to date'
								)
							}
						/>
					)}
					{certFact && <FactCell label="Certificates" value={certFact.value} note={certFact.note} />}
					<FactCell
						label="Apps and parts"
						value={`${list.length} ${list.length === 1 ? 'app' : 'apps'}, ${parts} ${parts === 1 ? 'part' : 'parts'}`}
						note={
							<>
								On {servers_.length} {servers_.length === 1 ? 'server' : 'servers'} ·{' '}
								<Go href={`/${w.id}/apps`} className="text-brand">
									Apps
								</Go>
							</>
						}
					/>
				</FactsStrip>
			</section>

			<p className="text-tag text-ink-3">
				Times are in your time zone, {Intl.DateTimeFormat().resolvedOptions().timeZone}.
			</p>
		</div>
	)
}

/**
 * Home's Certificates cell (redesign/v7 home7): "All valid", and when the next one renews by itself.
 * Left out when no certificate is known, rather than say they are fine.
 */
function certificatesFact(c: Overview['certificates'], ws: string, now = Date.now()) {
	if (!c || c.count === 0) return null
	if (c.notValid > 0) {
		return {
			value: `${c.notValid} of ${c.count} not valid`,
			note: (
				<Go href={`/${ws}/addresses`} className="text-brand">
					Addresses
				</Go>
			),
		}
	}
	const days = c.nextRenewAt
		? Math.max(0, Math.ceil((new Date(c.nextRenewAt).getTime() - now) / 86_400_000))
		: null
	const when =
		days === null
			? ''
			: days === 0
				? 'Next renews today, by itself'
				: `Next renews in ${days} ${days === 1 ? 'day' : 'days'}, by itself`
	return { value: 'All valid', note: when || undefined }
}
