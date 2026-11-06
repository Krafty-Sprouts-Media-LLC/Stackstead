// Settings, Members: the people in this workspace, their roles, pending
// invites, inviting someone, and leaving. Controls a person's role does not
// allow are hidden, not disabled (plan Task 18). Owners and admins manage
// members; everyone can leave.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CopyIcon, EllipsisIcon, UserPlusIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import type { Member, PendingInvite, Role } from '@/api/types'
import { FormError } from '@/auth/layout'
import { meQuery, useMe } from '@/auth/session'
import { Confirm, Pick, useLast } from '@/components/confirm'
import { EmptyState, Panel, SimpleTable, Status, Tag } from '@/components/kit'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { ago, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { NEED_OWNER, OWNER_ONLY, ROLE_TEXT, ROLES } from '@/roles'
import { atLeast, type MyWorkspace, useCurrentWorkspace } from '@/workspace'
import { copy } from '../servers/AddServerDialog'

const membersQuery = (ws: string) => ({
	queryKey: ['members', ws],
	queryFn: () => api<{ members: Member[] }>(`/api/v1/workspaces/${ws}/members`).then((r) => r.members),
})
const invitesQuery = (ws: string) => ({
	queryKey: ['invites', ws],
	queryFn: () => api<{ invites: PendingInvite[] }>(`/api/v1/workspaces/${ws}/invites`).then((r) => r.invites),
})

/** Loading, failed or the content, for a panel's body. */
function Loaded<T>({ q, children }: { q: ReturnType<typeof useQuery<T>>; children: (data: T) => ReactNode }) {
	if (q.isPending)
		return (
			<div className="space-y-2 p-4" role="status" aria-label="Loading">
				<Skeleton className="h-8 w-full" />
				<Skeleton className="h-8 w-full" />
			</div>
		)
	if (q.isError)
		return (
			<div className="space-y-3 p-4">
				<FormError>{q.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => q.refetch()}>
					Try again
				</Button>
			</div>
		)
	return <>{children(q.data as T)}</>
}

/** The section. */
export function MembersSettings() {
	const w = useCurrentWorkspace()
	const manage = atLeast(w.role, 'admin')
	return (
		<div className="space-y-5">
			{manage ? (
				<ManageMembers w={w} />
			) : (
				<Panel>
					<EmptyState
						icon="ph-lock-simple"
						title="Only owners and admins manage members"
						text={`You are a ${ROLE_TEXT[w.role][0]} in ${w.name}. Ask an owner to change roles or invite people.`}
					/>
				</Panel>
			)}
			<LeavePanel w={w} />
		</div>
	)
}

function ManageMembers({ w }: { w: MyWorkspace }) {
	const qc = useQueryClient()
	const me = useMe()
	const members = useQuery(membersQuery(w.id))
	const invites = useQuery(invitesQuery(w.id))
	const [inviting, setInviting] = useState(false)
	const [removing, setRemoving] = useState<Member | null>(null)
	const [revoking, setRevoking] = useState<PendingInvite | null>(null)
	const isOwner = w.role === 'owner'
	const myId = me.data?.user.id
	const lastRemoving = useLast(removing)
	const lastRevoking = useLast(revoking)
	const refresh = () => qc.invalidateQueries({ queryKey: ['members', w.id] })

	const setRole = useMutation({
		mutationFn: ({ m, role }: { m: Member; role: Role }) =>
			api(`/api/v1/workspaces/${w.id}/members/${m.userId}`, { method: 'PATCH', body: { role } }),
		onSuccess: async (_, { m, role }) => {
			await refresh()
			if (m.userId === myId) await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			toast.success(`${m.email} is now ${ROLE_TEXT[role][0]}.`)
		},
		onError: (err) => toast.error(err.message),
	})
	// Admins may not give the owner role, so they are not offered it.
	const roleOptions = ROLES.filter((r) => isOwner || r !== 'owner').map(
		(r) => [r, ROLE_TEXT[r][0]] as [string, string],
	)

	return (
		<>
			<Panel
				title={`Members${members.data ? ` (${members.data.length})` : ''}`}
				hint="Members belong to this workspace only. Their role decides what they can see and do here."
				pad={false}
				actions={
					<Button size="sm" onClick={() => setInviting(true)}>
						<UserPlusIcon data-icon="inline-start" />
						Invite
					</Button>
				}
			>
				<Loaded q={members}>
					{(list) => (
						<div className="overflow-x-auto">
							<SimpleTable
								rows={list}
								rowKey={(m) => m.userId}
								cols={[
									{
										id: 'person',
										h: 'Person',
										cell: (m) => (
											<span className="inline-flex items-center gap-1.5">
												<span className="font-medium">{m.email}</span>
												{m.userId === myId && <Tag>You</Tag>}
											</span>
										),
									},
									{
										id: 'role',
										h: 'Role',
										cell: (m) =>
											m.role === 'owner' && !isOwner ? (
												<span>{ROLE_TEXT[m.role][0]}</span>
											) : (
												<Pick
													label={`Role for ${m.email}`}
													value={m.role}
													onChange={(r) => r !== m.role && setRole.mutate({ m, role: r as Role })}
													options={roleOptions}
													className="w-[118px]"
													disabled={setRole.isPending}
												/>
											),
									},
									{
										id: '2fa',
										h: 'Two-step',
										cell: (m) =>
											m.totpEnabled ? <Status tone="ok">On</Status> : <Status tone="warn">Off</Status>,
									},
									{
										id: 'last',
										h: 'Last sign-in',
										cell: (m) => (
											<span className="whitespace-nowrap">
												{m.lastLoginAt ? ago(m.lastLoginAt) : 'Never'}
											</span>
										),
									},
									{
										id: 'actions',
										h: <span className="sr-only">Actions</span>,
										className: 'w-10 text-right',
										cell: (m) =>
											m.userId === myId || (m.role === 'owner' && !isOwner) ? null : (
												<DropdownMenu>
													<DropdownMenuTrigger
														render={
															<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${m.email}`} />
														}
													>
														<EllipsisIcon />
													</DropdownMenuTrigger>
													<DropdownMenuContent align="end" className="min-w-52">
														<DropdownMenuItem variant="destructive" onClick={() => setRemoving(m)}>
															Remove from workspace
														</DropdownMenuItem>
													</DropdownMenuContent>
												</DropdownMenu>
											),
									},
								]}
							/>
						</div>
					)}
				</Loaded>
			</Panel>

			<Panel
				title={`Pending invites${invites.data?.length ? ` (${invites.data.length})` : ''}`}
				hint="Invite links are stored scrambled, so they cannot be shown again. If someone lost theirs, revoke it and invite them again."
				pad={false}
			>
				<Loaded q={invites}>
					{(list) => (
						<div className="overflow-x-auto">
							<SimpleTable
								rows={list}
								rowKey={(i) => i.id}
								empty="No pending invites."
								cols={[
									{ id: 'email', h: 'Email', cell: (i) => <span className="font-medium">{i.email}</span> },
									{ id: 'role', h: 'Role', cell: (i) => ROLE_TEXT[i.role][0] },
									{
										id: 'invited',
										h: 'Invited',
										cell: (i) => (
											<span className="whitespace-nowrap">
												{when(i.createdAt)}
												{i.invitedBy ? ` by ${i.invitedBy}` : ''}
											</span>
										),
									},
									{
										id: 'expires',
										h: 'Expires',
										cell: (i) => <span className="whitespace-nowrap">{when(i.expiresAt)}</span>,
									},
									{
										id: 'revoke',
										h: <span className="sr-only">Actions</span>,
										className: 'text-right',
										cell: (i) =>
											i.role === 'owner' && !isOwner ? null : (
												<Button size="sm" variant="outline" onClick={() => setRevoking(i)}>
													Revoke
												</Button>
											),
									},
								]}
							/>
						</div>
					)}
				</Loaded>
			</Panel>

			<Panel title="Roles" pad={false}>
				<SimpleTable
					rows={ROLES}
					rowKey={(r) => r}
					cols={[
						{
							id: 'role',
							h: 'Role',
							className: 'w-28',
							cell: (r) => <span className="font-medium">{ROLE_TEXT[r][0]}</span>,
						},
						{ id: 'can', h: 'Can', className: 'whitespace-normal', cell: (r) => ROLE_TEXT[r][1] },
						{
							id: 'n',
							h: 'Members',
							className: 'w-24 tabular-nums',
							cell: (r) => members.data?.filter((m) => m.role === r).length ?? '—',
						},
					]}
				/>
				<ul className="space-y-0.5 border-t px-4 py-2.5 text-[12px] text-muted-foreground">
					<li>{OWNER_ONLY}</li>
					<li>A workspace always keeps at least one owner.</li>
				</ul>
			</Panel>

			<InviteDialog w={w} open={inviting} onOpenChange={setInviting} />
			<Confirm
				open={removing != null}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${lastRemoving?.email} from ${w.name}?`}
				desc="They lose access to this workspace straight away. Their account stays on the installation, and anything they changed stays in Activity."
				action="Remove"
				onConfirm={async () => {
					if (!removing) return
					await api(`/api/v1/workspaces/${w.id}/members/${removing.userId}`, { method: 'DELETE' })
					await refresh()
					toast.success(`${removing.email} was removed from ${w.name}.`)
				}}
			/>
			<Confirm
				open={revoking != null}
				onOpenChange={(o) => !o && setRevoking(null)}
				title={`Revoke the invite for ${lastRevoking?.email}?`}
				desc="The link stops working straight away. You can invite them again later."
				action="Revoke"
				onConfirm={async () => {
					if (!revoking) return
					await api(`/api/v1/workspaces/${w.id}/invites/${revoking.id}`, { method: 'DELETE' })
					await qc.invalidateQueries({ queryKey: ['invites', w.id] })
					toast.success(`Invite for ${revoking.email} revoked.`)
				}}
			/>
		</>
	)
}

/* ---------- Invite ---------- */

type Sent = { email: string; link?: string; error?: string }

function InviteDialog({
	w,
	open,
	onOpenChange,
}: {
	w: MyWorkspace
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-lg">
				{open && <Invite w={w} close={() => onOpenChange(false)} />}
			</DialogContent>
		</Dialog>
	)
}

function Invite({ w, close }: { w: MyWorkspace; close: () => void }) {
	const qc = useQueryClient()
	const [emails, setEmails] = useState('')
	const [role, setRole] = useState<Role>('developer')
	const [busy, setBusy] = useState(false)
	const [sent, setSent] = useState<Sent[] | null>(null)
	const list = emails
		.split(/[\s,;]+/)
		.map((e) => e.trim())
		.filter(Boolean)
	const valid = list.length > 0 && list.every((e) => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(e))
	const roles = ROLES.filter((r) => w.role === 'owner' || r !== 'owner')

	if (sent)
		return (
			<>
				<DialogHeader>
					<DialogTitle>Send {sent.length === 1 ? 'this link' : 'these links'}</DialogTitle>
					<DialogDescription>
						Stackstead does not send email yet, so send each person their link yourself. Each works once, for
						7 days, and is not shown again.
					</DialogDescription>
				</DialogHeader>
				<ul className="space-y-3">
					{sent.map((x) => (
						<li key={x.email} className="text-[13px]">
							<p className="font-medium">{x.email}</p>
							{x.link ? (
								<div className="relative mt-1">
									<pre className="overflow-x-auto rounded-md bg-muted p-2.5 pr-20 font-mono text-[12px] break-all whitespace-pre-wrap">
										{x.link}
									</pre>
									<Button
										size="xs"
										variant="secondary"
										className="absolute top-2 right-2"
										onClick={() => copy(x.link as string)}
									>
										<CopyIcon data-icon="inline-start" />
										Copy
									</Button>
								</div>
							) : (
								<FormError>{x.error}</FormError>
							)}
						</li>
					))}
				</ul>
				<DialogFooter>
					<Button onClick={close}>Done</Button>
				</DialogFooter>
			</>
		)

	return (
		<>
			<DialogHeader>
				<DialogTitle>Invite to {w.name}</DialogTitle>
				<DialogDescription>
					You get a link for each person to send them. It works once and expires in 7 days.
				</DialogDescription>
			</DialogHeader>
			<form
				className="grid gap-4 text-[13px]"
				onSubmit={async (e) => {
					e.preventDefault()
					if (!valid) return
					setBusy(true)
					const out: Sent[] = []
					for (const email of list) {
						try {
							const r = await api<{ inviteUrl: string }>(`/api/v1/workspaces/${w.id}/invites`, {
								method: 'POST',
								body: { email, role },
							})
							out.push({ email, link: r.inviteUrl })
						} catch (err) {
							out.push({ email, error: err instanceof Error ? err.message : 'Could not invite.' })
						}
					}
					setBusy(false)
					await qc.invalidateQueries({ queryKey: ['invites', w.id] })
					setSent(out)
				}}
			>
				<div className="grid gap-1.5">
					<label htmlFor="inv-email" className="font-medium">
						Email addresses
					</label>
					<Input
						id="inv-email"
						autoFocus
						value={emails}
						onChange={(e) => setEmails(e.target.value)}
						placeholder="name@example.com, another@example.com"
					/>
					<p className="text-[12px] text-muted-foreground">Separate several with commas.</p>
				</div>
				<div className="grid gap-2">
					<span className="font-medium" id="inv-role">
						Role
					</span>
					<RadioGroup
						value={role}
						onValueChange={(v) => setRole(v as Role)}
						aria-labelledby="inv-role"
						className="gap-1.5"
					>
						{roles.map((r) => (
							<label
								key={r}
								htmlFor={`inv-role-${r}`}
								className={cn(
									'flex cursor-pointer items-start gap-2.5 rounded-md border p-2.5',
									role === r && 'border-foreground',
								)}
							>
								<RadioGroupItem id={`inv-role-${r}`} value={r} className="mt-0.5" />
								<span>
									<span className="font-medium">{ROLE_TEXT[r][0]}</span>
									<span className="block text-[12px] text-muted-foreground">{ROLE_TEXT[r][1]}</span>
								</span>
							</label>
						))}
					</RadioGroup>
					{w.role !== 'owner' && <p className="text-[12px] text-muted-foreground">{OWNER_ONLY}</p>}
				</div>
				<DialogFooter>
					<Button type="button" variant="outline" onClick={close}>
						Cancel
					</Button>
					<Button type="submit" disabled={!valid || busy}>
						{busy ? <Spinner data-icon="inline-start" /> : <UserPlusIcon data-icon="inline-start" />}
						Create invite link{list.length > 1 ? 's' : ''}
					</Button>
				</DialogFooter>
			</form>
		</>
	)
}

/* ---------- Leave ---------- */

function LeavePanel({ w }: { w: MyWorkspace }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const [leaving, setLeaving] = useState(false)
	// Only owners and admins can list members; anyone else is not an owner.
	const members = useQuery({ ...membersQuery(w.id), enabled: w.role === 'owner' })
	const onlyOwner = w.role === 'owner' && (members.data?.filter((m) => m.role === 'owner').length ?? 2) < 2
	return (
		<Panel title="Leave workspace">
			<div className="flex flex-wrap items-center justify-between gap-3">
				<p className="max-w-[60ch] text-[13px] text-muted-foreground">
					{onlyOwner
						? NEED_OWNER
						: `You lose access to ${w.name} straight away. An owner can invite you again.`}
				</p>
				{!onlyOwner && (
					<Button variant="destructive" size="sm" onClick={() => setLeaving(true)}>
						Leave {w.name}
					</Button>
				)}
			</div>
			<Confirm
				open={leaving}
				onOpenChange={setLeaving}
				title={`Leave ${w.name}?`}
				desc="You lose access straight away. An owner can invite you again."
				action="Leave workspace"
				typed={w.name}
				onConfirm={async () => {
					await api(`/api/v1/workspaces/${w.id}/leave`, { method: 'POST' })
					await qc.invalidateQueries({ queryKey: meQuery.queryKey })
					toast.success(`You left ${w.name}.`)
					navigate({ to: '/' })
				}}
			/>
		</Panel>
	)
}
