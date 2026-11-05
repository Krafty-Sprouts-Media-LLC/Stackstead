// Logs explorer (demo v2's observe.js): search every service's logs in one
// place, with facets, saved searches, a histogram and a line detail sheet.
import { SearchIcon, SparklesIcon } from 'lucide-react'
import { type FormEvent, useMemo, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { cn } from '@/lib/utils'
import { Dot, Explain, PageHeader, Panel } from '../../components/kit'
import { rng } from '../../data/series'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { LocalPick } from './ui'

export interface LogLine {
	ts: string
	level: 'error' | 'warn' | 'info' | 'debug'
	msg: string
	svc: string
	replica: string
}

/** demo v2's genLogs: seeded log lines that read like each app's real output. */
export function genLogs(svc: Service, n = 40): LogLine[] {
	const r = rng(`logs${svc.id}`)
	const lines: LogLine[] = []
	const now = Date.now()
	const paths =
		svc.type === 'wordpress'
			? ['/shop/', '/product/agege-bread/', '/checkout/', '/wp-json/wc/store/cart', '/', '/product/coconut-buns/']
			: svc.type === 'laravel'
				? ['/api/availability', '/api/bookings', '/api/bookings/8812', '/api/health', '/api/slots?day=2026-11-07']
				: ['/', '/dashboard', '/api/session', '/orders', '/_next/static/chunks/app.js']
	for (let i = n - 1; i >= 0; i--) {
		const t = new Date(now - i * (9000 + r() * 20000))
		const ts = t.toLocaleTimeString([], { hour12: false })
		const x = r()
		const path = paths[Math.floor(r() * paths.length)]
		let level: LogLine['level'] = 'info'
		let msg: string
		if (svc.id === 'booking-api' && x > 0.82) {
			level = x > 0.95 ? 'error' : 'warn'
			msg =
				level === 'error'
					? 'upstream timed out (30 s) while reading /api/availability. SQLSTATE[HY000]: General error: 2006 server has gone away'
					: `slow request ${path} took ${(1.4 + r() * 1.6).toFixed(2)}s (query: select * from slots where day = ?)`
		} else if (svc.type === 'wordpress' && x > 0.9) {
			level = 'warn'
			msg = x > 0.96 ? 'blocked: 31 login attempts to /wp-login.php from 185.220.101.4 in 60 s' : 'PHP Warning: Undefined array key "variation" in wp-content/plugins/woo-extra/cart.php on line 88'
		} else if (x > 0.97) {
			level = 'debug'
			msg = 'cache miss: availability:2026-11-07 (rebuilding)'
		} else {
			const ms = Math.round((svc.p95 || 200) * (0.15 + r() * 0.7))
			msg = `${['GET', 'GET', 'GET', 'POST'][Math.floor(r() * 4)]} ${path} ${r() > 0.97 ? 404 : 200} ${ms}ms`
		}
		const reps = svc.replicas ?? 1
		lines.push({ ts, level, msg, svc: svc.name, replica: reps > 1 ? `${svc.name}-${1 + Math.floor(r() * reps)}` : `${svc.name}-1` })
	}
	return lines
}

const LV: Record<LogLine['level'], string> = {
	error: 'text-rose-400',
	warn: 'text-amber-300',
	info: 'text-zinc-300',
	debug: 'text-zinc-500',
}

/** A dark log view (v2's logView). */
export function LogView({ lines, className }: { lines: LogLine[]; className?: string }) {
	return (
		<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
			<div className={cn('h-[260px] overflow-y-auto p-3 font-mono text-[12px] leading-5', className)}>
				{lines.map((l, i) => (
					<div key={i} className="flex gap-3 whitespace-pre-wrap">
						<span className="shrink-0 text-zinc-500">{l.ts}</span>
						<span className={cn('w-12 shrink-0 uppercase', LV[l.level])}>{l.level}</span>
						<span className="hidden shrink-0 text-zinc-500 md:inline">{l.replica}</span>
						<span className={LV[l.level]}>{l.msg}</span>
					</div>
				))}
			</div>
		</div>
	)
}

const LEVELS: LogLine['level'][] = ['error', 'warn', 'info', 'debug']
const SAVED: [string, string][] = [
	['Errors everywhere', 'level:error'],
	['Booking timeouts', 'timed out service:booking-api'],
	['Login attacks', 'blocked'],
]

function FacetHead({ children }: { children: string }) {
	return <p className="mb-1 px-2 text-[11px] font-medium tracking-wide text-muted-foreground uppercase">{children}</p>
}

export function LogsPage() {
	const { ws, route, go, ask } = useApp()
	// Examples use one of this workspace's own apps.
	const example = ws.services.find((s) => s.kind === 'app')?.name ?? 'my-app'
	const q = (route.q.q ?? '').trim()
	const lvF = route.q.lv ?? ''
	const svcF = route.q.svc ?? ''
	const [draft, setDraft] = useState(q)
	const [seenQ, setSeenQ] = useState(q)
	if (seenQ !== q) {
		setSeenQ(q)
		setDraft(q)
	}
	const [open, setOpen] = useState<LogLine | null>(null)

	const all = useMemo(
		() =>
			ws.services
				.filter((s) => s.kind === 'app' && s.status !== 'sleeping')
				.flatMap((s) => genLogs(s, 30))
				.sort((a, b) => (a.ts < b.ts ? 1 : -1)),
		[ws.services],
	)
	const tokens = q.split(/\s+/).filter(Boolean)
	const kv = Object.fromEntries(tokens.filter((t) => t.includes(':')).map((t) => t.split(':')))
	const free = tokens
		.filter((t) => !t.includes(':'))
		.join(' ')
		.toLowerCase()
	const lines = all.filter(
		(l) =>
			(!lvF || l.level === lvF) &&
			(!svcF || l.svc === svcF) &&
			(!kv.level || l.level === kv.level) &&
			(!kv.service || l.svc === kv.service) &&
			(!free || l.msg.toLowerCase().includes(free)),
	)
	const svcs = [...new Set(all.map((l) => l.svc))]
	const bins = 40
	const hist = Array.from(
		{ length: bins },
		(_, i) => lines.filter((_, j) => Math.floor((j / Math.max(1, lines.length)) * bins) === i).length + Math.round(rng(`h${i}${q}`)() * 3),
	)
	const errBins = hist.map((h, i) => (i > 30 ? Math.round(h * 0.3) : 0))
	const maxH = Math.max(...hist, 1)
	const href = (k: string, v: string) => `#/logs?${new URLSearchParams({ ...route.q, [k]: v })}`

	const facet = (key: string, v: string, n: number, active: boolean) => (
		<a
			key={v}
			href={href(key, active ? '' : v)}
			aria-current={active ? 'true' : undefined}
			className={cn('flex items-center justify-between rounded px-2 py-1 text-[13px]', active ? 'bg-foreground text-background' : 'hover:bg-muted')}
		>
			<span className="truncate">{v}</span>
			<span className={cn('tabular-nums', !active && 'text-muted-foreground')}>{n}</span>
		</a>
	)

	const submit = (e: FormEvent) => {
		e.preventDefault()
		go(href('q', draft))
	}

	return (
		<>
			<PageHeader
				title="Logs"
				desc={`Search every service's logs in one place. Type words to search, or filters like level:error service:${example}. Click a line to see the lines around it.`}
				actions={<Explain q="Summarise errors across all services in the last hour" label="Summarise errors" />}
			/>
			<form onSubmit={submit} className="mb-3 flex flex-wrap items-center gap-2">
				<div className="relative min-w-[240px] flex-1">
					<SearchIcon className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
					<Input
						value={draft}
						onChange={(e) => setDraft(e.target.value)}
						className="h-8 pl-8 font-mono text-[13px]"
						placeholder={`timeout level:error service:${example}`}
						aria-label="Search logs"
					/>
				</div>
				<LocalPick label="Time range" initial="Last 15 minutes" options={['Last 15 minutes', 'Last hour', 'Last 24 hours', 'Last 7 days']} saved="Showing the new time range." />
				<Button type="submit" size="sm" className="h-8">
					Search
				</Button>
				<span className="inline-flex items-center gap-1.5 text-[12px] text-muted-foreground">
					<Dot tone="run" />
					Live
				</span>
			</form>

			<div className="grid gap-5 lg:grid-cols-[220px_1fr]">
				<aside className="grid gap-4 sm:grid-cols-3 lg:block lg:space-y-4">
					<div>
						<FacetHead>Level</FacetHead>
						{LEVELS.map((l) => facet('lv', l, all.filter((x) => x.level === l).length, lvF === l))}
					</div>
					<div>
						<FacetHead>Service</FacetHead>
						{svcs.map((s) => facet('svc', s, all.filter((x) => x.svc === s).length, svcF === s))}
					</div>
					<div>
						<FacetHead>Saved searches</FacetHead>
						{SAVED.map(([l, v]) => (
							<a key={l} href={`#/logs?q=${encodeURIComponent(v)}`} className="block rounded px-2 py-1 text-[13px] hover:bg-muted">
								{l}
							</a>
						))}
					</div>
				</aside>
				<div className="min-w-0">
					<Panel className="mb-3" pad>
						<div className="-mt-1 mb-1 flex justify-between text-[12px] text-muted-foreground">
							<span>{lines.length} matching lines</span>
							<span className="inline-flex items-center gap-1.5">
								<Dot tone="err" />
								errors
							</span>
						</div>
						<div className="flex h-14 items-end gap-px" aria-hidden>
							{hist.map((h, i) => (
								<div key={i} className="relative flex-1 rounded-t-sm bg-zinc-300 dark:bg-zinc-700" style={{ height: `${(h / maxH) * 100}%` }}>
									{errBins[i] > 0 && <div className="absolute inset-x-0 bottom-0 rounded-t-sm bg-rose-500" style={{ height: `${(errBins[i] / h) * 100}%` }} />}
								</div>
							))}
						</div>
					</Panel>
					<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
						<div className="h-[560px] overflow-y-auto py-1 font-mono text-[12px] leading-5">
							{lines.length ? (
								lines.map((l, i) => (
									<button key={i} type="button" onClick={() => setOpen(l)} className="flex w-full gap-3 px-3 text-left hover:bg-zinc-900 focus-visible:bg-zinc-900 focus-visible:outline-none">
										<span className="shrink-0 text-zinc-500">{l.ts}</span>
										<span className={cn('w-12 shrink-0 uppercase', LV[l.level])}>{l.level}</span>
										<span className="w-28 shrink-0 truncate text-cobalt-300">{l.svc}</span>
										<span className={cn('truncate', LV[l.level])}>{l.msg}</span>
									</button>
								))
							) : (
								<p className="p-6 text-center text-zinc-500">No lines match. Clear a filter or widen the time range.</p>
							)}
						</div>
					</div>
				</div>
			</div>

			<Sheet open={!!open} onOpenChange={(o) => !o && setOpen(null)}>
				<SheetContent className="flex w-full flex-col sm:max-w-[560px]">
					{open && (
						<>
							<SheetHeader>
								<SheetTitle>Log line</SheetTitle>
								<SheetDescription>
									{open.svc}, {open.ts}
								</SheetDescription>
							</SheetHeader>
							<div className="flex-1 space-y-4 overflow-y-auto px-4 pb-4">
								<div className="rounded-md bg-zinc-950 p-3 font-mono text-[12px] break-words text-zinc-200">{open.msg}</div>
								<dl className="grid grid-cols-2 gap-2 text-[13px]">
									{[
										['Level', open.level],
										['Service', open.svc],
										['Replica', open.replica],
										['Time', open.ts],
									].map(([k, v]) => (
										<div key={k}>
											<dt className="text-muted-foreground">{k}</dt>
											<dd className="font-mono">{v}</dd>
										</div>
									))}
								</dl>
								<div className="flex flex-wrap gap-2">
									<Button
										size="sm"
										onClick={() => {
											setOpen(null)
											ask(`Explain this log line from ${open.svc}: ${open.msg}`)
										}}
									>
										<SparklesIcon data-icon="inline-start" />
										Explain this
									</Button>
									<Button
										size="sm"
										variant="outline"
										onClick={() => {
											setOpen(null)
											go(`#/logs?q=${encodeURIComponent(`service:${open.svc}`)}`)
										}}
									>
										Only {open.svc}
									</Button>
								</div>
								<div>
									<p className="mb-1 text-[13px] font-medium">Lines around it</p>
									<LogView lines={all.filter((x) => x.svc === open.svc).slice(0, 9)} />
								</div>
							</div>
						</>
					)}
				</SheetContent>
			</Sheet>
		</>
	)
}
