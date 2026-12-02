// An app's Metrics, V7 (redesign/v7/views/metrics7.js, .m7-* in redesign/v7/app.css; #1039).
// Overview's charts say how it is doing at a glance; this page holds more, read
// across the screen: what visitors feel (requests, failed, how long answers take,
// with the slowest 5% as a second line), every deploy marked on every chart, the
// period against yesterday as a dashed line, and what each part uses, one row per
// part: CPU, memory against its limit, and restarts today. A part's own charts
// still open below when its name is followed (?part=).
import { useQueries, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import type { MapPart } from '@/api/app-map'
import type { Environment, Project } from '@/api/apps'
import { type MetricsCompare, type ServiceMetrics, serviceMetricsQuery } from '@/api/observe'
import type { MetricsRange } from '@/api/types'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { CHART_RANGES } from '@/components/chart-card'
import { Chart7, pathOf } from '@/components/chart7'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { versionLabel } from '@/lib/version'
import { appDeploysQuery, type Entry } from '@/routes/apps/deploy-entries'
import { type LimitDraft, LimitSheet } from '@/routes/apps/part/settings/LimitForm'
import { findSpike } from '@/routes/apps/part/spike'
import { partState } from '@/routes/apps/parts-map'
import { serverQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const MB = 1024 ** 2
const mbWords = (b: number) =>
	b >= 1000 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`
const last = (v: (number | null)[] | undefined) =>
	[...(v ?? [])].reverse().find((x): x is number => x != null)
const num = (v: number) => Math.round(v).toLocaleString('en-US')
const clock = (iso: string | number) =>
	new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false })

/** What a part is, in a few words, under its name. */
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

/** A part's icon (redesign/v7 partIcon), by what it does. */
const ICON: Record<MapPart['role'], GlyphName> = {
	web: 'globe',
	worker: 'cog',
	job: 'clock',
	database: 'database',
	cache: 'zap',
	search: 'search',
	files: 'files',
	proxy: 'proxy',
}

/** The screen's time zone, as the drawing says it: "UTC−5", "UTC+5.5". */
function tzOffset(d = new Date()) {
	const m = -d.getTimezoneOffset()
	const h = m / 60
	return `UTC${m >= 0 ? '+' : '−'}${Number.isInteger(h) ? Math.abs(h) : Math.abs(h).toFixed(1)}`
}

const SPAN_MS: Record<string, number> = { '1h': 3_600_000, '24h': 86_400_000, '7d': 7 * 86_400_000 }

function axisOf(range: MetricsRange): [string, string, string] {
	if (range === '1h') return ['1 hour ago', '30 min', 'now']
	if (range === '24h') return ['24 h ago', '12 h', 'now']
	return ['7 days ago', '3 days', 'now']
}

/** A point's time in words, for a chart's reading. */
const atOf = (m: ServiceMetrics | undefined) => (i: number) => {
	const t = m?.times[i]
	if (!t) return ''
	return m.range === '7d'
		? new Date(t).toLocaleString('en-US', { weekday: 'short', hour: 'numeric', minute: '2-digit' })
		: clock(t)
}

/** A deploy's marks across the charts: where it falls in the range, its words, whether it failed. */
function marksOf(deploys: Entry[], from: number, to: number) {
	return deploys
		.map((d) => ({ d, at: Date.parse(d.startedAt ?? d.createdAt) }))
		.filter(({ at }) => at >= from && at <= to)
		.map(({ d, at }) => {
			const bad = d.state === 'failed'
			const v = versionLabel(d.tag, d.commit)
			return {
				key: d.id,
				x: ((at - from) / Math.max(1, to - from)) * 100,
				bad,
				tip: `${bad ? 'Failed deploy' : 'Deploy'} ${v}, ${clock(at)}`,
			}
		})
}

type Mark = ReturnType<typeof marksOf>[number]

/** One chart card (redesign/v7 .m7-card): its words, the chart, the dashed second line, the deploys. */
function Card({
	k,
	v,
	unit,
	n,
	bad,
	values,
	prev,
	floor,
	tone,
	fmt,
	at,
	axis,
	marks,
	legend,
	v7,
}: {
	k: string
	v: string
	unit?: string
	n?: string
	bad?: boolean
	values: (number | null)[]
	prev?: (number | null)[]
	floor?: number
	tone: 'brand' | 'quiet' | 'faint' | 'bad'
	fmt: (v: number) => string
	at: (i: number) => string
	axis: [string, string, string]
	marks: Mark[]
	legend?: [string, string]
	v7: string
}) {
	const H = 132
	const all = [...values, ...(prev ?? [])].filter((x): x is number => x != null)
	const max = Math.max(0, ...all, floor ?? 0) * 1.18 || 1
	return (
		<article
			data-v7={v7}
			className={cn(
				'flex min-w-0 flex-col rounded-14 px-5 pt-4.5 pb-4 shadow-line',
				bad && 'shadow-bad-edge',
			)}
		>
			<header data-v7="m7-card-h" className="min-h-23">
				<p data-v7="m7-k" className="text-note font-medium text-ink-3">
					{k}
				</p>
				<p
					data-v7="m7-v"
					className={cn('mt-1 text-figure font-semibold tracking-figure tabular-nums', bad && 'text-err-ink')}
				>
					{v}
					{unit && <small className="ml-1.5 text-more font-medium tracking-normal text-ink-3">{unit}</small>}
				</p>
				{n && (
					<p data-v7="m7-n" className={cn('mt-1.25 text-note', bad ? 'text-err-ink' : 'text-ink-3')}>
						{n}
					</p>
				)}
			</header>
			<div data-v7="m7-plot" className="relative mt-auto pt-3">
				<Chart7 name={k} values={values} h={H} max={max} tone={tone} axis={axis} fmt={fmt} at={at} />
				{prev && (
					<svg
						aria-hidden="true"
						viewBox={`0 0 100 ${H}`}
						preserveAspectRatio="none"
						className="pointer-events-none absolute top-3 left-0 w-full"
						style={{ height: H }}
					>
						<polyline
							points={pathOf(prev, max, H).slice(1).replaceAll(' L', ' ')}
							fill="none"
							className="stroke-ink-3"
							strokeWidth={1.4}
							strokeDasharray="4 4"
							vectorEffect="non-scaling-stroke"
						/>
					</svg>
				)}
				<div
					data-v7="m7-marks"
					className="pointer-events-none absolute inset-x-0 top-3"
					style={{ height: H }}
				>
					{marks.map((m) => (
						<i
							key={m.key}
							data-tip={m.tip}
							className={cn(
								'mark-deploy pointer-events-auto absolute inset-y-0 w-0',
								m.bad && 'mark-deploy-bad',
							)}
							style={{ left: `${m.x.toFixed(2)}%` }}
						/>
					))}
				</div>
			</div>
			{legend && (
				<p data-v7="m7-legend" className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1 text-fine text-ink-3">
					<span className="inline-flex items-center gap-1.5">
						<i className="inline-block w-3.5 border-t-2 border-brand" />
						{legend[0]}
					</span>
					<span className="inline-flex items-center gap-1.5">
						<i className="inline-block w-3.5 border-t-2 border-dashed border-ink-3" />
						{legend[1]}
					</span>
					{marks.length > 0 && (
						<span className="inline-flex items-center gap-1.5">
							<i className="inline-block size-2 rounded-half bg-brand" />A deploy
						</span>
					)}
				</p>
			)}
		</article>
	)
}

/** The app's charts and its parts' rows. `detail` is the part whose own charts open below, by name. */
export function AppMetrics({
	app,
	project,
	env,
	parts,
	detail,
	href,
}: {
	app: string
	project: Project
	env?: Environment
	parts: MapPart[]
	/** The part whose own charts are open, from the address (?part=). */
	detail?: string
	/** This tab's address, to open a part's charts (?part=<name>). */
	href: string
}) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const [range, setRange] = useState<MetricsRange>('1h')
	const [cmp, setCmp] = useState<'just' | 'against'>('just')
	const [draft, setDraft] = useState<LimitDraft | null>(null)
	const live = range === '1h'
	const against = !live && cmp === 'against'
	const compare: MetricsCompare | undefined = against ? (range === '7d' ? 'week' : 'day') : undefined
	const served = parts.filter((p) => p.kind !== 'outside')
	const qs = useQueries({ queries: served.map((p) => serviceMetricsQuery(w.id, p.id, range, compare)) })
	// Restarts today come from the day's chart, whatever range is shown.
	const day = useQueries({ queries: served.map((p) => serviceMetricsQuery(w.id, p.id, '24h')) })
	const server = useQuery({ ...serverQuery(w.id, env?.serverId ?? ''), enabled: !!env?.serverId })
	const deploys = useQuery({ ...appDeploysQuery(w.id, env?.id ?? '', 'all', 'all'), enabled: !!env?.id })
	if (served.length === 0) return <p className="text-ink-3">Nothing here yet to measure.</p>

	const byId = new Map<string, ServiceMetrics | undefined>(served.map((p, i) => [p.id, qs[i]?.data]))
	const dayOf = new Map<string, ServiceMetrics | undefined>(served.map((p, i) => [p.id, day[i]?.data]))
	const web = served.find((p) => p.role === 'web' && p.public)
	const wm = web ? byId.get(web.id) : undefined
	const perMinute = (wm?.stepSeconds ?? 60) / 60
	const sep = href.includes('?') ? '&' : '?'
	const axis = axisOf(range)
	const to = wm?.times.length ? Date.parse(wm.times[wm.times.length - 1]) : Date.now()
	const from = wm?.times.length ? Date.parse(wm.times[0]) : to - SPAN_MS[range]
	const marks = marksOf(deploys.data ?? [], from, to)
	const pair: [string, string][] =
		range === '7d'
			? [
					['just', 'Just this week'],
					['against', 'Against the week before'],
				]
			: [
					['just', 'Just today'],
					['against', 'Against yesterday'],
				]

	const perMin = (v: (number | null)[] | undefined) =>
		(v ?? []).map((x) => (x == null ? null : x / perMinute))
	const req = perMin(wm?.requests?.sum)
	const failedPct = (wm?.requests?.sum ?? []).map((r, i) => {
		const bad = wm?.r5xx?.sum[i]
		return r == null || !r ? (bad == null ? null : 0) : ((bad ?? 0) / r) * 100
	})
	const reqSum = (wm?.requests?.sum ?? []).reduce<number>((a, b) => a + (b ?? 0), 0)
	const badSum = (wm?.r5xx?.sum ?? []).reduce<number>((a, b) => a + (b ?? 0), 0)
	const failed = reqSum ? (badSum / reqSum) * 100 : 0
	const failing = failed >= 1
	const p50 = last(wm?.p50Ms?.avg)
	const p95 = last(wm?.p95Ms?.avg)
	const spike = findSpike(req, 'requests')

	const cpus = server.data?.cpuCount
	const canSet = atLeast(w.role, 'developer')
	const today = new Date()
	today.setHours(0, 0, 0, 0)

	return (
		<div data-v7="m7" className="@container mt-6 grid min-h-0 gap-8.5">
			<LimitSheet p={project} draft={draft} onClose={() => setDraft(null)} />
			<div data-v7="m7-bar" className="flex flex-wrap items-center gap-2.5">
				<Seg label="Range" value={range} onChange={setRange} options={CHART_RANGES} />
				{!live && (
					<Seg label="Compare" small value={cmp} onChange={setCmp} options={pair as [typeof cmp, string][]} />
				)}
				<span className="flex-1" />
				{assistant && (
					<button
						type="button"
						data-v7="btn-ask"
						data-tip="The assistant reads these charts, the deploys marked on them and the logs from the same minutes"
						className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-brand')}
						onClick={() =>
							assistant.shortcut(
								{
									label: `${app} charts`,
									context: {
										kind: 'explain',
										serviceId: web?.id ?? served[0]?.id,
										from: new Date(from).toISOString(),
										to: new Date(to).toISOString(),
									},
								},
								`What changed in ${app}’s charts over the ${live ? 'last hour' : range === '24h' ? 'last 24 hours' : 'last 7 days'}, and why?`,
							)
						}
					>
						<Glyph name="sparkle" size="sm" />
						Ask about these charts
					</button>
				)}
				<span data-v7="m7-hint" className="text-note text-ink-3">
					Point at a line for its value. Times in {tzOffset()}.
				</span>
			</div>

			{web && (
				<section data-v7="m7-sec" aria-label="What visitors feel">
					<div className="mb-3.5 flex flex-wrap items-center justify-between gap-3">
						<h2 data-v7="h2" className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">
							What visitors feel
						</h2>
					</div>
					<div data-v7="m7-cards" className="grid grid-cols-1 gap-3.5 @m7-2:grid-cols-2 @m7-3:grid-cols-3">
						<Card
							v7="m7-card"
							k="Requests a minute"
							v={last(req) == null ? '—' : num(last(req) ?? 0)}
							values={req}
							prev={against ? perMin(wm?.requests?.before) : undefined}
							tone="brand"
							fmt={(v) => `${num(v)} a minute`}
							at={atOf(wm)}
							axis={axis}
							marks={marks}
							legend={[
								range === '7d' ? 'This week' : live ? 'Now' : 'Today',
								against
									? range === '7d'
										? 'The week before'
										: 'Yesterday, same hours'
									: 'Point at the line for a value',
							]}
						/>
						<Card
							v7={failing ? 'm7-card-bad' : 'm7-card'}
							k="Failed"
							v={failed.toFixed(1)}
							unit="%"
							n="Of requests, answered 5xx"
							bad={failing}
							values={failedPct}
							floor={1.2}
							tone={failing ? 'bad' : 'faint'}
							fmt={(v) => `${v.toFixed(2)}% failed`}
							at={atOf(wm)}
							axis={axis}
							marks={marks}
						/>
						<Card
							v7="m7-card"
							k="How long answers take"
							v={p50 == null ? '—' : String(Math.round(p50))}
							unit="ms for half"
							n={p95 == null ? undefined : `The slowest 5% wait over ${Math.round(p95)} ms`}
							values={wm?.p50Ms?.avg ?? []}
							prev={wm?.p95Ms?.avg}
							tone="quiet"
							fmt={(v) => `${Math.round(v)} ms for half`}
							at={atOf(wm)}
							axis={axis}
							marks={marks}
							legend={['Half answer within', 'The slowest 5%']}
						/>
					</div>
					{spike && wm && (
						<div
							data-v7="m7-spike"
							className="mt-3.5 flex flex-wrap items-center gap-3 rounded-12 bg-brand-soft px-4 py-3 text-ui"
						>
							<Glyph name="sparkle" size="sm" className="text-brand" />
							<span className="flex-1 basis-80">
								<b className="font-semibold">Requests more than doubled at {clock(wm.times[spike.index])}</b>,
								to {num(spike.value)} a minute{spike.wentBack ? ', then went back.' : '.'}
							</span>
							{canSet && env && (
								<button
									type="button"
									data-v7="m7-spike-btn"
									className={buttonVariants({ variant: 'outline', size: 'sm' })}
									onClick={() =>
										setDraft({
											environmentId: env.id,
											serviceId: null,
											measure: 'requests',
											direction: 'above',
											value: String(spike.suggested),
											minutes: '5',
											level: 'today',
										})
									}
								>
									Suggest an alert
								</button>
							)}
						</div>
					)}
				</section>
			)}

			<section data-v7="m7-sec2" aria-label="What each part uses">
				<div className="mb-3.5 flex flex-wrap items-center justify-between gap-3">
					<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">
						What each part uses
					</h2>
					<Go
						href={href.replace(/\/metrics(\?|$)/, '/settings$1')}
						data-v7="more-link"
						className="inline-flex items-center gap-1 text-more text-ink-3 hover:text-ink"
					>
						Sizes in Settings
						<Glyph name="arrow" size="sm" />
					</Go>
				</div>
				<div data-v7="m7-table" className="overflow-hidden rounded-14 shadow-line">
					<div
						data-v7="m7-head"
						aria-hidden="true"
						className="grid h-9.5 grid-cols-m7 items-center gap-7 border-b border-line bg-side px-5 text-fine font-medium text-ink-3 @max-m7-fold:hidden"
					>
						<span>Part</span>
						<span>CPU</span>
						<span>Memory, against its limit</span>
						<span>Restarts today</span>
					</div>
					{served.map((p, i) => {
						const m = byId.get(p.id)
						const cpu = last(m?.cpu.avg)
						const mem = last(m?.mem.avg)
						const limit = m?.memLimitBytes || p.limitBytes
						const st = partState(p)
						const bad = st.tone === 'err'
						const near = !!limit && mem != null && mem / limit > 0.85
						const restarts = (dayOf.get(p.id)?.deaths ?? []).filter(
							(d) => Date.parse(d.at) >= today.getTime(),
						).length
						const open = detail === p.name
						return (
							<div
								key={p.id}
								data-v7={bad ? 'm7-row-bad' : 'm7-row'}
								className={cn(
									'grid grid-cols-m7 items-center gap-7 px-5 py-4 @max-m7-fold:grid-cols-2 @max-m7-fold:gap-x-5 @max-m7-fold:gap-y-3.5',
									i > 0 && 'border-t border-line',
								)}
							>
								<div
									data-v7="m7-part"
									className="grid min-w-0 justify-items-start gap-0.75 @max-m7-fold:col-span-full"
								>
									<Go
										href={`${href}${sep}part=${encodeURIComponent(p.name)}`}
										aria-current={open ? 'true' : undefined}
										data-v7="m7-nm"
										className="inline-flex items-center gap-1.75 font-semibold"
									>
										<Glyph name={ICON[p.role]} size="sm" />
										{p.name}
									</Go>
									<span data-v7="m7-tech" className="text-note text-ink-3">
										{WHAT[p.role]}
									</span>
									<StateWord tone={st.tone} className="text-fine">
										{st.word}
									</StateWord>
								</div>
								<div data-v7="m7-m" className="min-w-0">
									<p className="mb-1.5 flex items-baseline gap-1.5">
										<b className="text-h3 font-semibold tabular-nums">
											{cpu == null ? '—' : `${Math.round(cpu)}%`}
										</b>
										{cpus ? (
											<span className="text-note text-ink-3">
												of {cpus} {cpus === 1 ? 'CPU' : 'CPUs'}
											</span>
										) : null}
									</p>
									{
										<Chart7
											name={`${p.name}: CPU`}
											values={m?.cpu.avg ?? []}
											h={46}
											tone="quiet"
											fmt={(v) => `${v.toFixed(0)}% CPU`}
											at={atOf(m ?? wm)}
										/>
									}
								</div>
								<div data-v7="m7-m" className="min-w-0">
									<p className="mb-1.5 flex items-baseline gap-1.5">
										<b
											data-v7="m7-mem"
											className={cn(
												'text-h3 font-semibold tabular-nums',
												bad ? 'text-err-ink' : near && 'text-warn-ink',
											)}
										>
											{mem == null ? '—' : mbWords(mem)}
										</b>
										{limit ? <span className="text-note text-ink-3">of {mbWords(limit)}</span> : null}
									</p>
									{
										<Chart7
											name={`${p.name}: memory`}
											values={m?.mem.avg ?? []}
											h={46}
											tone={bad ? 'bad' : 'quiet'}
											max={limit ? limit * 1.08 : undefined}
											limit={limit || undefined}
											fmt={mbWords}
											at={atOf(m ?? wm)}
										/>
									}
								</div>
								<div data-v7="m7-rs" className="grid justify-items-start gap-0.5">
									<b
										data-v7="m7-rs-n"
										className={cn(
											'text-h3 font-semibold tabular-nums',
											bad && restarts > 0 && 'text-err-ink',
										)}
									>
										{restarts}
									</b>
									{bad && (
										<Go
											href={
												href.replace(/\/metrics(\?|$)/, `/logs$1`) +
												`${href.includes('?') ? '&' : '?'}part=${encodeURIComponent(p.name)}`
											}
											data-v7="m7-logs"
											className="text-note font-medium text-brand hover:underline"
										>
											Its logs
										</Go>
									)}
								</div>
							</div>
						)
					})}
				</div>
				<p data-v7="m7-note" className="mt-2.5 text-note text-ink-3">
					The dashed red line is the part's memory limit: above it, the part is restarted. Kept 7 days at one
					point a minute, then 30 days at one an hour.
				</p>
			</section>
		</div>
	)
}
