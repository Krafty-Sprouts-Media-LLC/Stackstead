// One server, v6 (redesign/v6/views/servers.js VIEWS.server, srvOverview): its
// state in a sentence, its figures now, its charts over a range, and what runs
// here: the apps by the memory their parts use, and the software Stackstead
// keeps on it. Its head and tabs (head.tsx) are shared with Builds and
// Settings (ServerSection.tsx). The range is in the address (?range=).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { ApiError } from '@/api/client'
import { overviewQuery } from '@/api/overview'
import type { MetricsRange, Server } from '@/api/types'
import { AskButton } from '@/assistant/Dock'
import type { Subject } from '@/assistant/useAssistant'
import { MetricChart } from '@/components/metric-chart'
import { buttonVariants } from '@/components/ui/button'
import { ago, chartTime, gb, pct, rate } from '@/lib/format'
import { cn } from '@/lib/utils'
import { metricsQuery, serverQuery } from '@/routes/servers/queries'
import { useCurrentWorkspace } from '@/workspace'
import { Figures } from '../figures'
import { appHue, Lane } from '../lane'
import { Go } from '../link'
import { RANGES } from '../ranges'
import { Section } from '../section'
import { Seg } from '../seg'
import { Tag } from '../tag'
import { AddServerDialog } from './AddServerDialog'
import { ServerHead } from './head'
import { load, type Software, usage, version } from './parts'

const OUTLINE = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')

