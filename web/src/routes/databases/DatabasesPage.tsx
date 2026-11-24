// Databases: every managed database in the workspace (services of kind
// "database" in the project list), with engine and version, project,
// environment and status; New database for owners and admins.
import { useQuery } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { projectsQuery } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { Empty } from '@/components/empty'
import { A } from '@/components/link'
import { Table } from '@/components/table'
import { Button } from '@/components/ui/button'
import { ToneWord } from '@/routes/apps/part/tone'
import { NewDatabaseDialog } from '@/routes/databases/NewDatabaseDialog'
import { allDatabases, engineOf, serviceState } from '@/routes/databases/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The databases list. */
export function DatabasesPage() {
	const w = useCurrentWorkspace()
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
			<p role="status" className="text-ink-2">
				Looking at the databases…
			</p>
		)
	else if (projects.isError)
		body = (
			<div className="grid justify-items-start gap-3">
				<FormError>{projects.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => projects.refetch()}>
					Try again
				</Button>
			</div>
		)
	else if (rows.length === 0)
		body = (
			<Empty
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
			<Table
				label="Databases"
				rows={rows}
				rowKey={(r) => r.service.id}
				empty=""
				cols={[
					{
						id: 'name',
						h: 'Database',
						cell: (r) => (
							<A to="/$ws/databases/$id" params={{ ws: w.id, id: r.service.id }} className="font-mono">
								{r.service.name}
							</A>
						),
					},
					{ id: 'engine', h: 'Engine', cell: (r) => engineOf(r.service).label },
					{
						id: 'project',
						h: 'Project',
						cell: (r) => (
							<A to="/$ws/apps/$id" params={{ ws: w.id, id: r.project.slug ?? r.project.id }}>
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
									<div className="text-note text-ink-3">on {r.environment.serverName}</div>
								)}
							</>
						),
					},
					{
						id: 'status',
						h: 'Status',
						cell: (r) => {
							const [tone, word] = serviceState(r.service.status)
							return <ToneWord tone={tone}>{word}</ToneWord>
						},
					},
				]}
			/>
		)

	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-start justify-between gap-4">
				<div className="min-w-0">
					<h1 className="text-title font-semibold tracking-tight">Databases</h1>
					<p className="mt-1.5 max-w-170 text-ink-2">
						Managed PostgreSQL and Redis. Each runs on its environment's server, keeps its data on a volume
						and is reachable only by apps in the same environment.
					</p>
				</div>
				{rows.length > 0 && addButton}
			</header>
			<div className="mt-7">{body}</div>
			{canAdd && <NewDatabaseDialog open={adding} onOpenChange={setAdding} />}
		</div>
	)
}
