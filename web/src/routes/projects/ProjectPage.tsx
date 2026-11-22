// One project, in three sections (redesign/v3/project.html,
// project-variables.html, project-settings.html): its services, its shared
// variables, and its settings (environments, each environment's branch,
// renaming and deleting). The environment shown is kept in the address as
// ?env=<name>. Owners and admins add environments and rename the project;
// only owners delete it (project.delete needs the owner role).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { PlusIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { type Environment, type Project, projectsQuery, type ServiceSummary } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, Pick } from '@/components/confirm'
import { A, EmptyState, Hint, PageHeader, PageTitle, Panel, SimpleTable, Status } from '@/components/kit'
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
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { HrefLink } from '@/shell/thing-nav'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { ProjectBackups } from '../backups/ProjectBackups'
import { serversQuery } from '../servers/queries'
import { ComposeImportDialog } from '../services/ComposeImport'
import { StagedBar } from '../services/StagedBar'
import { EnvironmentBranch } from './EnvironmentBranch'
import { NewServiceDialog } from './NewServiceDialog'
import { ProjectStandard } from './ProjectStandard'
import { defaultServer, serverOptions } from './ProjectsPage'
import { type CopyResult, count, servicesSentence, servicesTone, serviceTone } from './queries'
import { SharedVariables } from './SharedVariables'

const envIcon = (e: string) =>
	e.startsWith('pr-') ? 'ph-git-pull-request' : e === 'production' ? 'ph-broadcast' : 'ph-flask'

/** A section of a project. */
export type ProjectSection = 'services' | 'variables' | 'settings' | 'backups'

/** One project; env is the environment name from the address. */
export function ProjectPage({
	id,
	env,
	section = 'services',
}: {
	id: string
	env?: string
	section?: ProjectSection
}) {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const crumb = (
		<A to="/w/$ws/projects" params={{ ws: w.id }}>
			Projects
		</A>
	)

	if (projects.isPending)
		return (
			<div role="status" aria-label="Loading project" className="space-y-3">
				<Skeleton className="h-8 w-60" />
				<Skeleton className="h-40 w-full" />
			</div>
		)
	if (projects.isError)
		return (
			<>
				<PageHeader title="Project" crumb={crumb} />
				<Panel>
					<div className="space-y-3">
						<FormError>{projects.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => projects.refetch()}>
							Try again
						</Button>
					</div>
				</Panel>
			</>
		)
	const p = projects.data.find((x) => x.id === id)
	if (!p)
		return (
			<>
				<PageHeader title="Project not found" crumb={crumb} />
				<Panel>
					<EmptyState
						icon="ph-folder-dashed"
						title="Project not found"
						text="It may have been deleted, belong to another workspace, or not be one you have access to."
						action={
							<Button
								variant="outline"
								nativeButton={false}
								render={<Link to="/w/$ws/projects" params={{ ws: w.id }} />}
							>
								All projects
							</Button>
						}
					/>
				</Panel>
			</>
		)
	return <ProjectView p={p} env={env} section={section} />
}

