// Every deployment in the workspace (redesign/v3/deployments.html): what is
// running now first, then every deployment newest first with its message,
// services, project, how it started, who, when and its state; a filter by
// state and "Older" to page back. Only the projects the person is in.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { type WorkspaceDeployment, workspaceDeploymentsQuery } from '@/api/apps'
import { EmptyState, PageTitle, Panel, Status, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'
import { HrefLink } from '@/shell/thing-nav'
import { useCurrentWorkspace } from '@/workspace'

const STATE: Record<WorkspaceDeployment['status'], [Tone, string]> = {
	queued: ['idle', 'Queued'],
	running: ['run', 'Running'],
	waiting: ['warn', 'Waiting for a choice'],
	succeeded: ['ok', 'Live'],
	failed: ['err', 'Failed'],
	cancelled: ['idle', 'Cancelled'],
}

const HOW: Record<string, string> = {
	git: 'A push',
	dashboard: 'The dashboard',
	ci: 'CI',
	watch: 'A new image',
	rollback: 'A rollback',
	promote: 'A promotion',
}

const FILTERS: [label: string, status: string][] = [
	['All', ''],
	['Live', 'succeeded'],
	['Failed', 'failed'],
	['Waiting', 'waiting'],
	['Cancelled', 'cancelled'],
]

function Row({ ws, d }: { ws: string; d: WorkspaceDeployment }) {
	const [tone, word] = STATE[d.status] ?? STATE.queued
	const title = d.commitMessage || d.label || d.tag
	return (
		<li className="grid items-center gap-x-4 gap-y-1 px-5 py-3 md:grid-cols-[minmax(0,1fr)_minmax(0,14rem)_8rem_7rem]">
			<div className="min-w-0">
				<HrefLink href={`/w/${ws}/deployments/${d.id}`} className="block truncate font-medium" title={title}>
					{title}
				</HrefLink>
				<span className="text-[12.5px] text-ink-3">
					{[d.serviceNames.join(', '), d.commit?.slice(0, 7), HOW[d.trigger] ?? d.trigger, d.startedBy]
						.filter(Boolean)
						.join(' · ')}
				</span>
			</div>
			<span className="truncate text-[13px] text-ink-2">{`${d.projectName} · ${d.environmentName}`}</span>
			<Status tone={tone}>{word}</Status>
			<span className="text-[12.5px] text-ink-3 md:text-right">{ago(d.createdAt)}</span>
		</li>
	)
}

/** The workspace's deployments. */
export function DeploymentsPage() {
	const ws = useCurrentWorkspace()
	const [status, setStatus] = useState('')
	const [before, setBefore] = useState<string[]>([])
	const query = [
		'limit=50',
		status && `status=${status}`,
		before.length && `before=${encodeURIComponent(before[before.length - 1])}`,
	]
		.filter(Boolean)
		.join('&')
	const running = useQuery(workspaceDeploymentsQuery(ws.id, 'status=running'))
	const list = useQuery(workspaceDeploymentsQuery(ws.id, query))
	const deps = list.data ?? []
	const now = running.data ?? []
	return (
		<>
			<PageTitle
				kind="rocket"
				title="Deployments"
				state={now.length ? { tone: 'run', label: `${now.length} running` } : undefined}
				sentence="Every deployment in the projects you are in, newest first. Open one to see its steps and logs."
			/>
			<div className="grid gap-5">
				{now.length > 0 && (
					<Panel title="Running now" pad={false}>
						<section aria-label="Running now">
							<ul className="divide-y">
								{now.map((d) => (
									<Row key={d.id} ws={ws.id} d={d} />
								))}
							</ul>
						</section>
					</Panel>
				)}
				<Panel
					title="Every deployment"
					actions={
						<fieldset className="flex flex-wrap gap-1" aria-label="Show">
							{FILTERS.map(([label, value]) => (
								<button
									key={label}
									type="button"
									aria-pressed={status === value}
									onClick={() => {
										setStatus(value)
										setBefore([])
									}}
									className={cn(
										'rounded-md px-2 py-1 text-[12.5px] font-medium text-ink-2 hover:bg-sunken',
										status === value && 'bg-sunken text-ink',
									)}
								>
									{label}
								</button>
							))}
						</fieldset>
					}
					pad={false}
				>
					<section aria-label="Every deployment">
						{list.isError ? (
							<p className="px-5 py-4 text-ink-2">The deployments could not be read. {list.error.message}</p>
						) : deps.length === 0 && !list.isPending ? (
							<EmptyState
								icon="rocket"
								title={status ? 'None like that' : 'No deployments yet'}
								text="Deploy a service and it shows here."
							/>
						) : (
							<ul className="divide-y">
								{deps.map((d) => (
									<Row key={d.id} ws={ws.id} d={d} />
								))}
							</ul>
						)}
						{(before.length > 0 || deps.length === 50) && (
							<div className="flex gap-2 border-t px-5 py-2.5">
								{before.length > 0 && (
									<Button size="sm" variant="ghost" onClick={() => setBefore(before.slice(0, -1))}>
										Newer
									</Button>
								)}
								{deps.length === 50 && (
									<Button
										size="sm"
										variant="ghost"
										onClick={() => setBefore([...before, deps[deps.length - 1].createdAt])}
									>
										Older
									</Button>
								)}
							</div>
						)}
					</section>
				</Panel>
			</div>
		</>
	)
}
