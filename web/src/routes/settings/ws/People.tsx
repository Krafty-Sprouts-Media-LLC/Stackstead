// The workspace's Settings, People (redesign/v6 more.js, peopleHTML): one line
// per person (their initials, email, two-step on or off, their role), the
// invites waiting, and Invite. Owners and admins change roles, remove people
// and revoke invites; admins are not offered the owner role.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { UserPlusIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import type { Member, PendingInvite, Role } from '@/api/types'
import { meQuery, useMe } from '@/auth/session'
import { Confirm, Pick, useLast } from '@/components/confirm'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ago } from '@/lib/format'
import { ROLE_TEXT, ROLES } from '@/roles'
import { InviteDialog, invitesQuery, LeavePanel, membersQuery } from '@/routes/settings/MembersSettings'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const initials = (email: string) => {
	const name = email
		.split('@')[0]
		.split(/[._-]+/)
		.filter(Boolean)
	return (name.length > 1 ? name[0][0] + name[1][0] : email.slice(0, 2)).toUpperCase()
}

/** The People section. */
export function People() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const me = useMe()
	const admin = atLeast(w.role, 'admin')
	const isOwner = w.role === 'owner'
	const myId = me.data?.user.id
	const members = useQuery(membersQuery(w.id))
	const invites = useQuery({ ...invitesQuery(w.id), enabled: admin })
	const [inviting, setInviting] = useState(false)
	// The inline field's address, handed to the invite dialog when Invite is pressed.
	const [draft, setDraft] = useState('')
	const [removing, setRemoving] = useState<Member | null>(null)
	const [revoking, setRevoking] = useState<PendingInvite | null>(null)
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
	const roleOptions = ROLES.filter((r) => isOwner || r !== 'owner').map(
		(r) => [r, ROLE_TEXT[r][0]] as [string, string],
	)

	if (members.isError)
		return <p className="text-ink-2">The people could not be read. {members.error.message}</p>
	if (!members.data)
		return (
			<p role="status" className="text-ink-2">
				Looking at who is here…
			</p>
		)

	return (
		<div>
			<ul aria-label="People" className="divide-y divide-line">
				{members.data.map((m) => {
					const fixed = !admin || (m.role === 'owner' && !isOwner)
					return (
						<li key={m.userId} className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3">
							<span
								aria-hidden="true"
								className="grid size-8 shrink-0 place-items-center rounded-full bg-fill-2 text-tag font-semibold text-ink-2"
							>
								{initials(m.email)}
							</span>
							<span className="min-w-0 flex-1">
								<span className="flex flex-wrap items-center gap-2">
									<b className="font-medium break-all">{m.email}</b>
									{m.userId === myId && <Tag>You</Tag>}
								</span>
								<span className="text-note text-ink-3">
									Last signed in {m.lastLoginAt ? ago(m.lastLoginAt) : 'never'}
								</span>
							</span>
							<Tag className={m.totpEnabled ? 'bg-ok-soft text-ok-ink' : 'bg-warn-soft text-warn-ink'}>
								{m.totpEnabled ? 'Two-step on' : 'Two-step off'}
							</Tag>
							{fixed ? (
								<span className="w-30 text-right text-ui">{ROLE_TEXT[m.role][0]}</span>
							) : (
								<Pick
									label={`Role for ${m.email}`}
									value={m.role}
									onChange={(r) => r !== m.role && setRole.mutate({ m, role: r as Role })}
									options={roleOptions}
									className="w-30"
									disabled={setRole.isPending}
								/>
							)}
							{admin && m.userId !== myId && !(m.role === 'owner' && !isOwner) ? (
								<Button
									variant="ghost"
									size="sm"
									className="text-err-ink"
									aria-label={`Remove ${m.email} from ${w.name}`}
									onClick={() => setRemoving(m)}
								>
									Remove
								</Button>
							) : (
								<span className="w-16" />
							)}
						</li>
					)
				})}
				{(invites.data ?? []).map((i) => (
					<li key={i.id} className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3">
						<span
							aria-hidden="true"
							className="grid size-8 shrink-0 place-items-center rounded-full border border-dashed border-line-strong text-tag text-ink-3"
						>
							{initials(i.email)}
						</span>
						<span className="min-w-0 flex-1">
							<b className="font-medium break-all">{i.email}</b>
							<span className="block text-note text-ink-3">
								Invited as {ROLE_TEXT[i.role][0]} {ago(i.createdAt)}; the link works until{' '}
								{new Date(i.expiresAt).toLocaleDateString()}
							</span>
						</span>
						<Tag>Waiting</Tag>
						<Button size="sm" variant="ghost" onClick={() => setRevoking(i)}>
							Revoke
						</Button>
					</li>
				))}
			</ul>
			{admin && (
				<form
					className="mt-3 flex flex-wrap items-center gap-2"
					onSubmit={(e) => {
						e.preventDefault()
						setInviting(true)
					}}
				>
					<Input
						type="email"
						aria-label="Email to invite"
						placeholder="name@example.com"
						value={draft}
						onChange={(e) => setDraft(e.target.value)}
						className="w-72 max-w-full"
					/>
					<Button type="submit" size="sm">
						<UserPlusIcon data-icon="inline-start" />
						Invite
					</Button>
					<p className="w-full text-note text-ink-3">
						Invite links are stored scrambled, so they cannot be shown again. If someone lost theirs, revoke
						it and invite them again.
					</p>
				</form>
			)}
			<div className="mt-8">
				<LeavePanel w={w} />
			</div>
			<InviteDialog
				w={w}
				open={inviting}
				onOpenChange={(o) => {
					setInviting(o)
					if (!o) setDraft('')
				}}
				initial={draft}
			/>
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
		</div>
	)
}
