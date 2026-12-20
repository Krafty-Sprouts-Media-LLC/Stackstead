// One server, V7
// (redesign/v7 views/servers7.js, #1039): problems as flat strips; four chart cards
// (CPU, memory, disk with its 90% line, network) over a range; what runs here as a
// lined-up table beside what fills the disk (disk.tsx, #845); what it is as one
// strip of facts. The Move to menu and the Terminal of the control server are
// left out, not built. Its head and tabs (head.tsx) are shared with Settings
// (ServerSection.tsx). The range is in the address (?range=).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { PlusIcon, ScrollTextIcon } from 'lucide-react'
import { alertsQuery } from '@/api/alerts'
import { workspaceDeploymentsQuery } from '@/api/apps'
import { ApiError } from '@/api/client'
import { overviewQuery } from '@/api/overview'
import type { MetricsRange, Server } from '@/api/types'
import { CHART_RANGES, ChartCard, ChartRow } from '@/components/chart-card'
import { type Fact, FactsStrip } from '@/components/facts-strip'
import { LineChart } from '@/components/line-chart'
import { LinedTable } from '@/components/lined-table'
import { Go } from '@/components/link'
import { Meter } from '@/components/meter'
import { ProblemStrip } from '@/components/problem-strip'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { buttonVariants } from '@/components/ui/button'
import { ago, clock, gb, mem } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { useAppKey } from '@/routes/apps/PartChoice'
import { backupGroups, partBackups, partTrouble } from '@/routes/apps/trouble'
import { DiskFill } from '@/routes/servers/disk'
import { ServerHead } from '@/routes/servers/head'
import { HelperLinkProblem } from '@/routes/servers/helperlink'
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
	const online = s.status === 'online'
	// What the parts book (#1619): each its busiest moment this week plus a quarter, as the control
	// server stores it. The server's own total counts every part, not only those the viewer sees (#1731);
	// an older control server sends none, and then the parts shown count, by limit, else by use.
	const setAside =
		s.bookedBytes ??
		apps.reduce(
			(t, a) => t + a.parts.reduce((v, p) => v + (p.bookedBytes ?? (p.limitBytes || p.memBytes)), 0),
			0,
		)
	// Kept free for the system and builds, as Add app, moves and previews keep it: 1 GB, or a tenth.
	const margin = Math.max(GiB, s.memTotalBytes / 10)
	// What Stackstead itself uses (#781); an older helper does not say.
	const own = s.latest?.own ? s.latest.own.reduce((t, p) => t + p.memBytes, 0) : null
	const free = Math.max(0, s.memTotalBytes - setAside - margin)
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
			stopped: a.parts.filter((p) => p.limitBytes === 0).length,
			cpu: a.parts.reduce((t, p) => t + (p.cpuPct ?? 0), 0),
			// What it books: what counts against the server's room (#1619, #2034), its busiest
			// moment this week plus a quarter, never its limit unless it uses that much.
			booked: a.parts.reduce((t, p) => t + (p.bookedBytes ?? p.limitBytes), 0),
		}))
		.sort((x, y) => (cpuHigh ? y.cpu - x.cpu : 0) || y.bytes - x.bytes)
	// The apps' own figures add up to more than the server counts when they are not all busy at once (#2039).
	const bookedApps = listed.reduce((t, x) => t + x.booked, 0)
	// Apps with a part in its first day count it in full until it has run a day (#2045).
	const learning = listed.filter((x) => x.a.parts.some((p) => p.learning)).map((x) => x.a.name)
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

	return (
		<div>
			<ServerHead
				s={s}
				tab="overview"
				onInstall={() => navigate({ href: `/${w.id}/new/server?name=${encodeURIComponent(s.name)}` })}
			/>
			<div className="@container mt-8.5 grid gap-8.5">
				<HelperLinkProblem s={s} />
				<ReachProblem s={s} />
				{backupGroups(alerts.data ?? [], s.id).map((a) => (
					<ProblemStrip key={a.id} tone="warn" title={a.title} cause={a.what}>
						<Go href={a.link} className={buttonVariants({ variant: 'outline', size: 'sm' })}>
							Open it
						</Go>
					</ProblemStrip>
				))}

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
								The lines stop when the helper last reported ({ago(s.lastSeenAt)}). Nothing is drawn while it
								is offline.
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
								compare={{ text: u ? `${gb(free)} room for new apps` : none }}
								chart={
									d && (
										<LineChart
											name={d.peak?.memUsedBytes ? `${s.name} memory: average and peak` : `${s.name} memory`}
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
												.replace(/^./, (c) => c.toUpperCase()) || `${gb(s.latest?.diskUsedBytes ?? 0)} used`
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
									d && <LineChart name={`${s.name} network`} values={netLine} height={64} tone="quiet" />
								}
							/>
						</ChartRow>
					</section>
				)}

				<div data-v7="v7c-grid" className="grid grid-cols-1 gap-x-12 gap-y-9 @map:grid-cols-map">
					<Section
						title="What runs here"
						count={ov.isSuccess ? apps.length : undefined}
						hint="Each app you may see, with the memory its parts use now; the bar sizes a part by its memory limit when it has one. Stackstead keeps its helper and web proxy up to date; Docker Engine updates with the server's packages."
						action={
							atLeast(w.role, 'admin') && (
								<Go href={`/${w.id}/new/app`} className={buttonVariants({ variant: 'ghost', size: 'sm' })}>
									<PlusIcon aria-hidden="true" />
									Add an app here
								</Go>
							)
						}
					>
						{ov.isPending && <p className="text-ink-2">Looking at what runs here…</p>}
						{ov.isError && (
							<p className="text-ink-2">
								The apps on {s.name} could not be read. {ov.error.message}
							</p>
						)}
						{ov.isSuccess && (
							<LinedTable
								label={`What runs on ${s.name}`}
								rows={listed}
								rowKey={(r) => r.a.projectId}
								empty="Nothing runs here yet."
								cols={[
									{
										id: 'app',
										role: 'name',
										h: 'App',
										w: 'minmax(160px, 1.3fr)',
										cell: ({ a }) => (
											<Go
												href={`/${w.id}/apps/${appKey(a.projectId)}`}
												className="group flex min-w-0 items-center gap-2.5 text-ink"
											>
												<AppTile name={a.name} row />
												<b className="font-semibold group-hover:text-brand">{a.name}</b>
												{needs(a) > 0 && (
													<span
														className="ml-1.5 grid h-4.5 min-w-4.5 place-items-center rounded-full bg-err px-1.25 text-tag font-semibold text-brand-ink tabular-nums"
														title={`${needs(a)} needs you`}
													>
														{needs(a)}
													</span>
												)}
												{needs(a) === 0 && backupsOf(a) > 0 && (
													<span
														className="ml-1.5 grid h-4.5 min-w-4.5 place-items-center rounded-full bg-warn px-1.25 text-tag font-semibold text-brand-ink tabular-nums"
														title={`${backupsOf(a)} backup ${backupsOf(a) === 1 ? 'problem' : 'problems'}`}
													>
														{backupsOf(a)}
													</span>
												)}
											</Go>
										),
									},
									{
										id: 'parts',
										h: 'Parts',
										w: '70px',
										cell: ({ a }) => `${a.parts.length} ${a.parts.length === 1 ? 'part' : 'parts'}`,
									},
									{
										id: 'memory',
										h: 'Memory: in use, counted, its limit',
										w: 'minmax(160px, 1.5fr)',
										// The limit is only its most; what counts against the server's room is
										// what it books (#2034): the owner read "2.0 of 6.1 GB set aside" as 6.1 held.
										cell: ({ a, bytes, booked, limit, noLimit, stopped }) => (
											<span className="grid min-w-0 gap-1">
												<span className="tabular-nums">
													{bytes ? gb(bytes) : '—'}
													<span className="text-ink-2"> · {gb(booked)} counted</span>
													<span className="text-ink-3">{limitWords(limit, noLimit, stopped)}</span>
												</span>
												<Meter
													pct={booked > 0 ? Math.min(100, Math.round((bytes / booked) * 100)) : 0}
													label={`${a.name}'s memory against what counts for it`}
												/>
											</span>
										),
									},
									{
										id: 'cpu',
										h: 'CPU',
										w: '56px',
										// Its parts' newest samples, as a share of the whole server.
										cell: ({ a, cpu }) =>
											a.parts.some((p) => p.cpuPct != null) ? (
												<span className="tabular-nums">{cpuWords(cpu)}</span>
											) : (
												'—'
											),
									},
									{
										id: 'share',
										h: 'Share',
										w: '56px',
										cell: ({ bytes }) => (
											<span className="tabular-nums">
												{s.memTotalBytes > 0 ? Math.round((bytes / s.memTotalBytes) * 100) : 0}%
											</span>
										),
									},
									{
										id: 'logs',
										role: 'end',
										h: '',
										hLabel: 'Logs',
										w: '84px',
										className: 'flex justify-end',
										cell: ({ a }) => (
											<Go
												href={`/${w.id}/apps/${appKey(a.projectId)}/logs`}
												aria-label={`${a.name}'s logs`}
												className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
											>
												<ScrollTextIcon className="size-4" aria-hidden="true" />
											</Go>
										),
									},
								]}
							/>
						)}
						{online && apps.length > 0 && s.memTotalBytes > 0 && (
							<p className="mt-2.5 text-note text-ink-3">
								<span className="block">{bookedOf(setAside, s.memTotalBytes, used)}</span>
								{bookedApps > setAside + 64 * 1024 ** 2 && (
									<span className="block">{togetherWords(bookedApps)}</span>
								)}
								{learning.length > 0 && <span className="block">{learningWords(learning)}</span>}
								<span className="block">
									{mem(margin)} kept free for the system and builds.
									{own != null && ` Stackstead itself uses ${mem(own)}.`}
								</span>
							</p>
						)}

						{s.dockerBehind && (
							<div className="mt-3 rounded-note bg-warn-soft px-4 py-3 text-ui">
								<p className="font-medium text-warn-ink">
									Docker Engine is behind: {s.dockerCurrent} is current
								</p>
								<p className="mt-1 text-ink-2">
									It updates with the server's packages, which Ubuntu's automatic updates skip. Upgrade it on
									the server; running apps restart once:
								</p>
								<code className="mt-1.5 block rounded-md bg-bg px-2 py-1 font-mono text-note break-all">
									{s.dockerUpgrade}
								</code>
							</div>
						)}
					</Section>
					<aside data-v7="v7-side" className="grid min-w-0 content-start gap-x-12 gap-y-8.5">
						<DiskFill ws={w.id} s={s} />
					</aside>
				</div>

				<section>
					<h2 className="mb-3 flex items-center gap-1.75 text-h2 font-semibold tracking-h2">What it is</h2>
					<FactsStrip label={`What ${s.name} is`} items={facts} />
				</section>
			</div>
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

