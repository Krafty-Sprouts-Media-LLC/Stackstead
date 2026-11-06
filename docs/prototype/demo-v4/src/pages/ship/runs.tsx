// Runs tab of a scheduled service (#/service/<id>?tab=runs): a service with a
// schedule is not kept running. It starts for each run and stops when the
// command exits; each run shows when it started, how long it took, its exit
// code, its outcome and its output (expand a row).
import { ChevronRightIcon, PlayIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { EmptyState, Facts, Hint, Panel, Status, type Tone } from '../../components/kit'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { logActivity } from './common'
import { addRun, getShip, key, type RunOutcome, runsOf, scheduleOf, setShip, useShip } from './store'

const TONE: Record<RunOutcome, Tone> = { succeeded: 'ok', failed: 'err', skipped: 'idle', 'timed out': 'warn', running: 'run' }

/** Next run in words, for the samples. */
function nextRun(cron: string) {
	const m = cron.match(/^(\d+) (\d+) \* \* \*$/)
	if (m) return `Tomorrow ${m[2].padStart(2, '0')}:${m[1].padStart(2, '0')}`
	const e = cron.match(/^\*\/(\d+) \* \* \* \*$/)
	if (e) return `In under ${e[1]} minutes`
	return 'As scheduled'
}

export function RunsTab({ s }: { s: Service }) {
	const { wsId, server, update } = useApp()
	const st = useShip()
	const sch = scheduleOf(st, wsId, s)
	const runs = runsOf(st, wsId, s)
	const [open, setOpen] = useState<string[]>([])
	const tz = `${server(s.server)?.name ?? s.server}: UTC`
	const running = runs.some((r) => r.outcome === 'running')

	const runNow = () => {
		const id = `r-${100 + runs.length}`
		if (running) {
			addRun(wsId, s, { id: `${id}s`, started: 'just now', duration: '0 s', exit: null, outcome: 'skipped', output: 'skipped: the previous run is still going' })
			toast('Skipped: the previous run is still going.')
			return
		}
		addRun(wsId, s, { id, started: 'just now', duration: 'running', exit: null, outcome: 'running', output: 'Starting...' })
		update((w) => logActivity(w, 'started a run by hand', s.name))
		toast(`Started a run of ${s.name}.`)
		setTimeout(() => {
			setShip((x) => {
				const k = key(wsId, s.id)
				const list = (x.runs[k] ?? runsOf(getShip(), wsId, s)).map((r) => (r.id === id ? { ...r, duration: '39 s', exit: 0, outcome: 'succeeded' as const, output: 'Pruning bookings older than 18 months...\nDeleted 12 bookings and 31 reminders.\nDone in 38.8 s.' } : r))
				return { ...x, runs: { ...x.runs, [k]: list } }
			})
		}, 2600)
	}

	if (!sch)
		return (
			<Panel title="Runs">
				<EmptyState
					icon="ph-clock"
					title={`${s.name} has no schedule`}
					text="It is kept running. Give it a schedule in Settings to run it as a job instead: it starts for each run and stops when the command exits."
					action={
						<Button variant="outline" nativeButton={false} render={<a href={`#/service/${s.id}?tab=settings&section=schedule`} />}>
							Set a schedule
						</Button>
					}
				/>
			</Panel>
		)

	return (
		<>
			<Facts
				items={[
					['Schedule', sch.words],
					['Cron', <span className="font-mono text-[12px]">{sch.cron}</span>],
					['Time zone', `The server's (${tz})`],
					['Next run', running ? 'After the current one' : nextRun(sch.cron)],
					['Last result', runs[0] ? <Status tone={TONE[runs[0].outcome]}>{runs[0].outcome}</Status> : <span className="text-muted-foreground">No runs yet</span>],
				]}
			/>
			<Panel
				className="mt-5"
				title="Runs"
				hint="Not kept running: it starts for each run and stops when the command exits. If a run is still going when the next is due, the next one is skipped."
				actions={
					<Button size="sm" variant="outline" onClick={runNow}>
						<PlayIcon data-icon="inline-start" />
						Run now
					</Button>
				}
				pad={false}
			>
				{runs.length === 0 ? (
					<EmptyState icon="ph-clock" title="No runs yet" text={`The first run starts ${nextRun(sch.cron).toLowerCase()}, or press Run now.`} />
				) : (
					<div className="overflow-x-auto">
						<div className="min-w-[560px] text-[13px]">
							<div className="grid grid-cols-[28px_1.3fr_1fr_0.8fr_1fr] bg-muted/40 px-4 py-2 text-[12px] font-medium text-muted-foreground">
								<span />
								<span>Started</span>
								<span>Duration</span>
								<span>Exit code</span>
								<span>Outcome</span>
							</div>
							<ul className="divide-y border-t">
								{runs.map((r) => {
									const isOpen = open.includes(r.id)
									return (
										<li key={r.id}>
											<button
												type="button"
												aria-expanded={isOpen}
												onClick={() => setOpen((o) => (isOpen ? o.filter((x) => x !== r.id) : [...o, r.id]))}
												className="grid w-full grid-cols-[28px_1.3fr_1fr_0.8fr_1fr] items-center px-4 py-2 text-left hover:bg-muted/40"
											>
												<ChevronRightIcon className={cn('size-4 text-muted-foreground transition-transform', isOpen && 'rotate-90')} aria-hidden />
												<span className="whitespace-nowrap">{r.started}</span>
												<span>{r.duration}</span>
												<span className="font-mono text-[12px]">{r.exit ?? 'n/a'}</span>
												<span>
													<Status tone={TONE[r.outcome]}>{r.outcome}</Status>
												</span>
											</button>
											{isOpen && (
												<div className="px-4 pb-3 pl-11">
													<pre className="scroll-thin max-h-60 overflow-auto rounded-md bg-zinc-950 p-3 font-mono text-[12px] leading-5 whitespace-pre-wrap text-zinc-200">{r.output}</pre>
												</div>
											)}
										</li>
									)
								})}
							</ul>
						</div>
					</div>
				)}
			</Panel>
			<Hint className="mt-2">Output is kept for the last 50 runs. A run that goes past its time limit is stopped and marked timed out; the next one still starts as scheduled.</Hint>
		</>
	)
}
