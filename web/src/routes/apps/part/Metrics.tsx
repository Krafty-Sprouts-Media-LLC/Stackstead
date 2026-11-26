// A part's Metrics, v6 (first drawn in redesign/v3/service-metrics.html): CPU and memory with
// their peaks (its copies on every server added up), and for a service with
// a site its requests, errors and response times; the copies that stopped
// are listed under the charts.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import type { Service } from '@/api/apps'
import { type MetricsCompare, serviceMetricsQuery } from '@/api/observe'
import type { MetricsRange } from '@/api/types'
import { AskButton } from '@/assistant/Dock'
import type { Subject } from '@/assistant/useAssistant'
import { type ChartSeries, MetricChart } from '@/components/metric-chart'
import { RANGES } from '@/components/ranges'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { useCurrentWorkspace } from '@/workspace'

const mb = (v: number | null) => (v == null ? null : +(v / 1e6).toFixed(1))

function label(iso: string, range: MetricsRange): string {
	const d = new Date(iso)
	return range === '7d' || range === '30d'
		? d.toLocaleDateString(undefined, { day: 'numeric', month: 'short' })
		: d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
}

function Chart({
	title,
	note,
	explain,
	compared,
	children,
}: {
	title: string
	note?: string
	/** Against yesterday is on: a legend says which line is which. */
	compared?: string
	/** The Explain shortcut: what the chart shows, as IDs and a range. */
	explain?: Subject
	children: React.ReactNode
}) {
	return (
		<section className="min-w-0" aria-label={title}>
			<div className="mb-2 flex items-baseline gap-2">
				<h3 className="text-ui font-semibold">{title}</h3>
				{note && <span className="text-note text-ink-3">{note}</span>}
				{explain && (
					<AskButton
						className="ml-auto"
						label="Explain"
						question={`Explain the ${title.toLowerCase()} chart: what happened in this time, and why?`}
						subject={explain}
					/>
				)}
			</div>
			{children}
			{compared && (
				<p className="mt-1 flex gap-4 text-note text-ink-3">
					<span className="flex items-center gap-1.5">
						<i aria-hidden className="inline-block h-0.5 w-4 bg-brand" />
						Today
					</span>
					<span className="flex items-center gap-1.5">
						<i aria-hidden className="inline-block w-4 border-t-2 border-dashed border-ink-3" />
						{compared}
					</span>
				</p>
			)}
		</section>
	)
}

/** The switch's two names for each range that can be compared. */
const COMPARE: Partial<
	Record<MetricsRange, { mode: MetricsCompare; off: string; on: string; legend: string }>
> = {
	'24h': { mode: 'day', off: 'Just today', on: 'Against yesterday', legend: 'Yesterday, same hours' },
	'7d': {
		mode: 'week',
		off: 'Just this week',
		on: 'Against the week before',
		legend: 'The week before, same days',
	},
}

/** The dashed line of a series: its values from the same measure earlier. */
function before(name: string, values: (number | null)[] | undefined): ChartSeries[] {
	return values ? [{ key: 'before', name, values, dashed: true }] : []
}

