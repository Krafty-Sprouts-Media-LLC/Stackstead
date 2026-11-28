// An app's Metrics, as v6 draws it (redesign/v6 apps.js tabMetrics): a range
// (Live, 24 hours, 7 days); for an app on the web, its requests a minute and
// how fast half of them are answered; then one row per part with a small CPU
// line and a small memory line under its limit, each with its value now.
// Clicking a part opens its own charts (errors, slowest answers, copies that
// stopped) below, so nothing the old tab showed is lost.
import { useQueries } from '@tanstack/react-query'
import { useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { type ServiceMetrics, serviceMetricsQuery } from '@/api/observe'
import type { MetricsRange } from '@/api/types'
import { LineChart } from '@/components/line-chart'
import { Go } from '@/components/link'
import { Seg } from '@/components/seg'
import { cn } from '@/lib/utils'
import { PartIcon } from '@/routes/apps/parts-map'
import { useCurrentWorkspace } from '@/workspace'

/** v6's three ranges; Live is the last hour. */
const RANGE_OPTIONS: [MetricsRange, string][] = [
	['1h', 'Live'],
	['24h', '24 hours'],
	['7d', '7 days'],
]

const MB = 1024 ** 2
const mbWords = (b: number) =>
	b >= 1024 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`
const last = (v: (number | null)[]) => [...v].reverse().find((x): x is number => x != null)

/** What a part is, in a few words, under its name (v6 shows its tech). */
const WHAT: Record<MapPart['role'], string> = {
	web: 'Answers visitors',
	worker: 'Works in the background',
	job: 'Runs on a schedule',
	database: 'Run by Stackstead',
	cache: 'Run by Stackstead',
	search: 'Search',
	files: 'Files',
	proxy: 'In front of the app',
}

function axisOf(range: MetricsRange): [string, string, string] {
	if (range === '1h') return ['1 hour ago', '30 min', 'now']
	if (range === '24h') return ['24 hours ago', '12 h', 'now']
	return ['7 days ago', '3 days', 'now']
}

/** The app's charts and its parts' lines. `detail` is the part whose own charts open below, by name. */
export function AppMetrics({
	parts,
	detail,
	href,
}: {
	app: string
	parts: MapPart[]
	/** The part whose own charts are open, from the address (?part=). */
	detail?: string
	/** This tab's address, to open a part's charts (?part=<name>). */
	href: string
}) {
	const w = useCurrentWorkspace()
	const [range, setRange] = useState<MetricsRange>('24h')
	const served = parts.filter((p) => p.kind !== 'outside')
	const qs = useQueries({ queries: served.map((p) => serviceMetricsQuery(w.id, p.id, range)) })
	if (served.length === 0) return <p className="text-ink-3">Nothing here yet to measure.</p>
	const byId = new Map<string, ServiceMetrics | undefined>(served.map((p, i) => [p.id, qs[i]?.data]))
	const web = served.find((p) => p.role === 'web' && p.public)
	const wm = web ? byId.get(web.id) : undefined
	const perMinute = (wm?.stepSeconds ?? 60) / 60
	const sep = href.includes('?') ? '&' : '?'
	return (
		<div>
			<div className="flex flex-wrap items-center justify-between gap-3">
				<Seg label="Range" value={range} onChange={setRange} options={RANGE_OPTIONS} />
				<span className="text-note text-ink-3">Times in your time zone.</span>
			</div>
			{wm?.requests && (
				<div className="mt-6.5 grid gap-8 md:grid-cols-2 md:gap-12">
					<div>
						<p className="text-h2 font-semibold tracking-h2">
							Requests <span className="font-medium text-ink-3">a minute</span>
						</p>
						<LineChart
							className="mt-2.5"
							name={`${web?.name}: requests a minute`}
							values={wm.requests.sum.map((v) => (v == null ? null : v / perMinute))}
							axis={axisOf(range)}
							height={90}
						/>
					</div>
					{wm.p50Ms && (
						<div>
							<p className="text-h2 font-semibold tracking-h2">
								Half answer within <span className="font-medium text-ink-3">ms</span>
							</p>
							<LineChart
								className="mt-2.5"
								name={`${web?.name}: half of the answers within, in ms`}
								values={wm.p50Ms.avg}
								axis={axisOf(range)}
								height={90}
								tone="quiet"
							/>
						</div>
					)}
				</div>
			)}
			<ul className="mt-11 divide-y divide-line" aria-label="Its parts">
				{served.map((p) => {
					const m = byId.get(p.id)
					const cpu = m ? last(m.cpu.avg) : undefined
					const mem = m ? last(m.mem.avg) : undefined
					const limit = m?.memLimitBytes || p.limitBytes
					const open = detail === p.name
					return (
						<li key={p.id} className="grid gap-x-7 gap-y-3 py-4 md:flex md:items-center">
							<Go
								href={`${href}${sep}part=${encodeURIComponent(p.name)}`}
								aria-current={open ? 'true' : undefined}
								className={cn('min-w-0 md:w-42.5 md:shrink-0', open && 'text-brand')}
							>
								<span className="flex items-center gap-1.75 font-semibold">
									<PartIcon role={p.role} className="size-3.5" />
									<span className="truncate">{p.name}</span>
								</span>
								<span className="block text-note text-ink-3">{WHAT[p.role]}</span>
							</Go>
							<div className="min-w-0 md:flex-1">
								<p className="flex justify-between text-note text-ink-3">
									CPU{' '}
									<b className="font-semibold text-ink tabular-nums">
										{cpu == null ? '—' : `${Math.round(cpu)}%`}
									</b>
								</p>
								{m && <LineChart name={`${p.name}: CPU`} values={m.cpu.avg} height={44} tone="quiet" />}
							</div>
							<div className="min-w-0 md:flex-1">
								<p className="flex justify-between text-note text-ink-3">
									Memory{limit ? `, of ${mbWords(limit)}` : ''}{' '}
									<b className="font-semibold text-ink tabular-nums">{mem == null ? '—' : mbWords(mem)}</b>
								</p>
								{m && (
									<LineChart
										name={`${p.name}: memory`}
										values={m.mem.avg}
										height={44}
										tone={limit && mem != null && mem > limit * 0.95 ? 'bad' : 'quiet'}
										max={limit ? limit * 1.08 : undefined}
										limit={limit || undefined}
									/>
								)}
							</div>
						</li>
					)
				})}
			</ul>
		</div>
	)
}
