// v6's time chart (the v6 drawing chart(): a brand line over a soft fill, a faint
// hairline and an ink reading chip on hover, 11.5px labels in ink-3) on
// Recharts (decision 0007), for any number of series. Null samples stay null, so the line breaks where data is missing and
// an outage never looks like zero; accessibilityLayer lets keyboard users step
// through the points.
import { Area, AreaChart, CartesianGrid, Line, LineChart, ReferenceLine, XAxis, YAxis } from 'recharts'
import {
	type ChartConfig,
	ChartContainer,
	ChartLegend,
	ChartLegendContent,
	ChartTooltip,
} from '@/components/ui/chart'

/** One line. values lines up with the chart's labels; null is a gap. */
export interface ChartSeries {
	key: string
	name: string
	values: (number | null)[]
	/** CSS colour; the first line is the brand colour, the rest follow the theme's chart colours. */
	color?: string
	/** A dashed line in the quiet ink colour, with no fill: an earlier time drawn under today's. */
	dashed?: boolean
}

/** Recharts rows: one per label, with each series' value or null. */
export function chartRows(labels: string[], series: ChartSeries[]): Record<string, string | number | null>[] {
	return labels.map((label, i) => {
		const row: Record<string, string | number | null> = { label }
		for (const s of series) row[s.key] = s.values[i] ?? null
		return row
	})
}

/** True where a sample has no sample on either side: a line cannot show it. */
export function isolated(values: (number | null)[]): boolean[] {
	return values.map((v, i) => v != null && values[i - 1] == null && values[i + 1] == null)
}

/** Draws a dot only for isolated samples, so a lone reading is never invisible. */
function loneDot(lone: boolean[], color: string) {
	return (p: { cx?: number; cy?: number; index?: number }) =>
		p.index != null && lone[p.index] && p.cx != null && p.cy != null ? (
			<circle key={p.index} cx={p.cx} cy={p.cy} r={2.5} fill={color} />
		) : (
			<g key={p.index} />
		)
}

const AXIS = { fontSize: 11.5, fill: 'var(--ink-3)' }

/** The hover reading, the drawing's chip: the time, then each line's value. */
function Reading({
	active,
	payload,
	label,
	format,
	names,
}: {
	active?: boolean
	payload?: { dataKey?: string | number; value?: number | string | null }[]
	label?: string | number
	format: (v: number) => string
	names: Record<string, string>
}) {
	const rows = (payload ?? []).filter((p) => p.value != null)
	if (!active || rows.length === 0) return null
	return (
		<div className="grid gap-0.5 rounded-md bg-ink px-2 py-1 text-tag font-medium whitespace-nowrap text-surface">
			<span className="opacity-70">{label}</span>
			{rows.map((p) => (
				<span key={String(p.dataKey)}>
					{rows.length > 1 && `${names[String(p.dataKey)] ?? p.dataKey}: `}
					{format(Number(p.value))}
				</span>
			))}
		</div>
	)
}

