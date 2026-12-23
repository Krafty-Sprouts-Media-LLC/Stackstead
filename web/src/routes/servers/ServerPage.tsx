// One server, in v10's layout (redesign/v10 operations.js srv7Overview, opened with ?now=1): what is
// wrong as flat strips; what uses its memory beside how much more would fit (memory.tsx); the apps on
// it; and, folded, its charts over a range, what fills its disk (disk.tsx, #845) and what it is.
// Moving an app between servers is left out, not built. Its head and tabs (head.tsx) are shared with Settings
// (ServerSection.tsx). The range is in the address (?range=).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { type ReactNode, useId, useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { workspaceDeploymentsQuery } from '@/api/apps'
import { ApiError } from '@/api/client'
import { overviewQuery } from '@/api/overview'
import type { MetricsRange, Server } from '@/api/types'
import { CHART_RANGES, ChartCard, ChartRow } from '@/components/chart-card'
import { type Fact, FactsStrip } from '@/components/facts-strip'
import { Glyph } from '@/components/glyph'
import { LineChart } from '@/components/line-chart'
import { Go } from '@/components/link'
import { Jump, Panel } from '@/components/panel'
import { Seg } from '@/components/seg'
import { buttonVariants } from '@/components/ui/button'
import { WARNING_BUTTON, Warning } from '@/components/warning'
import { ago, clock, gb } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { useAppKey } from '@/routes/apps/PartChoice'
import { backupGroups, partBackups, partTrouble } from '@/routes/apps/trouble'
import { DiskFill } from '@/routes/servers/disk'
import { ServerHead } from '@/routes/servers/head'
import { HelperLinkProblem } from '@/routes/servers/helperlink'
import { CapacityPlanner, keptFree, MemoryPanel, slicesOf } from '@/routes/servers/memory'
import { fullIn, type Software, steady, usage } from '@/routes/servers/parts'
import { metricsQuery, useServer } from '@/routes/servers/queries'
import { ReachProblem } from '@/routes/servers/reach'
import type { ServerBuilds } from '@/routes/servers/ServerSettings'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const OUTLINE = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')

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
	// The fold opens on its own when the address asks for a range: that is what it holds.
	const [open, setOpen] = useState(range !== '24h')
	const foldId = useId()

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
	const last = (vals: (number | null)[] | undefined) => [...(vals ?? [])].reverse().find((x) => x != null)
	// The rates are in bits a second (as the helper sends them); the card says megabytes.
	const mbps = (rx: (number | null)[] | undefined, tx: (number | null)[] | undefined) => {
		const a = last(rx)
		const b = last(tx)
		return a == null && b == null ? '—' : (((a ?? 0) + (b ?? 0)) / 8e6).toFixed(1)
	}
	const diskBad = !!u && u.disk >= 80
	const series = (v: (number | null)[] | undefined) => (v ?? []).map((x) => x)
	const netLine = (d?.netRxBps ?? []).map((x, i) => {
		const t = d?.netTxBps?.[i]
		return x == null && t == null ? null : ((x ?? 0) + (t ?? 0)) / 8e6
	})
	const needs = (a: (typeof apps)[number]) => a.parts.filter((p) => trouble.has(p.serviceId)).length
	// Backup problems count apart and stay amber: the app still serves (#1637).
	const backupsOf = (a: (typeof apps)[number]) => a.parts.filter((p) => backups.has(p.serviceId)).length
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
	const facts: Fact[] = [
		{
			id: 'machine',
			label: 'Machine',
			value: `${s.cpuCount} vCPU, ${gb(s.memTotalBytes)}`,
			note: `${gb(s.diskTotalBytes)} disk${s.arch ? `, ${s.arch}` : ''}`,
		},
		...(s.os
			? [
					{
						id: 'system',
						label: 'System',
						value: `${s.os} ${s.osVersion}, ${s.arch}`,
						note: securityNote(s.securityUpdates),
					},
				]
			: []),
		// Only what its helper found: SSH sign-in is not reported, so only the firewall is said.
		...(s.firewall?.kind
			? [
					{
						id: 'security',
						label: 'Security',
						value: s.firewall.closed ? `Firewall on, ${s.firewall.kind}, 80 and 443 closed` : 'Firewall on',
						note: (
							<Go href={`/${w.id}/servers/${s.name}/settings?sec=security`} className="text-brand">
								Change
							</Go>
						),
					},
				]
			: []),
		...(s.builds
			? [
					{
						id: 'builds',
						label: 'Builds',
						value: `Run here, ${gb(s.builds.limits.memoryBytes)} each`,
						note: (
							<>
								At most {s.builds.limits.slots} at a time ·{' '}
								<Go href={`/${w.id}/servers/${s.name}/settings?sec=builds`} className="text-brand">
									Change
								</Go>
							</>
						),
					},
				]
			: []),
		{
			id: 'backups',
			label: 'Backups',
			value: 'The server itself needs none',
			note: 'Its apps’ databases and folders are backed up with their apps',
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
			<div className="mt-5.5 grid min-w-0 grid-cols-1 gap-5 max-page:gap-3.75">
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
							onClick={() => {
								setOpen(true)
								requestAnimationFrame(() =>
									document.getElementById(foldId)?.scrollIntoView?.({ block: 'start', behavior: 'smooth' }),
								)
							}}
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

				<Panel
					title="Apps on this server"
					count={ov.isSuccess ? apps.length : undefined}
					v7="usage"
					action={
						atLeast(w.role, 'admin') && (
							<Go href={`/${w.id}/new/app?server=${s.id}`} data-v7="usage-add" className={OUTLINE}>
								<Glyph name="plus" size="sm" />
								Add app
							</Go>
						)
					}
				>
					{ov.isPending && (
						<p className="px-5.5 pb-5 text-ink-3 @max-dash-m/page:px-4">Looking at what runs here…</p>
					)}
					{ov.isError && (
						<p className="px-5.5 pb-5 text-ink-2 @max-dash-m/page:px-4">
							The apps on {s.name} could not be read. {ov.error.message}
						</p>
					)}
					{ov.isSuccess && listed.length === 0 && (
						<p className="border-t border-line px-3.75 py-6.25 text-center text-ink-3">
							Nothing runs here yet.
						</p>
					)}
					{listed.map(({ a, bytes, limit, noLimit, cpu }) => (
						<article
							key={a.projectId}
							aria-label={a.name}
							data-v7="usage-row"
							className="grid grid-cols-hosting items-center gap-3.5 border-t border-line px-5.5 py-3.25 text-more @max-dash-m/page:px-4 @max-perf-s/page:grid-cols-hosting-s @max-perf-s/page:gap-2.5"
						>
							<Go
								href={`/${w.id}/apps/${appKey(a.projectId)}`}
								className="flex min-w-0 items-center gap-2.25 hover:text-brand @max-perf-s/page:col-span-2"
							>
								<AppTile name={a.name} mark />
								<strong className="min-w-0 truncate font-name" title={a.name}>
									{a.name}
								</strong>
								{needs(a) > 0 ? (
									<span
										className="grid h-4.5 min-w-4.5 place-items-center rounded-full bg-err-ink px-1.25 text-tag font-semibold text-brand-ink tabular-nums"
										title={`${needs(a)} needs you`}
									>
										{needs(a)}
									</span>
								) : (
									backupsOf(a) > 0 && (
										<span
											className="grid h-4.5 min-w-4.5 place-items-center rounded-full bg-warn-ink px-1.25 text-tag font-semibold text-brand-ink tabular-nums"
											title={`${backupsOf(a)} backup ${backupsOf(a) === 1 ? 'problem' : 'problems'}`}
										>
											{backupsOf(a)}
										</span>
									)
								)}
							</Go>
							<Figure label="CPU">{a.parts.some((p) => p.cpuPct != null) ? cpuWords(cpu) : '—'}</Figure>
							<Figure
								label="Memory used / limit"
								tip={
									bytes && s.memTotalBytes > 0
										? `${Math.round((bytes / s.memTotalBytes) * 100)}% of the server's memory`
										: undefined
								}
							>
								{bytes ? gb(bytes) : '—'} / {limit > 0 && !noLimit ? gb(limit) : 'no limit'}
							</Figure>
							<Figure label="Parts">{a.parts.length}</Figure>
							<Jump
								href={`/${w.id}/apps/${appKey(a.projectId)}/logs`}
								className="justify-self-start @max-perf-s/page:col-start-3 @max-perf-s/page:row-start-1 @max-perf-s/page:justify-self-end"
							>
								Logs<span className="sr-only"> of {a.name}</span>
							</Jump>
						</article>
					))}
				</Panel>

				<details
					id={foldId}
					open={open}
					onToggle={(e) => setOpen(e.currentTarget.open)}
					data-v7="fold"
					className="min-w-0 rounded-card border border-line bg-surface px-5.5 py-3.5 shadow-panel max-page:rounded-13 @max-dash-m/page:px-4"
				>
					<summary className="cursor-pointer font-name">Resource history, storage and what it is</summary>
					{open && (
						<div className="@container mt-4 mb-2 grid min-w-0 gap-8.5">
							{s.status !== 'waiting' && (
								<section aria-label="How it is doing" className="min-w-0">
									<div className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
										<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">
											How it is doing
										</h2>
										<Seg
											label="Range"
											small
											value={range}
											options={CHART_RANGES}
											onChange={(r) =>
												navigate({
													to: '/$ws/servers/$id',
													params: { ws: w.id, id: s.name },
													search: { range: r === '24h' ? undefined : r },
												})
											}
										/>
									</div>
									{s.status === 'offline' && (
										<p className="mb-3 text-note text-ink-3">
											The lines stop when the helper last reported ({ago(s.lastSeenAt)}). Nothing is drawn
											while it is offline.
										</p>
									)}
									{m.isError && <p className="text-ink-2">The charts could not be read. {m.error.message}</p>}
									<ChartRow>
										<ChartCard
											label="CPU"
											value={u ? `${u.cpu}%` : '—'}
											unit={u ? `of ${s.cpuCount} ${s.cpuCount === 1 ? 'CPU' : 'CPUs'}` : undefined}
											compare={{ text: u ? steady(d?.cpuPct) : none }}
											chart={
												d && (
													<LineChart
														name={d.peak?.cpuPct ? `${s.name} CPU: average and peak` : `${s.name} CPU`}
														values={series(d.cpuPct)}
														peak={d.peak?.cpuPct}
														height={64}
														tone="quiet"
														max={100}
													/>
												)
											}
										/>
										<ChartCard
											label="Memory in use"
											value={u ? gb(used) : '—'}
											unit={u ? `of ${gb(s.memTotalBytes)}` : undefined}
											compare={{ text: u ? `${gb(room)} room for new apps` : none }}
											chart={
												d && (
													<LineChart
														name={
															d.peak?.memUsedBytes ? `${s.name} memory: average and peak` : `${s.name} memory`
														}
														values={series(d.memUsedBytes)}
														peak={d.peak?.memUsedBytes}
														height={64}
														tone="quiet"
														max={s.memTotalBytes * 1.05}
														limit={s.memTotalBytes}
													/>
												)
											}
										/>
										<ChartCard
											label="Disk"
											value={u ? String(u.disk) : '—'}
											unit={u ? `% of ${gb(s.diskTotalBytes)}` : undefined}
											bad={diskBad}
											compare={{
												text: u
													? fullIn(d?.fullInDays)
															.replace(/^, /, '')
															.replace(/^./, (c) => c.toUpperCase()) ||
														`${gb(s.latest?.diskUsedBytes ?? 0)} used`
													: none,
											}}
											chart={
												d && (
													<LineChart
														name={`${s.name} disk`}
														values={series(d.diskUsedBytes)}
														height={64}
														tone={diskBad ? 'bad' : 'quiet'}
														max={s.diskTotalBytes}
														limit={s.diskTotalBytes * 0.9}
													/>
												)
											}
										/>
										<ChartCard
											label="Network"
											value={u ? mbps(d?.netRxBps, d?.netTxBps) : '—'}
											unit={u ? 'MB/s' : undefined}
											compare={{ text: u ? 'In and out' : none }}
											chart={
												d && (
													<LineChart name={`${s.name} network`} values={netLine} height={64} tone="quiet" />
												)
											}
										/>
									</ChartRow>
								</section>
							)}

							<DiskFill ws={w.id} s={s} />
							<section>
								<h2 className="mb-3 text-h2 font-panel tracking-panel">What it is</h2>
								<FactsStrip label={`What ${s.name} is`} items={facts} />
							</section>
						</div>
					)}
				</details>
			</div>
		</div>
	)
}

/** One figure of an app's row: its name over it. */
function Figure({ label, tip, children }: { label: string; tip?: string; children: ReactNode }) {
	return (
		<div data-tip={tip} className="min-w-0 tabular-nums">
			<small className="mb-0.5 block text-fine leading-small8 text-ink-3">{label}</small>
			{children}
		</div>
	)
}

/** Under System (redesign/v7 servers.js): when security updates install, or that they are off; nothing when the helper could not tell. */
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
