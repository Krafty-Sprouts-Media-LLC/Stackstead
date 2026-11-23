// An app's own sections, v6: Variables (shared by its parts), Backups and
// Settings (environments, each environment's branch, renaming and deleting),
// under the same header and tabs as its Overview. The environment shown is
// kept in the address as ?env=<name>. Owners and admins add environments and
// rename the app; only owners delete it (project.delete needs the owner role).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { type Environment, type Project, projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, Pick } from '@/components/confirm'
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
import { type CopyResult, count, servicesSentence, servicesTone } from '@/routes/projects/queries'
import { serversQuery } from '@/routes/servers/queries'
import { ProjectBackups } from '@/v6/backups/ProjectBackups'
import { StagedBar } from '@/v6/part/StagedBar'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { AppHeader, AppTabs } from '../app/app-header'
import { Empty } from '../empty'
import { A, Go } from '../link'
import { ToneWord } from '../part/tone'
import { Section } from '../section'
import { Seg } from '../seg'
import { EnvironmentBranch } from './EnvironmentBranch'
import { defaultServer, serverOptions } from './NewProjectDialog'
import { SharedVariables } from './SharedVariables'

/** A section of an app. */
export type ProjectSection = 'services' | 'variables' | 'settings' | 'backups'

/** One app at one of its sections; env is the environment name from the address. */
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

	if (projects.isPending)
		return (
			<div className="mx-auto max-w-270 py-3">
				<p role="status" className="text-ink-2">
					Looking at this app…
				</p>
			</div>
		)
	if (projects.isError)
		return (
			<div className="mx-auto grid max-w-270 justify-items-start gap-3 py-3">
				<h1 className="text-title font-semibold tracking-tight">App</h1>
				<FormError>{projects.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => projects.refetch()}>
					Try again
				</Button>
			</div>
		)
	const p = projects.data.find((x) => x.id === id)
	if (!p)
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">App not found</h1>
				<div className="mt-7">
					<Empty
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
				</div>
			</div>
		)
	return <AppSectionView p={p} env={env} section={section === 'services' ? 'settings' : section} />
}

function AppSectionView({
	p,
	env,
	section,
}: {
	p: Project
	env?: string
	section: 'variables' | 'settings' | 'backups'
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const isAdmin = atLeast(w.role, 'admin')
	const isOwner = w.role === 'owner'
	const current = p.environments.find((e) => e.name === env) ?? p.environments[0]
	const [addingEnv, setAddingEnv] = useState(false)
	const [renaming, setRenaming] = useState(false)
	const [deleting, setDeleting] = useState(false)

	const [tone, word] = current ? servicesTone(current.services) : (['idle', 'Empty'] as const)
	const main = current?.services.find((x) => x.kind !== 'database')
	const base = `/w/${w.id}/projects/${p.id}/${section}`

	return (
		<div className="mx-auto max-w-270 py-3">
			<AppHeader
				name={p.name}
				state={<ToneWord tone={tone}>{word}</ToneWord>}
				meta={
					<>
						<span>{current ? servicesSentence(current) : `${p.name} has no environments yet.`}</span>
						{current?.serverName && (
							<Go href={`/w/${w.id}/servers/${current.serverId}`} className="hover:text-ink">
								On {current.serverName}
							</Go>
						)}
					</>
				}
				actions={
					isAdmin && (
						<Button size="sm" variant="outline" onClick={() => setAddingEnv(true)}>
							<PlusIcon data-icon="inline-start" />
							Add environment
						</Button>
					)
				}
			/>
			<AppTabs ws={w.id} app={p.id} main={main?.id} current={section} memberRole={w.role} />

			{p.environments.length > 1 && current && (
				<div className="mt-4">
					<Seg
						label="Environments"
						small
						value={current.name}
						options={p.environments.map((e) => [e.name, e.name] as [string, string])}
						onChange={(name) => navigate({ href: `${base}?env=${encodeURIComponent(name)}` })}
					/>
				</div>
			)}

			<div className="mt-7">
				{section === 'backups' && <ProjectBackups projectId={p.id} />}
				{section === 'settings' && (
					<div className="grid grid-cols-1 gap-10">
						<Section
							id="environments"
							title="Environments"
							count={p.environments.length}
							hint="Each is one copy of the app on one server."
						>
							{p.environments.length === 0 ? (
								<p className="text-ink-2">No environments yet.</p>
							) : (
								<ul className="divide-y divide-line">
									{p.environments.map((e) => (
										<li key={e.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-3">
											<b className="font-medium">{e.name}</b>
											<span className="text-ink-3">{count(e.services.length, 'service')}</span>
											<span className="ml-auto text-ui text-ink-2">
												{e.serverName ? (
													<Go href={`/w/${w.id}/servers/${e.serverId}`} className="hover:underline">
														{e.serverName}
													</Go>
												) : (
													'a server that was removed'
												)}
											</span>
										</li>
									))}
								</ul>
							)}
						</Section>
						{current && <EnvironmentBranch ws={w.id} env={current} admin={isAdmin} />}
						{isAdmin && (
							<Section title="This project">
								<div className="flex flex-wrap items-center gap-3">
									<p className="min-w-60 flex-1 text-ink-2">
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
							</Section>
						)}
					</div>
				)}
				{section === 'variables' && current && (
					<div className="grid grid-cols-1 gap-6">
						<StagedBar envId={current.id} />
						<SharedVariables env={current} />
					</div>
				)}
			</div>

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
				<div className="space-y-3 text-ui">
					<p>
						Made {made.name} as a copy of {made.from.name}. Nothing runs until its first deploy.
						{made.secrets.length > 0 && <> Secrets to set before it: {made.secrets.join(', ')}.</>}
					</p>
					{dbs.length > 0 && (
						<ul className="space-y-0.5">
							{dbs.map((d) => (
								<li key={d.id}>
									<span className="font-mono text-note">{d.name}</span>{' '}
									<span className="text-ink-3">(new and empty)</span>
								</li>
							))}
						</ul>
					)}
					<p className="text-note text-ink-3">
						Secret values are never copied, and databases start new and empty. Deploy from the bar on the
						environment page once its secrets are set.
					</p>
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
				className="grid gap-3 text-ui"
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
						<p className="text-note text-destructive">
							{p.name} already has an environment called {slug}.
						</p>
					)}
				</div>
				<div className="grid gap-1.5">
					<Label>Start as</Label>
					<Pick label="Start as" className="w-full" value={source} onChange={setSource} options={sources} />
					<p className="text-note text-ink-3">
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
						<p className="text-ink-3">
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
				className="grid gap-1.5 text-ui"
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
