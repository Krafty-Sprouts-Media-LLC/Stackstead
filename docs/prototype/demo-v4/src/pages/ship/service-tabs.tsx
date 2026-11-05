// Service tabs Logs, Metrics and Terminal (demo v2's service.js).
import { DownloadIcon, HandIcon, SearchIcon, SparklesIcon } from 'lucide-react'
import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react'
import { toast } from 'sonner'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { Explain, Hint, RangePicker, Status } from '../../components/kit'
import { series as gen } from '../../data/series'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { logActivity, Pick, Segmented } from './common'
import { genLogs, LogView } from './logs'
import { gapFor, MetricPanel } from './service-overview'

/* ---------- Logs ---------- */

export function LogsTab({ s }: { s: Service }) {
	const [lv, setLv] = useState('all')
	const [q, setQ] = useState('')
	const all = useMemo(() => genLogs(s, 60), [s])
	const asleep = s.status === 'sleeping' || s.status === 'stopped'
	const lines = all.filter((l) => (lv === 'all' || l.level === lv || (lv === 'warn+' && (l.level === 'warn' || l.level === 'error'))) && (!q || l.msg.toLowerCase().includes(q.toLowerCase())))
	const replicas = [...Array.from({ length: s.replicas ?? 1 }, (_, i) => `${s.name}-${i + 1}`), ...(s.workers ?? []).map((w) => `worker: ${w.name}`)]
	return (
		<>
			<div className="mb-3 flex flex-wrap items-center gap-2">
				<div className="relative w-full sm:w-72">
					<SearchIcon className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
					<Input value={q} onChange={(e) => setQ(e.target.value)} className="h-8 pl-8 text-[13px]" placeholder="Search log lines" aria-label="Search log lines" />
				</div>
				<Segmented
					label="Log level"
					value={lv}
					onChange={setLv}
					options={[
						['all', 'All levels'],
						['warn+', 'Warnings + errors'],
						['error', 'Errors'],
					]}
				/>
				<Pick label="Replica" className="w-auto" options={['All replicas', ...replicas]} />
				<Pick label="Time" className="w-auto" options={['Last 15 minutes', 'Last hour', 'Last 24 hours', 'Last 7 days']} />
				<span className="ml-auto">{asleep ? <Status tone="idle">Paused</Status> : <Status tone="run">Live</Status>}</span>
				<Explain q={`Summarise the last hour of ${s.name} logs`} label="Explain these logs" />
				<Button variant="ghost" size="icon-sm" aria-label="Download logs" onClick={() => toast(`Downloaded ${s.name}-logs.txt.`)}>
					<DownloadIcon />
				</Button>
			</div>
			<LogView lines={asleep ? [] : lines} height="h-[560px]" empty={asleep ? `${s.name} is not running, so it writes no new lines. Older lines are kept for 14 days.` : 'No log lines match. Clear the search or choose All levels.'} />
			<Hint className="mt-2">Logs are kept for 14 days on the server (Settings, Platform). For longer history, add a log drain.</Hint>
		</>
	)
}

/* ---------- Metrics ---------- */

export function MetricsTab({ s }: { s: Service }) {
	const { range } = useApp()
	const { gap, note } = gapFor(s)
	const g = (k: string, b: number, a: number, n: number, o: Parameters<typeof gen>[5] = {}) => gen(k + s.id, range, b, a, n, { ...o, gap })
	const p95 = s.p95 ?? 200
	const rps = s.rps ?? 0
	return (
		<>
			<div className="mb-3 flex flex-wrap items-center justify-between gap-2">
				<div>
					<Hint>Collected every 15 seconds by the helper on {s.server}. Kept for 30 days.</Hint>
					{note && <p className="text-[12px] text-muted-foreground">{note}</p>}
				</div>
				<RangePicker />
			</div>
			<div className="grid gap-4 lg:grid-cols-2">
				<MetricPanel
					title="CPU, % of limit"
					value={`${s.cpu}%`}
					series={[{ key: 'cpu', name: 'CPU', values: g('cpu', s.cpu, s.cpu * 0.3 + 2, 6, { max: 100 }) }]}
					unit="%"
					max={100}
					threshold={{ value: 90, label: 'throttling' }}
					height={160}
				/>
				<MetricPanel
					title="Memory"
					value={`${s.memMb} MB`}
					series={[{ key: 'mem', name: 'Memory', values: g('mem', s.memMb || 190, s.memMb * 0.05, s.memMb * 0.04, { dp: 0 }) }]}
					unit=" MB"
					max={s.memLimitMb}
					threshold={{ value: s.memLimitMb * 0.9, label: '90% of limit' }}
					height={160}
				/>
				<MetricPanel
					title="Response time"
					value={`p50 ${Math.round(p95 * 0.35)} / p95 ${p95} / p99 ${Math.round(p95 * 1.7)} ms`}
					series={[
						{ key: 'p50', name: 'p50', values: g('p50', p95 * 0.35, 20, 30, { dp: 0 }) },
						{ key: 'p95', name: 'p95', values: g('p95', p95, p95 * 0.1, p95 * 0.2, { dp: 0 }) },
						{ key: 'p99', name: 'p99', values: g('p99', p95 * 1.7, p95 * 0.2, p95 * 0.3, { dp: 0 }) },
					]}
					unit=" ms"
					height={160}
				/>
				<MetricPanel
					title="Requests by result"
					value={`${rps} req/s`}
					series={[
						{ key: 'ok2xx', name: '2xx', values: g('2xx', rps * 0.95, rps * 0.4, rps * 0.2) },
						{ key: 'c4xx', name: '4xx', values: g('4xx', rps * 0.03, 0.05, 0.05), color: 'var(--color-amber-500)' },
						{ key: 'e5xx', name: '5xx', values: g('5xx', (rps * (s.errRate ?? 0)) / 100, 0.05, 0.05), color: 'var(--color-rose-500)' },
					]}
					fmt={(v) => v.toFixed(2)}
					height={160}
				/>
				<MetricPanel
					title="Network"
					value="in 1.2 / out 8.4 Mbit/s"
					series={[
						{ key: 'nin', name: 'In', values: g('nin', 1.2, 0.6, 0.4) },
						{ key: 'nout', name: 'Out', values: g('nout', 8.4, 4, 2) },
					]}
					unit=" Mb/s"
					height={160}
				/>
				<MetricPanel
					title="Disk I/O"
					value="read 0.4 / write 1.1 MB/s"
					series={[
						{ key: 'dr', name: 'Read', values: g('dr', 0.4, 0.2, 0.3) },
						{ key: 'dw', name: 'Write', values: g('dw', 1.1, 0.5, 0.5) },
					]}
					unit=" MB/s"
					height={160}
				/>
			</div>
		</>
	)
}

