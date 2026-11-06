// The dashboard's shared building blocks, from the approved design
// (docs/prototype/demo-v4/src/components/kit.tsx).
// Rules: colour only means state, and state is always a dot plus a word; page
// status is a pill and one quiet line in the header, never a banner.
import { createLink } from '@tanstack/react-router'
import type { AnchorHTMLAttributes, ReactNode } from 'react'
import type { MetricsRange } from '@/api/types'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { Icon } from '@/lib/icons'
import { usePrefs } from '@/lib/prefs'
import { cn } from '@/lib/utils'

/* ---------- Status vocabulary (5 tones) ---------- */

/** The five states colour may show. */
export type Tone = 'ok' | 'warn' | 'err' | 'idle' | 'run'

/** Dot colour per tone. */
export const DOT: Record<Tone, string> = {
	ok: 'bg-emerald-500',
	warn: 'bg-amber-500',
	err: 'bg-rose-500',
	idle: 'bg-zinc-400',
	run: 'bg-cobalt-500 pulse-dot',
}

const TEXT: Record<Tone, string> = {
	ok: 'text-emerald-700 dark:text-emerald-400',
	warn: 'text-amber-700 dark:text-amber-400',
	err: 'text-rose-700 dark:text-rose-400',
	idle: 'text-zinc-600 dark:text-zinc-400',
	run: 'text-cobalt-700 dark:text-cobalt-300',
}

/** A coloured dot, hidden from screen readers (the word beside it says it). */
export function Dot({ tone, className }: { tone: Tone; className?: string }) {
	return (
		<span
			aria-hidden
			data-tone={tone}
			className={cn('inline-block size-2 shrink-0 rounded-full', DOT[tone], className)}
		/>
	)
}

/** A dot plus a word, in the tone's colour. */
export function Status({ tone, children }: { tone: Tone; children: ReactNode }) {
	return (
		<span
			className={cn('inline-flex items-center gap-1.5 whitespace-nowrap text-[13px] font-medium', TEXT[tone])}
		>
			<Dot tone={tone} />
			{children}
		</span>
	)
}

/** The header status: an outline badge with a dot and a word. */
export function StatusPill({ tone, children }: { tone: Tone; children: ReactNode }) {
	return (
		<Badge variant="outline" className="gap-1.5 font-normal">
			<Dot tone={tone} className="size-1.5" />
			{children}
		</Badge>
	)
}

/* ---------- Text helpers ---------- */

/** Guidance text that experienced users can switch off (Guidance hints). */
export function Hint({ children, className }: { children: ReactNode; className?: string }) {
	const { hints } = usePrefs()
	if (!hints) return null
	return <p className={cn('text-[12px] leading-relaxed text-muted-foreground', className)}>{children}</p>
}

function UnderlinedAnchor({ className, ...props }: AnchorHTMLAttributes<HTMLAnchorElement>) {
	return (
		<a
			className={cn(
				'font-medium text-foreground underline decoration-border underline-offset-2 hover:decoration-foreground',
				className,
			)}
			{...props}
		/>
	)
}

/** An underlined internal link, with the router's typed to/params/search. */
export const A = createLink(UnderlinedAnchor)

/* ---------- Layout ---------- */

/**
 * Page header: title, then status as a pill plus one quiet sentence (never a
 * banner), then actions. desc is guidance and hides with hints off; status does not.
 */
