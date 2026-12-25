// Home: the workspace's Overview, v10 (redesign/v10 overview.js VIEWS.home, opened with ?now=1;
// #2046 step 3). A heading with New, then the panels in the drawing's order: the workspace's
// totals, Performance, what needs attention, the apps, recent activity and the
// servers. A wide panel and a narrow one share a row. No number is made up: a piece the API does
// not give yet is left out (issues labelled task). Before v10 Home was v7's control-system page
// (the v7 drawing views/home7.js); everything it said and could do is kept, in these panels. A
// workspace whose first app has not deployed yet gets the first run instead (FirstRun.tsx).
import { useQueries, useQuery } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { alertCountQuery, alertsQuery } from '@/api/alerts'
import { type Project, projectsQuery, stagedQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { coverageQuery, missedWords, nightsQuery, runsQuery } from '@/api/backups'
import { api } from '@/api/client'
import { controlMachineQuery } from '@/api/control'
import { type Overview, overviewQuery } from '@/api/overview'
import type { ActivityItem } from '@/api/types'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { uptimeQuery } from '@/api/uptime'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { useMe } from '@/auth/session'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { ago, agoTiny, clock, mem } from '@/lib/format'
import { cn } from '@/lib/utils'
import { type AppRow, appUse, serversOf } from '@/routes/apps/app-list'
import { mainEnv } from '@/routes/apps/trouble'
import { attention, type Waiting } from '@/routes/home/attention'
import { FirstRun } from '@/routes/home/FirstRun'
import { type PanelKey, rowsOf } from '@/routes/home/overview-layout'
import {
	ActivityPanel,
	AppsPanel,
	NeedsPanel,
	ServersPanel,
	type Total,
	TotalsPanel,
} from '@/routes/home/overview-panels'
import { type Metric, PerformancePanel, type PerfRange } from '@/routes/home/overview-performance'
import type { ServerCard } from '@/routes/servers/fleet'
import { serversQuery } from '@/routes/servers/queries'
import { notifyQuery } from '@/routes/settings/notify'
import { NewMenu } from '@/shell/new-menu'
import { updateShare, useSideApps } from '@/shell/side-lists'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** How many deployments are read to count the last 24 hours and find each app's newest: the API's most. */
const DEPLOYS_READ = 200

/** The headline today's Home led with, kept as the words of Needs attention: never an all-clear before everything was read. */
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

/** The workspace's Overview. */
export function HomePage() {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const admin = !!useMe().data?.user.instanceAdmin
	// The workspace overview answers 1h, 24h and 7d: the panel offers those only (#2108).
	const [range, setRange] = useState<Overview['range']>('24h')
	const [metric, setMetric] = useState<Metric>('requests')
	const [compare, setCompare] = useState(true)

	const servers = useQuery(serversQuery(w.id))
	const projects = useQuery(projectsQuery(w.id))
	const recent = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const many = useQuery(workspaceDeploymentsQuery(w.id, `limit=${DEPLOYS_READ}`))
	const coverage = useQuery(coverageQuery(w.id))
	const open = useQuery(alertsQuery(w.id))
	const count = useQuery(alertCountQuery(w.id))
	const overview = useQuery(
		overviewQuery(w.id, range, range === '30d' ? undefined : range === '7d' ? 'week' : 'day'),
	)
	const activity = useQuery(recentActivity(w.id))
	const uptime = useQuery(uptimeQuery(w.id))
	const runs = useQuery(runsQuery(w.id, { limit: 300 }))
	const night = useQuery(nightsQuery(w.id))
	const control = useQuery(controlInfoQuery)
	const machine = useQuery({ ...controlMachineQuery, enabled: admin })
	const updates = useQuery({
		...updatesQuery,
		enabled: admin,
		// While an update runs the fact follows it, as the menu does.
		refetchInterval: (q) => (q.state.data?.progress?.step ? 3000 : false),
	})
	const notify = useQuery(notifyQuery(w.id))
	const side = useSideApps(w.id)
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

	// The first run (#414, #1801): until an app has been deployed. Any deploy ends it, even a failed
	// one: its failure is what needs you, and the Overview says so. The deploys are read before the
	// first run replaces the Overview, so a working workspace never flashes it.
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
				appHref={hasProject ? `/${w.id}/apps/${list[0].slug ?? list[0].id}` : undefined}
			/>
		)
	}

	const ov: Overview | undefined = overview.data
	const servers_ = servers.data ?? []
	const parts = list.reduce((t, p) => t + p.environments.reduce((u, e) => u + e.services.length, 0), 0)
	const running = deps.filter((d) => d.status === 'running')
	const all = many.data ?? deps
	const saturated = all.length >= DEPLOYS_READ
	const day = all.filter((d) => Date.now() - Date.parse(d.createdAt) < 86_400_000)
	const warnings = side.list.filter((a) => a.tone === 'err' || a.tone === 'warn').length

	// Backups: what the last 24 hours did ("last night", wherever the viewer is).
	const lastDay = (runs.data ?? []).filter((r) => Date.now() - Date.parse(r.queuedAt) < 86_400_000)
	const backedUp = (coverage.data ?? []).filter((c) => c.kind !== 'platform')
	// Every app's own newest one: the runs read are only the newest few hundred (#2253).
	const lastBackup = backedUp
		.map((c) => c.lastOk)
		.concat((runs.data ?? []).map((r) => (r.status === 'succeeded' ? r.finishedAt : null)))
		.filter((t): t is string => !!t)
		.sort()
		.at(-1)
	// A clock time only while it is today's news; an older one says how long ago it was.
	const missed = night.data ? missedWords(night.data.last) : ''
	const lastWhen = !lastBackup
		? '—'
		: Date.now() - Date.parse(lastBackup) < 86_400_000
			? clock(lastBackup)
			: agoTiny(lastBackup)
	const backup: { value: string; note: string; warn?: boolean } =
		runs.isError || coverage.isError
			? { value: '—', note: 'Could not be read', warn: true }
			: runs.isPending || coverage.isPending
				? { value: '—', note: 'Looking…' }
				: coverage.isSuccess && backedUp.length === 0
					? { value: '—', note: 'No backups are set up yet' }
					: !missed && lastDay.some((r) => r.status === 'failed')
						? {
								value: lastWhen,
								note: 'Something failed in the last 24 hours',
								warn: true,
							}
						: missed
							? { value: lastWhen, note: `${missed} in the last 24 hours`, warn: true }
							: lastDay.some((r) => r.status === 'succeeded')
								? { value: lastWhen, note: 'All finished' }
								: lastDay.some((r) => r.status === 'running')
									? { value: lastWhen, note: 'Backing up now' }
									: lastDay.some((r) => r.status === 'queued')
										? { value: lastWhen, note: 'Waiting to start', warn: true }
										: {
												value: lastWhen,
												note: 'Nothing backed up in the last 24 hours',
												warn: true,
											}

	const totals: Total[] = [
		{
			href: `/${w.id}/apps`,
			icon: 'box',
			tone: 'brand',
			name: 'Apps',
			value: projects.isSuccess ? list.length : '—',
			note: !projects.isSuccess
				? projects.isError
					? 'Could not be read'
					: 'Looking…'
				: `${warnings ? `${warnings} ${warnings === 1 ? 'warning' : 'warnings'}, ` : ''}${parts} ${parts === 1 ? 'part' : 'parts'}`,
			warn: warnings > 0,
		},
		{
			href: `/${w.id}/servers`,
			icon: 'server',
			tone: 'blue',
			name: 'Servers',
			value: servers.isSuccess ? servers_.length + (control.data ? 1 : 0) : '—',
			note: servers.isSuccess
				? `${servers_.length} app ${servers_.length === 1 ? 'server' : 'servers'}`
				: servers.isError
					? 'Could not be read'
					: 'Looking…',
		},
		{
			href: `/${w.id}/deployments`,
			icon: 'rocket',
			tone: 'amber',
			name: 'Deployments',
			value: !many.isSuccess ? '—' : saturated && day.length === all.length ? `${DEPLOYS_READ}+` : day.length,
			note: many.isPending ? 'Looking…' : many.isError ? 'Could not be read' : 'Last 24 hours',
		},
		{
			href: `/${w.id}/backups`,
			icon: 'database',
			tone: 'ok',
			name: 'Last backup',
			value: backup.value,
			note: backup.note,
			warn: backup.warn,
		},
	]

	// The Stackstead way: apps with no open To do and no exception. Only notes that were read count.
	const notesUnread = notes.some((q) => q.isError)
	const notesRead = notes.length > 0 && notes.every((q) => q.isSuccess)
	const openNotes = notes.map((q) => (q.data ?? []).filter((n) => !n.doneAt))
	const following = notes.filter((q, i) => q.isSuccess && openNotes[i].length === 0).length
	const todoLeft = openNotes.reduce((t, ns) => t + ns.filter((n) => n.kind === 'todo').length, 0)
	const exceptions = openNotes.reduce((t, ns) => t + ns.filter((n) => n.kind === 'exception').length, 0)
	const way = notesUnread
		? 'The Stackstead way: the apps’ notes could not be read.'
		: notesRead
			? `The Stackstead way: ${following} of ${list.length} apps follow it, ${todoLeft} To do left${exceptions ? `, ${exceptions} ${exceptions === 1 ? 'exception' : 'exceptions'}` : ''}.`
			: undefined

	const use = appUse(ov)
	const byId = new Map(side.list.map((a) => [a.p.id, a]))
	const rows: AppRow[] = list.flatMap((p) => {
		const s = byId.get(p.id)
		if (!s) return []
		return [
			{
				side: s,
				href: `/${w.id}/apps/${p.slug ?? p.id}`,
				servers: serversOf(p),
				rpm: ov?.appRequests?.[p.id],
				line: ov?.appLines?.[p.id],
				last: all.find((d) => d.projectId === p.id),
				parts: use.get(p.id)?.parts ?? mainEnv(p)?.services.length ?? 0,
				memBytes: use.get(p.id)?.mem ?? 0,
			},
		]
	})
	// The order the Apps page uses: those that need you first, then the busiest.
	rows.sort(
		(a, b) =>
			Number(!['err', 'warn'].includes(a.side.tone)) - Number(!['err', 'warn'].includes(b.side.tone)) ||
			(b.rpm ?? 0) - (a.rpm ?? 0),
	)

	// Room for new apps, as the server page says it (#2050): measured, never the sum of the limits.
	const room = new Map(servers_.filter((s) => s.roomBytes != null).map((s) => [s.id, s.roomBytes as number]))
	const pct = (v: number, of: number) => (of > 0 ? (v / of) * 100 : 0)
	const updatingShare = admin ? updateShare(updates.data?.progress) : undefined
	const cards: ServerCard[] = []
	if (control.data) {
		const m = machine.data
		cards.push({
			key: 'control',
			name: control.data.name,
			// The control server's page is for instance admins (#1742): to anyone else, its name alone.
			href: admin ? `/${w.id}/control` : undefined,
			tone: 'ok',
			line: m ? `Control server · ${mem(m.memTotalBytes)}` : 'Control server · runs Stackstead',
			load:
				m?.latest != null
					? {
							cpu: m.latest.cpuPct,
							mem: pct(m.latest.memUsedBytes, m.memTotalBytes),
							disk: pct(m.latest.diskUsedBytes, m.diskTotalBytes),
						}
					: undefined,
			instead: 'Stackstead, its database and the dashboard run here.',
			extra:
				admin && updates.data ? (
					updatingShare !== undefined ? (
						`Stackstead ${updates.data.running}, updating, ${updatingShare}%`
					) : updates.data.offer ? (
						<>
							Stackstead {updates.data.running}. {updates.data.offer.version} is ready ·{' '}
							<Go href={`/${w.id}/control/settings?sec=updates`} className="text-brand hover:underline">
								Update now
							</Go>
						</>
					) : (
						`Stackstead ${updates.data.running}, up to date`
					)
				) : (
					`Stackstead ${control.data.running}`
				),
		})
	}
	for (const s of servers_) {
		const apps = ov?.servers.find((x) => x.id === s.id)?.apps ?? []
		const online = s.status === 'online'
		const empty = !!ov && online && apps.length === 0
		cards.push({
			key: s.id,
			name: s.name,
			href: `/${w.id}/servers/${s.name}`,
			tone: online ? 'ok' : s.status === 'reconnecting' ? 'warn' : 'err',
			line: [
				overview.isError
					? 'What runs here could not be read'
					: ov
						? `${apps.length} ${apps.length === 1 ? 'app' : 'apps'}`
						: 'Looking…',
				s.cpuCount ? `${s.cpuCount} vCPU` : '',
				s.memTotalBytes ? mem(s.memTotalBytes) : '',
				room.has(s.id) ? (room.get(s.id) ? `${mem(room.get(s.id) ?? 0)} room left` : 'no room left') : '',
			]
				.filter(Boolean)
				.join(' · '),
			load:
				s.latest && online
					? {
							cpu: s.latest.cpuPct,
							mem: pct(s.latest.memUsedBytes, s.memTotalBytes),
							disk: pct(s.latest.diskUsedBytes, s.diskTotalBytes),
						}
					: undefined,
			instead: s.statusSentence,
			extra: empty ? (
				<>
					Joined {ago(s.createdAt)} and has nothing on it
					{room.get(s.id) === 0 ? '' : ', room for a small app'} ·{' '}
					<Go href={`/${w.id}/new/app`} className="text-brand hover:underline">
						Add its first app
					</Go>
				</>
			) : undefined,
		})
	}

	const certs = ov?.certificates
	const certLine = certificatesLine(certs)

	const panels: Record<PanelKey, () => ReactNode> = {
		summary: () => <TotalsPanel totals={totals} />,
		performance: () => (
			<PerformancePanel
				range={range}
				onRange={(r: PerfRange) => setRange(r)}
				metric={metric}
				onMetric={setMetric}
				compare={compare}
				onCompare={setCompare}
				overview={ov}
				failed={overview.isError}
				checks={uptime.data}
				onAsk={
					assistant
						? (q) => {
								assistant.setOpen(true)
								void assistant.ask(q)
							}
						: undefined
				}
			/>
		),
		attention: () => (
			<NeedsPanel ws={w.id} items={items} unread={unread} looking={looking && !items.length} />
		),
		apps: () => (
			<AppsPanel
				ws={w.id}
				apps={rows}
				servers={servers_}
				room={room}
				failed={projects.isError ? projects.error.message : undefined}
				loading={projects.isPending || (list.length > 0 && !side.loaded)}
				saturated={saturated}
				way={way}
				canAddApp={atLeast(w.role, 'admin')}
			/>
		),
		activity: () => (
			<ActivityPanel ws={w.id} running={running} items={activity.data} failed={activity.isError} />
		),
		servers: () => (
			<ServersPanel
				ws={w.id}
				cards={cards}
				failed={servers.isError ? servers.error.message : undefined}
				loading={servers.isPending}
				action={
					atLeast(w.role, 'admin') ? (
						<Go
							href={`/${w.id}/new/server`}
							className="inline-flex items-center gap-1 text-note font-jump text-brand hover:underline"
						>
							<Glyph name="plus" size="sm" />
							Add a server
						</Go>
					) : undefined
				}
			/>
		),
	}

	return (
		<div className="@container/page tracking-body">
			<header
				data-match="title"
				className="relative z-4 mb-5.5 flex flex-wrap max-page:mb-4 items-center justify-between gap-3"
			>
				<h1 className="flex items-center gap-3.75 text-page font-title8 tracking-title8 max-page:text-page-s">
					Overview
					{ov && !overview.isError && (
						<span
							data-match="live"
							className="inline-flex items-center gap-1 text-fine leading-tight font-live tracking-none text-ink-3 @max-title-s/page:hidden"
						>
							<i aria-hidden className="mx-1.25 inline-block size-1.75 rounded-pill bg-ok shadow-live" />
							Live
						</span>
					)}
				</h1>
				<div className="flex flex-wrap items-center justify-end gap-2.25">
					<div className="relative">
						<NewMenu variant="page" />
					</div>
				</div>
			</header>
			<p className="sr-only" aria-live="polite">
				{headline(items.length, unread.length > 0, looking && !items.length, list.length)}
			</p>
			<div data-match="dash" className="grid min-w-0 grid-cols-1 gap-5 max-page:gap-3.75">
				{rowsOf().map((row) =>
					'one' in row ? (
						<div key={row.one} className="grid min-w-0">
							{panels[row.one]()}
						</div>
					) : (
						<div
							key={`${row.wide}-${row.narrow}`}
							data-match="pair"
							className={cn(
								'grid min-w-0 gap-5 @max-dash-m/page:gap-3.5 max-page:gap-3.75',
								row.narrowFirst
									? 'grid-cols-pair-r @max-dash-m/page:grid-cols-pair-r-m'
									: 'grid-cols-pair @max-dash-m/page:grid-cols-pair-m',
								'@max-pair/page:grid-cols-1',
							)}
						>
							{row.narrowFirst ? (
								<>
									{panels[row.narrow]()}
									{panels[row.wide]()}
								</>
							) : (
								<>
									{panels[row.wide]()}
									{panels[row.narrow]()}
								</>
							)}
						</div>
					),
				)}
			</div>
			<p className="mt-5 text-tag text-ink-3">
				{certLine && (
					<>
						Certificates: {certLine.text}
						{certLine.link && (
							<>
								{' '}
								·{' '}
								<Go href={`/${w.id}/addresses`} className="text-brand hover:underline">
									Addresses
								</Go>
							</>
						)}
						.{' '}
					</>
				)}
				Times are in your time zone, {Intl.DateTimeFormat().resolvedOptions().timeZone}.
			</p>
		</div>
	)
}

/**
 * The certificates' line (Home's Certificates fact since #862): all valid, and when the next one
 * renews by itself; or how many are not valid. Left out when no certificate is known, rather than
 * say they are fine.
 */
export function certificatesLine(c: Overview['certificates'], now = Date.now()) {
	if (!c || c.count === 0) return null
	if (c.notValid > 0) return { text: `${c.notValid} of ${c.count} not valid`, link: true }
	const days = c.nextRenewAt
		? Math.max(0, Math.ceil((new Date(c.nextRenewAt).getTime() - now) / 86_400_000))
		: null
	const when =
		days === null
			? ''
			: days === 0
				? ', the next renews today, by itself'
				: `, the next renews in ${days} ${days === 1 ? 'day' : 'days'}, by itself`
	return { text: `all valid${when}`, link: false }
}
