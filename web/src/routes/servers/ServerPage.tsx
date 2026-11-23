// One server: status, facts, usage with a time range (gaps where the helper
// could not report), and its settings (rename; remove for owners).

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { TerminalSquareIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import type { MetricsRange, Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { EmptyState, Facts, Hint, PageHeader, PageTitle, Panel, type Tone } from '@/components/kit'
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
import { ago, when } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { AddServerDialog } from './AddServerDialog'
import { BuildsSection } from './Builds'
import { CONN, load, size, usage, version } from './parts'
import { serverQuery } from './queries'

/** The server page's tabs. */
export type ServerTab = 'overview' | 'builds' | 'settings'

/** The page for server id. */
export function ServerPage({ id, tab }: { id: string; tab: ServerTab; range?: MetricsRange }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const server = useQuery(serverQuery(w.id, id))
	const [install, setInstall] = useState(false)

	if (server.isPending)
		return (
			<div className="space-y-3" role="status" aria-label="Loading server">
				<Skeleton className="h-8 w-60" />
				<Skeleton className="h-16 w-full" />
				<Skeleton className="h-40 w-full" />
			</div>
		)
	if (server.isError) {
		const gone = server.error instanceof ApiError && server.error.status === 404
		return (
			<>
				<PageHeader title="Server" />
				{gone ? (
					<EmptyState
						icon="ph-hard-drives"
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
			</>
		)
	}

	const s = server.data
	const u = usage(s)
	const [tone, word] = CONN[s.status]
	const status: { tone: Tone; word: string; sentence: ReactNode } =
		u && u.disk >= 80
			? {
					tone: 'warn',
					word: 'Needs attention',
					sentence: `${s.statusSentence} The disk is ${u.disk}% full; you get an alert at 90%.`,
				}
			: { tone, word, sentence: s.statusSentence }
	const unknown = <span className="text-muted-foreground">Not known yet</span>
	return (
		<>
			<PageTitle
				kind="server"
				title={s.name}
				state={{ tone: status.tone, label: status.word }}
				sentence={status.sentence}
				actions={
					s.status === 'waiting' &&
					atLeast(w.role, 'admin') && (
						<Button size="sm" onClick={() => setInstall(true)}>
							<TerminalSquareIcon data-icon="inline-start" />
							Show install command
						</Button>
					)
				}
			/>
			<Facts
				items={[
					['Hostname', s.hostname || unknown],
					['System', s.os ? `${s.os} ${s.osVersion}, ${s.arch}` : unknown],
					['Size', size(s) ?? unknown],
					[
						'Load (1 min)',
						s.status === 'online' && s.latest
							? load(s.latest.load1)
							: s.status === 'offline'
								? 'No live data'
								: unknown,
					],
					[
						'Helper',
						s.status === 'waiting' ? 'Not connected yet' : `${version(s.agentVersion)}, ${ago(s.lastSeenAt)}`,
					],
					['Added', when(s.createdAt)],
				]}
			/>
			<div className="mt-5">{tab === 'builds' ? <BuildsSection s={s} /> : <ServerSettings s={s} />}</div>
			<AddServerDialog ws={w.id} open={install} onOpenChange={setInstall} name={s.name} />
		</>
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
		<div className="space-y-5">
			<Panel
				title="General"
				actions={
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
				<div className="grid gap-1.5 sm:grid-cols-[200px_1fr] sm:items-center">
					<label htmlFor="srv-set-name" className="text-[13px] font-medium">
						Name
					</label>
					<div>
						<Input
							id="srv-set-name"
							value={name}
							onChange={(e) => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
							className="max-w-sm font-mono"
							disabled={!canRename}
						/>
						<Hint className="mt-1">
							{canRename
								? "Shown in the dashboard. The machine's own hostname is not changed."
								: 'Only owners and admins can rename servers.'}
						</Hint>
					</div>
				</div>
				<div className="mt-3">
					<FormError>{rename.error?.message}</FormError>
				</div>
			</Panel>

			<Panel title="Danger zone" className="ring-destructive/30">
				<div className="flex flex-wrap items-center justify-between gap-3">
					<div className="min-w-0 text-[13px]">
						<p className="font-medium">Remove {s.name}</p>
						<p className="text-muted-foreground">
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
			</Panel>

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
						<label htmlFor="srv-remove-confirm" className="text-[13px]">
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
