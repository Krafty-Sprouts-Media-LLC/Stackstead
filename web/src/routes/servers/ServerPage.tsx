// One server (redesign/v10-refresh refresh.js VIEWS.server): what is wrong as flat strips; how it is
// doing beside what fills its disk (usage-panel.tsx, disk.tsx #845); the apps on it, to find one by
// name; what uses its memory beside how much more would fit (memory.tsx); and what it is
// (system-details.tsx). Moving an app between servers and a memory share set aside for an app are drawn
// but not built, so they are left out: memory is measured (#2050). The head and tabs (head.tsx) are
// shared with Settings (ServerSection.tsx). The range is in the address (?range=).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useId, useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { workspaceDeploymentsQuery } from '@/api/apps'
import { ApiError } from '@/api/client'
import { overviewQuery } from '@/api/overview'
import type { MetricsRange, Server } from '@/api/types'
import { FindBox } from '@/components/find-box'
import { Go } from '@/components/link'
import { Jump, Panel, StateBadge } from '@/components/panel'
import { buttonVariants } from '@/components/ui/button'
import { WARNING_BUTTON, Warning } from '@/components/warning'
import { ago, clock, gb } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { appState } from '@/routes/apps/app-state'
import { useAppKey } from '@/routes/apps/PartChoice'
import { backupGroups, partBackups, partTrouble } from '@/routes/apps/trouble'
import { DiskFill } from '@/routes/servers/disk'
import { ServerHead, serverChecks } from '@/routes/servers/head'
import { HelperLinkProblem } from '@/routes/servers/helperlink'
import { CapacityPlanner, keptFree, MemoryPanel, slicesOf } from '@/routes/servers/memory'
import { fullIn, type Software, unreachable, usage } from '@/routes/servers/parts'
import { metricsQuery, useServer } from '@/routes/servers/queries'
import { ReachProblem } from '@/routes/servers/reach'
import type { ServerBuilds } from '@/routes/servers/ServerSettings'
import { type Detail, SystemDetails } from '@/routes/servers/system-details'
import { UsagePanel } from '@/routes/servers/usage-panel'
import { useCurrentWorkspace } from '@/workspace'

const OUTLINE = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')

/** A row of Hosted apps, and its headings: name, state, CPU, memory, its share of the server, its logs. */
const ROW =
	'grid grid-cols-hostrow items-center gap-3.5 border-t border-line px-5.25 py-3.25 text-more @max-host-m:grid-cols-hostrow-m @max-host-s:grid-cols-2 @max-host-s:gap-3 @max-host-s:px-3.5 @max-host-xs:gap-2'