/* ---------- Terminal ---------- */

type TLine = { k: 'in' | 'out' | 'sys' | 'err' } | { k: 'ai'; cmd?: string } | { k: 'danger' }
type Line = TLine & { t: ReactNode }

/** Terminal history per service, kept while the demo is open (like v2). */
const TERM: Record<string, Line[]> = {}
const start = (s: Service): Line[] => [
	{ k: 'sys', t: `Connected to ${s.name}-1 (${s.server}) as www-data with /bin/sh. Commands run inside this container only.` },
	{ k: 'sys', t: 'Type a command, or ask in plain English, for example "which plugins are installed".' },
]

function termExec(s: Service, raw: string, L: Line[]) {
	const c = raw.trim()
	const out = (t: string) => L.push({ k: 'out', t })
	const wp = s.type === 'wordpress'
	if (!c) return false
	L.push({ k: 'in', t: c })
	if (/^(rm\s+-rf|drop\s+database|mkfs|dd\s+if=|shutdown|reboot|chmod\s+-R\s+777)/i.test(c))
		L.push({
			k: 'danger',
			t: (
				<>
					This would <b>permanently delete or break things</b> and cannot be undone. If you are trying to free space or reset something, ask the assistant: it takes a snapshot first and shows you exactly what changes.
				</>
			),
		})
	else if (c === 'clear') L.length = 0
	else if (c === 'help') out('ls  df -h  free -m  ps  php -v  env | grep APP' + (wp ? '  wp plugin list' : '  php artisan about') + '\nOr ask a question in plain English.')
	else if (c === 'ls') out(wp ? 'index.php  wp-admin  wp-config.php  wp-content  wp-includes' : 'app  artisan  bootstrap  config  database  public  routes  storage  vendor')
	else if (c === 'df -h') {
		out('Filesystem  Size  Used Avail Use% Mounted on\noverlay     160G  129G   31G  81% /\n/dev/vdb1    20G  1.2G   19G   6% /app/storage/app')
		L.push({
			k: 'ai',
			t: (
				<>
					The container itself is fine (6% of its volume). The <b>server disk</b> is 81% full, which is the open alert on edge-01.
				</>
			),
		})
	} else if (c === 'free -m') out(`        total  used  free\nMem:     ${s.memLimitMb}   ${s.memMb}    ${s.memLimitMb - s.memMb}`)
	else if (c === 'ps') out('PID USER     CMD\n  1 www-data php-fpm: master process\n 23 www-data php-fpm: pool www\n 24 www-data php-fpm: pool www')
	else if (c === 'php -v') out('PHP 8.4.14 (cli) (NTS)')
	else if (c === 'env | grep APP') out('APP_ENV=production\nAPP_KEY=(secret, hidden)\nAPP_URL=https://' + s.url)
	else if (!wp && c === 'php artisan about') out('Environment ... production\nLaravel Version ... 13.2.0\nPHP Version ... 8.4.14\nCache ... redis\nQueue ... redis')
	else if (wp && c === 'wp plugin list') {
		out('name           status    update\nwoocommerce    active    none\nwoo-extra      active    available\nredis-cache    active    none\nwordfence      active    none')
		L.push({ k: 'ai', t: '"woo-extra" has an update and is the source of the PHP warning in your logs.' })
	} else if (/plugin/i.test(c) && wp) L.push({ k: 'ai', t: 'This lists installed WordPress plugins and pending updates.', cmd: 'wp plugin list' })
	else if (/\b(space|disk|full)\b/i.test(c)) L.push({ k: 'ai', t: 'This shows disk space for the container and its volumes.', cmd: 'df -h' })
	else if (/\b(memory|ram)\b/i.test(c)) L.push({ k: 'ai', t: 'This shows memory use inside the container.', cmd: 'free -m' })
	else if (/\b(process|running)\b/i.test(c)) L.push({ k: 'ai', t: 'This lists running processes.', cmd: 'ps' })
	else if (/\s/.test(c))
		L.push({
			k: 'ai',
			t: (
				<>
					I am not sure which command fits. Try asking about disk, memory, processes or plugins, or type <b>help</b>.
				</>
			),
		})
	else L.push({ k: 'err', t: `sh: ${c}: not available in this demo` })
	return true
}

