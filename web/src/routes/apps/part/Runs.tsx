// Scheduled runs of a part, v6: it is not kept running. It starts for each run
// and stops when the command exits; each run shows when it started, how long
// it took, its exit code, its outcome and its output (open a row). The last
// 100 runs are kept.
import { useQuery } from '@tanstack/react-query'
import { ChevronRightIcon } from 'lucide-react'
import { useState } from 'react'
import type { Service } from '@/api/apps'
import { FormError } from '@/auth/layout'
import type { DotTone } from '@/components/dot'
import { Empty } from '@/components/empty'
import { Go } from '@/components/link'
import { Pairs } from '@/components/pairs'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { when, whenExact } from '@/lib/format'
import { cn } from '@/lib/utils'
import { useAppKey, usePartHref } from '@/routes/apps/PartChoice'
import { runsQuery, took } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const TONE: Record<string, DotTone> = { succeeded: 'ok', failed: 'err', skipped: 'off', 'timed out': 'warn' }

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/** The row's columns: the open mark, started, duration, exit code, outcome. */
const COLS = ['w-7 shrink-0', 'w-44 shrink-0', 'w-28 shrink-0', 'w-20 shrink-0', 'min-w-0 flex-1']

/** The Scheduled runs tab. */
export function RunsTab({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const appKey = useAppKey()
	const settings = usePartHref(s.id)
	const runs = useQuery({ ...runsQuery(w.id, s.id), enabled: !!s.settings.schedule })
	const [open, setOpen] = useState<string[]>([])
	const cron = s.settings.schedule

	if (!cron)
		return (
			<Section title="Runs">
				<Empty
					title={`${s.name} has no schedule`}
					text="It is kept running. Give it a schedule in Settings, Scheduled jobs to run it as a job instead: it starts for each run and stops when the command exits."
					action={
						atLeast(w.role, 'developer') && (
							<Go
								href={`${settings ?? `/${w.id}/apps/${appKey(s.projectId)}/settings?part=${encodeURIComponent(s.name)}`}&sec=run`}
								className="inline-flex h-8 items-center rounded-lg border border-line-strong bg-surface px-3 text-ui font-medium hover:bg-sunken"
							>
								Set a schedule
							</Go>
						)
					}
				/>
			</Section>
		)

	const list = runs.data ?? []
	const last = list[0]
	return (
		<div className="grid grid-cols-1 gap-10 lg:grid-cols-3">
			<Section
				title="Runs"
				className="lg:col-span-2"
				hint="Not kept running: it starts for each run and stops when the command exits. If a run is still going when the next is due, the next one is skipped."
				note="The last 100 runs are kept, with their output. Secret values in the output are replaced with ••••."
			>
				{runs.isPending ? (
					<p role="status" className="text-ink-2">
						Looking at its runs…
					</p>
				) : runs.isError ? (
					<div className="grid justify-items-start gap-2">
						<FormError>{runs.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => runs.refetch()}>
							Try again
						</Button>
					</div>
				) : list.length === 0 ? (
					<Empty
						title="No runs yet"
						text={
							s.status === 'new'
								? 'The schedule starts after the first deploy.'
								: `The first run starts at the next time ${cron} matches.`
						}
					/>
				) : (
					<div className="overflow-x-auto">
						<div className="min-w-140 text-ui">
							<div className="flex border-b border-line py-2 text-note font-medium text-ink-3">
								<span className={COLS[0]} />
								<span className={COLS[1]}>Started</span>
								<span className={COLS[2]}>Duration</span>
								<span className={COLS[3]}>Exit code</span>
								<span className={COLS[4]}>Outcome</span>
							</div>
							<ul className="divide-y divide-line">
								{list.map((r) => {
									const isOpen = open.includes(r.id)
									return (
										<li key={r.id}>
											<button
												type="button"
												aria-expanded={isOpen}
												onClick={() => setOpen((o) => (isOpen ? o.filter((x) => x !== r.id) : [...o, r.id]))}
												className="flex w-full items-center py-2.5 text-left hover:bg-sunken/60"
											>
												<span className={COLS[0]}>
													<ChevronRightIcon
														className={cn('size-4 text-ink-3 transition-transform', isOpen && 'rotate-90')}
														aria-hidden
													/>
												</span>
												<span className={cn(COLS[1], 'whitespace-nowrap')} title={whenExact(r.startedAt)}>
													{when(r.startedAt)}
												</span>
												<span className={COLS[2]}>{took(r.startedAt, r.finishedAt)}</span>
												<span className={cn(COLS[3], 'font-mono text-note')}>{r.exitCode ?? 'n/a'}</span>
												<span className={COLS[4]}>
													<StateWord tone={TONE[r.outcome] ?? 'off'}>{cap(r.outcome)}</StateWord>
												</span>
											</button>
											{isOpen && (
												<div className="pb-3 pl-7">
													<pre className="scroll-thin max-h-60 overflow-auto rounded-lg bg-term p-3 font-mono text-note leading-5 whitespace-pre-wrap text-term-ink">
														{r.output || 'No output.'}
													</pre>
												</div>
											)}
										</li>
									)
								})}
							</ul>
						</div>
					</div>
				)}
			</Section>
			<Section title="How it runs">
				<Pairs
					items={[
						[
							'Schedule',
							<span key="s" className="font-mono text-note">
								{cron}
							</span>,
						],
						['Time zone', "The server's"],
						[
							'Command',
							s.settings.command?.length ? (
								<span key="c" className="font-mono text-note break-all">
									{s.settings.command.join(' ')}
								</span>
							) : (
								'The image’s own'
							),
						],
						[
							'Last result',
							last ? (
								<StateWord key="r" tone={TONE[last.outcome] ?? 'off'}>
									{cap(last.outcome)}
								</StateWord>
							) : (
								<span key="r" className="text-ink-3">
									No runs yet
								</span>
							),
						],
					]}
				/>
			</Section>
		</div>
	)
}