function ProjectView({ p, env, section }: { p: Project; env?: string; section: ProjectSection }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const isAdmin = atLeast(w.role, 'admin')
	const isOwner = w.role === 'owner'
	const canBuild = atLeast(w.role, 'developer')
	const current = p.environments.find((e) => e.name === env) ?? p.environments[0]
	const [addingEnv, setAddingEnv] = useState(false)
	const [newSvc, setNewSvc] = useState(false)
	const [importing, setImporting] = useState(false)
	const [renaming, setRenaming] = useState(false)
	const [deleting, setDeleting] = useState(false)

	const [tone, word] = current ? servicesTone(current.services) : (['idle', 'Empty'] as const)
	const envLink = (e: Environment) => (
		<Link
			key={e.id}
			to={section === 'services' ? '/w/$ws/projects/$id' : '/w/$ws/projects/$id/$section'}
			params={{ ws: w.id, id: p.id, section }}
			search={{ env: e.name }}
			aria-current={e.id === current?.id ? 'page' : undefined}
			className={cn(
				'inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-[13px] font-medium',
				e.id === current?.id
					? 'bg-foreground text-background'
					: 'text-muted-foreground hover:bg-muted hover:text-foreground',
			)}
		>
			<Icon name={envIcon(e.name)} className="size-3.5" />
			{e.name}
		</Link>
	)

	return (
		<>
			<PageTitle
				kind="folders"
				title={p.name}
				state={current ? { tone, label: word } : { tone: 'idle', label: 'Empty' }}
				sentence={current ? servicesSentence(current) : `${p.name} has no environments yet.`}
				actions={
					(p.environments.length > 0 || isAdmin) && (
						<nav className="flex flex-wrap gap-1 rounded-lg border p-1" aria-label="Environments">
							{p.environments.map(envLink)}
							{isAdmin && (
								<Button
									variant="ghost"
									size="icon-sm"
									aria-label="Add environment"
									onClick={() => setAddingEnv(true)}
								>
									<PlusIcon />
								</Button>
							)}
						</nav>
					)
				}
			/>

			{section === 'backups' && <ProjectBackups projectId={p.id} />}
			{section === 'settings' && (
				<div className="grid gap-5">
					<Panel
						id="environments"
						title="Environments"
						note="Each is one copy of the project on one server"
						actions={
							isAdmin && (
								<Button size="sm" variant="outline" onClick={() => setAddingEnv(true)}>
									<PlusIcon data-icon="inline-start" />
									Add environment
								</Button>
							)
						}
						pad={false}
					>
						<section aria-label="Environments">
							{p.environments.length === 0 ? (
								<p className="px-5 py-4 text-ink-2">No environments yet.</p>
							) : (
								<ul className="divide-y">
									{p.environments.map((e) => (
										<li key={e.id} className="flex items-center gap-3 px-5 py-3">
											<Icon name={envIcon(e.name)} className="size-4 text-ink-3" />
											<b className="font-medium">{e.name}</b>
											<span className="text-ink-3">{count(e.services.length, 'service')}</span>
											<span className="ml-auto text-[13px] text-ink-2">
												{e.serverName ? (
													<A to="/w/$ws/servers/$id" params={{ ws: w.id, id: e.serverId }}>
														{e.serverName}
													</A>
												) : (
													'a server that was removed'
												)}
											</span>
										</li>
									))}
								</ul>
							)}
						</section>
					</Panel>
					{current && <EnvironmentBranch ws={w.id} env={current} admin={isAdmin} />}
					{isAdmin && (
						<Panel title="This project">
							<div className="flex flex-wrap items-center gap-3">
								<p className="flex-1 text-ink-2">
									Renaming changes nothing that runs. Deleting needs the project to be empty, and only an
									owner may.
								</p>
								<Button variant="outline" size="sm" onClick={() => setRenaming(true)}>
									Rename
								</Button>
								{isOwner && (
									<Button variant="destructive" size="sm" onClick={() => setDeleting(true)}>
										Delete project
									</Button>
								)}
							</div>
						</Panel>
					)}
				</div>
			)}

			{section === 'variables' && current && (
				<>
					<StagedBar envId={current.id} />
					<SharedVariables env={current} />
				</>
			)}

			{section === 'services' && (
				<ProjectStandard ws={w.id} projectId={p.id} canTick={atLeast(w.role, 'developer')} />
			)}
			{/* An app whose databases have never started can still take its data from Dokploy. */}
			{section === 'services' &&
				w.role === 'owner' &&
				p.environments.some((e) => e.services.some((x) => x.kind === 'database' && x.status === 'new')) && (
					<Panel>
						<div className="flex flex-wrap items-center gap-3 text-[13.5px]">
							<p className="flex-1 text-ink-2">
								Its databases have not started yet. Its data can still come from Dokploy, before anything
								runs.
							</p>
							<HrefLink
								href={`/w/${w.id}/imports?into=${p.id}`}
								className="rounded-lg border bg-surface px-3 py-1.5 text-[13px] font-medium"
							>
								Bring its data from Dokploy
							</HrefLink>
						</div>
					</Panel>
				)}
			{section === 'services' && current ? (
				<>
					<StagedBar envId={current.id} />
					<div className="mb-3 flex flex-wrap items-center gap-2">
						<p className="text-[13px] text-muted-foreground">
							{current.name} runs on{' '}
							{current.serverName ? (
								<A to="/w/$ws/servers/$id" params={{ ws: w.id, id: current.serverId }}>
									{current.serverName}
								</A>
							) : (
								'a server that was removed'
							)}
							. Services here reach each other by name.
						</p>
						{canBuild && (
							<div className="ml-auto flex flex-wrap gap-2">
								<Button variant="outline" size="sm" onClick={() => setImporting(true)}>
									<Icon name="ph-arrow-square-in" data-icon="inline-start" />
									{current.services.length ? 'Import again' : 'Import Compose file'}
								</Button>
								<Button size="sm" onClick={() => setNewSvc(true)}>
									<PlusIcon data-icon="inline-start" />
									New service
								</Button>
							</div>
						)}
					</div>
					<Panel pad={false}>
						<ServicesTable
							ws={w.id}
							env={current}
							empty={
								<EmptyState
									icon="ph-stack"
									title={`No services in ${current.name} yet`}
									text={
										canBuild
											? 'Add an app from an image, import a Compose file, or add a database. Services here reach each other by name.'
											: 'A developer, admin or owner of this workspace can add services here.'
									}
									action={canBuild && <Button onClick={() => setNewSvc(true)}>New service</Button>}
								/>
							}
						/>
					</Panel>
					{canBuild && (
						<>
							<NewServiceDialog envId={current.id} open={newSvc} onOpenChange={setNewSvc} />
							<ComposeImportDialog
								envId={current.id}
								open={importing}
								onOpenChange={setImporting}
								again={current.services.length > 0}
							/>
						</>
					)}
				</>
			) : section !== 'services' ? null : (
				<Panel>
					<EmptyState
						icon="ph-stack"
						title="No environments yet"
						text={
							isAdmin
								? 'An environment is one copy of the project on one server, for example production. Add one, then add services to it.'
								: 'An owner or admin of this workspace can add one.'
						}
						action={isAdmin && <Button onClick={() => setAddingEnv(true)}>Add environment</Button>}
					/>
				</Panel>
			)}

			{isAdmin && (
				<>
					<AddEnvironmentDialog ws={w.id} p={p} from={current} open={addingEnv} onOpenChange={setAddingEnv} />
					<RenameDialog ws={w.id} p={p} open={renaming} onOpenChange={setRenaming} />
				</>
			)}
			{isOwner && (
				<Confirm
					open={deleting}
					onOpenChange={setDeleting}
					title={`Delete ${p.name}?`}
					desc="The project and its empty environments are removed. A project that still has services cannot be deleted: delete them first. Activity keeps the record."
					action="Delete project"
					typed={p.name}
					onConfirm={async () => {
						await api(`/api/v1/workspaces/${w.id}/projects/${p.id}`, { method: 'DELETE' })
						await navigate({ to: '/w/$ws/projects', params: { ws: w.id } })
						await qc.invalidateQueries({ queryKey: ['projects', w.id] })
						toast.success(`Deleted ${p.name}.`)
					}}
				/>
			)}
		</>
	)
}