const GiB = 1024 ** 3

/** "Counted for its apps 6.1 of 11.4 GB · in use 3.8 GB" (#1619, #2034): one unit said once when both are in it. */
export function bookedOf(booked: number, total: number, used: number): string {
	const b = mem(booked)
	const t = mem(total)
	const both = b.endsWith(' GB') && t.endsWith(' GB')
	return `Counted for its apps ${both ? b.slice(0, -3) : b} of ${t} · in use ${mem(used)}`
}

/** The limit after "counted" (#2040): what the parts with a limit add up to, and which parts have none or are not running. */
export function limitWords(limit: number, noLimit: number, stopped: number): string {
	const parts = (n: number) => `${n} ${n === 1 ? 'part' : 'parts'}`
	const out: string[] = []
	if (limit > 0) out.push(`${gb(limit)} limit`)
	if (noLimit > 0) out.push(`no limit on ${parts(noLimit)}`)
	if (stopped > 0 && limit > 0) out.push(`${parts(stopped)} not running`)
	return out.map((x) => ` · ${x}`).join('')
}

/** An app's CPU, its share of the whole server: "12%", "0.4%", "0%". */
export function cpuWords(pct: number): string {
	if (pct <= 0) return '0%'
	return pct < 1 ? `${pct.toFixed(1)}%` : `${Math.round(pct)}%`
}

/** Under the list when the apps' own figures add up to more than the server counts (#2039). */
export function togetherWords(apps: number): string {
	return `Their own figures add up to ${mem(apps)}: they are not all busy at once, so the server counts its own busiest moment.`
}

/** Under the list when apps are in their first day (#2045): why the room is lower than their use says. */
export function learningWords(names: string[]): string {
	const list =
		names.length === 1 ? names[0] : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`
	const are = names.length === 1 ? 'is' : 'are'
	return `${list} ${are} in ${names.length === 1 ? 'its' : 'their'} first day: counted at an estimate in full until ${names.length === 1 ? 'it has' : 'they have'} run a day, then at what ${names.length === 1 ? 'it uses' : 'they use'}, with the other apps.`
}
