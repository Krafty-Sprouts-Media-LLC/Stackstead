// Databases: every managed database in the workspace (services of kind
// "database" in the project list), with engine and version, project,
// environment and status; New database for owners and admins.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { PlusIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { projectsQuery } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { A, EmptyState, PageHeader, Panel, SimpleTable, Status } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { NewDatabaseDialog } from './NewDatabaseDialog'
import { allDatabases, engineOf, serviceState } from './queries'

/** The databases list. */
export function DatabasesPage() {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const projects = useQuery(projectsQuery(w.id))
	const [adding, setAdding] = useState(false)
	const canAdd = atLeast(w.role, 'admin')
	const rows = allDatabases(projects.data)
	const addButton = canAdd && (projects.data?.length ?? 0) > 0 && (
		<Button size="sm" onClick={() => setAdding(true)}>
			<PlusIcon data-icon="inline-start" />
			New database
		</Button>
	)

	let body: ReactNode
	if (projects.isPending)
		body = (
			<div className="space-y-2 p-4" role="status" aria-label="Loading databases">
				{[0, 1, 2].map((i) => (
					<Skeleton key={i} className="h-9 w-full" />
				))}
			</div>
		)
	else if (projects.isError)
		body = (
			<div className="space-y-3 p-4">
				<FormError>{projects.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => projects.refetch()}>
					Try again
				</Button>
			</div>
		)
	else if (rows.length === 0)
		body = (
			<EmptyState
				icon="ph-database"
				title="No databases yet"
				text={
					projects.data.length === 0
						? 'A database belongs to an environment of a project. Create a project first, then add a database to it.'
						: canAdd
							? 'Add a managed PostgreSQL or Redis database to an environment. It starts new and empty, and runs from the next deploy.'
							: 'An owner or admin of this workspace can add one.'
				}
				action={addButton}
			/>
		)
	else
		body = (
			<div className="overflow-x-auto">
				<SimpleTable
					rows={rows}
					rowKey={(r) => r.service.id}
					onRow={(r) => navigate({ to: '/w/$ws/databases/$id', params: { ws: w.id, id: r.service.id } })}
					cols={[
						{
							id: 'name',
							h: 'Database',
							cell: (r) => (
								<A to="/w/$ws/databases/$id" params={{ ws: w.id, id: r.service.id }} className="font-mono">
									{r.service.name}
								</A>
							),
						},
						{ id: 'engine', h: 'Engine', cell: (r) => engineOf(r.service).label },
						{
							id: 'project',
							h: 'Project',
							cell: (r) => (
								<A to="/w/$ws/projects/$id" params={{ ws: w.id, id: r.project.id }}>
									{r.project.name}
								</A>
							),
						},
						{
							id: 'env',
							h: 'Environment',
							cell: (r) => (
								<>
									<span>{r.environment.name}</span>
									{r.environment.serverName && (
										<div className="text-[12px] text-muted-foreground">on {r.environment.serverName}</div>
									)}
								</>
							),
						},
						{
							id: 'status',
							h: 'Status',
							cell: (r) => {
								const [tone, word] = serviceState(r.service.status)
								return <Status tone={tone}>{word}</Status>
							},
						},
					]}
				/>
			</div>
		)

	return (
		<>
			<PageHeader
				title="Databases"
				desc="Managed PostgreSQL and Redis. Each runs on its environment's server, keeps its data on a volume and is reachable only by apps in the same environment."
				actions={rows.length ? addButton : undefined}
			/>
			<Panel pad={false}>{body}</Panel>
			{canAdd && <NewDatabaseDialog open={adding} onOpenChange={setAdding} />}
		</>
	)
}
