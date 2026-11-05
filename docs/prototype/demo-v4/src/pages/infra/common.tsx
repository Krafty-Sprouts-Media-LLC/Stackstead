// Helpers shared by the Data and Infrastructure pages (v2's field, segmented,
// tabs, logView, svcIcon and restorePoints, rebuilt on shadcn/ui).
import { CircleHelpIcon } from 'lucide-react'
import { type ReactNode, useCallback, useRef, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { Explain, Hint, Meter, Status, type Tone } from '../../components/kit'
import { TYPES } from '../../data/sample'
import type { Server, Service } from '../../data/types'
import { useApp } from '../../state'

/** Copies text and says so. */
export function copy(text: string) {
	void navigator.clipboard?.writeText(text).catch(() => undefined)
	toast('Copied to clipboard.')
}

/**
 * A stable callback that runs at most once. StepRunner calls onDone again
 * whenever its identity changes, so actions that change data use this.
 */
export function useOnce(fn: () => void): () => void {
	const ref = useRef(fn)
	ref.current = fn
	const done = useRef(false)
	return useCallback(() => {
		if (done.current) return
		done.current = true
		ref.current()
	}, [])
}

/** The address of the control server (the dashboard), as the installer sets it up. */
export const CONTROL_URL = 'https://49-12-188-31.sslip.io'

/** A select with plain string options (or [value, label] pairs). Controlled or not. */
export function Choice({
	options,
	value,
	defaultValue,
	onChange,
	className,
	label,
}: {
	options: (string | [string, string])[]
	value?: string
	defaultValue?: string
	onChange?: (v: string) => void
	className?: string
	label?: string
}) {
	const items = options.map((o) => (typeof o === 'string' ? { value: o, label: o } : { value: o[0], label: o[1] }))
	const [own, setOwn] = useState(defaultValue ?? items[0]?.value ?? '')
	const v = value ?? own
	return (
		<Select
			items={items}
			value={v}
			onValueChange={(x) => {
				if (x == null) return
				setOwn(x as string)
				onChange?.(x as string)
			}}
		>
			<SelectTrigger size="sm" className={cn('w-full text-[13px]', className)} aria-label={label}>
				<SelectValue />
			</SelectTrigger>
			<SelectContent>
				{items.map((i) => (
					<SelectItem key={i.value} value={i.value} className="text-[13px]">
						{i.label}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	)
}

/** v2's segmented control: a small single-choice toggle. */
export function Segmented({
	options,
	value,
	onChange,
	label,
}: {
	options: [string, string][]
	value: string
	onChange: (v: string) => void
	label: string
}) {
	return (
		<ToggleGroup variant="outline" size="sm" spacing={0} value={[value]} onValueChange={(v: string[]) => v[0] && onChange(v[0])} aria-label={label}>
			{options.map(([k, l]) => (
				<ToggleGroupItem key={k} value={k} className="h-7 px-2.5 text-[12px]">
					{l}
				</ToggleGroupItem>
			))}
		</ToggleGroup>
	)
}

/** v2's field(): label and help on the left, the control on the right. */
export function Row({ label, help, children, htmlFor }: { label: ReactNode; help?: ReactNode; children: ReactNode; htmlFor?: string }) {
	return (
		<div className="grid gap-1 py-3 first:pt-0 last:pb-0 md:grid-cols-[minmax(0,240px)_1fr] md:gap-6">
			<div>
				{htmlFor ? (
					<label htmlFor={htmlFor} className="text-[13px] font-medium">
						{label}
					</label>
				) : (
					<div className="text-[13px] font-medium">{label}</div>
				)}
				{help && <Hint className="mt-1">{help}</Hint>}
			</div>
			<div className="min-w-0 text-[13px]">{children}</div>
		</div>
	)
}

/** Rows separated by thin lines (v2's field list). */
export function Rows({ children }: { children: ReactNode }) {
	return <div className="divide-y">{children}</div>
}

/** Tabs bound to the address: #/<base>?tab=<key>, so Back works. */
export function RouteTabs({ base, active, items }: { base: string; active: string; items: [key: string, label: string, icon: string, count?: number][] }) {
	const { go } = useApp()
	return (
		<Tabs value={active} onValueChange={(v) => go(v === items[0][0] ? base : `${base}?tab=${v}`)} className="mb-5">
			<div className="overflow-x-auto border-b">
				<TabsList variant="line" className="h-9">
					{items.map(([k, l, ic, n]) => (
						<TabsTrigger key={k} value={k} className="text-[13px]">
							<Icon name={ic} className="size-3.5" />
							{l}
							{n != null && <span className="rounded bg-muted px-1 text-[11px] text-muted-foreground">{n}</span>}
						</TabsTrigger>
					))}
				</TabsList>
			</div>
		</Tabs>
	)
}

/** The square icon for an app or database type. */
export function SvcIcon({ s, size = 'sm' }: { s: Service; size?: 'sm' | 'lg' }) {
	return (
		<span
			className={cn(
				'grid shrink-0 place-items-center rounded-md border bg-card text-foreground/80',
				size === 'lg' ? 'size-11 [&_svg]:size-6' : 'size-7 [&_svg]:size-4',
			)}
		>
			<Icon name={TYPES[s.type]?.icon ?? 'ph-cube'} />
		</span>
	)
}

/** A big square icon for a record page header. */
export function BigIcon({ name }: { name: string }) {
	return (
		<span className="grid size-11 shrink-0 place-items-center rounded-md border bg-card [&_svg]:size-6">
			<Icon name={name} />
		</span>
	)
}

/** v2's metricPanel: title, current value, a line under it and the chart. */
export function ChartCard({
	title,
	value,
	sub,
	explainQ,
	children,
	className,
}: {
	title: string
	value: ReactNode
	sub?: ReactNode
	explainQ?: string
	children: ReactNode
	className?: string
}) {
	return (
		<section className={cn('rounded-xl bg-card p-4 ring-1 ring-foreground/10', className)}>
			<div className="mb-3 flex items-start justify-between gap-2">
				<div>
					<div className="text-[12px] text-muted-foreground">{title}</div>
					<div className="mt-0.5 text-lg font-semibold tabular-nums">{value}</div>
					{sub && <div className="text-[12px] text-muted-foreground">{sub}</div>}
				</div>
				{explainQ && <Explain q={explainQ} />}
			</div>
			{children}
		</section>
	)
}

/** A "?" that explains what a number means. */
export function WhatIsThis({ title, children }: { title: string; children: ReactNode }) {
	return (
		<Popover>
			<PopoverTrigger render={<Button variant="ghost" size="icon-xs" aria-label={`What ${title} means`} />}>
				<CircleHelpIcon />
			</PopoverTrigger>
			<PopoverContent className="w-72 text-[13px] leading-relaxed">
				<p className="font-medium">{title}</p>
				<div className="text-muted-foreground">{children}</div>
			</PopoverContent>
		</Popover>
	)
}

/** A usage card: big %, the real amount, a bar, a "?" and a plain footnote. */
export function UsageCard({
	title,
	pct,
	amount,
	help,
	foot,
	noData,
	warnAt,
	errAt,
	action,
}: {
	title: string
	pct: number
	amount: ReactNode
	help: ReactNode
	foot: ReactNode
	/** Shown instead of the number when there is no live data (never 0%). */
	noData?: string
	warnAt?: number
	errAt?: number
	action?: ReactNode
}) {
	return (
		<section className="flex flex-col rounded-xl bg-card p-4 ring-1 ring-foreground/10">
			<div className="flex items-center justify-between gap-2">
				<h3 className="text-[13px] font-medium">{title}</h3>
				<WhatIsThis title={title}>{help}</WhatIsThis>
			</div>
			{noData ? (
				<p className="mt-3 flex-1 text-[13px] text-muted-foreground">{noData}</p>
			) : (
				<>
					<div className="mt-1 flex items-baseline gap-2">
						<span className="text-3xl font-semibold tracking-tight tabular-nums">{pct}%</span>
						<span className="text-[13px] text-muted-foreground">{amount}</span>
					</div>
					<div className="mt-2.5">
						<Meter pct={pct} warnAt={warnAt} errAt={errAt} label={`${title} used`} />
					</div>
					<p className="mt-2.5 flex-1 text-[12px] leading-relaxed text-muted-foreground">{foot}</p>
					{action && <div className="mt-2.5">{action}</div>}
				</>
			)}
		</section>
	)
}

/* ---------- Servers ---------- */

export type Conn = 'online' | 'offline' | 'waiting'

/** Whether a server's helper is reporting. */
export function conn(s: Server): Conn {
	if (s.status === 'waiting') return 'waiting'
	if (s.status === 'offline') return 'offline'
	return 'online'
}

export const CONN: Record<Conn, [Tone, string]> = {
	online: ['ok', 'Online'],
	offline: ['err', 'Offline'],
	waiting: ['run', 'Waiting for helper'],
}

/** Online, Offline (not reporting since ...) or Waiting for helper. */
export function ServerStatus({ s, detail = true }: { s: Server; detail?: boolean }) {
	const c = conn(s)
	const [tone, word] = CONN[c]
	return (
		<div>
			<Status tone={tone}>{word}</Status>
			{detail && c === 'offline' && <div className="text-[12px] text-muted-foreground">Not reporting since {s.seen}</div>}
			{detail && c === 'online' && s.disk >= 80 && (
				<div className="mt-0.5">
					<Status tone="warn">Disk {s.disk}% full</Status>
				</div>
			)}
		</div>
	)
}

/** A join code like 7KQ2-M4XP (no easily confused letters). */
export function joinCode(): string {
	const a = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'
	const pick = () => Array.from({ length: 4 }, () => a[Math.floor(Math.random() * a.length)]).join('')
	return `${pick()}-${pick()}`
}

export const CA_SHA256 = '9f2c41d7a3e85b60c1f4e2a9d8b7c6051e3f9a2b4c6d8e0f1a3b5c7d9e1f2a4b'

export function installCommand(code: string): string {
	return `curl -fsSL ${CONTROL_URL}/install.sh | sudo sh -s -- --control ${CONTROL_URL} --join ${code} --ca-sha256 ${CA_SHA256}`
}

/* ---------- Backups ---------- */

export interface RestorePoint {
	when: string
	id: string
	size: string
	kind: string
}

/** The restore points every service shows (v2's B.restorePoints). */
export function restorePoints(): RestorePoint[] {
	return ['Today 02:04', 'Yesterday 02:03', 'Monday 02:05', 'Sunday 02:04', 'Saturday 02:02', '1 week ago', '2 weeks ago', '1 month ago'].map((w, i) => ({
		when: w,
		id: ['51aa0e', '4c2a1f', '9b1e27', '0f3d88', 'c1e004', '7aa912', '33b1d0', 'e09a7c'][i],
		size: `${(2.1 + i * 0.07).toFixed(2)} GB`,
		kind: i < 7 ? (i === 6 ? 'Weekly' : 'Daily') : 'Monthly',
	}))
}

/* ---------- Logs ---------- */

export interface LogLine {
	ts: string
	level: 'info' | 'warn' | 'error' | 'debug'
	replica: string
	msg: string
}

const LV: Record<LogLine['level'], string> = {
	error: 'text-rose-400',
	warn: 'text-amber-300',
	info: 'text-zinc-200',
	debug: 'text-zinc-500',
}

/** A dark log viewer (v2's logView). */
export function LogView({ lines, className = 'h-[420px]' }: { lines: LogLine[]; className?: string }) {
	return (
		<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
			<div className={cn('overflow-y-auto p-3 font-mono text-[12px] leading-5', className)} role="log">
				{lines.map((l, i) => (
					<div key={i} className="flex gap-3 whitespace-pre-wrap">
						<span className="shrink-0 text-zinc-500">{l.ts}</span>
						<span className={cn('w-12 shrink-0 uppercase', LV[l.level])}>{l.level}</span>
						<span className="hidden shrink-0 text-zinc-500 md:inline">{l.replica}</span>
						<span className={cn('min-w-0 break-all', LV[l.level])}>{l.msg}</span>
					</div>
				))}
			</div>
		</div>
	)
}

/** A thin labelled bar (used in breakdowns). */
export function BarRow({ label, value, pct, warnAt = 200, errAt = 300 }: { label: ReactNode; value: ReactNode; pct: number; warnAt?: number; errAt?: number }) {
	return (
		<div>
			<div className="mb-1 flex justify-between gap-3 text-[13px]">
				<span>{label}</span>
				<span className="text-muted-foreground tabular-nums">{value}</span>
			</div>
			<Meter pct={pct} warnAt={warnAt} errAt={errAt} label={typeof label === 'string' ? label : undefined} />
		</div>
	)
}