export function TerminalTab({ s }: { s: Service }) {
	const { update } = useApp()
	const [, bump] = useState(0)
	const [cmd, setCmd] = useState('')
	const box = useRef<HTMLDivElement>(null)
	const input = useRef<HTMLInputElement>(null)
	const lines = (TERM[s.id] ??= start(s))
	const asleep = s.status === 'stopped'
	const run = (c: string) => {
		if (termExec(s, c, lines)) {
			update((w) => logActivity(w, `ran "${c.trim()}" in the terminal`, s.name))
			bump((n) => n + 1)
		}
	}
	useEffect(() => {
		if (box.current) box.current.scrollTop = box.current.scrollHeight
	})
	useEffect(() => input.current?.focus(), [])
	const replicas = [...Array.from({ length: s.replicas ?? 1 }, (_, i) => `${s.name}-${i + 1}`), ...(s.workers ?? []).map((w) => `worker: ${w.name}`)]
	const kc = { in: 'text-zinc-100', out: 'text-zinc-300', sys: 'text-zinc-500', err: 'text-rose-300' }

	return (
		<>
			<div className="mb-3 flex flex-wrap items-center gap-2">
				<Pick label="Container" className="w-auto" options={replicas} />
				<Pick label="Shell" className="w-auto" options={['/bin/sh', '/bin/bash']} />
				<Pick label="User" className="w-auto" options={['as www-data', 'as root (owners only)']} />
				<Hint className="ml-auto">Every command is saved to Activity. Dangerous commands are stopped before they run.</Hint>
			</div>
			<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
				<div ref={box} className="scroll-thin h-[460px] overflow-y-auto p-3 font-mono text-[12.5px] leading-6" role="log" aria-live="polite" aria-label="Terminal output">
					{asleep && <div className="text-zinc-500">{s.name} is stopped. Start it to open a terminal inside it.</div>}
					{lines.map((l, i) =>
						l.k === 'ai' ? (
							<div key={i} className="my-2 rounded-md border border-cobalt-500/30 bg-cobalt-500/10 p-2.5 font-sans text-[13px] text-zinc-200">
								<div className="mb-1 flex items-center gap-1 text-[11px] font-medium text-cobalt-200">
									<SparklesIcon className="size-3" /> Assistant
								</div>
								{l.t}
								{l.cmd && (
									<div className="mt-2 flex flex-wrap items-center gap-2">
										<code className="rounded bg-zinc-900 px-2 py-0.5 font-mono text-[12px]">{l.cmd}</code>
										<button type="button" onClick={() => run(l.cmd!)} className="rounded bg-cobalt-600 px-2 py-0.5 text-[12px] font-medium text-white hover:bg-cobalt-500">
											Run it
										</button>
										<span className="text-[11px] text-zinc-400">read-only, changes nothing</span>
									</div>
								)}
							</div>
						) : l.k === 'danger' ? (
							<div key={i} className="my-2 rounded-md border border-rose-500/40 bg-rose-500/10 p-2.5 font-sans text-[13px] text-zinc-200">
								<div className="mb-1 flex items-center gap-1 text-[11px] font-medium text-rose-300">
									<HandIcon className="size-3" /> Stopped before running
								</div>
								{l.t}
							</div>
						) : (
							<div key={i} className={`whitespace-pre-wrap ${kc[l.k]}`}>
								{l.k === 'in' && <span className="text-emerald-400">$ </span>}
								{l.t}
							</div>
						),
					)}
				</div>
				<form
					className="flex items-center gap-2 border-t border-zinc-800 px-3 py-2"
					onSubmit={(e) => {
						e.preventDefault()
						run(cmd)
						setCmd('')
					}}
				>
					<span className="font-mono text-emerald-400" aria-hidden>
						$
					</span>
					<input
						ref={input}
						value={cmd}
						onChange={(e) => setCmd(e.target.value)}
						disabled={asleep}
						autoComplete="off"
						spellCheck={false}
						aria-label="Command"
						placeholder="help, ls, df -h, php -v, or a question"
						className="h-7 flex-1 bg-transparent font-mono text-[12.5px] text-zinc-100 placeholder:text-zinc-600 focus:outline-none"
					/>
				</form>
			</div>
		</>
	)
}
