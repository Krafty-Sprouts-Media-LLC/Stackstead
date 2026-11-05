// Service overview tab: what needs attention here, health charts, recent
// deployments, latest log lines, replicas, workers, storage, connections.
import { useMemo, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { IssueItem } from '../../components/issues'
import { A, DepStatus, Dot, Explain, Hint, Panel, RangePicker, SimpleTable, Status, svcTone, type Tone } from '../../components/kit'
import { MetricChart, type ChartSeries } from '../../components/metric-chart'
import { type Range, series, type SeriesOptions } from '../../data/series'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { depHref, svcHref, typeLabel } from './common'
import { genLogs, LogView } from './logs'

/** Where the helper had no samples: while a service slept, or while it was restarting. */
export function gapFor(s: Service): { gap?: SeriesOptions['gap']; note?: string } {
	if (s.status === 'sleeping') return { gap: { fromMin: 320, toMin: 0 }, note: 'No samples while it sleeps (since about 5 h ago).' }
	if (s.status === 'stopped') return { gap: { fromMin: 30, toMin: 0 }, note: 'No samples while it is stopped.' }
	if (s.id === 'automations') return { gap: { fromMin: 50, toMin: 36 }, note: 'The gap is when it stopped answering and auto-heal restarted it.' }
	return {}
}

/** The four health series every app has, shaped by its state. */
export function healthSeries(s: Service, range: Range) {
	const { gap } = gapFor(s)
	const deg = s.status === 'degraded'
	const asleep = s.status === 'sleeping' || s.status === 'stopped'
	const rpsB = asleep ? 0.3 : (s.rps ?? 0)
	const p95B = asleep ? 600 : (s.p95 ?? 200)
	const cpuB = asleep ? 3 : s.cpu
	const memB = asleep ? 190 : s.memMb
	return {
		rps: series('rps' + s.id, range, rpsB, rpsB * 0.5, rpsB * 0.3, { min: 0, gap }),
		p95: series('p95' + s.id, range, p95B * (deg ? 0.45 : 1), p95B * 0.15, p95B * 0.2, { min: 10, dp: 0, spike: deg ? { withinMin: 85, add: p95B * 0.6 } : undefined, gap }),
		cpu: series('cpu' + s.id, range, cpuB * (deg ? 0.6 : 1), Math.max(2, cpuB * 0.3), Math.max(2, cpuB * 0.3), { min: 0, max: 100, spike: deg ? { withinMin: 85, add: 35 } : undefined, gap }),
		mem: series('mem' + s.id, range, memB, memB * 0.05, memB * 0.05, { min: 0, dp: 0, gap }),
	}
}

/** v2's metricPanel: title, current value, a line under it, the chart. */
export function MetricPanel({
	title,
	value,
	sub,
	explainQ,
	series: ser,
	unit,
	max,
	threshold,
	fmt,
	height = 120,
}: {
	title: string
	value: ReactNode
	sub?: ReactNode
	explainQ?: string
	series: ChartSeries[]
	unit?: string
	max?: number
	threshold?: { value: number; label: string }
	fmt?: (v: number) => string
	height?: number
}) {
	const { range } = useApp()
	return (
		<Panel>
			<div className="mb-3 flex items-start justify-between gap-2">
				<div className="min-w-0">
					<div className="text-[12px] text-muted-foreground">{title}</div>
					<div className="mt-0.5 text-lg font-semibold tabular-nums">{value}</div>
					{sub && <div className="text-[12px] text-muted-foreground">{sub}</div>}
				</div>
				{explainQ && <Explain q={explainQ} />}
			</div>
			<MetricChart series={ser} range={range} unit={unit} max={max} threshold={threshold} fmt={fmt} height={height} label={title} />
		</Panel>
	)
}

export function OverviewTab({ s }: { s: Service }) {
	const { ws, range, svc } = useApp()
	const h = healthSeries(s, range)
	const { note } = gapFor(s)
	const deps = ws.deployments.filter((d) => d.svc === s.id).slice(0, 4)
	const issues = ws.issues.filter((i) => i.target === s.id)
	const logs = useMemo(() => genLogs(s, 12), [s])
	const asleep = s.status === 'sleeping' || s.status === 'stopped'
	const replicaTone: Tone = asleep ? 'idle' : s.status === 'degraded' ? 'warn' : 'ok'
	const replicaWord = s.status === 'sleeping' ? 'Sleeping' : s.status === 'stopped' ? 'Stopped' : s.status === 'degraded' ? 'Throttled' : 'Running'

	return (
		<>
			{issues.length > 0 && (
				<Panel className="mb-5" title="Needs attention" pad={false}>
					<ul className="divide-y">
						{issues.map((x) => (
							<IssueItem key={x.id} x={x} />
						))}
					</ul>
				</Panel>
			)}

			<div className="mb-3 flex flex-wrap items-center justify-between gap-2">
				<div>
					<h2 className="text-sm font-semibold">Health</h2>
					{note && <p className="text-[12px] text-muted-foreground">{note}</p>}
				</div>
				<RangePicker />
			</div>
			<div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
				<MetricPanel title="Requests per second" value={asleep ? '0' : `${s.rps}`} sub="Across all replicas" series={[{ key: 'rps', name: 'req/s', values: h.rps }]} fmt={(v) => v.toFixed(1)} />
				<MetricPanel
					title="Response time (p95)"
					value={asleep ? 'n/a' : `${s.p95} ms`}
					sub={s.status === 'degraded' ? '4.5× slower than usual' : asleep ? 'Not answering while asleep' : 'Normal'}
					series={[{ key: 'p95', name: 'p95', values: h.p95 }]}
					unit=" ms"
					threshold={{ value: 1000, label: 'alert at 1 s' }}
					explainQ={s.status === 'degraded' ? `Why is ${s.name} slow?` : undefined}
				/>
				<MetricPanel title="CPU, % of limit" value={`${s.cpu}%`} sub={`Limit: ${s.cpuLimit} core${s.cpuLimit > 1 ? 's' : ''}`} series={[{ key: 'cpu', name: 'CPU', values: h.cpu }]} unit="%" max={100} />
				<MetricPanel
					title="Memory"
					value={`${s.memMb} MB`}
					sub={`${Math.round((s.memMb / s.memLimitMb) * 100)}% of ${s.memLimitMb} MB limit`}
					series={[{ key: 'mem', name: 'Memory', values: h.mem }]}
					unit=" MB"
					max={s.memLimitMb}
				/>
			</div>

			<div className="mt-5 grid gap-5 xl:grid-cols-3">
				<div className="min-w-0 space-y-5 xl:col-span-2">
					<Panel
						title="Recent deployments"
						pad={false}
						actions={
							<Button variant="ghost" size="sm" nativeButton={false} render={<a href={`#/service/${s.id}?tab=deployments`} />}>
								All
							</Button>
						}
					>
						<div className="overflow-x-auto">
							<SimpleTable
								rows={deps}
								empty="No deployments yet. Press Deploy to release the current version."
								cols={[
									{ h: 'Status', cell: (d) => <DepStatus status={d.status} /> },
									{ h: 'Change', cell: (d) => <A to={depHref(d)}>{d.msg}</A> },
									{ h: 'By', className: 'hidden sm:table-cell', cell: (d) => d.by },
									{ h: 'When', cell: (d) => <span className="whitespace-nowrap">{d.started}</span> },
								]}
							/>
						</div>
					</Panel>
					<Panel
						title="Latest log lines"
						actions={
							<>
								<Explain q={`Summarise the last hour of ${s.name} logs`} label="Explain logs" />
								<Button variant="ghost" size="sm" nativeButton={false} render={<a href={`#/service/${s.id}?tab=logs`} />}>
									Open logs
								</Button>
							</>
						}
					>
						<LogView lines={asleep ? [] : logs} height="h-[240px]" empty={asleep ? 'No new lines while it is not running.' : undefined} />
					</Panel>
				</div>
				<div className="min-w-0 space-y-5">
					<Panel title="Replicas" pad={false}>
						<SimpleTable
							rows={Array.from({ length: s.replicas ?? 1 }, (_, i) => `${s.name}-${i + 1}`)}
							cols={[
								{ h: 'Name', cell: (n) => <span className="font-mono text-[12px]">{n}</span> },
								{ h: 'Status', cell: () => <Status tone={replicaTone}>{replicaWord}</Status> },
								{ h: 'CPU', cell: () => `${s.cpu}%` },
								{ h: 'Up', cell: () => (asleep ? 'n/a' : '1 h 22 m') },
							]}
						/>
					</Panel>
					{s.workers && s.workers.length > 0 && (
						<Panel title="Workers" hint="Background processes that share this service's code and settings." pad={false}>
							<SimpleTable
								rows={s.workers}
								cols={[
									{
										h: 'Process',
										cell: (x) => (
											<>
												<b>{x.name}</b>
												<div className="font-mono text-[11px] text-muted-foreground">{x.cmd}</div>
											</>
										),
									},
									{ h: 'Status', cell: () => (asleep ? <Status tone="idle">Stopped</Status> : <Status tone="ok">Running</Status>) },
								]}
							/>
						</Panel>
					)}
					<Panel title="Storage" pad={false}>
						{s.volumes && s.volumes.length ? (
							<SimpleTable
								rows={s.volumes}
								cols={[
									{
										h: 'Volume',
										cell: (v) => (
											<>
												<span className="font-mono text-[12px]">{v.name}</span>
												<div className="font-mono text-[11px] text-muted-foreground">{v.mount}</div>
											</>
										),
									},
									{ h: 'Size', cell: (v) => <span className="whitespace-nowrap">{v.size}</span> },
								]}
							/>
						) : (
							<p className="px-4 py-4 text-[13px] text-muted-foreground">No persistent storage. The service keeps no files between deploys.</p>
						)}
					</Panel>
					{s.depends && s.depends.length > 0 && (
						<Panel title="Connects to">
							<div className="space-y-1.5">
								{s.depends.map((d) => {
									const x = svc(d)
									if (!x) return null
									return (
										<a key={d} href={svcHref(x)} className="flex items-center gap-2 text-[13px] hover:underline">
											<Dot tone={svcTone(x.status)} />
											<span className="font-mono">{d}</span>
											<span className="text-muted-foreground">{x.engine ?? typeLabel(x)}</span>
											<span className="sr-only">, {x.status}</span>
										</a>
									)
								})}
							</div>
							<Hint className="mt-2">Reached by name on the environment's private network.</Hint>
						</Panel>
					)}
				</div>
			</div>
		</>
	)
}
