// One server, v6 (redesign/v6/views/servers.js VIEWS.server, srvOverview): its
// figures now (CPU, memory, disk, network), one chart you switch between CPU,
// Memory, Disk (with its 90% alert line) and Network over a range, and what
// runs here (the apps by the memory their parts use). Its head and tabs (head.tsx) are shared with Settings
// (ServerSection.tsx). The range is in the address (?range=).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ChevronRightIcon } from 'lucide-react'
import { useState } from 'react'
import { ApiError } from '@/api/client'
import { overviewQuery } from '@/api/overview'
import type { MetricsRange, Server } from '@/api/types'
import { AskButton } from '@/assistant/Dock'
import type { Subject } from '@/assistant/useAssistant'
import { Figures } from '@/components/figures'
import { Go } from '@/components/link'
import { Meter } from '@/components/meter'
import { MetricChart } from '@/components/metric-chart'
import { RANGES } from '@/components/ranges'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { buttonVariants } from '@/components/ui/button'
import { ago, chartTime, gb, pct, rate } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { useAppKey } from '@/routes/apps/PartChoice'
import { ServerHead } from '@/routes/servers/head'
import { HelperLinkProblem } from '@/routes/servers/helperlink'
import { type Software, usage } from '@/routes/servers/parts'
import { metricsQuery, serverQuery } from '@/routes/servers/queries'
import { ReachProblem } from '@/routes/servers/reach'
import type { ServerBuilds } from '@/routes/servers/ServerSettings'
import { useCurrentWorkspace } from '@/workspace'

const OUTLINE = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')

