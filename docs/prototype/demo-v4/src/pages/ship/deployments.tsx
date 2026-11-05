// Deployments (demo v2's ship.js): every release of every service, filtered by
// status (?s=failed), with the build queue in a side sheet.
import { GitCommitIcon, ListOrderedIcon, PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { A, DepStatus, EmptyState, PageHeader, Panel, SimpleTable, Status, Tag, type Tone } from '../../components/kit'
import type { DeployStatus } from '../../data/types'
import { useApp } from '../../state'
import { depHref, Segmented } from './common'
import { NewServiceDialog } from './new-service'

const FILTERS: [DeployStatus | 'all', string][] = [
	['all', 'All'],
	['building', 'Running'],
	['live', 'Live'],
	['failed', 'Failed'],
	['superseded', 'Superseded'],
	['cancelled', 'Cancelled'],
]

export function DeploymentsPage() {
	const { ws, route, go, svc } = useApp()
	const [queue, setQueue] = useState(false)
	const builder = ws.servers.find((x) => x.role === 'Builds')?.name ?? ws.servers[0]?.name ?? 'the app server'
	const [newSvc, setNewSvc] = useState(false)
	const f = FILTERS.some(([k]) => k === route.q.s) ? route.q.s : 'all'
	const list = ws.deployments.filter((d) => f === 'all' || d.status === f || (f === 'building' && d.status === 'queued'))
	const building = ws.deployments.filter((d) => d.status === 'building' || d.status === 'queued')
	const failed = ws.deployments.filter((d) => d.status === 'failed')
	const count = (k: string) => ws.deployments.filter((d) => k === 'all' || d.status === k || (k === 'building' && d.status === 'queued')).length

	const tone: Tone = building.length ? 'run' : failed.length ? 'warn' : ws.deployments.length ? 'ok' : 'idle'
	const word = building.length ? `${building.length} running` : failed.length ? `${failed.length} failed` : ws.deployments.length ? 'All live' : 'None yet'
	const sentence = ws.deployments.length ? (
		<>
			{building.map((d) => (
				<span key={d.id}>
					<A to={depHref(d)}>{d.svc}</A> is deploying "{d.msg}" (stage {(d.stage ?? 0) + 1} of 6).{' '}
				</span>
			))}
			{failed.map((d) => (
				<span key={d.id}>
					The {d.via.toLowerCase()} of <A to={depHref(d)}>{d.svc}</A> failed {d.started.toLowerCase()}; the previous version kept running.{' '}
				</span>
			))}
			{!building.length && !failed.length && 'Every service runs its latest deployment.'}
		</>
	) : (
		<>No deployments in this workspace yet.</>
	)

	return (
		<>
			<PageHeader
				title="Deployments"
				status={{ tone, word, sentence }}
				desc="Every release of every service. Each deployment keeps a snapshot of its code and settings, so rolling back restores exactly what ran."
				actions={
					<Button variant="outline" size="sm" onClick={() => setQueue(true)}>
						<ListOrderedIcon data-icon="inline-start" />
						Queue ({building.length})
					</Button>
				}
			/>
			{ws.deployments.length === 0 ? (
				<Panel>
					<EmptyState
						icon="ph-rocket-launch"
						title="No deployments yet"
						text="Services created from an image or template run the version they started with. Connect a Git repository or press Deploy on a service, and every release shows up here with its build log and a snapshot for rollback."
						action={
							<Button onClick={() => setNewSvc(true)}>
								<PlusIcon data-icon="inline-start" />
								New service
							</Button>
						}
					/>
				</Panel>
			) : (
				<>
					<div className="mb-3">
						<Segmented label="Filter by status" value={f} onChange={(v) => go(v === 'all' ? '#/deployments' : `#/deployments?s=${v}`)} options={FILTERS.map(([k, l]) => [k, `${l} ${count(k)}`])} />
					</div>
					<Panel pad={false}>
						<div className="overflow-x-auto">
							<SimpleTable
								rows={list}
								onRow={(d) => go(depHref(d))}
								empty={
									<>
										No {FILTERS.find(([k]) => k === f)?.[1].toLowerCase()} deployments.{' '}
										<A to="#/deployments">Show all</A>
									</>
								}
								cols={[
									{ h: 'Status', cell: (d) => <DepStatus status={d.status} /> },
									{ h: 'Deployment', cell: (d) => <A to={depHref(d)} className="font-mono text-[12px]">{d.id}</A> },
									{
										h: 'Service',
										cell: (d) => {
											const s = svc(d.svc)
											return s ? (
												<span className="inline-flex flex-wrap items-center gap-1.5">
													<A to={`#/service/${s.id}`}>{s.name}</A> <Tag>{s.env}</Tag>
												</span>
											) : (
												<span className="text-muted-foreground">{d.svc} (deleted)</span>
											)
										},
									},
									{
										h: 'Change',
										cell: (d) => (
											<>
												<span className="block max-w-[320px] truncate">{d.msg}</span>
												<span className="inline-flex items-center gap-1 text-[12px] text-muted-foreground">
													{d.commit ? (
														<>
															<GitCommitIcon className="size-3.5" /> <span className="font-mono">{d.commit}</span> {d.branch}
														</>
													) : (
														d.via
													)}
												</span>
											</>
										),
									},
									{
										h: 'Trigger',
										className: 'hidden md:table-cell',
										cell: (d) => (
											<>
												<span className="text-[12px]">{d.via}</span>
												<div className="text-[12px] text-muted-foreground">{d.by}</div>
											</>
										),
									},
									{ h: 'Started', cell: (d) => <span className="whitespace-nowrap">{d.started}</span> },
									{ h: 'Duration', className: 'hidden sm:table-cell', cell: (d) => d.duration ?? <span className="text-muted-foreground">running</span> },
								]}
							/>
						</div>
					</Panel>
				</>
			)}

			<Sheet open={queue} onOpenChange={setQueue}>
				<SheetContent side="right" className="w-full sm:max-w-md">
					<SheetHeader>
						<SheetTitle>Build queue</SheetTitle>
						<SheetDescription>
							{building.filter((d) => d.status === 'building').length} building on {builder}, {building.filter((d) => d.status === 'queued').length} queued. Concurrency 2 (Settings, Platform).
						</SheetDescription>
					</SheetHeader>
					<div className="space-y-3 px-4">
						{building.length === 0 && <p className="py-6 text-center text-[13px] text-muted-foreground">Nothing is building. New pushes start right away.</p>}
						{building.map((d) => (
							<a key={d.id} href={depHref(d)} onClick={() => setQueue(false)} className="block rounded-lg border p-3 hover:bg-muted/40">
								<div className="flex items-center justify-between gap-2">
									<span className="font-medium">{d.svc}</span>
									<DepStatus status={d.status} />
								</div>
								<p className="mt-1 truncate text-[13px]">{d.msg}</p>
								<p className="text-[12px] text-muted-foreground">
									{d.commit && <span className="font-mono">{d.commit}</span>} by {d.by}, started {d.started}
								</p>
								<div className="mt-2 h-1 overflow-hidden rounded bg-muted text-cobalt-500">
									<div className="progress-indeterminate h-full rounded" />
								</div>
								<p className="mt-1 text-[12px] text-muted-foreground">Stage {(d.stage ?? 0) + 1} of 6</p>
							</a>
						))}
						<div className="flex items-center justify-between rounded-lg border px-3 py-2 text-[13px]">
							<span>Build server</span>
							<Status tone="ok">{builder} online</Status>
						</div>
					</div>
				</SheetContent>
			</Sheet>
			<NewServiceDialog open={newSvc} onOpenChange={setNewSvc} />
		</>
	)
}
