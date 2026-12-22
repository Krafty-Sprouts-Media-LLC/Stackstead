// The workspace's Settings, People (redesign/v6 more.js, peopleHTML): one line
// per person (their initials, email, two-step on or off, their role), the
// invites waiting, and Invite. Owners and admins change roles, remove people
// and revoke invites; admins are not offered the owner role.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import type { Member, PendingInvite, Role } from '@/api/types'
import { meQuery, useMe } from '@/auth/session'
import { Confirm, Pick, useLast } from '@/components/confirm'
import { Go } from '@/components/link'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { ago, when } from '@/lib/format'
import { ROLE_TEXT, ROLES } from '@/roles'
import {
	InviteDialog,
	invitesQuery,
	LeavePanel,
	membersQuery,
	type Sent,
	SentLinks,
} from '@/routes/settings/MembersSettings'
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
	// The invite field's example address: the viewer's own domain.
	const domain = me.data?.user.email.split('@')[1] ?? ''
	const invites = useQuery({ ...invitesQuery(w.id), enabled: admin })
	const [inviting, setInviting] = useState(false)
	// The inline field's address, handed to the invite dialog when Invite is pressed.
	const [draft, setDraft] = useState('')
	const [inviteRole, setInviteRole] = useState<Role>('developer')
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
	// Sending again makes a new link: emailed when there is mail, else shown
	// once to pass on. The earlier link stops working either way.
	const [resent, setResent] = useState<Sent[] | null>(null)
	const resend = useMutation({
		mutationFn: (i: PendingInvite) =>
			api<{ inviteUrl?: string; emailed?: boolean; emailError?: string }>(
				`/api/v1/workspaces/${w.id}/invites/${i.id}/resend`,
				{ method: 'POST' },
			),
		onSuccess: async (r, i) => {
			await qc.invalidateQueries({ queryKey: ['invites', w.id] })
			if (r.emailed) toast.success(`Invitation sent to ${i.email} again.`)
			else setResent([{ email: i.email, link: r.inviteUrl, emailed: false, emailError: r.emailError }])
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

	const ROW =
		'grid min-h-13.5 grid-cols-people items-center gap-3 border-b border-line max-md:grid-cols-people-narrow'
	return (
		<div>
			{admin && (
				<form
					className="flex flex-wrap gap-2 border-b border-line py-3.5"
					onSubmit={(e) => {
						e.preventDefault()
						setInviting(true)
					}}
				>
					<Input
						type="email"
						aria-label="Email to invite"
						placeholder={domain ? `Invite: name@${domain}` : undefined}
						value={draft}
						onChange={(e) => setDraft(e.target.value)}
						autoComplete="off"
						className="h-8.5 flex-field rounded-lg border-0 bg-surface px-2.75 py-0 leading-normal ring-1 ring-line-strong ring-inset"
					/>
					<Pick
						label="Role"
						value={inviteRole}
						onChange={(r) => setInviteRole(r as Role)}
						options={roleOptions}
						className="w-auto gap-0 border-0 bg-surface px-2.75 py-0 text-sm ring-1 ring-line-strong ring-inset h-8.5! rounded-lg!"
					/>
					<Button type="submit" size="sm" className="gap-1.75">
						Invite
					</Button>
				</form>
			)}
			<ul aria-label="People" className="m-0 list-none p-0">
				{members.data.map((m) => {
					const fixed = !admin || (m.role === 'owner' && !isOwner) || m.userId === myId
					return (
						<li key={m.userId} className={ROW}>
							<span
								aria-hidden="true"
								className="grid size-7 shrink-0 place-items-center rounded-avatar bg-fill-2 text-tag font-semibold text-ink"
							>
								{initials(m.email)}
							</span>
							<span className="min-w-0">
								<b className="block truncate font-medium">
									{m.email}
									{m.userId === myId && ' (you)'}
								</b>
								<span className="block truncate text-note text-ink-3">
									Last signed in {m.lastLoginAt ? ago(m.lastLoginAt) : 'never'}
									{m.emailConfirmed === false && '; email not confirmed'}
								</span>
							</span>
							<span>
								{m.totpEnabled ? (
									<Tag className="bg-ok-soft text-ok-ink">Two-step on</Tag>
								) : (
									<Tooltip>
										<TooltipTrigger render={<span />}>
											<Tag className="bg-warn-soft text-warn-ink">Two-step off</Tag>
										</TooltipTrigger>
										<TooltipContent>Developers can still deploy; owners must use it</TooltipContent>
									</Tooltip>
								)}
							</span>
							{fixed ? (
								<span className="text-right text-more text-ink-2">{ROLE_TEXT[m.role][0]}</span>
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
								<span />
							)}
						</li>
					)
				})}
				{(invites.data ?? []).map((i) => (
					<li key={i.id} className={ROW}>
						<span
							aria-hidden="true"
							className="grid size-7 shrink-0 place-items-center rounded-full border border-dashed border-line-strong text-note text-ink-3"
						>
							{initials(i.email)}
						</span>
						<span className="min-w-0">
							<b className="block truncate font-medium">{i.email}</b>
							<span className="block truncate text-note text-ink-3">
								Invited as {ROLE_TEXT[i.role][0]} {ago(i.createdAt)},{' '}
								{i.emailedAt ? 'by email' : 'by a link you passed on'}; the link works until{' '}
								{when(i.expiresAt)}
							</span>
						</span>
						<span>
							<Tag>Waiting</Tag>
						</span>
						{i.role === 'owner' && !isOwner ? (
							<span />
						) : (
							<Button
								size="sm"
								variant="ghost"
								disabled={resend.isPending}
								aria-label={`Send the invitation to ${i.email} again`}
								onClick={() => resend.mutate(i)}
							>
								Send again
							</Button>
						)}
						<Button size="sm" variant="ghost" onClick={() => setRevoking(i)}>
							Revoke
						</Button>
					</li>
				))}
			</ul>
			<p className="py-2.5 pb-3.5 text-note text-ink-3">
				Owners can do everything. Admins everything but delete the workspace. Developers deploy and read logs.
				Viewers only look.
			</p>
			{/* Instance admins, who run the whole installation, are made elsewhere (#1779). Its own line, so the
			    roles sentence stays the drawing's one line. */}
			<p className="-mt-2 pb-3.5 text-note text-ink-3">
				These roles are for {w.name} only; instance admins run the whole installation and its control server.{' '}
				{me.data?.user.instanceAdmin ? (
					<>
						Make one under{' '}
						<Go href={`/${w.id}/control/settings?sec=people`} className="text-brand">
							People on this installation
						</Go>{' '}
						on the control server's page.
					</>
				) : (
					'An instance admin makes another, from the control server’s page.'
				)}
			</p>
			<div className="pb-3.5">
				<LeavePanel w={w} />
			</div>
			<Dialog open={resent != null} onOpenChange={(o) => !o && setResent(null)}>
				<DialogContent className="sm:max-w-lg">
					{resent && <SentLinks sent={resent} close={() => setResent(null)} />}
				</DialogContent>
			</Dialog>
			<InviteDialog
				w={w}
				open={inviting}
				onOpenChange={(o) => {
					setInviting(o)
					if (!o) setDraft('')
				}}
				initial={draft}
				initialRole={inviteRole}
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
