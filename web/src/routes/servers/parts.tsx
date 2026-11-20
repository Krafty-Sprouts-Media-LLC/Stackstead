// Pieces shared by the servers list, the server page and Home, from the
// approved design (docs/prototype/demo-v4/src/pages/infra/common.tsx).
import { CircleHelpIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import type { ServerStatus as Conn, Server } from '@/api/types'
import { AskButton } from '@/assistant/Dock'
import type { Subject } from '@/assistant/useAssistant'
import { Meter, MeterCell, Panel, Status, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { ago, gb, pct } from '@/lib/format'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'

/** Tone and word for each connection state. */
export const CONN: Record<Conn, [Tone, string]> = {
	online: ['ok', 'Online'],
	offline: ['err', 'Offline'],
	waiting: ['run', 'Waiting for helper'],
}

/** Live usage from the latest sample, or null when there is none. */
export function usage(s: Server): { cpu: number; mem: number; disk: number } | null {
	if (s.status !== 'online' || !s.latest) return null
	return {
		cpu: Math.round(s.latest.cpuPct),
		mem: pct(s.latest.memUsedBytes, s.memTotalBytes),
		disk: pct(s.latest.diskUsedBytes, s.diskTotalBytes),
	}
}

/** "4 vCPU, 7.8 GB, 160 GB", or null before the helper has reported its size. */
export function size(s: Server): string | null {
	if (!s.cpuCount) return null
	return `${s.cpuCount} vCPU, ${gb(s.memTotalBytes)}, ${gb(s.diskTotalBytes)}`
}

/** Online, Offline (not reporting since ...) or Waiting for helper. */
export function ServerStatus({ s, detail = true }: { s: Server; detail?: boolean }) {
	const [tone, word] = CONN[s.status]
	const u = usage(s)
	return (
		<div>
			<Status tone={tone}>{word}</Status>
			{detail && s.status === 'offline' && (
				<div className="text-[12px] text-muted-foreground">Last seen {ago(s.lastSeenAt)}</div>
			)}
			{detail && u && u.disk >= 80 && (
				<div className="mt-0.5">
					<Status tone="warn">Disk {u.disk}% full</Status>
				</div>
			)}
		</div>
	)
}

/** A usage cell: never a number when the helper is not reporting. */
export function UsageCell({
	s,
	pick,
	warnAt,
	label,
}: {
	s: Server
	pick: 'cpu' | 'mem' | 'disk'
	warnAt?: number
	label: string
}) {
	const u = usage(s)
	if (!u)
		return (
			<span className="text-[12px] text-muted-foreground">
				{s.status === 'offline' ? 'No live data' : 'No data yet'}
			</span>
		)
	return <MeterCell pct={u[pick]} warnAt={warnAt} label={`${s.name} ${label}`} />
}

/** The helper version for display: "v0.4.1", or a build name such as "dev" as is. */
export function version(v: string): string {
	return /^\d/.test(v) ? `v${v}` : v
}

/** The software versions a server's helper reports (internal/api server_handlers.go). */
export type Software = {
	dockerVersion?: string
	caddyVersion?: string
	/** The current Docker Engine release, and whether this server's is older (#92). */
	dockerCurrent?: string
	dockerBehind?: boolean
	dockerUpgrade?: string
}

/**
 * What runs on a server: the helper, Docker Engine and the web proxy, with
 * the versions its helper last reported.
 */
export function WhatRunsHere({ s }: { s: Server & Software }) {
	if (s.status === 'waiting')
		return (
			<section aria-label="What runs here" className="mt-5">
				<Panel title="What runs here">
					<p className="text-[13px] text-muted-foreground">
						Versions appear once the helper connects: the helper itself, Docker Engine and the web proxy.
					</p>
				</Panel>
			</section>
		)
	const last = s.status === 'offline' ? ' (last reported)' : ''
	const rows: [string, string | undefined, ReactNode?][] = [
		[
			'Stackstead helper',
			s.agentVersion && version(s.agentVersion),
			'Connects out to the control server and does the work on this machine.',
		],
		[
			'Docker Engine',
			s.dockerVersion,
			s.dockerBehind ? (
				<span key="behind" className="mt-1 block space-y-1">
					<Status tone="warn">Behind: {s.dockerCurrent} is current</Status>
					<span className="block">
						Docker Engine updates with the server's packages, which Ubuntu's automatic updates skip. Upgrade
						it on the server; running apps restart once:
					</span>
					<code className="block rounded bg-muted px-2 py-1 font-mono text-[12px] break-all">
						{s.dockerUpgrade}
					</code>
				</span>
			) : (
				"Updates with the server's packages; Stackstead says here when it is behind."
			),
		],
		['Web proxy', s.caddyVersion, 'Serves your addresses and gets their HTTPS certificates.'],
	]
	return (
		<section aria-label="What runs here" className="mt-5">
			<Panel
				title="What runs here"
				hint="Stackstead installs these and keeps its helper and web proxy up to date. Apps and databases are yours."
			>
				<dl className="divide-y text-[13px]">
					{rows.map(([label, v, help]) => (
						<div key={label} className="grid gap-1 py-2 sm:grid-cols-[200px_1fr] sm:gap-4">
							<dt className="font-medium">{label}</dt>
							<dd>
								{v ? (
									<>
										<span className="font-mono">{v}</span>
										{last}
									</>
								) : (
									<span className="text-muted-foreground">Not reported yet</span>
								)}
								{help && <span className="block text-[12px] text-muted-foreground">{help}</span>}
							</dd>
						</div>
					))}
				</dl>
			</Panel>
		</section>
	)
}

/** A load average with two decimals. */
export function load(v: number): string {
	return v.toFixed(2)
}

/** A big square icon for a record page header. */
export function BigIcon({ name }: { name: string }) {
	return (
		<span className="grid size-11 shrink-0 place-items-center rounded-md border bg-card [&_svg]:size-6">
			<Icon name={name} />
		</span>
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
	pct: value,
	amount,
	help,
	foot,
	noData,
	warnAt,
	errAt,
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
						<span className="text-3xl font-semibold tracking-tight tabular-nums">{value}%</span>
						<span className="text-[13px] text-muted-foreground">{amount}</span>
					</div>
					<div className="mt-2.5">
						<Meter pct={value} warnAt={warnAt} errAt={errAt} label={`${title} used`} />
					</div>
					<p className="mt-2.5 flex-1 text-[12px] leading-relaxed text-muted-foreground">{foot}</p>
				</>
			)}
		</section>
	)
}

/** A chart panel: title, current value, a line under it and the chart. */
export function ChartCard({
	title,
	value,
	sub,
	explain,
	children,
	className,
}: {
	title: string
	value: ReactNode
	sub?: ReactNode
	/** The Explain shortcut: what the chart shows, as IDs and a range. */
	explain?: Subject
	children: ReactNode
	className?: string
}) {
	return (
		<section className={cn('rounded-xl bg-card p-4 ring-1 ring-foreground/10', className)}>
			<div className="relative mb-3">
				{explain && (
					<AskButton
						className="absolute top-0 right-0"
						label="Explain"
						question={`Explain the ${title.toLowerCase()} chart: what happened in this time, and why?`}
						subject={explain}
					/>
				)}
				<div className="text-[12px] text-muted-foreground">{title}</div>
				<div className="mt-0.5 text-lg font-semibold tabular-nums">{value}</div>
				{sub && <div className="text-[12px] text-muted-foreground">{sub}</div>}
			</div>
			{children}
		</section>
	)
}
