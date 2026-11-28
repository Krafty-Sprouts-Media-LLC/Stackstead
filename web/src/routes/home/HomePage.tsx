// Home, v6 (redesign/v6/views/home.js): the whole installation as a control
// system. The headline is the state; live figures and the traffic line; what
// needs you, each with its cause and where to fix it, beside what is happening
// now; where everything runs, each server a lane of app blocks; then the
// Stackstead way, backups and Stackstead itself. No number is made up: no data
// says so. A workspace with no app yet gets the first-run guide.
import { useQueries, useQuery } from '@tanstack/react-query'
import {
	ArrowRightIcon,
	CircleCheckIcon,
	FlagIcon,
	PlusIcon,
	SparklesIcon,
	TriangleAlertIcon,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { alertCountQuery, alertsQuery } from '@/api/alerts'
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
import { Dot } from '@/components/dot'
import { Figures } from '@/components/figures'
import { appHue, Lane, type LaneApp } from '@/components/lane'
import { LineChart } from '@/components/line-chart'
import { Go } from '@/components/link'
import { Meter } from '@/components/meter'
import { Problem } from '@/components/problem'
import { MORE, Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { useAppKey } from '@/routes/apps/PartChoice'
import { STEP_LABEL, stepsQuery } from '@/routes/deployments/model'
import { attention, type Waiting } from '@/routes/home/attention'
import { FirstRun } from '@/routes/home/FirstRun'
import { serversQuery } from '@/routes/servers/queries'
import { notifyQuery } from '@/routes/settings/notify'
import { useCurrentWorkspace } from '@/workspace'

type Range = Overview['range']
const RANGES: [Range, string][] = [
	['1h', 'Live'],
	['24h', '24 hours'],
	['7d', '7 days'],
]
const AXIS: Record<Range, [string, string, string]> = {
	'1h': ['1 h ago', '30 min', 'now'],
	'24h': ['24 h ago', '12 h', 'now'],
	'7d': ['7 days ago', '3 days', 'now'],
}
const GB = 1024 ** 3
const fmtBytes = (b: number) => (b >= GB ? `${+(b / GB).toFixed(1)} GB` : `${Math.round(b / 1024 ** 2)} MB`)
const clock = (iso: string) =>
	new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false })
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
export function headline(needs: number, unread: boolean, looking = false) {
	if (needs === 0 && looking) return 'Looking at everything…'
	if (needs === 0 && unread) return 'Running. Some of it could not be read.'
	if (needs === 0) return 'Everything is running.'
	return `Running. ${needs === 1 ? 'One thing needs' : `${needs} things need`} you.`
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
		<div className="border-line border-b pb-3.5">
			<Go
				href={`/${ws}/deployments/${d.id}`}
				className="flex items-baseline justify-between gap-3 hover:text-brand"
			>
				<span>
					<b className="font-semibold">{d.projectName}</b>{' '}
					<span className="text-ink-3">is deploying {d.commit.slice(0, 7) || d.tag}</span>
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
	const set = laneApps.reduce((t, a) => t + a.parts.reduce((u, p) => u + p.bytes, 0), 0)
	const used = s.latest?.memUsedBytes ?? 0
	const system = Math.max(0, used - apps.reduce((t, a) => t + a.parts.reduce((u, p) => u + p.memBytes, 0), 0))
	const free = Math.max(0, s.memTotalBytes - set - system)
	const pct = (v: number, of: number) => (of > 0 ? (v / of) * 100 : 0)
	const online = s.status === 'online'
	return (
		<div className="grid gap-x-5.5 gap-y-2 border-line py-4 not-first:border-t md:flex md:items-start">
			<Go
				href={`/${ws}/servers/${s.name}`}
				className="flex min-w-0 items-center gap-2.5 md:w-42.5 md:shrink-0"
			>
				<Dot tone={online ? 'ok' : 'err'} />
				<span className="min-w-0">
					<b className="block truncate leading-tight font-semibold">{s.name}</b>
					<span className="block text-xs text-ink-3">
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
					{!unread && <span className="text-ink-3">{fmtBytes(free)} free</span>}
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
	if (!info.data) return null
	return (
		<div className="grid gap-x-5.5 gap-y-2 py-4 md:flex md:items-start">
			<Go href={`/${ws}/control`} className="flex min-w-0 items-center gap-2.5 md:w-42.5 md:shrink-0">
				<span
					className="grid size-6.5 shrink-0 place-items-center rounded-lg bg-ink text-bg"
					aria-hidden="true"
				>
					<svg
						viewBox="0 0 24 24"
						aria-hidden="true"
						className="size-3.75"
						fill="none"
						stroke="currentColor"
						strokeWidth="2.2"
						strokeLinecap="round"
					>
						<path d="M5 7.5h14" />
						<path d="M5 12h14" opacity=".72" />
						<path d="M5 16.5h8" opacity=".45" />
						<circle cx="18" cy="16.5" r="1.6" fill="currentColor" stroke="none" />
					</svg>
				</span>
				<span className="min-w-0">
					<b className="block truncate leading-tight font-semibold">{info.data.name}</b>
					<span className="block text-xs text-ink-3">Runs Stackstead</span>
				</span>
			</Go>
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

/** A ring for "n of m". */
function Ring({ n, of }: { n: number; of: number }) {
	const r = 22
	const c = 2 * Math.PI * r
	return (
		<svg viewBox="0 0 54 54" className="size-13.5 shrink-0 -rotate-90" aria-hidden="true">
			<circle cx="27" cy="27" r={r} className="fill-none stroke-fill-2" strokeWidth={6} />
			<circle
				cx="27"
				cy="27"
				r={r}
				className="fill-none stroke-ok transition-all duration-500"
				strokeWidth={6}
				strokeLinecap="round"
				strokeDasharray={c}
				strokeDashoffset={c * (1 - n / Math.max(1, of))}
			/>
		</svg>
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
	const overview = useQuery(overviewQuery(w.id, range))
	const activity = useQuery(recentActivity(w.id))
	const uptime = useQuery(uptimeQuery(w.id))
	const runs = useQuery(runsQuery(w.id, { limit: 300 }))
	const updates = useQuery({ ...updatesQuery, enabled: admin })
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
	const hasTraffic = !!ov && ov.traffic.requests.some((v) => v != null)
	const noTraffic = overview.isError ? 'Could not be read' : ov ? 'No traffic yet' : 'Looking…'

	// The first-run guide: no app yet (#414), and alone while there is no server either.
	if (projects.data?.length === 0) {
		const noServer = servers.data?.length === 0
		return (
			<div className="mx-auto grid max-w-270 gap-10 py-3">
				<h1 className="text-title font-semibold tracking-tight">Welcome to Stackstead</h1>
				<FirstRun
					ws={w.id}
					role={w.role}
					hasServer={!noServer}
					hasProject={false}
					hasDeploy={deps.length > 0}
				/>
			</div>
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

	// Backups: the last 14 nights, each all finished, something failed, or none.
	const nights = Array.from({ length: 14 }, (_, i) => {
		const d = new Date()
		d.setDate(d.getDate() - (13 - i))
		const day = d.toDateString()
		const those = (runs.data ?? []).filter((r) => new Date(r.queuedAt).toDateString() === day)
		const tone =
			those.length === 0
				? 'none'
				: those.some((r) => r.status === 'failed')
					? 'bad'
					: those.some((r) => r.status === 'running' || r.status === 'queued')
						? 'run'
						: 'ok'
		return { day, tone }
	})
	// "Last night" is the last 24 hours, whatever time it is now and wherever the viewer is.
	const lastDay = (runs.data ?? []).filter((r) => Date.now() - Date.parse(r.queuedAt) < 86_400_000)
	const backedUp = (coverage.data ?? []).filter((c) => c.kind !== 'platform')

	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-end justify-between gap-4">
				<div>
					<h1 className="flex items-center gap-3 text-title-s font-semibold md:text-title tracking-tight">
						{looking && !items.length ? null : items.length || unread.length ? (
							<TriangleAlertIcon className="size-6 text-warn" aria-hidden="true" />
						) : (
							<CircleCheckIcon className="size-6 text-ok" aria-hidden="true" />
						)}
						{headline(items.length, unread.length > 0, looking)}
					</h1>
					<p className="mt-1.5 text-ink-2">
						{list.length} {list.length === 1 ? 'app' : 'apps'} with {parts} {parts === 1 ? 'part' : 'parts'}{' '}
						on {servers.data?.length ?? 0} {servers.data?.length === 1 ? 'server' : 'servers'}
						{hasTraffic && lm ? (
							<>
								{' '}
								answered <b className="tabular-nums">{lm.requests.toLocaleString('en-US')}</b> requests in the
								last minute.
							</>
						) : (
							'.'
						)}
					</p>
				</div>
				<Seg label="Time range" value={range} options={RANGES} onChange={setRange} />
			</header>

			<section aria-label="Figures" className="mt-7">
				<Figures
					items={[
						{
							label: 'Requests, last minute',
							live: hasTraffic,
							value: hasTraffic && lm ? lm.requests.toLocaleString('en-US') : '—',
							note: hasTraffic ? 'Across every app' : noTraffic,
						},
						{
							label: 'Failed',
							hint: 'Answers of 500 and above, across every app.',
							value: hasTraffic && lm ? String(lm.failedPct) : '—',
							unit: hasTraffic ? '%' : undefined,
							note: hasTraffic ? 'Of the last minute’s requests' : noTraffic,
						},
						{
							label: 'Half answer within',
							hint: 'The median time to answer, across every app.',
							value: lm?.p50Ms != null ? String(lm.p50Ms) : '—',
							unit: lm?.p50Ms != null ? 'ms' : undefined,
							note: hasTraffic ? 'Across every app' : noTraffic,
						},
						{
							label: 'Up, last 30 days',
							value: up == null ? '—' : up >= 99.995 ? '100' : up.toFixed(2),
							unit: up == null ? undefined : '%',
							note:
								up == null
									? 'No address is checked yet'
									: worst
										? `${worst.c.address}, ${new Date(worst.d.day).toLocaleDateString([], { day: 'numeric', month: 'short' })}`
										: 'Not once down',
						},
					]}
				/>
				{hasTraffic && ov && (
					<LineChart
						className="mt-4.5"
						name={`Requests a minute, ${RANGES.find((r) => r[0] === range)?.[1]}`}
						values={ov.traffic.requests.map((v) => (v == null ? null : v / (ov.stepSeconds / 60)))}
						axis={AXIS[range]}
					/>
				)}
			</section>

			<div className="mt-11 grid gap-12 lg:flex">
				<Section title="For you" count={items.length} className="lg:flex-1">
					{unread.length > 0 && (
						<p className="mb-2 text-ui text-warn-ink">
							What needs you could not all be read: {unread.join(', ')} did not answer, so something may be
							missing.
						</p>
					)}
					{items.length === 0 && unread.length === 0 && !looking && (
						<p className="text-ink-2">
							Nothing needs you. Servers report, the latest deploys went live, and nothing waits to deploy.
						</p>
					)}
					{items.slice(0, 6).map((i) => (
						<Problem key={i.key} tone={i.tone === 'err' ? 'err' : 'warn'} title={i.title} cause={i.body}>
							<Go href={`/${w.id}${i.href}`} className={OUTLINE}>
								{i.action}
							</Go>
							{i.soon && (
								<span className="inline-flex items-center gap-2">
									<Button variant="outline" size="sm" disabled>
										{i.soon}
									</Button>
									<Tag>Coming soon</Tag>
								</span>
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
						</Problem>
					))}
					{ov &&
						(servers.data ?? [])
							.filter(
								(s) => s.status === 'online' && !(ov.servers.find((x) => x.id === s.id)?.apps.length ?? 0),
							)
							.map((s) => (
								<Problem
									key={`empty-${s.id}`}
									tone="idea"
									title={`${s.name} joined ${ago(s.createdAt)} and has nothing on it`}
									cause={`${s.cpuCount} vCPU and ${fmtBytes(s.memTotalBytes)}: room for a small app.`}
								>
									<Go href={`/${w.id}/new/app`} className={OUTLINE}>
										<PlusIcon className="size-3.5" aria-hidden="true" />
										Add its first app
									</Go>
								</Problem>
							))}
				</Section>
				<Section title="Now" className="lg:w-75 lg:shrink-0">
					<div className="grid gap-3">
						{running.map((d) => (
							<Running key={d.id} ws={w.id} d={d} />
						))}
					</div>
					<div className="mt-1">
						{(activity.data ?? []).map((e) => (
							<div key={e.id} className="flex gap-2.5 border-line py-2.25 text-ui not-first:border-t">
								<time className="w-11.5 shrink-0 pt-px font-mono text-note text-ink-3">{clock(e.at)}</time>
								<span className="min-w-0">
									<span className="text-ink-3">{e.actorLabel}</span> {e.summary}
								</span>
							</div>
						))}
						{activity.data?.length === 0 && running.length === 0 && (
							<p className="text-ink-2">Nothing has happened yet.</p>
						)}
						<Go href={`/${w.id}/activity`} className={cn(MORE, 'mt-1.5')}>
							All activity
							<ArrowRightIcon className="size-3.5" aria-hidden="true" />
						</Go>
					</div>
				</Section>
			</div>

			<Section
				className="mt-11"
				title="Where everything runs"
				hint="Each server, with one block per app sized by the memory set aside for its parts (or what they use, when no limit is set). The stripes inside a block are its parts; databases are darker. Click a block to open the app."
				action={
					w.role === 'owner' || w.role === 'admin' ? (
						<Go href={`/${w.id}/new/server`} className={OUTLINE}>
							<PlusIcon className="size-3.5" aria-hidden="true" />
							Server
						</Go>
					) : undefined
				}
			>
				{servers.isError && (
					<p className="text-ink-2">The servers could not be read. {servers.error.message}</p>
				)}
				<ControlHost ws={w.id} />
				{(servers.data ?? []).map((s) => (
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

			<div className="mt-11 grid gap-9 md:grid-cols-3">
				<Section
					title="The Stackstead way"
					hint="Stackstead does the platform’s jobs once for every app (HTTPS, compression, headers, health, backups, logs). Each app does its own part; what is left is its To do. Keeping something non-standard makes it an exception."
				>
					{notesUnread && <p className="text-note text-ink-3">The apps’ notes could not be read.</p>}
					{notesRead && (
						<div className="flex items-center gap-4">
							<Ring n={following} of={list.length} />
							<div>
								<p>
									<b className="tabular-nums">
										{following} of {list.length}
									</b>{' '}
									apps follow it fully
								</p>
								<p className="text-note text-ink-3">{todoLeft} To do left across apps</p>
							</div>
						</div>
					)}
					<div className="mt-2.5">
						{exceptions.map(({ p, n }) => (
							<Go
								key={`${p.id}${n.text}`}
								href={`/${w.id}/apps/${p.slug ?? p.id}/way`}
								className="flex items-center gap-2 py-1 text-note"
							>
								<FlagIcon className="size-3.5 shrink-0 text-warn" aria-hidden="true" />
								<span>
									<b className="font-medium">{p.name}</b>{' '}
									<span className="text-ink-3">{n.text.toLowerCase()}</span>
								</span>
							</Go>
						))}
					</div>
				</Section>
				<Section
					title="Backups"
					action={
						<Go href={`/${w.id}/backups`} className={MORE}>
							All
							<ArrowRightIcon className="size-3.5" aria-hidden="true" />
						</Go>
					}
				>
					<div className="flex gap-0.75" role="img" aria-label="The last 14 nights of backups">
						{nights.map((n) => (
							<i
								key={n.day}
								title={`${n.day}: ${n.tone === 'ok' ? 'all finished' : n.tone === 'bad' ? 'something failed' : n.tone === 'run' ? 'running' : 'nothing ran'}`}
								className={cn(
									'h-5.5 w-3 rounded',
									n.tone === 'ok'
										? 'bg-ok'
										: n.tone === 'bad'
											? 'bg-err'
											: n.tone === 'run'
												? 'pulse-dot bg-brand'
												: 'bg-fill-2',
								)}
							/>
						))}
					</div>
					<p className="mt-2 text-note text-ink-3">
						{runs.isError || coverage.isError
							? 'The backups could not be read.'
							: coverage.isSuccess && backedUp.length === 0
								? 'No backups are set up yet. Backups sets them up for every database.'
								: lastDay.some((r) => r.status === 'failed')
									? 'Something failed in the last 24 hours. Open Backups for what.'
									: lastDay.some((r) => r.status === 'succeeded')
										? 'In the last 24 hours every backup finished.'
										: lastDay.length
											? 'Backing up now.'
											: 'Nothing was backed up in the last 24 hours.'}
					</p>
				</Section>
				{admin && updates.data && (
					<Section title="Stackstead">
						{updates.data.offer ? (
							<>
								<p>
									<b>{updates.data.offer.version}</b>{' '}
									<span className="text-ink-3">is ready; you run {updates.data.running}</span>
								</p>
								<Go href={`/${w.id}/control/settings?sec=updates`} className={cn(OUTLINE, 'mt-2')}>
									See the update
								</Go>
							</>
						) : (
							<p>
								<b>{updates.data.running}</b> <span className="text-ink-3">is the newest</span>
							</p>
						)}
					</Section>
				)}
			</div>

			<p className="mt-14 text-tag text-ink-3">
				Times are in your time zone, {Intl.DateTimeFormat().resolvedOptions().timeZone}.
			</p>
		</div>
	)
}
