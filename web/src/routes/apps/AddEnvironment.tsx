// Adding an environment to an app: a new, empty one or a copy of one it has.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { createContext, type ReactNode, useContext, useState } from 'react'
import { toast } from 'sonner'
import type { Environment, Project } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Pick } from '@/components/confirm'
import { A } from '@/components/link'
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
import { defaultServer, serverOptions } from '@/routes/apps/NewProjectDialog'
import { type CopyResult, count } from '@/routes/projects/queries'
import { serversQuery } from '@/routes/servers/queries'

/* ---------- Add environment ---------- */

/** The add-a-copy dialog, from the app's More menu. */
export function AddEnvironmentDialog({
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

/** A context that is true when the form sits on the page, not in a dialog. */
const InlineCtx = createContext(false)

/** Header, title, description and footer: a dialog's when it is in one, plain parts when it sits on the page. */
function Head({ children }: { children: ReactNode }) {
	const inline = useContext(InlineCtx)
	return inline ? <div className="grid gap-1">{children}</div> : <DialogHeader>{children}</DialogHeader>
}
function Title({ children }: { children: ReactNode }) {
	const inline = useContext(InlineCtx)
	return inline ? (
		<h2 className="text-ui font-semibold tracking-tight">{children}</h2>
	) : (
		<DialogTitle>{children}</DialogTitle>
	)
}
function Desc({ children, className }: { children: ReactNode; className?: string }) {
	const inline = useContext(InlineCtx)
	if (inline)
		return className?.includes('sr-only') ? null : <p className="text-note text-ink-3">{children}</p>
	return <DialogDescription className={className}>{children}</DialogDescription>
}
function Foot({ children }: { children: ReactNode }) {
	const inline = useContext(InlineCtx)
	return inline ? (
		<div className="flex flex-wrap justify-end gap-2 pt-2">{children}</div>
	) : (
		<DialogFooter>{children}</DialogFooter>
	)
}

/** The add-a-copy form, in place on the Environments tab (the owner's ruling: no dialog). */
export function AddEnvironmentPanel({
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
	return (
		<InlineCtx.Provider value={true}>
			<section aria-label="Add a copy" className="rounded-lg border border-line bg-surface p-5">
				<AddEnvironment ws={ws} p={p} from={from} close={close} />
			</section>
		</InlineCtx.Provider>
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
		navigate({ to: '/$ws/apps/$id', params: { ws, id: p.slug ?? p.id }, search: { env: envName } })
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
				<Head>
					<Title>{made.name} is staged</Title>
					<Desc className="sr-only">What the copy made.</Desc>
				</Head>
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
				<Foot>
					<Button onClick={() => openEnv(made.name)}>Open {made.name}</Button>
				</Foot>
			</>
		)
	}

	const sources: [string, string][] = [
		...p.environments.map((e): [string, string] => [e.id, `A copy of ${e.name}`]),
		['empty', 'Empty'],
	]
	return (
		<>
			<Head>
				<Title>Add environment</Title>
				<Desc>
					An environment is a separate copy of the project, for example staging, with its own addresses,
					variables and private network, on one server.
				</Desc>
			</Head>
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
							<A to="/$ws/new/server" params={{ ws }} onClick={close}>
								Add a server
							</A>{' '}
							first.
						</p>
					)}
				</div>
				<FormError>{add.error?.message}</FormError>
			</form>
			<Foot>
				<Button variant="ghost" onClick={close}>
					Cancel
				</Button>
				<Button type="submit" form="add-env" disabled={!slug || taken || !chosen || add.isPending}>
					{add.isPending && <Spinner data-icon="inline-start" />}
					{src ? 'Make the copy' : 'Add environment'}
				</Button>
			</Foot>
		</>
	)
}
