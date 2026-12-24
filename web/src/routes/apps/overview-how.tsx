// How an app is doing, V7 (the v7 drawing views/apps.js tabOverview "version c",
// approved 2026-11-30): four chart cards across the width, each with its number
// now, one line against the same hours yesterday (last week on a week's chart)
// and a real chart of the period. Requests a minute, the share that failed and
// how fast half are answered come from the app's web part; memory is every part
// it runs, against what they are set to use. An app with no web part shows memory
// alone. The range (Live, 24 hours, 7 days) sits once above the cards.
import { useQueries } from '@tanstack/react-query'
import { useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { type MetricsCompare, type ServiceMetrics, serviceMetricsQuery } from '@/api/observe'
import type { MetricsRange } from '@/api/types'
import { CHART_RANGES, ChartCard, compareWithBefore, meanOf } from '@/components/chart-card'
import { Glyph } from '@/components/glyph'
import { LineChart } from '@/components/line-chart'
import { Go } from '@/components/link'
import { MORE } from '@/components/section'
import { Seg } from '@/components/seg'

type Values = (number | null)[]

const MB = 1024 ** 2
/** Memory in words: "300 MB", "1.5 GB". */
export const memWords = (b: number) =>
	b >= 1024 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`

/** True when a series has at least one number to draw. */
const has = (v: Values | undefined) => !!v?.some((x) => x != null)

const lastOf = (v: Values | undefined) => [...(v ?? [])].reverse().find((x): x is number => x != null)

/** Point by point a / b × k; null where either is missing or b is 0. */
function ratio(a: Values | undefined, b: Values | undefined, k: number): Values {
	return (b ?? []).map((d, i) => {
		const n = a?.[i]
		return n == null || d == null || d === 0 ? null : (n / d) * k
	})
}

/** Point by point sum of several series; null where every series is missing. */
export function sumSeries(list: (Values | undefined)[]): Values {
	const len = Math.max(0, ...list.map((v) => v?.length ?? 0))
	return Array.from({ length: len }, (_, i) => {
		const known = list.map((v) => v?.[i]).filter((x): x is number => x != null)
		return known.length ? known.reduce((a, b) => a + b, 0) : null
	})
}

/** The share that failed over a whole period: every failure over every request. */
function failedShare(failed: Values | undefined, all: Values | undefined): number | undefined {
	const f = (failed ?? []).reduce<number>((t, v) => t + (v ?? 0), 0)
	const n = (all ?? []).reduce<number>((t, v) => t + (v ?? 0), 0)
	return n > 0 ? (f / n) * 100 : undefined
}

const pctWords = (v: number) => (v < 10 ? v.toFixed(1) : String(Math.round(v)))

/** The four cards and their range, for the parts of the copy shown. */
export function HowItIsDoing({ ws, app, parts }: { ws: string; app: string; parts: MapPart[] }) {
	const [range, setRange] = useState<MetricsRange>('1h')
	const compare: MetricsCompare = range === '7d' ? 'week' : 'day'
	const when = compare === 'week' ? 'last week' : 'yesterday'
	const own = parts.filter((p) => p.kind !== 'outside')
	const qs = useQueries({ queries: own.map((p) => serviceMetricsQuery(ws, p.id, range, compare)) })
	const byId = new Map<string, ServiceMetrics | undefined>(own.map((p, i) => [p.id, qs[i]?.data]))
	const web = own.find((p) => p.role === 'web' && p.public)
	const wm = web ? byId.get(web.id) : undefined
	const perMinute = (wm?.stepSeconds ?? 60) / 60

	const req = wm?.requests ? wm.requests.sum.map((v) => (v == null ? null : v / perMinute)) : undefined
	const reqBefore = wm?.requests?.before?.map((v) => (v == null ? null : v / perMinute))
	const failed = wm?.requests ? ratio(wm.r5xx?.sum, wm.requests.sum, 100) : undefined
	const failedNow = failedShare(wm?.r5xx?.sum, wm?.requests?.sum)
	const failedBefore = failedShare(wm?.r5xx?.before, wm?.requests?.before)
	const failing = failedNow != null && failedNow >= 1
	const ms = wm?.p50Ms?.avg

	const memUsed = own.reduce((t, p) => t + p.memBytes, 0)
	const memLimit = own.reduce((t, p) => t + p.limitBytes, 0)
	const mems = own.map((p) => byId.get(p.id))
	const memSeries = sumSeries(mems.map((m) => m?.mem.avg))
	const memBefore = sumSeries(mems.map((m) => m?.mem.before))
	const nearLimit = memLimit > 0 && memUsed >= memLimit * 0.9

	return (
		<section aria-label="How it is doing" data-match="v7c-how" className="min-w-0">
			<div data-match="sec-h" className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
				<h2 data-match="h2" className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">
					How it is doing
				</h2>
				<div className="flex items-center gap-3.5">
					<Seg label="Range" value={range} onChange={setRange} options={CHART_RANGES} small />
					<Go href={`/${ws}/apps/${app}/metrics`} className={MORE}>
						Every chart
						<Glyph name="arrow" className="size-3.5" aria-hidden="true" />
					</Go>
				</div>
			</div>
			<div
				data-match="v7c-charts"
				className="grid grid-cols-1 gap-3.5 @charts-2:grid-cols-2 @charts-4:grid-cols-4"
			>
				{web && (
					<>
						<ChartCard
							label="Requests a minute"
							value={lastOf(req) == null ? '—' : Math.round(lastOf(req) ?? 0).toLocaleString('en')}
							compare={compareWithBefore({
								now: meanOf(req),
								before: meanOf(reqBefore),
								kind: 'count',
								when,
							})}
							chart={
								has(req) &&
								req && <LineChart name={`${web.name}: requests a minute`} values={req} height={64} />
							}
						/>
						<ChartCard
							label="Failed"
							value={failedNow == null ? '—' : pctWords(failedNow)}
							unit={failedNow == null ? undefined : '%'}
							bad={failing}
							compare={compareWithBefore({ now: failedNow, before: failedBefore, kind: 'pct', when })}
							chart={
								has(failed) &&
								failed && (
									<LineChart
										name={`${web.name}: share of answers that failed`}
										values={failed}
										height={64}
										tone={failing ? 'bad' : 'quiet'}
									/>
								)
							}
						/>
						<ChartCard
							label="Half answer within"
							value={lastOf(ms) == null ? '—' : Math.round(lastOf(ms) ?? 0)}
							unit={lastOf(ms) == null ? undefined : 'ms'}
							compare={compareWithBefore({
								now: meanOf(ms),
								before: meanOf(wm?.p50Ms?.before),
								kind: 'ms',
								when,
							})}
							chart={
								has(ms) &&
								ms && (
									<LineChart
										name={`${web.name}: half of the answers within, in ms`}
										values={ms}
										height={64}
										tone="quiet"
									/>
								)
							}
						/>
					</>
				)}
				<ChartCard
					label="Memory"
					value={memUsed ? memWords(memUsed) : '—'}
					unit={memUsed && memLimit ? `of ${memWords(memLimit)}` : undefined}
					bad={nearLimit}
					compare={compareWithBefore({
						now: meanOf(memSeries),
						before: meanOf(memBefore),
						kind: 'count',
						when,
						upIsBad: true,
					})}
					chart={
						has(memSeries) && (
							<LineChart
								name="Memory of every part"
								values={memSeries}
								height={64}
								tone={nearLimit ? 'bad' : 'quiet'}
								max={memLimit ? memLimit * 1.08 : undefined}
								limit={memLimit || undefined}
							/>
						)
					}
				/>
			</div>
		</section>
	)
}
