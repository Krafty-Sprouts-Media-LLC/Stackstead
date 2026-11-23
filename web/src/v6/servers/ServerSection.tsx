// One server's Builds and Settings tabs (v6): the same head and tabs as its
// Overview (head.tsx), then the tab: its build limits (Builds.tsx), or its
// settings (rename; remove for owners).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import type { MetricsRange, Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import {
	AlertDialog,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { serverQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Empty } from '../empty'
import { Section } from '../section'
import { AddServerDialog } from './AddServerDialog'
import { BuildsSection } from './Builds'
import { ServerHead, type ServerTab } from './head'

export type { ServerTab }

/** The page for server id, on its Builds or Settings tab. */
export function ServerPage({ id, tab }: { id: string; tab: ServerTab; range?: MetricsRange }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const server = useQuery(serverQuery(w.id, id))
	const [install, setInstall] = useState(false)

	if (server.isPending)
		return (
			<div className="mx-auto max-w-270 space-y-3 py-3" role="status" aria-label="Loading server">
				<Skeleton className="h-8 w-60" />
				<Skeleton className="h-16 w-full" />
				<Skeleton className="h-40 w-full" />
			</div>
		)
	if (server.isError) {
		const gone = server.error instanceof ApiError && server.error.status === 404
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="mb-5 text-title font-semibold tracking-tight">Server</h1>
				{gone ? (
					<Empty
						title="Server not found"
						text="It may belong to another workspace, or it was removed."
						action={
							<Button
								size="sm"
								variant="outline"
								onClick={() => navigate({ to: '/w/$ws/servers', params: { ws: w.id } })}
							>
								All servers
							</Button>
						}
					/>
				) : (
					<div className="space-y-3">
						<FormError>{server.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => server.refetch()}>
							Try again
						</Button>
					</div>
				)}
			</div>
		)
	}

	const s = server.data
	return (
		<div className="mx-auto max-w-270 py-3">
			<ServerHead s={s} tab={tab} onInstall={() => setInstall(true)} />
			<div className="mt-7">{tab === 'builds' ? <BuildsSection s={s} /> : <ServerSettings s={s} />}</div>
			<AddServerDialog ws={w.id} open={install} onOpenChange={setInstall} name={s.name} />
		</div>
	)
}

/* ---------- Settings ---------- */

const NAME = /^[a-z0-9][a-z0-9-]{0,30}$/

function ServerSettings({ s }: { s: Server }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const [name, setName] = useState(s.name)
	const [removing, setRemoving] = useState(false)
	const [confirm, setConfirm] = useState('')
	const canRename = atLeast(w.role, 'admin')
	const canRemove = w.role === 'owner'

	const rename = useMutation({
		mutationFn: (n: string) =>
			api(`/api/v1/workspaces/${w.id}/servers/${s.id}`, { method: 'PATCH', body: { name: n } }),
		onSuccess: async (_, n) => {
			await qc.invalidateQueries({ queryKey: ['servers', w.id] })
			toast.success(`Renamed ${s.name} to ${n}.`)
		},
	})
	const remove = useMutation({
		mutationFn: () => api(`/api/v1/workspaces/${w.id}/servers/${s.id}`, { method: 'DELETE' }),
		onSuccess: async () => {
			setRemoving(false)
			qc.removeQueries({ queryKey: ['servers', w.id, s.id] })
			await qc.invalidateQueries({ queryKey: ['servers', w.id] })
			toast.success(`Removed ${s.name}.`)
			navigate({ to: '/w/$ws/servers', params: { ws: w.id } })
		},
	})

	return (
		<div className="space-y-10">
			<Section
				title="General"
				action={
					canRename && (
						<Button
							size="sm"
							disabled={name === s.name || !NAME.test(name) || rename.isPending}
							onClick={() => rename.mutate(name)}
						>
							{rename.isPending && <Spinner data-icon="inline-start" />}
							Save
						</Button>
					)
				}
			>
				<div className="grid gap-1.5 border-t border-line pt-3 sm:grid-cols-3 sm:items-start sm:gap-4">
					<label htmlFor="srv-set-name" className="text-ui font-medium sm:pt-1.5">
						Name
					</label>
					<div className="min-w-0 sm:col-span-2">
						<Input
							id="srv-set-name"
							value={name}
							onChange={(e) => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
							className="max-w-sm font-mono"
							disabled={!canRename}
						/>
						<p className="mt-1 text-note text-ink-3">
							{canRename
								? "Shown in the dashboard. The machine's own hostname is not changed."
								: 'Only owners and admins can rename servers.'}
						</p>
					</div>
				</div>
				<div className="mt-3">
					<FormError>{rename.error?.message}</FormError>
				</div>
			</Section>

			<Section title="Danger zone">
				<div className="flex flex-wrap items-center justify-between gap-3 rounded-xl px-4 py-3 ring-1 ring-line">
					<div className="min-w-0 text-ui">
						<p className="font-medium break-all">Remove {s.name}</p>
						<p className="text-ink-2">
							{canRemove
								? 'Its helper can no longer connect. The machine itself is not deleted at the provider.'
								: 'Only owners can remove servers.'}
						</p>
					</div>
					<Button
						size="sm"
						variant="destructive"
						disabled={!canRemove}
						onClick={() => {
							setConfirm('')
							setRemoving(true)
						}}
					>
						Remove server
					</Button>
				</div>
			</Section>

			<AlertDialog open={removing} onOpenChange={setRemoving}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>Remove {s.name}?</AlertDialogTitle>
						<AlertDialogDescription>
							Its helper can no longer connect. The machine itself is not deleted at the provider. To add it
							back later, run a new install command on it.
						</AlertDialogDescription>
					</AlertDialogHeader>
					<div className="space-y-1.5">
						<label htmlFor="srv-remove-confirm" className="text-ui">
							Type <span className="font-mono font-medium">{s.name}</span> to confirm
						</label>
						<Input
							id="srv-remove-confirm"
							value={confirm}
							onChange={(e) => setConfirm(e.target.value)}
							className="font-mono"
							autoComplete="off"
						/>
						<FormError>{remove.error?.message}</FormError>
					</div>
					<AlertDialogFooter>
						<AlertDialogCancel>Cancel</AlertDialogCancel>
						<Button
							variant="destructive"
							disabled={confirm !== s.name || remove.isPending}
							onClick={() => remove.mutate()}
						>
							{remove.isPending && <Spinner data-icon="inline-start" />}
							Remove {s.name}
						</Button>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</div>
	)
}