/** The chart. */
export function MetricChart({
	series,
	labels,
	unit = '',
	max,
	threshold,
	height = 160,
	fmt,
	area,
	label,
	bare,
}: {
	series: ChartSeries[]
	/** One label per value, shown on the x axis and in the tooltip. */
	labels: string[]
	unit?: string
	max?: number
	threshold?: { value: number; label: string }
	height?: number
	fmt?: (v: number) => string
	/** Filled area (default for a single series) or plain lines. */
	area?: boolean
	/** What the chart shows, for screen readers. */
	label?: string
	/** v6's plain chart (Home, a server): no grid or axes, three times under it; readings stay on hover and keys. */
	bare?: boolean
}) {
	const data = chartRows(labels, series)
	const config: ChartConfig = Object.fromEntries(
		series.map((s, i) => [
			s.key,
			{
				label: s.name,
				color: s.dashed
					? 'var(--ink-3)'
					: (s.color ?? (i === 0 ? 'var(--brand)' : `var(--chart-${(i % 5) + 1})`)),
			},
		]),
	)
	const names = Object.fromEntries(series.map((s) => [s.key, s.name]))
	const empty = series.every((s) => s.values.every((v) => v == null))
	const format = fmt ?? ((v: number) => `${+v.toFixed(Math.abs(v) < 10 ? 1 : 0)}${unit}`)
	const filled = area ?? series.length === 1

	if (empty)
		return (
			<div style={{ height }} className="grid place-items-center text-ui text-ink-3">
				No samples in this time range yet.
			</div>
		)

	const common = (
		<>
			{!bare && <CartesianGrid vertical={false} strokeDasharray="3 3" stroke="var(--line)" />}
			<XAxis
				dataKey="label"
				hide={bare}
				tickLine={false}
				axisLine={false}
				tickMargin={8}
				minTickGap={48}
				tick={AXIS}
			/>
			<YAxis
				hide={bare}
				width={60}
				tickLine={false}
				axisLine={false}
				tick={AXIS}
				domain={[0, bare ? 'auto' : (max ?? 'auto')]}
				tickFormatter={format}
			/>
			{threshold && (
				<ReferenceLine
					y={threshold.value}
					strokeDasharray="4 4"
					stroke="var(--err)"
					label={{
						value: threshold.label,
						position: 'insideTopRight',
						fontSize: 11.5,
						fill: 'var(--err-ink)',
					}}
				/>
			)}
			<ChartTooltip
				cursor={{ stroke: 'var(--ink-3)', strokeOpacity: 0.35 }}
				content={<Reading format={format} names={names} />}
			/>
			{series.filter((s) => !s.dashed).length > 1 && <ChartLegend content={<ChartLegendContent />} />}
		</>
	)

	const chart = (
		<ChartContainer
			config={config}
			className="w-full"
			style={{ height }}
			aria-label={label ?? series.map((s) => s.name).join(', ')}
		>
			{filled ? (
				<AreaChart data={data} margin={{ left: 0, right: 8, top: 8 }} accessibilityLayer>
					<defs>
						{series.map((s) => (
							<linearGradient key={s.key} id={`fill-${s.key}`} x1="0" y1="0" x2="0" y2="1">
								<stop offset="5%" stopColor={s.color ?? 'var(--brand)'} stopOpacity={s.color ? 0.3 : 0.22} />
								<stop offset="95%" stopColor={s.color ?? 'var(--brand)'} stopOpacity={0.02} />
							</linearGradient>
						))}
					</defs>
					{common}
					{series.map((s) => (
						<Area
							key={s.key}
							dataKey={s.key}
							type="monotone"
							stroke={`var(--color-${s.key})`}
							strokeWidth={s.dashed ? 1.4 : 1.6}
							strokeDasharray={s.dashed ? '4 4' : undefined}
							legendType={s.dashed ? 'none' : undefined}
							fill={s.dashed ? 'none' : `url(#fill-${s.key})`}
							dot={loneDot(isolated(s.values), `var(--color-${s.key})`)}
							connectNulls={false}
							isAnimationActive={false}
						/>
					))}
				</AreaChart>
			) : (
				<LineChart data={data} margin={{ left: 0, right: 8, top: 8 }} accessibilityLayer>
					{common}
					{series.map((s) => (
						<Line
							key={s.key}
							dataKey={s.key}
							type="monotone"
							stroke={`var(--color-${s.key})`}
							strokeWidth={s.dashed ? 1.4 : 1.6}
							strokeDasharray={s.dashed ? '4 4' : undefined}
							legendType={s.dashed ? 'none' : undefined}
							dot={loneDot(isolated(s.values), `var(--color-${s.key})`)}
							connectNulls={false}
							isAnimationActive={false}
						/>
					))}
				</LineChart>
			)}
		</ChartContainer>
	)
	if (!bare) return chart
	// v6: the first, middle and last time under a plain chart.
	const mid = labels[Math.floor(labels.length / 2)]
	return (
		<div>
			{chart}
			<div className="mt-1.5 flex justify-between text-xs text-ink-3">
				<span>{labels[0]}</span>
				<span>{mid}</span>
				<span>{labels.at(-1)}</span>
			</div>
		</div>
	)
}
