// The control server's "How it is doing" (#827; redesign/v7 views/servers7.js,
// srv7Cards in ctl7Overview): its CPU, memory, disk and network over a range,
// the same four cards as any server's page, measured by the control server
// itself every 15 seconds. The range is in the address (?range=).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { type ControlMachine, controlMetricsQuery } from '@/api/control'
import type { MetricsRange } from '@/api/types'
import { CHART_RANGES, ChartCard, ChartRow } from '@/components/chart-card'
import { LineChart } from '@/components/line-chart'
import { Seg } from '@/components/seg'
import { gb, pct } from '@/lib/format'
import { fullIn, steady } from '@/routes/servers/parts'
import { useCurrentWorkspace } from '@/workspace'

/** The four cards over range; machine is what the control server says about itself (undefined while it is read). */
export function ControlCharts({ machine, range }: { machine?: ControlMachine; range: MetricsRange }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const m = useQuery(controlMetricsQuery(range))
	const d = m.data
	const now = machine?.latest
	const none = 'No live data'
	const last = (vals: (number | null)[] | undefined) => [...(vals ?? [])].reverse().find((x) => x != null)
	const rx = last(d?.netRxBps)
	const tx = last(d?.netTxBps)
	const net = rx == null && tx == null ? '—' : (((rx ?? 0) + (tx ?? 0)) / 8e6).toFixed(1)
	// The rates are in bits a second (as helpers send them); the card says megabytes.
	const netLine = (d?.netRxBps ?? []).map((x, i) => {
		const t = d?.netTxBps?.[i]
		return x == null && t == null ? null : ((x ?? 0) + (t ?? 0)) / 8e6
	})
	// A disk whose size could not be read has no share to show.
	const sized = !!now && !!machine?.diskTotalBytes
	const disk = sized && machine ? pct(now.diskUsedBytes, machine.diskTotalBytes) : 0
	const diskBad = sized && disk >= 80
	const cpus = machine?.cpuCount ?? 0
	return (
		<section aria-label="How it is doing" className="min-w-0">
			<div className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
				<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">How it is doing</h2>
				<Seg
					label="Range"
					small
					value={range}
					options={CHART_RANGES}
					onChange={(r) =>
						navigate({
							to: '/$ws/control',
							params: { ws: w.id },
							search: { range: r === '24h' ? undefined : r },
						})
					}
				/>
			</div>
			{m.isError && <p className="text-ink-2">The charts could not be read. {m.error.message}</p>}
			<ChartRow>
				<ChartCard
					label="CPU"
					value={now ? `${Math.round(now.cpuPct)}%` : '—'}
					unit={now ? `of ${cpus} ${cpus === 1 ? 'CPU' : 'CPUs'}` : undefined}
					compare={{ text: now ? steady(d?.cpuPct) : none }}
					chart={
						d && (
							<LineChart
								name={d.peak?.cpuPct ? 'Control server CPU: average and peak' : 'Control server CPU'}
								values={d.cpuPct}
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
					value={now ? gb(now.memUsedBytes) : '—'}
					unit={now && machine ? `of ${gb(machine.memTotalBytes)}` : undefined}
					compare={{
						text:
							now && machine
								? `${gb(Math.max(0, machine.memTotalBytes - now.memUsedBytes))} free to set aside`
								: none,
					}}
					chart={
						d && (
							<LineChart
								name={
									d.peak?.memUsedBytes ? 'Control server memory: average and peak' : 'Control server memory'
								}
								values={d.memUsedBytes}
								peak={d.peak?.memUsedBytes}
								height={64}
								tone="quiet"
								max={d.memTotalBytes * 1.05}
								limit={d.memTotalBytes}
							/>
						)
					}
				/>
				<ChartCard
					label="Disk"
					value={sized ? String(disk) : '—'}
					unit={sized && machine ? `% of ${gb(machine.diskTotalBytes)}` : undefined}
					bad={diskBad}
					compare={{
						text: now
							? fullIn(d?.fullInDays)
									.replace(/^, /, '')
									.replace(/^./, (c) => c.toUpperCase()) || `${gb(now.diskUsedBytes)} used`
							: none,
					}}
					chart={
						d && (
							<LineChart
								name="Control server disk"
								values={d.diskUsedBytes}
								height={64}
								tone={diskBad ? 'bad' : 'quiet'}
								max={d.diskTotalBytes}
								limit={d.diskTotalBytes * 0.9}
							/>
						)
					}
				/>
				<ChartCard
					label="Network"
					value={now ? net : '—'}
					unit={now ? 'MB/s' : undefined}
					compare={{ text: now ? 'In and out' : none }}
					chart={d && <LineChart name="Control server network" values={netLine} height={64} tone="quiet" />}
				/>
			</ChartRow>
		</section>
	)
}
