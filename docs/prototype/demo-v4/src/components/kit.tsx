// The demo's shared building blocks (demo v2's ui.js on shadcn/ui).
// Rules: colour only means state, and state is always a dot plus a word; page
// status is a badge and one quiet line in the header, never a banner.
import { SparklesIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { RANGES, type Range } from '../data/series'
import type { DeployStatus, ServiceStatus, Severity } from '../data/types'
import { useApp } from '../state'

/* ---------- Status vocabulary (5 tones) ---------- */

export type Tone = 'ok' | 'warn' | 'err' | 'idle' | 'run'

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
	return <span aria-hidden className={cn('inline-block size-2 shrink-0 rounded-full', DOT[tone], className)} />
}

/** A dot plus a word, in the tone's colour. */
export function Status({ tone, children }: { tone: Tone; children: ReactNode }) {
	return (
		<span className={cn('inline-flex items-center gap-1.5 whitespace-nowrap text-[13px] font-medium', TEXT[tone])}>
			<Dot tone={tone} />
			{children}
		</span>
	)
}

const SVC: Record<ServiceStatus, [Tone, string]> = {
	healthy: ['ok', 'Healthy'],
	degraded: ['warn', 'Degraded'],
	failed: ['err', 'Failed'],
	sleeping: ['idle', 'Sleeping'],
	stopped: ['idle', 'Stopped'],
	deploying: ['run', 'Deploying'],
}
export const svcTone = (s: ServiceStatus): Tone => (SVC[s] ?? SVC.healthy)[0]
export function SvcStatus({ status }: { status: ServiceStatus }) {
	const [tone, word] = SVC[status] ?? SVC.healthy
	return <Status tone={tone}>{word}</Status>
}

const DEP: Record<DeployStatus, [Tone, string]> = {
	live: ['ok', 'Live'],
	superseded: ['idle', 'Superseded'],
	failed: ['err', 'Failed'],
	cancelled: ['idle', 'Cancelled'],
	building: ['run', 'Building'],
	queued: ['run', 'Queued'],
}
export function DepStatus({ status }: { status: DeployStatus }) {
	const [tone, word] = DEP[status]
	return <Status tone={tone}>{word}</Status>
}

const SEV: Record<Severity, [Tone, string]> = {
	outage: ['err', 'Outage'],
	action: ['warn', 'Action needed'],
	advisory: ['idle', 'Advisory'],
}
export function SevStatus({ sev }: { sev: Severity }) {
	const [tone, word] = SEV[sev]
	return <Status tone={tone}>{word}</Status>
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
	const { hints } = useApp()
	if (!hints) return null
	return <p className={cn('text-[12px] leading-relaxed text-muted-foreground', className)}>{children}</p>
}

/** An internal link that follows the hash router. */
export function A({ to, children, className }: { to: string; children: ReactNode; className?: string }) {
	return (
		<a
			href={to}
			className={cn(
				'font-medium text-foreground underline decoration-border underline-offset-2 hover:decoration-foreground',
				className,
			)}
		>
			{children}
		</a>
	)
}

/** Asks the assistant about something, with the question filled in. */
export function Explain({ q, label = 'Explain' }: { q: string; label?: string }) {
	const { ask } = useApp()
	return (
		<Button variant="ghost" size="sm" className="text-cobalt-700 hover:text-cobalt-700 dark:text-cobalt-300" onClick={() => ask(q)}>
			<SparklesIcon data-icon="inline-start" />
			{label}
		</Button>
	)
}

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
	const { hints } = useApp()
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

/** A strip of facts: label over value (v2's facts). */
export function Facts({ items }: { items: [label: string, value: ReactNode, title?: string][] }) {
	return (
		<dl
			className={cn(
				'grid grid-cols-2 gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-3',
				{ 4: 'lg:grid-cols-4', 5: 'lg:grid-cols-5', 6: 'lg:grid-cols-6' }[Math.min(items.length, 6)] ?? 'lg:grid-cols-6',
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

/** A panel: v2's card, with an optional title bar (title, hint, actions). */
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
export function EmptyState({ icon, title, text, action }: { icon: string; title: string; text?: ReactNode; action?: ReactNode }) {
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
export function Meter({ pct, warnAt = 80, errAt = 92, label }: { pct: number; warnAt?: number; errAt?: number; label?: string }) {
	const v = Math.max(0, Math.min(100, pct))
	const fill = v >= errAt ? 'bg-rose-500' : v >= warnAt ? 'bg-amber-500' : 'bg-zinc-800 dark:bg-zinc-300'
	return (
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

/** A tiny line chart for tables. */
export function Spark({ values, tone = 'zinc' }: { values: (number | null)[]; tone?: 'zinc' | 'warn' | 'err' | 'ok' | 'cobalt' }) {
	const w = 120
	const h = 28
	const v = values.filter((x): x is number => x != null)
	const max = Math.max(...v, 1)
	const min = Math.min(...v, 0)
	const pts = values
		.map((x, i) => (x == null ? null : `${((i / (values.length - 1)) * w).toFixed(1)},${(h - 2 - ((x - min) / (max - min || 1)) * (h - 4)).toFixed(1)}`))
		.filter(Boolean)
		.join(' ')
	const col = { zinc: 'text-zinc-500', warn: 'text-amber-500', err: 'text-rose-500', ok: 'text-emerald-500', cobalt: 'text-cobalt-500' }[tone]
	return (
		<svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" className={cn('h-7 w-full', col)} aria-hidden>
			<polyline points={pts} fill="none" stroke="currentColor" strokeWidth={1.5} vectorEffect="non-scaling-stroke" />
		</svg>
	)
}

/** The chart range picker, bound to the shared range. */
export function RangePicker() {
	const { range, setRange } = useApp()
	return (
		<ToggleGroup
			variant="outline"
			size="sm"
			spacing={0}
			value={[range]}
			onValueChange={(v: string[]) => v[0] && setRange(v[0] as Range)}
			aria-label="Time range"
		>
			{(Object.keys(RANGES) as Range[]).map((r) => (
				<ToggleGroupItem key={r} value={r} className="h-6 px-2 text-[12px]">
					{r}
				</ToggleGroupItem>
			))}
		</ToggleGroup>
	)
}

/** A column for SimpleTable. */
export interface Col<T> {
	h: ReactNode
	cell: (row: T, i: number) => ReactNode
	className?: string
}

/** v2's table(): headers, rows, an empty message; click a row to open it. */
export function SimpleTable<T>({
	cols,
	rows,
	empty = 'Nothing here yet.',
	onRow,
	dense,
}: {
	cols: Col<T>[]
	rows: T[]
	empty?: ReactNode
	onRow?: (row: T) => void
	dense?: boolean
}) {
	if (rows.length === 0) return <div className="px-4 py-10 text-center text-[13px] text-muted-foreground">{empty}</div>
	return (
		<Table className="text-[13px]">
			<TableHeader>
				<TableRow className="bg-muted/40 hover:bg-muted/40">
					{cols.map((c, i) => (
						<TableHead key={i} className={cn('h-8 text-[12px] font-medium text-muted-foreground first:pl-4 last:pr-4', c.className)}>
							{c.h}
						</TableHead>
					))}
				</TableRow>
			</TableHeader>
			<TableBody>
				{rows.map((r, i) => (
					<TableRow key={i} className={onRow ? 'cursor-pointer' : undefined} onClick={onRow ? () => onRow(r) : undefined}>
						{cols.map((c, j) => (
							<TableCell key={j} className={cn(dense ? 'py-1.5' : 'py-2', 'first:pl-4 last:pr-4', c.className)}>
								{c.cell(r, i)}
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
