// Settings, Platform, Workspaces (v6, instance admins): every workspace on
// this control server, and New workspace, which invites its first owner. The
// invite link is shown once, to copy and send.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CopyIcon, PlusIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { api } from '@/api/client'
import type { WorkspaceSummary } from '@/api/types'
import { FormError } from '@/auth/layout'
import { copy } from '@/components/copy'
import { Section } from '@/components/section'
import { type Col, Table } from '@/components/table'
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
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'

const workspacesQuery = {
	queryKey: ['admin', 'workspaces'],
	queryFn: () =>
		api<{ workspaces: WorkspaceSummary[] }>('/api/v1/admin/workspaces').then((r) => r.workspaces),
}

const COLS: Col<WorkspaceSummary>[] = [
	{ id: 'name', h: 'Name', cell: (x) => <span className="font-medium break-all">{x.name}</span> },
	{
		id: 'owners',
		h: 'Owners',
		cell: (x) =>
			x.owners.length ? (
				<span className="break-all">{x.owners.join(', ')}</span>
			) : (
				<span className="text-ink-3">Invite pending</span>
			),
	},
	{ id: 'servers', h: 'Servers', className: 'w-24 text-right tabular-nums', cell: (x) => x.servers },
]

/** The section. */
export function WorkspacesSettings() {
	const list = useQuery(workspacesQuery)
	const [creating, setCreating] = useState(false)

	let body: ReactNode
	if (list.isPending)
		body = (
			<div className="space-y-2" role="status" aria-label="Loading workspaces">
				<Skeleton className="h-8 w-full" />
				<Skeleton className="h-8 w-full" />
			</div>
		)
	else if (list.isError)
		body = (
			<div className="space-y-3">
				<FormError>{list.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => list.refetch()}>
					Try again
				</Button>
			</div>
		)
	else
		body = (
			<Table
				label="Workspaces"
				rows={list.data}
				rowKey={(x) => x.id}
				empty="No workspaces yet."
				cols={COLS}
			/>
		)

	return (
		<>
			<Section
				title="Workspaces"
				hint="Each workspace has its own servers, apps, members and settings. Nobody sees across workspaces, including you, unless you are a member."
				action={
					<Button size="sm" onClick={() => setCreating(true)}>
						<PlusIcon data-icon="inline-start" />
						New workspace
					</Button>
				}
			>
				{body}
			</Section>
			<Dialog open={creating} onOpenChange={setCreating}>
				<DialogContent className="sm:max-w-lg">
					{creating && <NewWorkspace close={() => setCreating(false)} />}
				</DialogContent>
			</Dialog>
		</>
	)
}

function NewWorkspace({ close }: { close: () => void }) {
	const qc = useQueryClient()
	const [name, setName] = useState('')
	const [email, setEmail] = useState('')
	const create = useMutation({
		mutationFn: (body: { name: string; ownerEmail: string }) =>
			api<{ workspace: { id: string; name: string }; inviteUrl: string }>('/api/v1/admin/workspaces', {
				method: 'POST',
				body,
			}),
		onSuccess: () => qc.invalidateQueries({ queryKey: workspacesQuery.queryKey }),
	})

	if (create.data)
		return (
			<>
				<DialogHeader>
					<DialogTitle>{create.data.workspace.name} is ready</DialogTitle>
					<DialogDescription>
						Send this link to {email}. It makes them the owner. It works once, for 7 days, and is not shown
						again.
					</DialogDescription>
				</DialogHeader>
				<div className="relative min-w-0">
					<pre className="overflow-x-auto rounded-lg bg-sunken p-3 pr-20 font-mono text-note break-all whitespace-pre-wrap ring-1 ring-line">
						{create.data.inviteUrl}
					</pre>
					<Button
						size="xs"
						variant="secondary"
						className="absolute top-2 right-2"
						onClick={() => copy(create.data.inviteUrl)}
					>
						<CopyIcon data-icon="inline-start" />
						Copy
					</Button>
				</div>
				<DialogFooter>
					<Button onClick={close}>Done</Button>
				</DialogFooter>
			</>
		)

	const ok = name.trim() !== '' && email.includes('@')
	return (
		<>
			<DialogHeader>
				<DialogTitle>New workspace</DialogTitle>
				<DialogDescription>
					For a team or a client. Its owner manages its members and servers.
				</DialogDescription>
			</DialogHeader>
			<form
				className="space-y-3 text-ui"
				onSubmit={(e) => {
					e.preventDefault()
					if (ok) create.mutate({ name: name.trim(), ownerEmail: email.trim() })
				}}
			>
				<div>
					<label htmlFor="ws-name" className="mb-1 block font-medium">
						Name
					</label>
					<Input
						id="ws-name"
						autoFocus
						value={name}
						onChange={(e) => setName(e.target.value)}
						placeholder="Okafor Bakeries"
					/>
				</div>
				<div>
					<label htmlFor="ws-owner" className="mb-1 block font-medium">
						Owner's email
					</label>
					<Input
						id="ws-owner"
						type="email"
						value={email}
						onChange={(e) => setEmail(e.target.value)}
						placeholder="owner@example.com"
					/>
					<p className="mt-1 text-note text-ink-3">
						You get an invite link to send them. It can be your own email.
					</p>
				</div>
				<FormError>{create.error?.message}</FormError>
				<DialogFooter>
					<Button type="button" variant="ghost" onClick={close}>
						Cancel
					</Button>
					<Button type="submit" disabled={!ok || create.isPending}>
						{create.isPending && <Spinner data-icon="inline-start" />}
						Create and get invite link
					</Button>
				</DialogFooter>
			</form>
		</>
	)
}
