// Runs tab of a scheduled service (demo v4 runs.tsx): it is not kept
// running. It starts for each run and stops when the command exits; each run
// shows when it started, how long it took, its exit code, its outcome and its
// output (expand a row). The last 100 runs are kept.
import { useQuery } from '@tanstack/react-query'
import { ChevronRightIcon } from 'lucide-react'
import { useState } from 'react'
import type { Service } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { A, EmptyState, Facts, Hint, Panel, Status, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { runsQuery, took } from './queries'

const TONE: Record<string, Tone> = { succeeded: 'ok', failed: 'err', skipped: 'idle', 'timed out': 'warn' }

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/** The Runs tab. */
export function RunsTab({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const runs = useQuery({ ...runsQuery(w.id, s.id), enabled: !!s.settings.schedule })
	const [open, setOpen] = useState<string[]>([])
	const cron = s.settings.schedule

	if (!cron)
		return (
			<Panel title="Runs">
				<EmptyState
					icon="ph-clock"
					title={`${s.name} has no schedule`}
					text="It is kept running. Give it a schedule in Resources & copies to run it as a job instead: it starts for each run and stops when the command exits."
					action={
						atLeast(w.role, 'developer') && (
							<Button
								variant="outline"
								size="sm"
								nativeButton={false}
								render={
									<A
										to="/w/$ws/services/$id/$section"
										params={{ ws: w.id, id: s.id, section: 'resources' }}
									/>
								}
							>
								Set a schedule
							</Button>
						)
					}
				/>
			</Panel>
		)

	const list = runs.data ?? []
	const last = list[0]
	return (
		<>
			<Facts
				items={[
					[
						'Schedule',
						<span key="c" className="font-mono text-[12px]">
							{cron}
						</span>,
					],
					['Time zone', "The server's"],
					[
						'Command',
						s.settings.command?.length ? (
							<span key="m" className="font-mono text-[12px]">
								{s.settings.command.join(' ')}
							</span>
						) : (
							"The image's own"
						),
					],
					[
						'Last result',
						last ? (
							<Status key="r" tone={TONE[last.outcome] ?? 'idle'}>
								{cap(last.outcome)}
							</Status>
						) : (
							<span key="r" className="text-muted-foreground">
								No runs yet
							</span>
						),
					],
				]}
			/>
			<Panel
				className="mt-5"
				title="Runs"
				hint="Not kept running: it starts for each run and stops when the command exits. If a run is still going when the next is due, the next one is skipped."
				pad={false}
			>
				{runs.isPending ? (
					<Skeleton className="m-4 h-20" role="status" aria-label="Loading runs" />
				) : runs.isError ? (
					<div className="space-y-2 p-4">
						<FormError>{runs.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => runs.refetch()}>
							Try again
						</Button>
					</div>
				) : list.length === 0 ? (
					<EmptyState
						icon="ph-clock"
						title="No runs yet"
						text={
							s.status === 'new'
								? 'The schedule starts after the first deploy.'
								: `The first run starts at the next time ${cron} matches.`
						}
					/>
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
								{list.map((r) => {
									const isOpen = open.includes(r.id)
									return (
										<li key={r.id}>
											<button
												type="button"
												aria-expanded={isOpen}
												onClick={() => setOpen((o) => (isOpen ? o.filter((x) => x !== r.id) : [...o, r.id]))}
												className="grid w-full grid-cols-[28px_1.3fr_1fr_0.8fr_1fr] items-center px-4 py-2 text-left hover:bg-muted/40"
											>
												<ChevronRightIcon
													className={cn(
														'size-4 text-muted-foreground transition-transform',
														isOpen && 'rotate-90',
													)}
													aria-hidden
												/>
												<span className="whitespace-nowrap">{when(r.startedAt)}</span>
												<span>{took(r.startedAt, r.finishedAt)}</span>
												<span className="font-mono text-[12px]">{r.exitCode ?? 'n/a'}</span>
												<span>
													<Status tone={TONE[r.outcome] ?? 'idle'}>{cap(r.outcome)}</Status>
												</span>
											</button>
											{isOpen && (
												<div className="px-4 pb-3 pl-11">
													<pre className="scroll-thin max-h-60 overflow-auto rounded-md bg-zinc-950 p-3 font-mono text-[12px] leading-5 whitespace-pre-wrap text-zinc-200">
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
			</Panel>
			<Hint className="mt-2">
				The last 100 runs are kept, with their output. Secret values in the output are replaced with ••••.
			</Hint>
		</>
	)
}