function ServicesTable({ ws, env, empty }: { ws: string; env: Environment; empty: ReactNode }) {
	if (env.services.length === 0) return empty
	return (
		<div className="overflow-x-auto">
			<SimpleTable<ServiceSummary>
				rows={env.services}
				rowKey={(s) => s.id}
				cols={[
					{
						id: 'name',
						h: 'Service',
						cell: (s) => (
							<div className="flex items-center gap-2.5">
								<Icon
									name={s.kind === 'database' ? 'ph-database' : 'ph-cube'}
									className="size-4 text-muted-foreground"
								/>
								<div>
									{s.kind === 'database' ? (
										<A to="/w/$ws/databases/$id" params={{ ws, id: s.id }}>
											{s.name}
										</A>
									) : (
										<A to="/w/$ws/services/$id" params={{ ws, id: s.id }}>
											{s.name}
										</A>
									)}
									<div className="text-[12px] text-muted-foreground">
										{s.kind === 'database' ? 'Database' : 'App'}
									</div>
								</div>
							</div>
						),
					},
					{
						id: 'status',
						h: 'Status',
						cell: (s) => {
							const [t, word] = serviceTone(s.status)
							return <Status tone={t}>{word}</Status>
						},
					},
					{
						id: 'image',
						h: 'Image',
						cell: (s) => (
							<span className="font-mono text-[12px] break-all">
								{s.image}:{s.tag}
							</span>
						),
					},
				]}
			/>
		</div>
	)
}

