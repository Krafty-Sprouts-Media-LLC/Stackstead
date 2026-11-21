// Projects: every project the person may see, with its environments and
// services. Owners and admins make new ones here, then add a first
// environment. Limited members get only their projects from the API, so the
// page shows whatever it is given.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { FolderPlusIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { type Project, projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import type { Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { Pick } from '@/components/confirm'
import { A, Dot, EmptyState, Hint, PageTitle, Panel, Status } from '@/components/kit'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { HrefLink } from '@/shell/thing-nav'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { serversQuery } from '../servers/queries'
import { count, servicesTone, serviceTone } from './queries'

/** The projects list. */
export function ProjectsPage() {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const [creating, setCreating] = useState(false)
	const canCreate = atLeast(w.role, 'admin')
	const newButton = canCreate && (
		<>
			<HrefLink
				href={`/w/${w.id}/new/app`}
				className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-ink px-3 text-[13px] font-medium text-surface"
			>
				Add an app
			</HrefLink>
			<Button
				size="sm"
				variant={projects.data?.length ? 'outline' : 'default'}
				onClick={() => setCreating(true)}
			>
				<FolderPlusIcon data-icon="inline-start" />
				New project
			</Button>
		</>
	)

	let body: ReactNode
	if (projects.isPending)
		body = (
			<div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3" role="status" aria-label="Loading projects">
				{[0, 1, 2].map((i) => (
					<Skeleton key={i} className="h-36 w-full rounded-xl" />
				))}
			</div>
		)
	else if (projects.isError)
		body = (
			<Panel>
				<div className="space-y-3">
					<FormError>{projects.error.message}</FormError>
					<Button size="sm" variant="outline" onClick={() => projects.refetch()}>
						Try again
					</Button>
				</div>
			</Panel>
		)
	else if (projects.data.length === 0)
		body = (
			<Panel>
				<EmptyState
					icon="ph-folders"
					title="No projects yet"
					text={
						canCreate
							? 'A project holds an app with its database and cache. Make one, give it an environment such as production, then add services to it.'
							: 'There are no projects you can see here. An owner or admin of this workspace can make one, or give you access to one.'
					}
					action={newButton}
				/>
			</Panel>
		)
	else
		body = (
			<div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
				{projects.data.map((p) => (
					<ProjectCard key={p.id} ws={w.id} p={p} />
				))}
			</div>
		)

	const all = projects.data?.flatMap((p) => p.environments.flatMap((e) => e.services)) ?? []
	const [tone, word] = servicesTone(all)
	return (
		<>
			<PageTitle
				kind="folders"
				title="Projects"
				state={projects.data?.length ? { tone, label: word } : undefined}
				sentence={
					projects.data?.length
						? `${count(projects.data.length, 'project')} with ${count(all.length, 'service')}. A project groups the services that work together, each with environments such as production and staging.`
						: 'A project groups the services that work together, for example a website, its database and its cache.'
				}
				actions={projects.data?.length ? newButton : undefined}
			/>
			{body}
			{canCreate && <NewProjectDialog ws={w.id} open={creating} onOpenChange={setCreating} />}
		</>
	)
}

function ProjectCard({ ws, p }: { ws: string; p: Project }) {
	const svcs = p.environments.flatMap((e) => e.services)
	const first = p.environments[0]
	const [tone, word] = servicesTone(svcs)
	return (
		<div className="rounded-[10px] border bg-surface p-4 transition hover:border-line-strong">
			<div className="flex items-start justify-between gap-2">
				<Link
					to="/w/$ws/projects/$id"
					params={{ ws, id: p.id }}
					className="min-w-0 truncate font-semibold"
					title={p.name}
				>
					{p.name}
				</Link>
				<Status tone={tone}>{word}</Status>
			</div>
			<div className="mt-4 flex flex-wrap gap-1.5">
				{first?.services.map((s) => {
					const [t, label] = serviceTone(s.status)
					return (
						<HrefLink
							key={s.id}
							href={`/w/${ws}/${s.kind === 'database' ? 'databases' : 'services'}/${s.id}`}
							className="inline-flex max-w-[14rem] items-center gap-1.5 rounded-md border px-1.5 py-0.5 text-[12px] hover:border-line-strong"
							title={s.name}
						>
							<Dot tone={t} />
							<span className="truncate">{s.name}</span>
							<span className="sr-only">: {label}</span>
						</HrefLink>
					)
				})}
				{first && first.services.length === 0 && (
					<span className="text-[12px] text-muted-foreground">No services in {first.name} yet.</span>
				)}
				{!first && <span className="text-[12px] text-muted-foreground">No environments yet.</span>}
			</div>
			<div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t pt-3 text-[12px] text-muted-foreground">
				<span>
					{count(p.environments.length, 'environment')}
					{p.environments.length > 0 && `: ${p.environments.map((e) => e.name).join(', ')}`}
				</span>
				<span>{count(svcs.length, 'service')}</span>
			</div>
		</div>
	)
}