export function PageHeader({
	title,
	desc,
	status,
	actions,
	crumb,
}: {
	title: ReactNode
	desc?: ReactNode
	status?: { tone: Tone; word: string; sentence?: ReactNode }
	actions?: ReactNode
	crumb?: ReactNode
}) {
	const { hints } = usePrefs()
	return (
		<div className="mb-5 flex flex-wrap items-start justify-between gap-3">
			<div className="min-w-0 space-y-1">
				{crumb && <div className="text-[13px] text-muted-foreground">{crumb}</div>}
				<div className="flex flex-wrap items-center gap-2">
					<h1 className="text-xl font-semibold tracking-tight md:text-2xl">{title}</h1>
					{status && <StatusPill tone={status.tone}>{status.word}</StatusPill>}
				</div>
				{status?.sentence && <p className="max-w-[80ch] text-[13px]">{status.sentence}</p>}
				{desc && hints && <p className="max-w-[80ch] text-[13px] text-muted-foreground">{desc}</p>}
			</div>
			{actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
		</div>
	)
}

const FACT_COLS: Record<number, string> = { 4: 'lg:grid-cols-4', 5: 'lg:grid-cols-5', 6: 'lg:grid-cols-6' }

/** A strip of facts: label over value. */
export function Facts({ items }: { items: [label: string, value: ReactNode, title?: string][] }) {
	return (
		<dl
			className={cn(
				'grid grid-cols-2 gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-3',
				FACT_COLS[Math.min(items.length, 6)],
			)}
		>
			{items.map(([k, v, title]) => (
				<div key={k} className="bg-card px-3.5 py-2.5" title={title}>
					<dt className="text-[12px] text-muted-foreground">{k}</dt>
					<dd className="mt-0.5 truncate text-[13px] font-medium">{v}</dd>
				</div>
			))}
		</dl>
	)
}

/** A panel: a card with an optional title bar (title, hint, actions). */
export function Panel({
	title,
	hint,
	actions,
	pad = true,
	children,
	className,
	id,
}: {
	title?: ReactNode
	hint?: ReactNode
	actions?: ReactNode
	pad?: boolean
	children: ReactNode
	className?: string
	id?: string
}) {
	return (
		<Card id={id} className={cn('scroll-mt-28 gap-0 py-0', className)}>
			{title != null && (
				<div className="flex items-center justify-between gap-3 border-b px-4 py-2.5">
					<div className="min-w-0">
						<h2 className="text-sm font-semibold">{title}</h2>
						{hint && <Hint className="mt-0.5">{hint}</Hint>}
					</div>
					{actions && <div className="flex shrink-0 items-center gap-1.5">{actions}</div>}
				</div>
			)}
			<div className={pad ? 'p-4' : ''}>{children}</div>
		</Card>
	)
}

/** An empty state: what is missing and the step that fixes it. */
export function EmptyState({
	icon,
	title,
	text,
	action,
}: {
	icon: string
	title: string
	text?: ReactNode
	action?: ReactNode
}) {
	return (
		<Empty className="min-h-[180px]">
			<EmptyHeader>
				<EmptyMedia variant="icon">
					<Icon name={icon} />
				</EmptyMedia>
				<EmptyTitle>{title}</EmptyTitle>
				{text && <EmptyDescription>{text}</EmptyDescription>}
			</EmptyHeader>
			{action}
		</Empty>
	)
}

/* ---------- Data display ---------- */

/** A thin bar: dark until warnAt, amber, then red from errAt. */
export function Meter({
	pct,
	warnAt = 80,
	errAt = 92,
	label,
}: {
	pct: number
	warnAt?: number
	errAt?: number
	label?: string
}) {
	const v = Math.max(0, Math.min(100, pct))
	const fill = v >= errAt ? 'bg-rose-500' : v >= warnAt ? 'bg-amber-500' : 'bg-zinc-800 dark:bg-zinc-300'
	return (
		// biome-ignore lint/a11y/useSemanticElements: the native <meter> cannot be styled consistently across browsers; role="meter" with aria values gives screen readers the same information.
		<div
			role="meter"
			aria-label={label}
			aria-valuenow={Math.round(v)}
			aria-valuemin={0}
			aria-valuemax={100}
			className="h-1.5 w-full overflow-hidden rounded-full bg-muted"
		>
			<div className={cn('h-full rounded-full', fill)} style={{ width: `${v}%` }} />
		</div>
	)
}

/** A percentage with its meter, for table cells. */
export function MeterCell({ pct, warnAt, label }: { pct: number; warnAt?: number; label: string }) {
	return (
		<div className="flex items-center gap-2">
			<span className="w-9 text-right tabular-nums">{pct}%</span>
			<div className="flex-1">
				<Meter pct={pct} warnAt={warnAt} label={label} />
			</div>
		</div>
	)
}

/** The ranges the metrics API accepts (internal/metrics ParseRange), shortest first. */
export const RANGES: MetricsRange[] = ['1h', '6h', '24h', '7d', '30d']

/** The chart range picker. */
export function RangePicker({
	value,
	onChange,
}: {
	value: MetricsRange
	onChange: (r: MetricsRange) => void
}) {
	return (
		<ToggleGroup
			variant="outline"
			size="sm"
			spacing={0}
			value={[value]}
			onValueChange={(v: string[]) => v[0] && onChange(v[0] as MetricsRange)}
			aria-label="Time range"
		>
			{RANGES.map((r) => (
				<ToggleGroupItem key={r} value={r} className="h-6 px-2 text-[12px]">
					{r}
				</ToggleGroupItem>
			))}
		</ToggleGroup>
	)
}

/** A column for SimpleTable. */
export interface Col<T> {
	/** Unique within the table. */
	id: string
	h: ReactNode
	cell: (row: T) => ReactNode
	className?: string
}

/** A plain table: headers, rows, an empty message; click a row to open it. */
export function SimpleTable<T>({
	cols,
	rows,
	rowKey,
	empty = 'Nothing here yet.',
	onRow,
	dense,
}: {
	cols: Col<T>[]
	rows: T[]
	rowKey: (row: T) => string
	empty?: ReactNode
	onRow?: (row: T) => void
	dense?: boolean
}) {
	if (rows.length === 0)
		return <div className="px-4 py-10 text-center text-[13px] text-muted-foreground">{empty}</div>
	return (
		<Table className="text-[13px]">
			<TableHeader>
				<TableRow className="bg-muted/40 hover:bg-muted/40">
					{cols.map((c) => (
						<TableHead
							key={c.id}
							className={cn(
								'h-8 text-[12px] font-medium text-muted-foreground first:pl-4 last:pr-4',
								c.className,
							)}
						>
							{c.h}
						</TableHead>
					))}
				</TableRow>
			</TableHeader>
			<TableBody>
				{rows.map((r) => (
					<TableRow
						key={rowKey(r)}
						className={onRow ? 'cursor-pointer' : undefined}
						onClick={onRow ? () => onRow(r) : undefined}
					>
						{cols.map((c) => (
							<TableCell
								key={c.id}
								className={cn(dense ? 'py-1.5' : 'py-2', 'first:pl-4 last:pr-4', c.className)}
							>
								{c.cell(r)}
							</TableCell>
						))}
					</TableRow>
				))}
			</TableBody>
		</Table>
	)
}

/** A small neutral tag. */
export function Tag({ children, className }: { children: ReactNode; className?: string }) {
	return (
		<Badge variant="secondary" className={cn('h-5 rounded px-1.5 text-[11px] font-medium', className)}>
			{children}
		</Badge>
	)
}