/* ---------- Add environment ---------- */

function AddEnvironmentDialog({
	ws,
	p,
	from,
	open,
	onOpenChange,
}: {
	ws: string
	p: Project
	from?: Environment
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-md">
				{open && <AddEnvironment ws={ws} p={p} from={from} close={() => onOpenChange(false)} />}
			</DialogContent>
		</Dialog>
	)
}

type Made = { name: string; from?: Environment; secrets: string[] }

function AddEnvironment({
	ws,
	p,
	from,
	close,
}: {
	ws: string
	p: Project
	from?: Environment
	close: () => void
}) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const servers = useQuery(serversQuery(ws))
	const [name, setName] = useState('')
	const [source, setSource] = useState(from?.id ?? 'empty')
	const [server, setServer] = useState('')
	const [made, setMade] = useState<Made | null>(null)
	const src = p.environments.find((e) => e.id === source)
	const chosen = server || src?.serverId || defaultServer(servers.data)
	const slug = name.trim()
	const taken = p.environments.some((e) => e.name.toLowerCase() === slug.toLowerCase())
	const openEnv = (envName: string) => {
		close()
		navigate({ to: '/w/$ws/projects/$id', params: { ws, id: p.id }, search: { env: envName } })
	}

	const add = useMutation({
		mutationFn: async (): Promise<Made> => {
			const body = { name: slug, serverId: chosen }
			if (src) {
				const r = await api<CopyResult>(`/api/v1/workspaces/${ws}/environments/${src.id}/copy`, {
					method: 'POST',
					body,
				})
				return { name: slug, from: src, secrets: r.secretsToSet ?? [] }
			}
			await api(`/api/v1/workspaces/${ws}/projects/${p.id}/environments`, { method: 'POST', body })
			return { name: slug, secrets: [] }
		},
		onSuccess: async (m) => {
			await qc.invalidateQueries({ queryKey: ['projects', ws] })
			if (m.from) {
				setMade(m)
				toast.success(`Made ${m.name} as a copy of ${m.from.name}. Nothing runs until its first deploy.`)
			} else {
				toast.success(`Environment ${m.name} is ready. Add services to it, or import a Compose file.`)
				openEnv(m.name)
			}
		},
	})

	if (made?.from) {
		const dbs = made.from.services.filter((s) => s.kind === 'database')
		return (
			<>
				<DialogHeader>
					<DialogTitle>{made.name} is staged</DialogTitle>
					<DialogDescription className="sr-only">What the copy made.</DialogDescription>
				</DialogHeader>
				<div className="space-y-3 text-[13px]">
					<p>
						Made {made.name} as a copy of {made.from.name}. Nothing runs until its first deploy.
						{made.secrets.length > 0 && <> Secrets to set before it: {made.secrets.join(', ')}.</>}
					</p>
					{dbs.length > 0 && (
						<ul className="space-y-0.5">
							{dbs.map((d) => (
								<li key={d.id}>
									<span className="font-mono text-[12px]">{d.name}</span>{' '}
									<span className="text-muted-foreground">(new and empty)</span>
								</li>
							))}
						</ul>
					)}
					<Hint>
						Secret values are never copied, and databases start new and empty. Deploy from the bar on the
						environment page once its secrets are set.
					</Hint>
				</div>
				<DialogFooter>
					<Button onClick={() => openEnv(made.name)}>Open {made.name}</Button>
				</DialogFooter>
			</>
		)
	}

	const sources: [string, string][] = [
		...p.environments.map((e): [string, string] => [e.id, `A copy of ${e.name}`]),
		['empty', 'Empty'],
	]
	return (
		<>
			<DialogHeader>
				<DialogTitle>Add environment</DialogTitle>
				<DialogDescription>
					An environment is a separate copy of the project, for example staging, with its own addresses,
					variables and private network, on one server.
				</DialogDescription>
			</DialogHeader>
			<form
				id="add-env"
				className="grid gap-3 text-[13px]"
				onSubmit={(e) => {
					e.preventDefault()
					if (slug && !taken && chosen) add.mutate()
				}}
			>
				<div className="grid gap-1.5">
					<Label htmlFor="ne-name">Name</Label>
					<Input
						id="ne-name"
						className="font-mono"
						value={name}
						onChange={(e) => setName(e.target.value)}
						placeholder="staging"
						autoComplete="off"
						aria-invalid={taken || undefined}
					/>
					{taken && (
						<p className="text-[12px] text-destructive">
							{p.name} already has an environment called {slug}.
						</p>
					)}
				</div>
				<div className="grid gap-1.5">
					<Label>Start as</Label>
					<Pick label="Start as" className="w-full" value={source} onChange={setSource} options={sources} />
					<p className="text-[12px] text-muted-foreground">
						{src
							? `${count(src.services.length, 'service')} with their settings and variables, staged. Secrets are not copied, and databases start new and empty.`
							: 'Add services to it yourself, or import a Compose file.'}
					</p>
				</div>
				<div className="grid gap-1.5">
					<Label>Server</Label>
					{servers.isPending ? (
						<Skeleton className="h-8 w-full" />
					) : servers.isError ? (
						<FormError>{servers.error.message}</FormError>
					) : servers.data.length ? (
						<Pick
							label="Server"
							className="w-full"
							value={chosen}
							onChange={setServer}
							options={serverOptions(servers.data)}
						/>
					) : (
						<p className="text-muted-foreground">
							This workspace has no servers yet.{' '}
							<A to="/w/$ws/servers" params={{ ws }} search={{ add: true }} onClick={close}>
								Add a server
							</A>{' '}
							first.
						</p>
					)}
				</div>
				<FormError>{add.error?.message}</FormError>
			</form>
			<DialogFooter>
				<Button variant="ghost" onClick={close}>
					Cancel
				</Button>
				<Button type="submit" form="add-env" disabled={!slug || taken || !chosen || add.isPending}>
					{add.isPending && <Spinner data-icon="inline-start" />}
					{src ? 'Make the copy' : 'Add environment'}
				</Button>
			</DialogFooter>
		</>
	)
}