/** One server's Overview. */
export function ServerPage({ id, range }: { id: string; range: MetricsRange }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const server = useQuery(serverQuery(w.id, id))
	const [install, setInstall] = useState(false)
	const s = server.data as (Server & Software) | undefined
	const m = useQuery({ ...metricsQuery(w.id, id, range), enabled: !!s && s.status !== 'waiting' })
	const ov = useQuery(overviewQuery(w.id, '1h'))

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
				<Go href={`/w/${w.id}/servers`} className={cn(OUTLINE, 'mt-4')}>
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
	const chartHead = (title: string, metric?: string) => {
		const subject = metric ? explain(metric) : undefined
		return (
			<div className="mb-1 flex items-center justify-between gap-2">
				<p className="text-note text-ink-3">{title}</p>
				{subject && (
					<AskButton
						label="Explain"
						question={`Explain the ${title.toLowerCase()} chart: what happened in this time, and why?`}
						subject={subject}
					/>
				)}
			</div>
		)
	}
	const online = s.status === 'online'
	const free = Math.max(0, s.memTotalBytes - used)
	const lastNet = (vals: (number | null)[] | undefined) => {
		const v = [...(vals ?? [])].reverse().find((x) => x != null)
		return v == null ? '—' : rate(v)
	}

	return (
		<div className="mx-auto max-w-270 py-3">
			<ServerHead s={s} tab="overview" onInstall={() => setInstall(true)} />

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
							hint: 'Volumes and databases, images, build cache and logs. You get an alert at 90%. A full disk stops deploys and can crash databases; old images and build cache are the usual cause.',
							value: u ? String(u.disk) : '—',
							unit: u ? '%' : undefined,
							note: u ? `${gb(s.latest?.diskUsedBytes ?? 0)} of ${gb(s.diskTotalBytes)}` : none,
						},
						{
							label: 'Load, 1 minute',
							hint: `How many tasks wait for a processor. Below ${s.cpuCount || 'the number of cores'} is comfortable.`,
							value: u && s.latest ? load(s.latest.load1) : '—',
							note: u ? `Network in ${lastNet(d?.netRxBps)}, out ${lastNet(d?.netTxBps)}` : none,
						},
					]}
				/>
			</section>

			{s.status !== 'waiting' && (
				<Section
					title="Over time"
					hint="Point at a chart, or focus it and use the arrow keys, for exact values. Kept for 30 days on the control server."
					className="mt-10"
					action={
						<Seg
							label="Range"
							small
							value={range}
							options={RANGES}
							onChange={(r) =>
								navigate({
									to: '/w/$ws/servers/$id',
									params: { ws: w.id, id: s.id },
									search: { range: r === '24h' ? undefined : r },
								})
							}
						/>
					}
				>
					{s.status === 'offline' && (
						<p className="mb-3 text-note text-ink-3">
							The lines stop when the helper last reported ({ago(s.lastSeenAt)}). Nothing is drawn while it is
							offline.
						</p>
					)}
					{m.isError && <p className="text-ink-2">The charts could not be read. {m.error.message}</p>}
					{d && (
						<div className="grid gap-x-8 gap-y-6 md:grid-cols-2">
							<div>
								{chartHead('CPU', 'cpu')}
								<MetricChart
									labels={labels}
									height={140}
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
							</div>
							<div>
								{chartHead('Memory', 'memory')}
								<MetricChart
									labels={labels}
									height={140}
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
							</div>
							<div>
								{chartHead('Disk', 'disk')}
								<MetricChart
									labels={labels}
									height={140}
									unit="%"
									max={100}
									label={`${s.name} disk`}
									threshold={{ value: 90, label: 'Alert at 90%' }}
									series={[{ key: 'disk', name: 'Used', values: asPct(d.diskUsedBytes, s.diskTotalBytes) }]}
								/>
							</div>
							<div>
								{chartHead('Network')}
								<MetricChart
									labels={labels}
									height={140}
									unit=" Mb/s"
									label={`${s.name} network`}
									series={[
										{ key: 'in', name: 'In', values: toMbps(d.netRxBps) },
										{ key: 'out', name: 'Out', values: toMbps(d.netTxBps) },
									]}
								/>
							</div>
							<div>
								{chartHead(`Load average, ${s.cpuCount || '?'} cores`)}
								<MetricChart
									labels={labels}
									height={140}
									label={`${s.name} load`}
									series={[{ key: 'load', name: 'Load', values: d.load1 }]}
								/>
							</div>
						</div>
					)}
				</Section>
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
				{online && s.memTotalBytes > 0 && apps.length > 0 && (
					<Lane
						totalBytes={s.memTotalBytes}
						systemBytes={Math.max(0, used - appsBytes)}
						apps={apps.map((a) => ({
							id: a.projectId,
							name: a.name,
							href: `/w/${w.id}/projects/${a.projectId}`,
							hue: appHue(a.name),
							parts: a.parts.map((p) => ({
								name: p.name,
								bytes: p.limitBytes || p.memBytes,
								data: p.kind === 'database',
								bad: false,
								live: false,
							})),
						}))}
					/>
				)}
				<ul className="mt-2 divide-y divide-line">
					{apps.map((a) => {
						const bytes = a.parts.reduce((t, p) => t + p.memBytes, 0)
						return (
							<li key={a.projectId} className="flex items-center gap-3 py-2.5">
								<Go href={`/w/${w.id}/projects/${a.projectId}`} className="font-medium hover:text-brand">
									{a.name}
								</Go>
								<span className="text-note text-ink-3">
									{a.parts.length} {a.parts.length === 1 ? 'part' : 'parts'}
								</span>
								<span className="ml-auto text-note text-ink-3 tabular-nums">{bytes ? gb(bytes) : '—'}</span>
							</li>
						)
					})}
					{ov.isSuccess && apps.length === 0 && <li className="py-2.5 text-ink-2">No app runs here yet.</li>}
				</ul>
				<dl className="mt-4 grid gap-3 text-ui sm:grid-cols-3">
					{(
						[
							['Stackstead helper', s.agentVersion && version(s.agentVersion)],
							['Docker Engine', s.dockerVersion],
							['Web proxy', s.caddyVersion],
						] as const
					).map(([label, v]) => (
						<div key={label}>
							<dt className="text-note text-ink-3">{label}</dt>
							<dd className="font-mono">
								{v || <span className="font-sans text-ink-3">Not reported yet</span>}
							</dd>
						</div>
					))}
				</dl>
				{s.dockerBehind && (
					<div className="mt-3 rounded-xl bg-warn-soft px-4 py-3 text-ui">
						<p className="font-medium text-warn-ink">Docker Engine is behind: {s.dockerCurrent} is current</p>
						<p className="mt-1 text-ink-2">
							It updates with the server's packages, which Ubuntu's automatic updates skip. Upgrade it on the
							server; running apps restart once:
						</p>
						<code className="mt-1.5 block rounded-md bg-bg px-2 py-1 font-mono text-note break-all">
							{s.dockerUpgrade}
						</code>
					</div>
				)}
			</Section>

			<Section title="What fills the disk" className="mt-10">
				<p className="flex flex-wrap items-center gap-2 text-ink-3 opacity-70">
					Apps’ data, images kept for rolling back, logs, old images nothing uses and the system, each with
					its size, and a Clean up that never touches data. <Tag>Coming soon</Tag>
				</p>
			</Section>
			<AddServerDialog ws={w.id} open={install} onOpenChange={setInstall} name={s.name} />
		</div>
	)
}