/** One server's Overview. */
export function ServerPage({ id, range }: { id: string; range: MetricsRange }) {
	const w = useCurrentWorkspace()
	const appKey = useAppKey()
	const navigate = useNavigate()
	const server = useQuery(serverQuery(w.id, id))
	const s = server.data as (Server & Software & { builds?: ServerBuilds }) | undefined
	const m = useQuery({ ...metricsQuery(w.id, id, range), enabled: !!s && s.status !== 'waiting' })
	const ov = useQuery(overviewQuery(w.id, '1h'))
	const [metric, setMetric] = useState<'cpu' | 'memory' | 'disk' | 'network'>('cpu')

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
	const appsBytes = apps.reduce((t, a) => t + a.parts.reduce((v, p) => v + p.memBytes, 0), 0)
	const used = s.latest?.memUsedBytes ?? 0
	const d = m.data
	const labels = d ? d.times.map((t) => chartTime(t, range === '7d' || range === '30d')) : []
	const asPct = (vals: (number | null)[] | undefined, total: number) =>
		(vals ?? []).map((v) => (v == null ? null : pct(v, total)))
	const toMbps = (vals: (number | null)[] | undefined) =>
		(vals ?? []).map((v) => (v == null ? null : +((v * 8) / 1e6).toFixed(2)))
	// Ask the assistant about a chart: the server, the metric and the time shown.
	const explain = (metric: string): Subject | undefined =>
		d?.times.length
			? {
					label: s.name,
					context: {
						kind: 'explain',
						serverId: s.id,
						metric,
						from: d.times[0],
						to: d.times[d.times.length - 1],
					},
				}
			: undefined
	// The chart's Explain, at the left of its switches (v6 has no title over the chart).
	const chartHead = (title: string, metric?: string) => {
		const subject = metric ? explain(metric) : undefined
		return subject ? (
			<AskButton
				label="Explain"
				question={`Explain the ${title.toLowerCase()} chart: what happened in this time, and why?`}
				subject={subject}
			/>
		) : (
			<span />
		)
	}
	const online = s.status === 'online'
	const free = Math.max(0, s.memTotalBytes - used)
	const last = (vals: (number | null)[] | undefined) => [...(vals ?? [])].reverse().find((x) => x != null)
	const mbps = (rx: (number | null)[] | undefined, tx: (number | null)[] | undefined) => {
		const a = last(rx)
		const b = last(tx)
		return a == null && b == null ? '—' : ((((a ?? 0) + (b ?? 0)) * 8) / 1e6).toFixed(1)
	}
	const lastNet = (vals: (number | null)[] | undefined) => {
		const v = [...(vals ?? [])].reverse().find((x) => x != null)
		return v == null ? '—' : rate(v)
	}

	return (
		<div className="mx-auto max-w-270 py-3">
			<ServerHead
				s={s}
				tab="overview"
				onInstall={() => navigate({ href: `/${w.id}/new/server?name=${encodeURIComponent(s.name)}` })}
			/>
			<HelperLinkProblem s={s} />
			<ReachProblem s={s} />

			<div className="flex flex-col gap-x-14 xl:flex-row">
				<div className="min-w-0 xl:flex-1">
					<section aria-label="Figures" className="mt-7">
						<Figures
							items={[
								{
									label: `CPU, of ${s.cpuCount || '?'} cores`,
									value: u ? String(u.cpu) : '—',
									unit: u ? '%' : undefined,
									note: u ? `${((u.cpu * s.cpuCount) / 100).toFixed(1)} cores busy` : none,
									hint: 'How busy the processors are, averaged across all cores. Short spikes are normal; it matters when it stays above 80% for an hour.',
									live: !!u,
								},
								{
									label: 'Memory in use',
									hint: 'What runs here uses right now, the system included. Cache the system can free is not counted.',
									value: u ? String(u.mem) : '—',
									unit: u ? '%' : undefined,
									note: u ? `${gb(used)} of ${gb(s.memTotalBytes)}, ${gb(free)} free` : none,
								},
								{
									label: 'Disk',
									hint: 'Volumes and databases, images, build cache and logs. When it will be full is at its pace over the last 7 days. You get an alert when that is within 14 days, and at once within 3 days or past 95%. A full disk stops deploys and can crash databases; old images and build cache are the usual cause.',
									value: u ? String(u.disk) : '—',
									unit: u ? '%' : undefined,
									note: u
										? `${gb(s.latest?.diskUsedBytes ?? 0)} of ${gb(s.diskTotalBytes)}${fullIn(d?.fullInDays)}`
										: none,
								},
								{
									label: 'Network',
									hint: 'What the server sends and receives, in megabits per second, as of the last sample.',
									value: u ? mbps(d?.netRxBps, d?.netTxBps) : '—',
									unit: u ? 'Mb/s' : undefined,
									note: u ? `In ${lastNet(d?.netRxBps)}, out ${lastNet(d?.netTxBps)}` : none,
								},
							]}
						/>
					</section>

					{/* v6 srvOverview: the chart sits under the figures with no heading; its switch at the right. */}
					{s.status !== 'waiting' && (
						<section aria-label="Over time" className="mt-6">
							<div className="mb-2 flex flex-wrap items-center justify-between gap-2">
								{chartHead(
									{ cpu: 'CPU', memory: 'Memory', disk: 'Disk', network: 'Network' }[metric],
									metric,
								)}
								<span className="ml-auto flex flex-wrap gap-2">
									<Seg
										label="Range"
										small
										value={range}
										options={RANGES}
										onChange={(r) =>
											navigate({
												to: '/$ws/servers/$id',
												params: { ws: w.id, id: s.name },
												search: { range: r === '24h' ? undefined : r },
											})
										}
									/>
									<Seg
										label="Chart"
										small
										value={metric}
										options={[
											['cpu', 'CPU'],
											['memory', 'Memory'],
											['disk', 'Disk'],
											['network', 'Network'],
										]}
										onChange={setMetric}
									/>
								</span>
							</div>
							{s.status === 'offline' && (
								<p className="mb-3 text-note text-ink-3">
									The lines stop when the helper last reported ({ago(s.lastSeenAt)}). Nothing is drawn while
									it is offline.
								</p>
							)}
							{m.isError && <p className="text-ink-2">The charts could not be read. {m.error.message}</p>}
							{d && (
								<div>
									{metric === 'cpu' && (
										<MetricChart
											labels={labels}
											height={110}
											bare
											unit="%"
											max={100}
											label={d.peak?.cpuPct ? `${s.name} CPU: average and peak` : `${s.name} CPU`}
											area={!d.peak?.cpuPct}
											series={[
												{ key: 'cpu', name: 'Average', values: d.cpuPct },
												...(d.peak?.cpuPct
													? [{ key: 'cpuPeak', name: 'Peak', values: d.peak.cpuPct, color: 'var(--chart-3)' }]
													: []),
											]}
										/>
									)}
									{metric === 'memory' && (
										<MetricChart
											labels={labels}
											height={110}
											bare
											unit="%"
											max={100}
											label={d.peak?.memUsedBytes ? `${s.name} memory: average and peak` : `${s.name} memory`}
											area={!d.peak?.memUsedBytes}
											series={[
												{ key: 'mem', name: 'Used', values: asPct(d.memUsedBytes, s.memTotalBytes) },
												...(d.peak?.memUsedBytes
													? [
															{
																key: 'memPeak',
																name: 'Peak',
																values: asPct(d.peak.memUsedBytes, s.memTotalBytes),
																color: 'var(--chart-3)',
															},
														]
													: []),
											]}
										/>
									)}
									{metric === 'disk' && (
										<MetricChart
											labels={labels}
											height={110}
											bare
											unit="%"
											max={100}
											label={`${s.name} disk`}
											threshold={{ value: 90, label: 'Alert at 90%' }}
											series={[
												{ key: 'disk', name: 'Used', values: asPct(d.diskUsedBytes, s.diskTotalBytes) },
											]}
										/>
									)}
									{metric === 'network' && (
										<MetricChart
											labels={labels}
											height={110}
											bare
											unit=" Mb/s"
											label={`${s.name} network`}
											series={[
												{ key: 'in', name: 'In', values: toMbps(d.netRxBps) },
												{ key: 'out', name: 'Out', values: toMbps(d.netTxBps) },
											]}
										/>
									)}
								</div>
							)}
						</section>
					)}

					<Section
						title="What runs here"
						count={ov.isSuccess ? apps.length : undefined}
						hint="Each app you may see, with the memory its parts use now; the bar sizes a part by its memory limit when it has one. Stackstead keeps its helper and web proxy up to date; Docker Engine updates with the server's packages."
						className="mt-10"
					>
						{ov.isPending && <p className="text-ink-2">Looking at what runs here…</p>}
						{ov.isError && (
							<p className="text-ink-2">
								The apps on {s.name} could not be read. {ov.error.message}
							</p>
						)}
						{/* v6 srvOverview: a line per app, biggest first, with what it uses of what it may use and its share of the server. */}
						<ul className="divide-y divide-line">
							{[...apps]
								.map((a) => ({
									a,
									bytes: a.parts.reduce((t, p) => t + p.memBytes, 0),
									limit: a.parts.reduce((t, p) => t + p.limitBytes, 0),
								}))
								.sort((x, y) => y.bytes - x.bytes)
								.map(({ a, bytes, limit }) => {
									const share = s.memTotalBytes > 0 ? Math.round((bytes / s.memTotalBytes) * 100) : 0
									return (
										<li key={a.projectId}>
											<Go
												href={`/${w.id}/apps/${appKey(a.projectId)}`}
												className="-mx-3 flex min-h-13 items-center gap-3.5 rounded-xl px-3 py-2.5 transition-colors hover:bg-fill"
											>
												<AppTile name={a.name} small />
												<span className="min-w-0 flex-1">
													<b className="font-semibold">{a.name}</b>{' '}
													<span className="text-note text-ink-3">
														{a.parts.length} {a.parts.length === 1 ? 'part' : 'parts'}
													</span>
												</span>
												<span className="hidden text-note text-ink-3 tabular-nums sm:inline">
													{bytes ? gb(bytes) : '—'}
													{limit > 0 && ` of ${gb(limit)}`}
												</span>
												<Meter
													pct={share}
													label={`${a.name}'s share of ${s.name}'s memory`}
													className="hidden w-30 sm:block"
												/>
												<span className="w-9 text-right text-note tabular-nums">{share}%</span>
												<ChevronRightIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
											</Go>
										</li>
									)
								})}
							{ov.isSuccess && apps.length === 0 && (
								<li className="py-2.5 text-ink-2">No app runs here yet.</li>
							)}
						</ul>
						{online && apps.length > 0 && s.memTotalBytes > 0 && (
							<p className="mt-3 text-note text-ink-3">
								{gb(
									apps.reduce((t, a) => t + a.parts.reduce((v, p) => v + (p.limitBytes || p.memBytes), 0), 0),
								)}{' '}
								set aside for apps, {gb(Math.max(0, used - appsBytes))} for the system, {gb(free)} free. Every
								part has a limit, so one app cannot starve the rest.
							</p>
						)}

						{s.dockerBehind && (
							<div className="mt-3 rounded-xl bg-warn-soft px-4 py-3 text-ui">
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

					<Section title="What fills the disk" className="mt-10">
						<p className="flex flex-wrap items-center gap-2 text-ink-3 opacity-70">
							Apps’ data, images kept for rolling back, logs, old images nothing uses and the system, each
							with its size, and a Clean up that never touches data. <Tag>Coming soon</Tag>
						</p>
					</Section>
				</div>
				<aside className="mt-10 space-y-5 xl:mt-7 xl:w-75 xl:shrink-0" aria-label="About this server">
					{[
						s.os && ['System', `${s.os} ${s.osVersion}, ${s.arch}`, undefined, undefined],
						['Security', 'Firewall and SSH sign-in', undefined, 'security'],
						s.builds && [
							'Builds',
							`Run here, ${gb(s.builds.limits.memoryBytes)} each`,
							`At most ${s.builds.limits.slots} at a time`,
							'builds',
						],
						[
							'Backups',
							'The server itself needs none',
							"Its apps' databases and folders are backed up with their apps",
							undefined,
						],
					]
						.filter((x): x is string[] => !!x)
						.map(([label, val, note, sec]) => (
							<div key={label} className="border-line border-b pb-4 last:border-b-0">
								<p className="text-note text-ink-3">{label}</p>
								<p className="mt-0.5 font-medium">{val}</p>
								{note && <p className="mt-0.5 text-note text-ink-3">{note}</p>}
								{sec && (
									<Go
										href={`/${w.id}/servers/${s.name}/settings?sec=${sec}`}
										className="mt-1 inline-block text-note text-brand"
									>
										Change
									</Go>
								)}
							</div>
						))}
				</aside>
			</div>
		</div>
	)
}

/** When the disk will be full, as the figure's note ends: ", full in about 21 days", ", not filling", or nothing before the numbers come. */
function fullIn(days: number | null | undefined): string {
	if (days === undefined) return ''
	if (days === null) return ', not filling'
	if (days < 1) return ', full in less than a day'
	const n = Math.round(days)
	return `, full in about ${n} ${n === 1 ? 'day' : 'days'}`
}
