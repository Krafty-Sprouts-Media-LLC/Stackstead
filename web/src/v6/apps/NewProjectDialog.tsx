// The New project dialog (used by the New menu): a name, then a first
// environment on a server. Moved out of the old projects list when Apps became
// v6's (2026-11-23).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import type { Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { Pick } from '@/components/confirm'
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
import { serversQuery } from '@/routes/servers/queries'
import { A } from '../link'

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
					className="grid gap-3 text-ui"
					onSubmit={(e) => {
						e.preventDefault()
						if (env.trim() && chosen) addEnv.mutate(made)
					}}
				>
					<div className="grid gap-1.5">
						<Label htmlFor="fe-name">Environment name</Label>
						<Input id="fe-name" className="font-mono" value={env} onChange={(e) => setEnv(e.target.value)} />
						<p className="text-note text-ink-3">
							Lowercase letters, digits and dashes. It becomes part of each service's address.
						</p>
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
							<p className="text-ink-3">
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
				className="grid gap-3 text-ui"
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