/** One server's Overview. */
export function ServerPage({ id, range }: { id: string; range: MetricsRange }) {
	const w = useCurrentWorkspace()
	const appKey = useAppKey()
	const navigate = useNavigate()
	const server = useServer(w.id, id)
	const s = server.data as (Server & Software & { builds?: ServerBuilds }) | undefined
	const m = useQuery({ ...metricsQuery(w.id, id, range), enabled: !!s && s.status !== 'waiting' })
	const ov = useQuery(overviewQuery(w.id, '1h'))
	const alerts = useQuery(alertsQuery(w.id))
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const [find, setFind] = useState('')
	const diskId = useId()

	if (server.isPending) return <p className="py-6 text-ink-2">Looking at the server…</p>
	if (server.isError || !s) {
		const gone = server.error instanceof ApiError && server.error.status === 404
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">{gone ? 'Server not found' : 'Server'}</h1>
				<p className="mt-1.5 text-ink-2">
					{gone
						? 'It may belong to another workspace, or it was removed.'
						: `It could not be read. ${server.error?.message}`}
				</p>
				<Go href={`/${w.id}/servers`} className={cn(OUTLINE, 'mt-4')}>
					All servers
				</Go>
			</div>
		)
	}

	const u = usage(s)
	const none = s.status === 'waiting' ? 'Not connected yet' : 'No live data'
	const apps = ov.data?.servers.find((x) => x.id === s.id)?.apps ?? []
	const used = s.latest?.memUsedBytes ?? 0
	const d = m.data
	// Room for new apps (#2050): the server's memory less the most it really used this week and
	// what stays free for the system and builds, as the control server works it out; an older one
	// sends none, and then it is worked out from the newest sample.
	// What Stackstead itself uses (#781); an older helper does not say.
	const own = s.latest?.own ? s.latest.own.reduce((t, p) => t + p.memBytes, 0) : null
	const room = s.roomBytes ?? Math.max(0, s.memTotalBytes - used - keptFree(s.memTotalBytes))
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	const backups = partBackups(alerts.data ?? [])
	const diskBad = !!u && u.disk >= 80
	// A part without a memory limit reports the whole server as its limit; one not running reports none (#2040).
	const unlimited = (p: (typeof apps)[number]['parts'][number]) =>
		p.limitBytes > 0 && s.memTotalBytes > 0 && p.limitBytes >= s.memTotalBytes
	// With the server's CPU high, the busiest apps come first (#2040); else the biggest.
	const cpuHigh = !!u && u.cpu >= 70
	const listed = [...apps]
		.map((a) => ({
			a,
			bytes: a.parts.reduce((t, p) => t + p.memBytes, 0),
			limit: a.parts.reduce((t, p) => t + (unlimited(p) ? 0 : p.limitBytes), 0),
			noLimit: a.parts.filter(unlimited).length,
			cpu: a.parts.reduce((t, p) => t + (p.cpuPct ?? 0), 0),
		}))
		.sort((x, y) => (cpuHigh ? y.cpu - x.cpu : 0) || y.bytes - x.bytes)
	const q = find.trim().toLowerCase()
	const shown = listed.filter((x) => x.a.name.toLowerCase().includes(q))
	const reported = Object.fromEntries(serverChecks(s).map(([n, tone, words]) => [n, { tone, words }]))
	const set = (sec: string) => (
		<Go href={`/${w.id}/servers/${s.name}/settings?sec=${sec}`} className="text-brand">
			Change
		</Go>
	)
	const details: Detail[] = [
		{
			id: 'machine',
			label: 'Machine',
			value: s.cpuCount ? `${s.cpuCount} vCPU, ${gb(s.memTotalBytes)}` : 'Not known yet',
			note: s.cpuCount ? `${gb(s.diskTotalBytes)} disk${s.arch ? `, ${s.arch}` : ''}` : undefined,
		},
		...(s.os
			? [
					{
						id: 'system',
						label: 'Operating system',
						value: `${s.os} ${s.osVersion}`,
						note: securityNote(s.securityUpdates),
					},
				]
			: []),
		...['Helper', 'Docker', 'Proxy', 'Firewall']
			.filter((n) => reported[n])
			.map((n) => ({
				id: n,
				label: n,
				value: reported[n].words,
				tone: reported[n].tone,
				note: n === 'Firewall' ? set('security') : undefined,
			})),
		...(s.builds
			? [
					{
						id: 'builds',
						label: 'Builds',
						value: s.builds.off ? 'Off on this server' : `Run here, ${gb(s.builds.limits.memoryBytes)} each`,
						note: s.builds.off ? (
							set('builds')
						) : (
							<>
								At most {s.builds.limits.slots} at a time · {set('builds')}
							</>
						),
					},
				]
			: []),
		{
			id: 'backups',
			label: 'Backups',
			value: 'With each app',
			note: 'The server itself needs none',
		},
	]

	const memory = slicesOf({
		apps: listed
			.filter((x) => x.bytes > 0)
			.map((x) => ({ name: x.a.name, bytes: x.bytes, href: `/${w.id}/apps/${appKey(x.a.projectId)}` })),
		own,
		used,
		total: s.memTotalBytes,
		room,
	})

	return (
		<div className="@container/page tracking-body">
			<ServerHead
				s={s}
				tab="overview"
				onInstall={() => navigate({ href: `/${w.id}/new/server?name=${encodeURIComponent(s.name)}` })}
			/>
			<div className="mt-5.5 grid min-w-0 grid-cols-1 gap-4.75 max-page:gap-3.75">
				<HelperLinkProblem s={s} />
				<ReachProblem s={s} />
				{backupGroups(alerts.data ?? [], s.id).map((a) => (
					<Warning key={a.id} tone="warn" title={a.title} cause={a.what}>
						<Go href={a.link} className={WARNING_BUTTON}>
							Open it
						</Go>
					</Warning>
				))}
				{diskBad && (
					<Warning
						tone="warn"
						title={`Disk ${u?.disk}% full`}
						cause={`${gb(Math.max(0, s.diskTotalBytes - (s.latest?.diskUsedBytes ?? 0)))} of ${gb(s.diskTotalBytes)} is free${fullIn(d?.fullInDays)}.`}
					>
						<button
							type="button"
							className={WARNING_BUTTON}
							onClick={() =>
								document.getElementById(diskId)?.scrollIntoView?.({ block: 'center', behavior: 'smooth' })
							}
						>
							Review clean-up
						</button>
					</Warning>
				)}
				{s.dockerBehind && (
					<Warning
						tone="warn"
						title={`Docker Engine is behind: ${s.dockerCurrent} is current`}
						cause={
							<>
								It updates with the server's packages, which Ubuntu's automatic updates skip. Upgrade it on
								the server; running apps restart once:
								<code className="mt-1.5 block rounded-md bg-surface px-2 py-1 font-mono text-note break-all">
									{s.dockerUpgrade}
								</code>
							</>
						}
					/>
				)}

				<div className="grid min-w-0 grid-cols-machine gap-4.75 *:min-w-0 @max-host-m/page:grid-cols-1">
					<UsagePanel
						name={s.name}
						machine={{
							cpus: s.cpuCount,
							memTotal: s.memTotalBytes,
							diskTotal: s.diskTotalBytes,
							now:
								u && s.latest
									? {
											cpuPct: s.latest.cpuPct,
											memUsed: s.latest.memUsedBytes,
											diskUsed: s.latest.diskUsedBytes,
										}
									: undefined,
							room: u ? room : undefined,
						}}
						series={m.data}
						range={range}
						onRange={(r) =>
							navigate({
								to: '/$ws/servers/$id',
								params: { ws: w.id, id: s.name },
								search: { range: r === '24h' ? undefined : r },
							})
						}
						error={m.isError ? m.error.message : undefined}
						note={
							s.status === 'offline'
								? `The lines stop when the helper last reported (${ago(s.lastSeenAt)}). Nothing is drawn while it is offline.`
								: undefined
						}
						none={none}
					/>
					<div id={diskId} className="grid">
						<DiskFill ws={w.id} s={s} />
					</div>
				</div>

				<Panel
					title="Hosted apps"
					count={ov.isSuccess ? apps.length : undefined}
					match="usage"
					className="overflow-hidden"
					action={
						apps.length > 0 && (
							<FindBox
								label="Find an app"
								value={find}
								onChange={setFind}
								className="w-57.5 @max-host-s:w-full"
							/>
						)
					}
				>
					{ov.isPending && <p className="px-5.5 pb-5 text-ink-3">Looking at what runs here…</p>}
					{ov.isError && (
						<p className="px-5.5 pb-5 text-ink-2">
							The apps on {s.name} could not be read. {ov.error.message}
						</p>
					)}
					{ov.isSuccess && listed.length === 0 && (
						<p className="border-t border-line px-3.75 py-6.25 text-center text-ink-3">
							No app runs here yet.
						</p>
					)}
					{listed.length > 0 && shown.length === 0 && (
						<p className="border-t border-line px-3.75 py-6.25 text-center text-ink-3">
							No app here has that name.
						</p>
					)}
					{shown.length > 0 && (
						<div
							aria-hidden
							data-match="usage-labels"
							className={cn(ROW, 'border-t-0 bg-bg py-2.5 text-fine font-back text-ink-2 @max-host-s:hidden')}
						>
							<span>App</span>
							<span>Status</span>
							<span className="@max-host-m:hidden">CPU</span>
							<span>Memory used / limit</span>
							<span className="@max-host-m:hidden">Of the server</span>
							<span />
						</div>
					)}
					{shown.map(({ a, bytes, limit, noLimit, cpu }) => {
						const st = appState(
							a.parts.map((p) => ({ id: p.serviceId, status: p.status })),
							trouble,
							unreachable(s),
							backups,
						)
						const capped = limit > 0 && !noLimit
						return (
							<article key={a.projectId} aria-label={a.name} data-match="usage-row" className={ROW}>
								<Go
									href={`/${w.id}/apps/${appKey(a.projectId)}`}
									className="flex min-w-0 items-center gap-2.75 hover:text-brand"
								>
									<AppTile name={a.name} mark />
									<span className="min-w-0 wrap-anywhere">
										<strong className="block text-sline font-item-on">{a.name}</strong>
										<small className="block text-fine text-ink-2">
											{a.parts.length} {a.parts.length === 1 ? 'part' : 'parts'}
											{st.note && <span className="text-warn-ink"> · {st.note}</span>}
										</small>
									</span>
								</Go>
								<span className="min-w-0 @max-host-s:justify-self-end">
									<StateBadge tone={st.tone} wrap>
										{st.word}
									</StateBadge>
								</span>
								<span className="tabular-nums @max-host-m:hidden">
									<span className="sr-only">CPU </span>
									{a.parts.some((p) => p.cpuPct != null) ? cpuWords(cpu) : '—'}
								</span>
								<span className="max-w-43.75 min-w-0 text-ink-2 tabular-nums">
									<span className="sr-only">Memory used / limit </span>
									{bytes ? gb(bytes) : '—'} / {capped ? gb(limit) : 'no limit'}
									{capped && (
										<span aria-hidden className="mt-1.5 block h-1.25 overflow-hidden rounded-8 bg-fill-2">
											<span
												className="block h-full rounded-8 bg-brand"
												style={{ width: `${Math.min(100, (bytes / limit) * 100)}%` }}
											/>
										</span>
									)}
								</span>
								<span className="tabular-nums @max-host-m:hidden">
									<span className="sr-only">Of the server's memory </span>
									{bytes && s.memTotalBytes > 0 ? `${Math.round((bytes / s.memTotalBytes) * 100)}%` : '—'}
								</span>
								<Jump
									href={`/${w.id}/apps/${appKey(a.projectId)}/logs`}
									className="justify-self-end @max-host-s:self-center"
								>
									Logs<span className="sr-only"> of {a.name}</span>
								</Jump>
							</article>
						)
					})}
				</Panel>

				<div className="grid min-w-0 grid-cols-pair gap-5 @max-dash-m/page:grid-cols-pair-m @max-dash-m/page:gap-3.5 @max-pair/page:grid-cols-1 max-page:gap-3.75">
					<MemoryPanel
						name={s.name}
						used={used}
						total={s.memTotalBytes}
						slices={memory}
						none={
							u
								? undefined
								: s.status === 'waiting'
									? 'Not connected yet.'
									: `${s.name} does not report now, so its memory is not known.`
						}
					/>
					<CapacityPlanner room={u ? room : null} />
				</div>

				<SystemDetails name={s.name} details={details} settings={`/${w.id}/servers/${s.name}/settings`} />
			</div>
		</div>
	)
}

/** Under Operating system: when security updates install, or that they are off; nothing when the helper could not tell. */
function securityNote(u: { on: boolean; nextAt?: string } | undefined): string | undefined {
	if (!u) return undefined
	if (!u.on) return 'Security updates are off on this server'
	// Said when the helper connected, so a time already past says nothing rather than a stale one.
	return u.nextAt && new Date(u.nextAt).getTime() > Date.now()
		? `Security updates at ${clock(u.nextAt)} your time`
		: 'Security updates run by themselves'
}

/** An app's CPU, its share of the whole server: "12%", "0.4%", "0%". */
export function cpuWords(pct: number): string {
	if (pct <= 0) return '0%'
	return pct < 1 ? `${pct.toFixed(1)}%` : `${Math.round(pct)}%`
}
