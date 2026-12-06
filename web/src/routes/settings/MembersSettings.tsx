// Settings, Members (v6): the people in this workspace, their roles, pending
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
import { copy } from '@/components/copy'
import { Empty } from '@/components/empty'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { type Col, Table } from '@/components/table'
import { Tag } from '@/components/tag'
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

export const membersQuery = (ws: string) => ({
	queryKey: ['members', ws],
	queryFn: () => api<{ members: Member[] }>(`/api/v1/workspaces/${ws}/members`).then((r) => r.members),
})
export const invitesQuery = (ws: string) => ({
	queryKey: ['invites', ws],
	queryFn: () => api<{ invites: PendingInvite[] }>(`/api/v1/workspaces/${ws}/invites`).then((r) => r.invites),
})

/** Loading, failed or the content, for a section's body. */
function Loaded<T>({ q, children }: { q: ReturnType<typeof useQuery<T>>; children: (data: T) => ReactNode }) {
	if (q.isPending)
		return (
			<div className="space-y-2" role="status" aria-label="Loading">
				<Skeleton className="h-8 w-full" />
				<Skeleton className="h-8 w-full" />
			</div>
		)
	if (q.isError)
		return (
			<div className="space-y-3">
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
		<div className="grid min-w-0 gap-10">
			{manage ? (
				<ManageMembers w={w} />
			) : (
				<Empty
					title="Only owners and admins manage members"
					text={`You are a ${ROLE_TEXT[w.role][0]} in ${w.name}. Ask an owner to change roles or invite people.`}
				/>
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

	const memberCols: Col<Member>[] = [
		{
			id: 'person',
			h: 'Person',
			cell: (m) => (
				<span className="inline-flex min-w-0 items-center gap-1.5">
					<span className="font-medium break-all">{m.email}</span>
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
						className="w-30"
						disabled={setRole.isPending}
					/>
				),
		},
		{
			id: '2fa',
			h: 'Two-step',
			cell: (m) =>
				m.totpEnabled ? <StateWord tone="ok">On</StateWord> : <StateWord tone="warn">Off</StateWord>,
		},
		{
			id: 'last',
			h: 'Last sign-in',
			cell: (m) => <span className="whitespace-nowrap">{m.lastLoginAt ? ago(m.lastLoginAt) : 'Never'}</span>,
		},
		{
			id: 'actions',
			h: <span className="sr-only">Change</span>,
			className: 'w-10 text-right',
			cell: (m) =>
				m.userId === myId || (m.role === 'owner' && !isOwner) ? null : (
					<DropdownMenu>
						<DropdownMenuTrigger
							render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${m.email}`} />}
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
	]

	const inviteCols: Col<PendingInvite>[] = [
		{ id: 'email', h: 'Email', cell: (i) => <span className="font-medium break-all">{i.email}</span> },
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
			h: <span className="sr-only">Change</span>,
			className: 'text-right',
			cell: (i) =>
				i.role === 'owner' && !isOwner ? null : (
					<Button size="sm" variant="outline" onClick={() => setRevoking(i)}>
						Revoke
					</Button>
				),
		},
	]

	const roleCols: Col<Role>[] = [
		{
			id: 'role',
			h: 'Role',
			className: 'w-28',
			cell: (r) => <span className="font-medium">{ROLE_TEXT[r][0]}</span>,
		},
		{ id: 'can', h: 'Can', cell: (r) => ROLE_TEXT[r][1] },
		{
			id: 'n',
			h: 'Members',
			className: 'w-24 tabular-nums',
			cell: (r) => members.data?.filter((m) => m.role === r).length ?? '—',
		},
	]

	return (
		<>
			<Section
				title="Members"
				count={members.data?.length}
				hint="Members belong to this workspace only. Their role decides what they can see and do here."
				action={
					<Button size="sm" onClick={() => setInviting(true)}>
						<UserPlusIcon data-icon="inline-start" />
						Invite
					</Button>
				}
			>
				<Loaded q={members}>
					{(list) => (
						<Table
							label="Members"
							rows={list}
							rowKey={(m) => m.userId}
							empty="Nothing here yet."
							cols={memberCols}
						/>
					)}
				</Loaded>
			</Section>

			<Section
				title="Pending invites"
				count={invites.data?.length || undefined}
				note="Invite links are stored scrambled, so they cannot be shown again. If someone lost theirs, revoke it and invite them again."
			>
				<Loaded q={invites}>
					{(list) => (
						<Table
							label="Pending invites"
							rows={list}
							rowKey={(i) => i.id}
							empty="No pending invites."
							cols={inviteCols}
						/>
					)}
				</Loaded>
			</Section>

			<Section title="Roles">
				<Table label="Roles" rows={[...ROLES]} rowKey={(r) => r} empty="Nothing here yet." cols={roleCols} />
				<ul className="mt-2.5 space-y-0.5 text-note text-ink-3">
					<li>{OWNER_ONLY}</li>
					<li>A workspace always keeps at least one owner.</li>
				</ul>
			</Section>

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

function sentTitle(sent: { emailed?: boolean; link?: string }[]): string {
	const made = sent.filter((x) => x.link || x.emailed)
	if (made.length > 0 && made.every((x) => x.emailed))
		return made.length === 1 ? 'Invitation sent' : 'Invitations sent'
	return sent.length === 1 ? 'Send this link' : 'Send these links'
}

export type Sent = { email: string; link?: string; error?: string; emailed?: boolean; emailError?: string }

export function InviteDialog({
	w,
	open,
	onOpenChange,
	initial,
	initialRole,
}: {
	w: MyWorkspace
	open: boolean
	onOpenChange: (o: boolean) => void
	/** Addresses already typed on the page, shown in the dialog. */
	initial?: string
	/** The role chosen on the page, which the dialog starts with. */
	initialRole?: Role
}) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-lg">
				{open && (
					<Invite w={w} close={() => onOpenChange(false)} initial={initial} initialRole={initialRole} />
				)}
			</DialogContent>
		</Dialog>
	)
}

function Invite({
	w,
	close,
	initial,
	initialRole,
}: {
	w: MyWorkspace
	close: () => void
	initial?: string
	initialRole?: Role
}) {
	const qc = useQueryClient()
	const [emails, setEmails] = useState(initial ?? '')
	const [role, setRole] = useState<Role>(initialRole ?? 'developer')
	const [busy, setBusy] = useState(false)
	const [sent, setSent] = useState<Sent[] | null>(null)
	const list = emails
		.split(/[\s,;]+/)
		.map((e) => e.trim())
		.filter(Boolean)
	const valid = list.length > 0 && list.every((e) => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(e))
	const roles = ROLES.filter((r) => w.role === 'owner' || r !== 'owner')

	if (sent) return <SentLinks sent={sent} close={close} />

	return (
		<>
			<DialogHeader>
				<DialogTitle>Invite to {w.name}</DialogTitle>
				<DialogDescription>
					Each person gets their link by email when a mail service is set up; without one, you get the link to
					pass on. It works once and expires in 7 days.
				</DialogDescription>
			</DialogHeader>
			<form
				className="grid gap-4 text-ui"
				onSubmit={async (e) => {
					e.preventDefault()
					if (!valid) return
					setBusy(true)
					const out: Sent[] = []
					for (const email of list) {
						try {
							const r = await api<{ inviteUrl?: string; emailed?: boolean; emailError?: string }>(
								`/api/v1/workspaces/${w.id}/invites`,
								{ method: 'POST', body: { email, role } },
							)
							out.push({ email, link: r.inviteUrl, emailed: r.emailed, emailError: r.emailError })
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
					<p className="text-note text-ink-3">Separate several with commas.</p>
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
									'flex cursor-pointer items-start gap-2.5 rounded-lg border border-line p-2.5',
									role === r && 'border-brand bg-brand-soft',
								)}
							>
								<RadioGroupItem id={`inv-role-${r}`} value={r} className="mt-0.5" />
								<span className="min-w-0">
									<span className="font-medium">{ROLE_TEXT[r][0]}</span>
									<span className="block text-note text-ink-3">{ROLE_TEXT[r][1]}</span>
								</span>
							</label>
						))}
					</RadioGroup>
					{w.role !== 'owner' && <p className="text-note text-ink-3">{OWNER_ONLY}</p>}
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

export function LeavePanel({ w }: { w: MyWorkspace }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const [leaving, setLeaving] = useState(false)
	// Only owners and admins can list members; anyone else is not an owner.
	const members = useQuery({ ...membersQuery(w.id), enabled: w.role === 'owner' })
	const onlyOwner = w.role === 'owner' && (members.data?.filter((m) => m.role === 'owner').length ?? 2) < 2
	return (
		<Section title="Leave workspace">
			<div className="flex flex-wrap items-center justify-between gap-3">
				<p className="max-w-155 min-w-0 text-ink-2">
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
		</Section>
	)
}

/** What inviting, or sending an invitation again, did for each address: sent
 * by email (the link is then shown to no one, #11), or a link to pass on. */
export function SentLinks({ sent, close }: { sent: Sent[]; close: () => void }) {
	return (
		<>
			<DialogHeader>
				<DialogTitle>{sentTitle(sent)}</DialogTitle>
				<DialogDescription>
					{sent.every((x) => !x.link)
						? sent.some((x) => x.emailed)
							? 'Each person got their link by email. It works once, for 7 days.'
							: 'No invitation was made.'
						: sent.some((x) => x.emailed)
							? 'Send the links that were not emailed yourself. Each works once, for 7 days, and is not shown again.'
							: 'Send each person their link yourself. Each works once, for 7 days, and is not shown again.'}
				</DialogDescription>
			</DialogHeader>
			<ul className="min-w-0 space-y-3">
				{sent.map((x) => (
					<li key={x.email} className="min-w-0 text-ui">
						<p className="font-medium break-all">{x.email}</p>
						{x.emailed && <p className="text-note text-ok-ink">Sent to {x.email}</p>}
						{x.emailError && <p className="text-note text-warn-ink">{x.emailError}</p>}
						{x.link ? (
							<div className="relative mt-1">
								<pre className="overflow-x-auto rounded-lg bg-sunken p-2.5 pr-20 font-mono text-note break-all whitespace-pre-wrap ring-1 ring-line">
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
							x.error && <FormError>{x.error}</FormError>
						)}
					</li>
				))}
			</ul>
			<DialogFooter>
				<Button onClick={close}>Done</Button>
			</DialogFooter>
		</>
	)
}
