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
import { LineRow } from '@/routes/settings/engine'

const workspacesQuery = {
	queryKey: ['admin', 'workspaces'],
	queryFn: () =>
		api<{ workspaces: WorkspaceSummary[] }>('/api/v1/admin/workspaces').then((r) => r.workspaces),
}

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
			<ul aria-label="Workspaces">
				{list.data.map((x) => (
					<li key={x.id} className="not-first:border-t border-line">
						<LineRow label={x.name} sub={x.owners.length ? x.owners.join(', ') : 'Invite pending'}>
							<span className="tabular-nums text-ink-2">
								{x.servers === 1 ? '1 server' : `${x.servers} servers`}
							</span>
						</LineRow>
					</li>
				))}
				{list.data.length === 0 && <li className="py-3 text-ui text-ink-3">No workspaces yet.</li>}
			</ul>
		)

	return (
		<>
			{body}
			<LineRow
				label="New workspace"
				tip="Each workspace has its own servers, apps, members and settings. Nobody sees across workspaces, including you, unless you are a member."
			>
				<Button size="sm" onClick={() => setCreating(true)}>
					<PlusIcon data-icon="inline-start" />
					New workspace
				</Button>
			</LineRow>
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
			api<{
				workspace: { id: string; name: string }
				inviteUrl?: string
				emailed?: boolean
				emailError?: string
			}>('/api/v1/admin/workspaces', {
				method: 'POST',
				body,
			}),
		onSuccess: () => qc.invalidateQueries({ queryKey: workspacesQuery.queryKey }),
	})

	if (create.data) {
		// Emailed, the link went to the owner only and is not shown (#11).
		const link = create.data.inviteUrl
		return (
			<>
				<DialogHeader>
					<DialogTitle>{create.data.workspace.name} is ready</DialogTitle>
					<DialogDescription>
						{link
							? `Send this link to ${email}. It makes them the owner. It works once, for 7 days, and is not shown again.`
							: `${email} got their link by email. It makes them the owner, and works once, for 7 days.`}
					</DialogDescription>
				</DialogHeader>
				{create.data.emailError && <p className="text-note text-warn-ink">{create.data.emailError}</p>}
				{link && (
					<div className="relative min-w-0">
						<pre className="overflow-x-auto rounded-lg bg-sunken p-3 pr-20 font-mono text-note break-all whitespace-pre-wrap ring-1 ring-line">
							{link}
						</pre>
						<Button
							size="xs"
							variant="secondary"
							className="absolute top-2 right-2"
							onClick={() => copy(link)}
						>
							<CopyIcon data-icon="inline-start" />
							Copy
						</Button>
					</div>
				)}
				<DialogFooter>
					<Button onClick={close}>Done</Button>
				</DialogFooter>
			</>
		)
	}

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