/** Picks the server a new environment goes on: the first online one, else the first. */
export function defaultServer(servers: Server[] | undefined): string {
	return (servers?.find((s) => s.status === 'online') ?? servers?.[0])?.id ?? ''
}

/** Server choices for an environment. */
export function serverOptions(servers: Server[]): [string, string][] {
	return servers.map((s) => [s.id, s.status === 'online' ? s.name : `${s.name} (${s.status})`])
}

export function NewProjectDialog({
	ws,
	open,
	onOpenChange,
}: {
	ws: string
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-md">
				{open && <NewProject ws={ws} close={() => onOpenChange(false)} />}
			</DialogContent>
		</Dialog>
	)
}

function NewProject({ ws, close }: { ws: string; close: () => void }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const [name, setName] = useState('')
	const [made, setMade] = useState<{ id: string; name: string } | null>(null)
	const [env, setEnv] = useState('production')
	const servers = useQuery({ ...serversQuery(ws), enabled: made != null })
	const [server, setServer] = useState('')
	const chosen = server || defaultServer(servers.data)
	const refresh = () => qc.invalidateQueries({ queryKey: ['projects', ws] })
	const open = (id: string, envName?: string) => {
		close()
		navigate({ to: '/w/$ws/projects/$id', params: { ws, id }, search: envName ? { env: envName } : {} })
	}

	const create = useMutation({
		mutationFn: () =>
			api<{ id: string; name: string }>(`/api/v1/workspaces/${ws}/projects`, {
				method: 'POST',
				body: { name: name.trim() },
			}),
		onSuccess: async (p) => {
			setMade(p)
			await refresh()
		},
	})
	const addEnv = useMutation({
		mutationFn: (p: { id: string }) =>
			api<{ id: string; name: string }>(`/api/v1/workspaces/${ws}/projects/${p.id}/environments`, {
				method: 'POST',
				body: { name: env.trim(), serverId: chosen },
			}),
		onSuccess: async (e, p) => {
			await refresh()
			toast.success(`Added ${e.name} to ${made?.name}. Add services to it next.`)
			open(p.id, e.name)
		},
	})

	if (made)
		return (
			<>
				<DialogHeader>
					<DialogTitle>Add a first environment to {made.name}</DialogTitle>
					<DialogDescription>
						An environment is one copy of the project, for example production, on one server. Services live in
						an environment.
					</DialogDescription>
				</DialogHeader>
				<form
					id="first-env"
					className="grid gap-3 text-[13px]"
					onSubmit={(e) => {
						e.preventDefault()
						if (env.trim() && chosen) addEnv.mutate(made)
					}}
				>
					<div className="grid gap-1.5">
						<Label htmlFor="fe-name">Environment name</Label>
						<Input id="fe-name" className="font-mono" value={env} onChange={(e) => setEnv(e.target.value)} />
						<Hint>Lowercase letters, digits and dashes. It becomes part of each service's address.</Hint>
					</div>
					<div className="grid gap-1.5">
						<Label>Server</Label>
						{servers.isPending ? (
							<Skeleton className="h-8 w-full" />
						) : servers.data?.length ? (
							<Pick
								label="Server"
								className="w-full"
								value={chosen}
								onChange={setServer}
								options={serverOptions(servers.data)}
							/>
						) : (
							<p className="text-muted-foreground">
								This workspace has no servers yet, so there is nowhere to run it.{' '}
								<A to="/w/$ws/servers" params={{ ws }} search={{ add: true }} onClick={close}>
									Add a server
								</A>{' '}
								first, then come back. {made.name} is saved.
							</p>
						)}
					</div>
					<FormError>{addEnv.error?.message}</FormError>
				</form>
				<DialogFooter>
					<Button variant="ghost" onClick={() => open(made.id)}>
						Skip for now
					</Button>
					<Button type="submit" form="first-env" disabled={!env.trim() || !chosen || addEnv.isPending}>
						{addEnv.isPending && <Spinner data-icon="inline-start" />}
						Add environment
					</Button>
				</DialogFooter>
			</>
		)

	return (
		<>
			<DialogHeader>
				<DialogTitle>New project</DialogTitle>
				<DialogDescription>
					A project groups services that work together. Next you give it an environment, then add services.
				</DialogDescription>
			</DialogHeader>
			<form
				id="new-project"
				className="grid gap-3 text-[13px]"
				onSubmit={(e) => {
					e.preventDefault()
					if (name.trim()) create.mutate()
				}}
			>
				<div className="grid gap-1.5">
					<Label htmlFor="np-name">Name</Label>
					<Input
						id="np-name"
						value={name}
						onChange={(e) => setName(e.target.value)}
						placeholder="Booking or Company website"
						autoComplete="off"
					/>
				</div>
				<FormError>{create.error?.message}</FormError>
			</form>
			<DialogFooter>
				<Button variant="ghost" onClick={close}>
					Cancel
				</Button>
				<Button type="submit" form="new-project" disabled={!name.trim() || create.isPending}>
					{create.isPending && <Spinner data-icon="inline-start" />}
					Create project
				</Button>
			</DialogFooter>
		</>
	)
}
