// Home for one workspace, in Phase 1: how the servers are doing (one status
// pill and sentence, never a banner), the servers with their meters, and the
// latest changes. Later phases add apps, deploys and Needs attention.
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { PlusIcon } from 'lucide-react'
import type { Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { A, EmptyState, PageHeader, Panel, SimpleTable } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { ActivityTable, activityQuery } from './ActivityPage'
import { ServerStatus, UsageCell } from './servers/parts'
import { serversQuery } from './servers/queries'
import { fleetStatus } from './servers/ServersPage'

function greeting(hour = new Date().getHours()) {
	return hour < 12 ? 'Good morning' : hour < 18 ? 'Good afternoon' : 'Good evening'
}

/** The workspace's Home. */
export function HomePage() {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const servers = useQuery(serversQuery(w.id))
	const recent = useInfiniteQuery(activityQuery(w.id, undefined, 5))
	const link = (s: Server) => (
		<A to="/w/$ws/servers/$id" params={{ ws: w.id, id: s.id }}>
			{s.name}
		</A>
	)
	const canAdd = atLeast(w.role, 'admin')

	return (
		<>
			<PageHeader
				title={greeting()}
				status={servers.data?.length ? fleetStatus(servers.data, link) : undefined}
				desc={`What is happening in ${w.name}.`}
			/>
			<div className="grid gap-5">
				<Panel
					title="Servers"
					pad={false}
					actions={
						<Button
							size="sm"
							variant="ghost"
							onClick={() => navigate({ to: '/w/$ws/servers', params: { ws: w.id } })}
						>
							All servers
						</Button>
					}
				>
					{servers.isPending ? (
						<div className="space-y-2 p-4" role="status" aria-label="Loading servers">
							<Skeleton className="h-8 w-full" />
							<Skeleton className="h-8 w-full" />
						</div>
					) : servers.isError ? (
						<div className="space-y-3 p-4">
							<FormError>{servers.error.message}</FormError>
							<Button size="sm" variant="outline" onClick={() => servers.refetch()}>
								Try again
							</Button>
						</div>
					) : servers.data.length === 0 ? (
						<EmptyState
							icon="ph-hard-drives"
							title="No servers yet"
							text={
								canAdd
									? 'Add one with a single command. Any Ubuntu or Debian machine works.'
									: 'An owner or admin of this workspace can add one.'
							}
							action={
								canAdd && (
									<Button
										size="sm"
										onClick={() =>
											navigate({ to: '/w/$ws/servers', params: { ws: w.id }, search: { add: true } })
										}
									>
										<PlusIcon data-icon="inline-start" />
										Add server
									</Button>
								)
							}
						/>
					) : (
						<div className="overflow-x-auto">
							<SimpleTable
								rows={servers.data}
								rowKey={(s) => s.id}
								dense
								onRow={(s) => navigate({ to: '/w/$ws/servers/$id', params: { ws: w.id, id: s.id } })}
								cols={[
									{ id: 'name', h: 'Server', cell: link },
									{ id: 'status', h: 'Status', cell: (s) => <ServerStatus s={s} /> },
									{
										id: 'cpu',
										h: 'CPU',
										className: 'w-28',
										cell: (s) => <UsageCell s={s} pick="cpu" label="CPU" />,
									},
									{
										id: 'mem',
										h: 'Memory',
										className: 'w-28',
										cell: (s) => <UsageCell s={s} pick="mem" warnAt={85} label="memory" />,
									},
									{
										id: 'disk',
										h: 'Disk',
										className: 'w-28',
										cell: (s) => <UsageCell s={s} pick="disk" label="disk" />,
									},
								]}
							/>
						</div>
					)}
				</Panel>
				<Panel
					title="Recent activity"
					pad={false}
					actions={
						<Button
							size="sm"
							variant="ghost"
							onClick={() => navigate({ to: '/w/$ws/activity', params: { ws: w.id } })}
						>
							All activity
						</Button>
					}
				>
					{recent.isPending ? (
						<div className="space-y-2 p-4" role="status" aria-label="Loading activity">
							<Skeleton className="h-7 w-full" />
							<Skeleton className="h-7 w-full" />
						</div>
					) : recent.isError ? (
						<div className="p-4">
							<FormError>{recent.error.message}</FormError>
						</div>
					) : (
						<ActivityTable
							rows={recent.data.pages[0] ?? []}
							empty="Nothing has happened in this workspace yet."
						/>
					)}
				</Panel>
			</div>
		</>
	)
}
