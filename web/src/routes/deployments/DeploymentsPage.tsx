// Every deployment in the workspace, newest first: the list the platform
// menu's Deployments opens. Task 11 of the new frame redraws it to the
// redesign's page (redesign/v3/deployments.html).
import { useQuery } from '@tanstack/react-query'
import { workspaceDeploymentsQuery } from '@/api/apps'
import { EmptyState, PageTitle, Panel, SimpleTable, Status, type Tone } from '@/components/kit'
import { ago } from '@/lib/format'
import { HrefLink } from '@/shell/thing-nav'
import { useCurrentWorkspace } from '@/workspace'

const TONE: Record<string, [Tone, string]> = {
	queued: ['idle', 'Queued'],
	running: ['run', 'Running'],
	waiting: ['warn', 'Waiting'],
	succeeded: ['ok', 'Live'],
	failed: ['err', 'Failed'],
	cancelled: ['idle', 'Cancelled'],
}

/** The workspace's deployments. */
export function DeploymentsPage() {
	const ws = useCurrentWorkspace()
	const list = useQuery(workspaceDeploymentsQuery(ws.id, 'limit=50'))
	const deps = list.data ?? []
	return (
		<>
			<PageTitle
				kind="rocket"
				title="Deployments"
				sentence="Every deployment in the projects you are in, newest first."
			/>
			<Panel pad={false}>
				{list.isError ? (
					<p className="p-5 text-ink-2">The deployments could not be read. {list.error.message}</p>
				) : deps.length === 0 && !list.isPending ? (
					<EmptyState icon="rocket" title="No deployments yet" text="Deploy a service and it shows here." />
				) : (
					<SimpleTable
						rows={deps}
						rowKey={(d) => d.id}
						cols={[
							{
								id: 'dep',
								h: 'Deployment',
								cell: (d) => (
									<HrefLink href={`/w/${ws.id}/deployments/${d.id}`} className="font-medium">
										{d.commitMessage || d.label || d.tag}
									</HrefLink>
								),
							},
							{ id: 'svc', h: 'Services', cell: (d) => d.serviceNames.join(', ') },
							{ id: 'proj', h: 'Project', cell: (d) => `${d.projectName} · ${d.environmentName}` },
							{
								id: 'state',
								h: 'State',
								cell: (d) => (
									<Status tone={(TONE[d.status] ?? TONE.queued)[0]}>
										{(TONE[d.status] ?? TONE.queued)[1]}
									</Status>
								),
							},
							{ id: 'when', h: 'When', cell: (d) => ago(d.createdAt) },
						]}
					/>
				)}
			</Panel>
		</>
	)
}
