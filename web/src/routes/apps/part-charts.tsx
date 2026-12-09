// One part's own charts on the Metrics tab, V7: the part pills, then cards in the same style as
// the page's top half (metric-card.tsx), read over the page's one time control. A part gets
// the charts it has: requests, failures and response time only when it is reached over HTTP,
// else one plain line says why; CPU and memory always, memory against the same limit the
// "What each part uses" table shows.
import { useNavigate } from '@tanstack/react-router'
import type { MapPart } from '@/api/app-map'
import type { ServiceMetrics } from '@/api/observe'
import type { MetricsRange } from '@/api/types'
import { Glyph } from '@/components/glyph'
import { Seg } from '@/components/seg'
import { buttonVariants } from '@/components/ui/button'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import type { Entry } from '@/routes/apps/deploy-entries'
import { atOf, axisOf, Card, clock, last, marksOf, mbWords, num, SPAN_MS } from '@/routes/apps/metric-card'
import type { LimitDraft } from '@/routes/apps/part/settings/LimitForm'
import { findSpike, type LimitMeasure } from '@/routes/apps/part/spike'

/** The part's charts. `m` is the page's reading of this part over its range; `against` draws the dashed earlier line. */
export function PartCharts({
	part,
	parts,
	m,
	range,
	against,
	deploys,
	href,
	environmentId,
	canSet,
	onSuggest,
}: {
	part: MapPart
	/** Every part with charts, for the pills. */
	parts: MapPart[]
	m: ServiceMetrics | undefined
	range: MetricsRange
	against: boolean
	deploys: Entry[]
	/** The Metrics tab's address, to choose another part (?part=). */
	href: string
	environmentId?: string
	/** Whether this person may suggest an alert (a developer or more). */
	canSet: boolean
	onSuggest: (d: LimitDraft) => void
}) {
	const navigate = useNavigate()
	const go = (name: string) => {
		const u = new URL(href, 'http://x')
		u.searchParams.set('part', name)
		navigate({ href: `${u.pathname}${u.search}` })
	}
	const axis = axisOf(range)
	const at = atOf(m)
	const to = m?.times.length ? Date.parse(m.times[m.times.length - 1]) : Date.now()
	const from = m?.times.length ? Date.parse(m.times[0]) : to - SPAN_MS[range]
	const marks = marksOf(deploys, from, to)
	const perMinute = (m?.stepSeconds ?? 60) / 60
	const perMin = (v: (number | null)[] | undefined) =>
		(v ?? []).map((x) => (x == null ? null : x / perMinute))
	const cpu = last(m?.cpu.avg)
	const mem = last(m?.mem.avg)
	// The same limit as the table above: what the helper reports, else what the part is set to.
	const limit = m?.memLimitBytes || part.limitBytes
	const near = !!limit && mem != null && mem / limit > 0.85
	const req = m?.requests
	const reqSum = (req?.sum ?? []).reduce<number>((a, b) => a + (b ?? 0), 0)
	const badSum = (m?.r5xx?.sum ?? []).reduce<number>((a, b) => a + (b ?? 0), 0)
	const failed = reqSum ? (badSum / reqSum) * 100 : 0
	const failedPct = (req?.sum ?? []).map((r, i) => {
		const bad = m?.r5xx?.sum[i]
		return r == null || !r ? (bad == null ? null : 0) : ((bad ?? 0) / r) * 100
	})
	const p50 = last(m?.p50Ms?.avg)
	const p95 = last(m?.p95Ms?.avg)
	const stops = m?.deaths ?? []
	// A spike on a chart of this part: what happened and Suggest an alert. The page's top half
	// already says it for the site's requests, so those are not said twice.
	const topWeb = part.role === 'web' && part.public
	const readings: Partial<Record<LimitMeasure, (number | null)[]>> = {
		requests: topWeb ? [] : perMin(req?.sum),
		response_ms: m?.p50Ms?.avg ?? [],
		cpu_pct: m?.cpu.avg ?? [],
		mem_pct: limit ? (m?.mem.avg ?? []).map((v) => (v == null ? null : (v * 100) / limit)) : [],
	}
	const WORDS: Record<string, [string, (v: number) => string]> = {
		requests: ['Requests', (v) => `${Math.round(v)} a minute`],
		response_ms: ['Response time', (v) => `${Math.round(v)} ms`],
		cpu_pct: ['CPU', (v) => `${Math.round(v)}%`],
		mem_pct: ['Memory', (v) => `${Math.round(v)}% of its limit`],
	}
	const spikes = (['requests', 'response_ms', 'cpu_pct', 'mem_pct'] as const).flatMap((measure) => {
		const found = m ? findSpike(readings[measure] ?? [], measure) : null
		return found && m ? [{ measure, found, at: clock(m.times[found.index]) }] : []
	})
	const same = range === '7d' ? 'The week before' : 'Yesterday, same hours'
	const now = range === '7d' ? 'This week' : range === '1h' ? 'Now' : 'Today'

	return (
		<section data-v7="m7-part-sec" aria-label={`${part.name}, its own`}>
			<div className="mb-3.5 flex flex-wrap items-center justify-between gap-3">
				<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">{part.name}, its own</h2>
				{parts.length > 1 && (
					<Seg
						label="Part"
						small
						value={part.name}
						options={parts.map((p) => [p.name, p.name] as [string, string])}
						onChange={go}
					/>
				)}
			</div>
			{m && !req && (
				<p data-v7="m7-nohttp" className="mb-3.5 text-ui text-ink-3">
					{part.name} is not reached over the web, so it has no request, failure or response time charts.
				</p>
			)}
			<div data-v7="m7-cards" className="grid grid-cols-1 gap-3.5 @m7-2:grid-cols-2 @m7-3:grid-cols-3">
				{req && (
					<>
						<Card
							v7="m7-card"
							k="Requests a minute"
							v={last(perMin(req.sum)) == null ? '—' : num(last(perMin(req.sum)) ?? 0)}
							values={perMin(req.sum)}
							prev={against ? perMin(req.before) : undefined}
							tone="brand"
							fmt={(v) => `${num(v)} a minute`}
							at={at}
							axis={axis}
							marks={marks}
							legend={[now, against ? same : 'Point at the line for a value']}
						/>
						<Card
							v7={failed >= 1 ? 'm7-card-bad' : 'm7-card'}
							k="Failed"
							v={failed.toFixed(1)}
							unit="%"
							n="Of requests, answered 5xx"
							bad={failed >= 1}
							values={failedPct}
							floor={1.2}
							tone={failed >= 1 ? 'bad' : 'faint'}
							fmt={(v) => `${v.toFixed(2)}% failed`}
							at={at}
							axis={axis}
							marks={marks}
						/>
						<Card
							v7="m7-card"
							k="How long answers take"
							v={p50 == null ? '—' : String(Math.round(p50))}
							unit="ms for half"
							n={p95 == null ? undefined : `The slowest 5% wait over ${Math.round(p95)} ms`}
							values={m?.p50Ms?.avg ?? []}
							prev={m?.p95Ms?.avg}
							tone="quiet"
							fmt={(v) => `${Math.round(v)} ms for half`}
							at={at}
							axis={axis}
							marks={marks}
							legend={['Half answer within', 'The slowest 5%']}
						/>
					</>
				)}
				<Card
					v7="m7-card"
					k="CPU"
					v={cpu == null ? '—' : String(Math.round(cpu))}
					unit="%"
					n="Of the server"
					values={m?.cpu.avg ?? []}
					prev={against ? m?.cpu.before : undefined}
					tone="quiet"
					fmt={(v) => `${v.toFixed(0)}% CPU`}
					at={at}
					axis={axis}
					marks={marks}
					legend={against ? [now, same] : undefined}
				/>
				<Card
					v7="m7-card"
					k="Memory"
					v={mem == null ? '—' : mbWords(mem)}
					n={limit ? `Of ${mbWords(limit)}, its limit` : undefined}
					bad={near}
					values={m?.mem.avg ?? []}
					prev={against ? m?.mem.before : undefined}
					limit={limit || undefined}
					tone={near ? 'bad' : 'quiet'}
					fmt={mbWords}
					at={at}
					axis={axis}
					marks={marks}
					legend={against ? [now, same] : undefined}
				/>
			</div>
			{spikes.map(({ measure, found, at: when }) => (
				<div
					key={measure}
					data-v7="m7-spike"
					className="mt-3.5 flex flex-wrap items-center gap-3 rounded-12 bg-brand-soft px-4 py-3 text-ui"
				>
					<Glyph name="sparkle" size="sm" className="text-brand" />
					<span className="flex-1 basis-80">
						<b className="font-semibold">
							{WORDS[measure][0]} more than doubled at {when}
						</b>
						, to {WORDS[measure][1](found.value)}
						{found.wentBack ? ', then went back.' : ', and has not gone back yet.'}
					</span>
					{canSet && environmentId && (
						<button
							type="button"
							data-v7="m7-spike-btn"
							className={cn(buttonVariants({ variant: 'outline', size: 'sm' }))}
							onClick={() =>
								onSuggest({
									environmentId,
									serviceId: measure === 'cpu_pct' || measure === 'mem_pct' ? part.id : null,
									measure,
									direction: 'above',
									value: String(found.suggested),
									minutes: '5',
									level: 'today',
								})
							}
						>
							Suggest an alert
						</button>
					)}
				</div>
			))}
			{m && (
				<p data-v7="m7-stops" className="mt-3.5 text-note text-ink-3">
					{stops.length === 0
						? 'No copy stopped in this time. Every copy kept running.'
						: `Stopped ${stops.length === 1 ? 'once' : `${stops.length} times`} in this time, last ${when(stops[stops.length - 1].at)}${
								stops[stops.length - 1].exitCode === null
									? ', restarted by Docker'
									: `, exit code ${stops[stops.length - 1].exitCode}`
							}.`}
				</p>
			)}
		</section>
	)
}