/* ---------- Rename ---------- */

function RenameDialog({
	ws,
	p,
	open,
	onOpenChange,
}: {
	ws: string
	p: Project
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-md">
				{open && <Rename ws={ws} p={p} close={() => onOpenChange(false)} />}
			</DialogContent>
		</Dialog>
	)
}

function Rename({ ws, p, close }: { ws: string; p: Project; close: () => void }) {
	const qc = useQueryClient()
	const [name, setName] = useState(p.name)
	const rename = useMutation({
		mutationFn: () =>
			api(`/api/v1/workspaces/${ws}/projects/${p.id}`, { method: 'PATCH', body: { name: name.trim() } }),
		onSuccess: async () => {
			await qc.invalidateQueries({ queryKey: ['projects', ws] })
			toast.success(`Renamed ${p.name} to ${name.trim()}.`)
			close()
		},
	})
	const changed = name.trim() !== '' && name.trim() !== p.name
	return (
		<>
			<DialogHeader>
				<DialogTitle>Rename {p.name}</DialogTitle>
				<DialogDescription>
					Only the name changes. Services, addresses and history stay as they are.
				</DialogDescription>
			</DialogHeader>
			<form
				id="rename-project"
				className="grid gap-1.5 text-[13px]"
				onSubmit={(e) => {
					e.preventDefault()
					if (changed) rename.mutate()
				}}
			>
				<Label htmlFor="rp-name">Name</Label>
				<Input id="rp-name" value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" />
				<FormError>{rename.error?.message}</FormError>
			</form>
			<DialogFooter>
				<Button variant="ghost" onClick={close}>
					Cancel
				</Button>
				<Button type="submit" form="rename-project" disabled={!changed || rename.isPending}>
					{rename.isPending && <Spinner data-icon="inline-start" />}
					Rename
				</Button>
			</DialogFooter>
		</>
	)
}
