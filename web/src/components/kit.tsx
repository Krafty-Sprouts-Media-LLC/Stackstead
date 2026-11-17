// The dashboard's shared building blocks, from the approved design
// (docs/prototype/demo-v4/src/components/kit.tsx).
// Rules: colour only means state, and state is always a dot plus a word; page
// status is a pill and one quiet line in the header, never a banner.
import { createLink } from '@tanstack/react-router'
import { type AnchorHTMLAttributes, Children, type ReactNode } from 'react'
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
	ok: 'bg-ok',
	warn: 'bg-warn',
	err: 'bg-err',
	idle: 'bg-idle',
	run: 'bg-run pulse-dot',
}

const TEXT: Record<Tone, string> = {
	ok: 'text-ok-ink',
	warn: 'text-warn-ink',
	err: 'text-err-ink',
	idle: 'text-idle-ink',
	run: 'text-run-ink',
}

/** The soft background and ink of each tone, for marks and tiles. */
export const SOFT: Record<Tone, string> = {
	ok: 'bg-ok-soft text-ok-ink',
	warn: 'bg-warn-soft text-warn-ink',
	err: 'bg-err-soft text-err-ink',
	idle: 'bg-idle-soft text-idle-ink',
	run: 'bg-run-soft text-run-ink',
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

/**
 * The redesign's title row (redesign/v3 "title-row"): a kind tile, the name, a
 * state pill, and one sentence that says how it is. Every page starts with it.
 */
export function PageTitle({
	kind,
	title,
	state,
	sentence,
	actions,
}: {
	kind: string
	title: ReactNode
	state?: { tone: Tone; label: string }
	sentence?: ReactNode
	actions?: ReactNode
}) {
	return (
		<div className="mb-5 flex flex-wrap items-center gap-3.5">
			<span
				data-kind-tile
				className="grid size-11 shrink-0 place-items-center rounded-[10px] border bg-surface text-ink-2"
			>
				<Icon name={kind} className="size-5" />
			</span>
			<div className="min-w-0 flex-1">
				<div className="flex flex-wrap items-center gap-2.5">
					<h1
						className="truncate text-[22px] font-semibold tracking-tight"
						title={typeof title === 'string' ? title : undefined}
					>
						{title}
					</h1>
					{state && <StatusPill tone={state.tone}>{state.label}</StatusPill>}
				</div>
				{sentence && <p className="mt-0.5 max-w-[90ch] text-ink-2">{sentence}</p>}
			</div>
			{actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
		</div>
	)
}

/** "Needs attention": a panel of short issues, counted in its head. */
export function Issues({ title = 'Needs attention', children }: { title?: string; children: ReactNode }) {
	const items = Children.toArray(children).filter(Boolean)
	return (
		<Panel
			title={title}
			actions={
				<span
					role="img"
					aria-label={`${items.length} to look at`}
					className="grid h-5 min-w-5 place-items-center rounded-full bg-warn-soft px-1.5 text-[11px] font-semibold text-warn-ink"
				>
					{items.length}
				</span>
			}
			pad={false}
		>
			<div className="divide-y">{items}</div>
		</Panel>
	)
}

/** One issue: what is wrong, why it matters, and the one thing to do about it. */
export function Issue({
	icon = 'triangle-alert',
	tone = 'warn',
	title,
	body,
	meta,
	action,
}: {
	icon?: string
	tone?: Tone
	title: ReactNode
	body: ReactNode
	meta?: ReactNode
	action?: ReactNode
}) {
	return (
		<article className="grid grid-cols-[32px_minmax(0,1fr)_auto] gap-x-4 gap-y-3.5 py-4 pr-4 pl-5">
			<span className={cn('grid size-8 place-items-center rounded-lg', SOFT[tone])}>
				<Icon name={icon} className="size-4" />
			</span>
			<div className="min-w-0">
				<h3 className="text-[15px] leading-snug font-semibold">{title}</h3>
				<div className="mt-0.5 max-w-[68ch] text-ink-2">{body}</div>
			</div>
			{(meta || action) && (
				<div className="flex flex-col items-end justify-between gap-3">
					{meta && <span className="text-[12.5px] text-ink-3">{meta}</span>}
					{action}
				</div>
			)}
		</article>
	)
}

/** Label and value pairs, one a line (redesign "kv"). */
export function KV({ items }: { items: [label: ReactNode, value: ReactNode][] }) {
	return (
		<dl className="py-1.5">
			{items.map(([k, v], i) => (
				<div
					key={typeof k === 'string' ? k : i}
					className="flex justify-between gap-3 px-5 py-[7px] text-[13.5px]"
				>
					<dt className="text-ink-2">{k}</dt>
					<dd className="min-w-0 text-right font-medium">{v}</dd>
				</div>
			))}
		</dl>
	)
}

/** What happens, as kept, gone or careful (redesign "outcome"). */
export function Outcome({
	items,
}: {
	items: { kind: 'stays' | 'goes' | 'hurts'; icon: string; title: ReactNode; body: ReactNode }[]
}) {
	const ink = { stays: 'text-ok-ink', goes: 'text-err-ink', hurts: 'text-warn-ink' } as const
	return (
		<ul className="py-1.5">
			{items.map((it) => (
				<li
					key={`${it.kind}-${it.icon}-${typeof it.title === 'string' ? it.title : ''}`}
					data-kind={it.kind}
					className="grid grid-cols-[16px_minmax(0,1fr)] gap-2.5 px-5 py-1.5 text-[13.5px]"
				>
					<Icon name={it.icon} className={cn('mt-0.5 size-4', ink[it.kind])} />
					<span>
						<b className="font-semibold">{it.title}</b> {it.body}
					</span>
				</li>
			))}
		</ul>
	)
}

/** The page's numbers: a label, the value and a short note under it. */
export function Numbers({
	items,
}: {
	items: { label: string; value: ReactNode; note?: ReactNode; tone?: Tone }[]
}) {
	return (
		<section
			aria-label="Key numbers"
			className={cn(
				'grid grid-cols-2 gap-px overflow-hidden rounded-[10px] border bg-border sm:grid-cols-3',
				FACT_COLS[Math.min(items.length, 6)],
			)}
		>
			{items.map((n) => (
				<div key={n.label} className="bg-surface px-5 py-3.5">
					<div className="text-[12.5px] text-ink-3">{n.label}</div>
					<div className="mt-0.5 text-xl font-semibold tabular-nums">{n.value}</div>
					{n.note && (
						<div className={cn('text-[12.5px]', n.tone ? TEXT[n.tone] : 'text-ink-3')}>{n.note}</div>
					)}
				</div>
			))}
		</section>
	)
}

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

/**
 * A panel (redesign "panel"): an optional head with the title, a quiet note
 * and actions; the body; an optional foot, usually a link to the whole list.
 */
export function Panel({
	title,
	hint,
	note,
	actions,
	foot,
	pad = true,
	children,
	className,
	id,
}: {
	title?: ReactNode
	hint?: ReactNode
	note?: ReactNode
	actions?: ReactNode
	foot?: ReactNode
	pad?: boolean
	children: ReactNode
	className?: string
	id?: string
}) {
	return (
		<Card id={id} className={cn('scroll-mt-28 gap-0 rounded-[10px] py-0 shadow-none', className)}>
			{title != null && (
				<div className="flex min-h-[50px] items-center justify-between gap-3 border-b py-2 pr-3 pl-5">
					<div className="flex min-w-0 flex-wrap items-baseline gap-x-2">
						<h2 className="text-sm font-semibold">{title}</h2>
						{note && <span className="text-[13px] text-ink-3">{note}</span>}
						{hint && <Hint className="mt-0.5 basis-full">{hint}</Hint>}
					</div>
					{actions && <div className="flex shrink-0 items-center gap-1.5">{actions}</div>}
				</div>
			)}
			<div className={pad ? 'p-4' : ''}>{children}</div>
			{foot && (
				<div className="flex items-center gap-1.5 border-t px-5 py-[11px] text-[13px] font-medium text-ink-2">
					{foot}
				</div>
			)}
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
