// One app's Performance (redesign/v10 performance.js performance8 on an app's Overview): the
// Overview's panel, fed by the app's own figures. Requests, response time and the share that
// failed come from the part the internet reaches (its proxy's counts); uptime from the checks of
// that app's addresses; memory, kept from the earlier Overview's fourth card, is every part it
// runs, summed, against their limits. Each range compares with a day earlier (a week for 7 days);
// 30 days has nothing before it. An app nothing reaches from the internet shows memory and uptime.
import { useQueries, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { type MetricsCompare, type ServiceMetrics, serviceMetricsQuery } from '@/api/observe'
import { uptimeQuery } from '@/api/uptime'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { meanOf } from '@/components/chart-card'
import { memWords, sumSeries } from '@/routes/apps/overview-how'
import {
	change,
	type ExtraFigure,
	type Metric,
	type PerfData,
	type PerfEvent,
	PerformancePanel,
	type PerfRange,
} from '@/routes/home/overview-performance'

export const RANGES: [PerfRange, string][] = [
	['1h', '1h'],
	['24h', '24h'],
	['7d', '7d'],
	['30d', '30d'],
]

/** The web part's metrics as the panel's traffic: its requests, its failures (5xx) and its middle answer time. */
export function trafficOf(m: ServiceMetrics | undefined): PerfData | undefined {
	if (!m) return undefined
	const nothing = m.times.map(() => null)
	return {
		stepSeconds: m.stepSeconds,
		times: m.times,
		traffic: {
			requests: m.requests?.sum ?? nothing,
			r5xx: m.r5xx?.sum ?? nothing,
			p50Ms: m.p50Ms?.avg ?? nothing,
		},
		before: m.requests?.before
			? {
					requests: m.requests.before,
					r5xx: m.r5xx?.before ?? nothing,
					p50Ms: m.p50Ms?.before ?? nothing,
				}
			: undefined,
	}
}

/** The Performance panel of one app, for the parts of the copy shown. */
export function AppPerformance({
	ws,
	app,
	keep = '',
	appName,
	parts,
	range: asked,
	onRange,
	compare: comparing,
	onCompare,
	events,
	onPick,
	onAsk,
}: {
	ws: string
	/** The app's address name, for All metrics; none on the page that is all metrics. */
	app?: string
	/** `?env=<name>` when the copy shown is not the main one, so All metrics stays on it. */
	keep?: string
	appName: string
	parts: MapPart[]
	/** The range and the comparison, when the page around it shares them. */
	range?: PerfRange
	onRange?: (r: PerfRange) => void
	compare?: boolean
	onCompare?: (on: boolean) => void
	/** Deploys and stops, marked on the chart. */
	events?: PerfEvent[]
	/** Pressing a point of the chart chooses its moment. */
	onPick?: (at: string) => void
	/** Asks with the page's own context, in place of the plain question. */
	onAsk?: () => void
}) {
	const [ownRange, setOwnRange] = useState<PerfRange>('24h')
	const range = asked ?? ownRange
	const [metric, setMetric] = useState<Metric>('requests')
	const [ownCompare, setOwnCompare] = useState(true)
	const compare = comparing ?? ownCompare
	const assistant = useOptionalAssistant()
	const against: MetricsCompare | undefined = range === '30d' ? undefined : range === '7d' ? 'week' : 'day'
	const own = parts.filter((p) => p.kind !== 'outside')
	const web = own.find((p) => p.public && p.role !== 'database')
	const qs = useQueries({ queries: own.map((p) => serviceMetricsQuery(ws, p.id, range, against)) })
	const byId = new Map<string, ServiceMetrics | undefined>(own.map((p, i) => [p.id, qs[i]?.data]))
	const failed = web ? !!qs[own.indexOf(web)]?.isError : false
	const checks = useQuery(uptimeQuery(ws))
	const mine = checks.data?.filter((c) => own.some((p) => p.id === c.serviceId))

	// Memory: every part's line summed, read once each part has answered; never 0 before.
	const all = own.map((p) => byId.get(p.id))
	const read = all.length > 0 && all.every(Boolean)
	const mem = read ? sumSeries(all.map((m) => m?.mem.avg)) : []
	const memBefore = read && against ? sumSeries(all.map((m) => m?.mem.before)) : undefined
	const memNow = read ? meanOf(mem) : undefined
	const memLimit = own.reduce((t, p) => t + p.limitBytes, 0)
	const extra: ExtraFigure[] = own.length
		? [
				{
					id: 'memory',
					name: 'Memory',
					value: memNow == null ? '—' : memWords(memNow),
					moved: change(memNow, memBefore ? meanOf(memBefore) : undefined),
					note: memLimit > 0 && memNow != null && (
						<small className="ml-1.5 text-tag text-ink-3 @max-perf-s:ml-0 @max-perf-s:block">
							of {memWords(memLimit)}
						</small>
					),
					now: mem,
					before: memBefore,
					fmt: (v) => memWords(v),
					legend: 'Memory of every part',
					max: memLimit || undefined,
				},
			]
		: []
	const chosen: Metric = !own.length
		? 'uptime'
		: !web && ['requests', 'time', 'errors'].includes(metric)
			? 'memory'
			: metric

	return (
		<PerformancePanel
			range={range}
			onRange={onRange ?? setOwnRange}
			metric={chosen}
			onMetric={setMetric}
			compare={compare}
			onCompare={onCompare ?? setOwnCompare}
			// With no part on the internet its traffic is not shown, but the memory line still needs its times.
			overview={trafficOf(byId.get((web ?? own[0])?.id ?? ''))}
			failed={failed}
			checks={mine}
			ranges={RANGES}
			extra={extra}
			about={appName}
			all={app && `/${ws}/apps/${app}/metrics${keep}`}
			events={events}
			onPick={onPick}
			slowest={meanOf(byId.get(web?.id ?? '')?.p95Ms?.avg)}
			noTraffic={web ? undefined : 'Nothing reaches it from the internet'}
			onAsk={
				assistant
					? (q) => {
							if (onAsk) return onAsk()
							assistant.setOpen(true)
							void assistant.ask(q)
						}
					: undefined
			}
		/>
	)
}