/** The Metrics section of a service. */
export function MetricsTab({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const [range, setRange] = useState<MetricsRange>('24h')
	const [against, setAgainst] = useState(false)
	const cmp = COMPARE[range]
	const compare = against ? cmp?.mode : undefined
	const legend = compare ? cmp?.legend : undefined
	const q = useQuery(serviceMetricsQuery(w.id, s.id, range, compare))
	const m = q.data
	const labels = (m?.times ?? []).map((t) => label(t, range))
	const explain = (metric: string): Subject | undefined =>
		m?.times.length
			? {
					label: s.name,
					context: {
						kind: 'explain',
						serviceId: s.id,
						metric,
						from: m.times[0],
						to: m.times[m.times.length - 1],
					},
				}
			: undefined
	return (
		<div className="grid gap-8">
			<div className="flex flex-wrap items-center gap-3">
				<p className="text-ui text-ink-2">
					{q.isError
						? 'The charts could not be read.'
						: 'Each point is the average of its time; the lighter line is the highest reading in it.'}
				</p>
				<span className="ml-auto flex flex-wrap items-center gap-3">
					{cmp && (
						<Seg
							label="Compare"
							small
							value={against ? 'on' : 'off'}
							options={[
								['off', cmp.off],
								['on', cmp.on],
							]}
							onChange={(v) => setAgainst(v === 'on')}
						/>
					)}
					<Seg label="Time range" small value={range} options={RANGES} onChange={setRange} />
				</span>
			</div>
			{m && (
				<>
					{m.requests && (
						<div className="grid gap-4 lg:grid-cols-3">
							<Chart
								title="Requests"
								note="per time on the chart"
								explain={explain('requests')}
								compared={legend}
							>
								<MetricChart
									labels={labels}
									height={150}
									label={`${s.name} requests`}
									series={[
										{ key: 'req', name: 'Requests', values: m.requests.sum },
										...before('Requests, earlier', m.requests.before),
									]}
								/>
							</Chart>
							<Chart
								title="Errors"
								note="answers in the 400s and 500s"
								explain={explain('errors')}
								compared={legend}
							>
								<MetricChart
									labels={labels}
									height={150}
									area={false}
									label={`${s.name} errors`}
									series={[
										{
											key: 'r5',
											name: 'Server errors (5xx)',
											values: m.r5xx?.sum ?? [],
											color: 'var(--destructive)',
										},
										{ key: 'r4', name: 'Client errors (4xx)', values: m.r4xx?.sum ?? [] },
										...before('Server errors, earlier', m.r5xx?.before),
									]}
								/>
							</Chart>
							<Chart
								title="Response time"
								note="half answer within the median"
								explain={explain('response_time')}
								compared={legend}
							>
								<MetricChart
									labels={labels}
									height={150}
									unit=" ms"
									area={false}
									label={`${s.name} response time`}
									series={[
										{ key: 'p50', name: 'Median', values: m.p50Ms?.avg ?? [] },
										{ key: 'p95', name: 'Slowest 5%', values: m.p95Ms?.avg ?? [] },
										...before('Median, earlier', m.p50Ms?.before),
									]}
								/>
							</Chart>
						</div>
					)}
					<div className="grid gap-4 lg:grid-cols-2">
						<Chart title="CPU" note="share of the server" explain={explain('cpu')} compared={legend}>
							<MetricChart
								labels={labels}
								height={150}
								unit="%"
								area={false}
								label={`${s.name} CPU: average and peak`}
								series={[
									{ key: 'cpu', name: 'Average', values: m.cpu.avg },
									{ key: 'cpuPeak', name: 'Peak', values: m.cpu.peak, color: 'var(--chart-3)' },
									...before('Average, earlier', m.cpu.before),
								]}
							/>
						</Chart>
						<Chart
							title="Memory"
							explain={explain('memory')}
							compared={legend}
							note={m.memLimitBytes ? `of ${(m.memLimitBytes / 1e6).toFixed(0)} MB` : undefined}
						>
							<MetricChart
								labels={labels}
								height={150}
								unit=" MB"
								area={false}
								label={`${s.name} memory: average and peak`}
								threshold={m.memLimitBytes ? { value: m.memLimitBytes / 1e6, label: 'Limit' } : undefined}
								series={[
									{ key: 'mem', name: 'Average', values: m.mem.avg.map(mb) },
									{ key: 'memPeak', name: 'Peak', values: m.mem.peak.map(mb), color: 'var(--chart-3)' },
									...before('Average, earlier', m.mem.before?.map(mb)),
								]}
							/>
						</Chart>
					</div>
					<Section title="Copies that stopped" count={m.deaths.length} hint="In this time range.">
						{m.deaths.length === 0 ? (
							<p className="text-ui text-ink-2">None. Every copy kept running.</p>
						) : (
							<ul className="divide-y divide-line">
								{m.deaths
									.slice(-20)
									.reverse()
									.map((d) => (
										<li key={d.at} className="py-2 text-ui">
											<b className="font-medium">{new Date(d.at).toLocaleString()}</b>
											<span className="text-ink-2">
												{d.exitCode === null ? ', restarted by Docker' : `, exit code ${d.exitCode}`}
											</span>
											{d.exitCode === 137 && (
												<span className="text-ink-3"> (stopped from outside, often for memory)</span>
											)}
										</li>
									))}
							</ul>
						)}
					</Section>
				</>
			)}
		</div>
	)
}
