// Sample log lines for a service (demo v2's B.genLogs) and the dark log view.
// Seeded, so the same service always shows the same story.
import { cn } from '@/lib/utils'
import { rng } from '../../data/series'
import type { Service } from '../../data/types'

export type Level = 'error' | 'warn' | 'info' | 'debug'
export interface LogLine {
	ts: string
	level: Level
	msg: string
	replica: string
}

export function genLogs(s: Service, n = 40): LogLine[] {
	const r = rng('logs' + s.id)
	const lines: LogLine[] = []
	const now = Date.now()
	const paths =
		s.type === 'wordpress'
			? ['/shop/', '/product/agege-bread/', '/checkout/', '/wp-json/wc/store/cart', '/', '/product/coconut-buns/']
			: s.type === 'laravel'
				? ['/api/availability', '/api/bookings', '/api/bookings/8812', '/api/health', '/api/slots?day=2026-11-07']
				: ['/', '/dashboard', '/api/session', '/orders', '/_next/static/chunks/app.js']
	const replicas = s.replicas ?? 1
	for (let i = n - 1; i >= 0; i--) {
		const t = new Date(now - i * (9000 + r() * 20000))
		const ts = t.toLocaleTimeString([], { hour12: false })
		const x = r()
		const path = paths[Math.floor(r() * paths.length)]
		let level: Level = 'info'
		let msg: string
		if (s.id === 'booking-api' && x > 0.82) {
			level = x > 0.95 ? 'error' : 'warn'
			msg =
				level === 'error'
					? 'upstream timed out (30 s) while reading /api/availability. SQLSTATE[HY000]: General error: 2006 server has gone away'
					: `slow request ${path} took ${(1.4 + r() * 1.6).toFixed(2)}s (query: select * from slots where day = ?)`
		} else if (s.type === 'wordpress' && x > 0.9) {
			level = 'warn'
			msg =
				x > 0.96
					? 'blocked: 31 login attempts to /wp-login.php from 185.220.101.4 in 60 s'
					: 'PHP Warning: Undefined array key "variation" in wp-content/plugins/woo-extra/cart.php on line 88'
		} else if (x > 0.97) {
			level = 'debug'
			msg = 'cache miss: availability:2026-11-07 (rebuilding)'
		} else {
			const ms = Math.round((s.p95 || 200) * (0.15 + r() * 0.7))
			msg = `${['GET', 'GET', 'GET', 'POST'][Math.floor(r() * 4)]} ${path} ${r() > 0.97 ? 404 : 200} ${ms}ms`
		}
		lines.push({ ts, level, msg, replica: replicas > 1 ? `${s.name}-${1 + Math.floor(r() * replicas)}` : `${s.name}-1` })
	}
	return lines
}

export const LEVEL_CLASS: Record<Level, string> = {
	error: 'text-rose-300',
	warn: 'text-amber-300',
	info: 'text-zinc-200',
	debug: 'text-zinc-500',
}

/** A dark, scrolling log box: time, level word, replica, message. */
export function LogView({ lines, height = 'h-[420px]', empty = 'No log lines match.' }: { lines: LogLine[]; height?: string; empty?: string }) {
	return (
		<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
			<div className={cn('scroll-thin overflow-y-auto p-3 font-mono text-[12px] leading-5', height)} role="log" aria-label="Log lines">
				{lines.length === 0 && <p className="py-10 text-center font-sans text-[13px] text-zinc-500">{empty}</p>}
				{lines.map((l, i) => (
					<div key={i} className="flex gap-3 whitespace-pre-wrap">
						<span className="shrink-0 text-zinc-500">{l.ts}</span>
						<span className={cn('w-12 shrink-0 uppercase', LEVEL_CLASS[l.level])}>{l.level}</span>
						<span className="hidden shrink-0 text-zinc-500 md:inline">{l.replica}</span>
						<span className={cn('min-w-0 break-words', LEVEL_CLASS[l.level])}>{l.msg}</span>
					</div>
				))}
			</div>
		</div>
	)
}
