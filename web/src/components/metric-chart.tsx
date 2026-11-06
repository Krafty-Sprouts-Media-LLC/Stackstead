// A time chart (shadcn chart on Recharts, decision 0007) for any number of
// series. Null samples stay null, so the line breaks where data is missing and
// an outage never looks like zero; accessibilityLayer lets keyboard users step
// through the points.
import { Area, AreaChart, CartesianGrid, Line, LineChart, ReferenceLine, XAxis, YAxis } from 'recharts'
import {
	type ChartConfig,
	ChartContainer,
	ChartLegend,
	ChartLegendContent,
	ChartTooltip,
	ChartTooltipContent,
} from '@/components/ui/chart'

/** One line. values lines up with the chart's labels; null is a gap. */
export interface ChartSeries {
	key: string
	name: string
	values: (number | null)[]
	/** CSS colour; defaults to the theme's chart colours in order. */
	color?: string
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
}) {
	const data = chartRows(labels, series)
	const config: ChartConfig = Object.fromEntries(
		series.map((s, i) => [s.key, { label: s.name, color: s.color ?? `var(--chart-${(i % 5) + 1})` }]),
	)
	const empty = series.every((s) => s.values.every((v) => v == null))
	const format = fmt ?? ((v: number) => `${+v.toFixed(Math.abs(v) < 10 ? 1 : 0)}${unit}`)
	const filled = area ?? series.length === 1

	if (empty)
		return (
			<div style={{ height }} className="grid place-items-center text-[13px] text-muted-foreground">
				No samples in this time range yet.
			</div>
		)

	const common = (
		<>
			<CartesianGrid vertical={false} strokeDasharray="3 3" />
			<XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={8} minTickGap={48} fontSize={11} />
			<YAxis
				width={60}
				tickLine={false}
				axisLine={false}
				fontSize={11}
				domain={[0, max ?? 'auto']}
				tickFormatter={format}
			/>
			{threshold && (
				<ReferenceLine
					y={threshold.value}
					strokeDasharray="4 4"
					stroke="var(--destructive)"
					label={{
						value: threshold.label,
						position: 'insideTopRight',
						fontSize: 10,
						fill: 'var(--destructive)',
					}}
				/>
			)}
			<ChartTooltip
				cursor={false}
				content={
					<ChartTooltipContent
						indicator="line"
						formatter={(value, name) => (
							<div className="flex w-full items-center justify-between gap-4">
								<span className="text-muted-foreground">{config[name as string]?.label ?? name}</span>
								<span className="font-mono font-medium tabular-nums">{format(Number(value))}</span>
							</div>
						)}
					/>
				}
			/>
			{series.length > 1 && <ChartLegend content={<ChartLegendContent />} />}
		</>
	)

	return (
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
								<stop offset="5%" stopColor={`var(--color-${s.key})`} stopOpacity={0.3} />
								<stop offset="95%" stopColor={`var(--color-${s.key})`} stopOpacity={0.02} />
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
							strokeWidth={1.6}
							fill={`url(#fill-${s.key})`}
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
							strokeWidth={1.6}
							dot={loneDot(isolated(s.values), `var(--color-${s.key})`)}
							connectNulls={false}
							isAnimationActive={false}
						/>
					))}
				</LineChart>
			)}
		</ChartContainer>
	)
}
