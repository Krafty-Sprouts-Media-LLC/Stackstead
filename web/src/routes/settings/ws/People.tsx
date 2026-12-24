// The workspace's Settings, People (redesign/v10-refresh refresh-access.js people7): Invite, with what the
// chosen role may do; the invites waiting, then one line per person (their initials, email, role, and
// two-step on or off), to find by email or role; and what each role may do. Owners and admins change roles, remove people
// and revoke invites; admins are not offered the owner role.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import type { Member, PendingInvite, Role } from '@/api/types'
import { meQuery, useMe } from '@/auth/session'
import { Confirm, Pick, useLast } from '@/components/confirm'
import { FindBox } from '@/components/find-box'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Amount, StateBadge } from '@/components/panel'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { ago, when } from '@/lib/format'
import { cn } from '@/lib/utils'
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

/** A person's line: their face, email, role, and state with what can be done. */
const ROW =
	'grid grid-cols-person items-center gap-3.5 border-t border-line py-4.25 @max-host-s:grid-cols-person-s @max-host-s:gap-2.25'
const REST = 'text-more @max-host-s:col-start-2 @max-host-s:justify-self-start'
const FACE =
	'grid size-9 shrink-0 place-items-center rounded-half bg-brand-soft text-fine font-semibold text-brand'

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
	const [query, setQuery] = useState('')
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

	const find = query.trim().toLowerCase()
	const hit = (email: string, role: Role) => `${email} ${ROLE_TEXT[role][0]}`.toLowerCase().includes(find)
	const people = members.data.filter((m) => hit(m.email, m.role))
	const waiting = invites.data ?? []
	const asked = waiting.filter((i) => hit(i.email, i.role))
	return (
		<div className="@container py-5.5">
			{admin && (
				<section
					aria-label="Invite a teammate"
					data-match="invite-box"
					className="rounded-12 border border-line bg-bg p-5"
				>
					<h3 className="text-sec font-switch tracking-say">Invite a teammate</h3>
					<form
						data-match="invite-form"
						className="mt-4 mb-2.5 grid grid-cols-invite items-end gap-3 @max-host-s:grid-cols-invite-s"
						onSubmit={(e) => {
							e.preventDefault()
							setInviting(true)
						}}
					>
						<label
							htmlFor="invite-email"
							className="grid min-w-0 gap-1.5 text-more text-ink-2 @max-host-s:col-span-full"
						>
							Email address
							<Input
								id="invite-email"
								type="email"
								placeholder={domain ? `name@${domain}` : undefined}
								value={draft}
								onChange={(e) => setDraft(e.target.value)}
								autoComplete="off"
								className="h-9.5 rounded-9 px-2.75 text-ink"
							/>
						</label>
						<div className="grid min-w-0 gap-1.5 text-more text-ink-2">
							<span aria-hidden>Role</span>
							<Pick
								label="Role"
								value={inviteRole}
								onChange={(r) => setInviteRole(r as Role)}
								options={roleOptions}
								className="h-9.5! w-full rounded-9! bg-surface text-ink"
							/>
						</div>
						<Button type="submit" className="h-9.5">
							<Glyph name="plus" />
							Invite
						</Button>
					</form>
					<p className="text-more leading-edit text-ink-2">{ROLE_TEXT[inviteRole][1]}</p>
				</section>
			)}
			<header className="mt-5.5 mb-3.5 flex flex-wrap items-center justify-between gap-3">
				<h3 className="flex items-center gap-2 text-sec font-switch tracking-say">
					Members
					<Amount>{members.data.length}</Amount>
					{waiting.length > 0 && (
						<span className="text-more font-normal tracking-normal text-ink-3">{waiting.length} pending</span>
					)}
				</h3>
				<FindBox
					label="Find a person or role"
					value={query}
					onChange={setQuery}
					className="w-65 max-w-full"
				/>
			</header>
			<ul aria-label="People" className="m-0 list-none p-0">
				{asked.map((i) => (
					<li key={i.id} data-match="person-waiting" className={ROW}>
						<span aria-hidden="true" className={FACE}>
							<Glyph name="mail" size="sm" />
						</span>
						<span className="min-w-0 wrap-anywhere">
							<b className="block text-sline font-item-on">{i.email}</b>
							<span className="block text-note text-ink-3">
								Invited {ago(i.createdAt)}, {i.emailedAt ? 'by email' : 'by a link you passed on'}; the link
								works until {when(i.expiresAt)}
							</span>
						</span>
						<span className={cn(REST, 'text-ink-2')}>{ROLE_TEXT[i.role][0]}</span>
						<span
							className={cn(REST, 'flex flex-wrap items-center justify-end gap-1 @max-host-s:justify-start')}
						>
							<StateBadge tone="off">Waiting</StateBadge>
							{!(i.role === 'owner' && !isOwner) && (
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
						</span>
					</li>
				))}
				{people.map((m) => {
					const fixed = !admin || (m.role === 'owner' && !isOwner) || m.userId === myId
					return (
						<li key={m.userId} data-match="member" className={ROW}>
							<span aria-hidden="true" className={FACE}>
								{initials(m.email)}
							</span>
							<span className="min-w-0 wrap-anywhere">
								<b className="block text-sline font-item-on">
									{m.email}
									{m.userId === myId && ' (you)'}
								</b>
								<span className="block text-note text-ink-3">
									Last signed in {m.lastLoginAt ? ago(m.lastLoginAt) : 'never'}
									{m.emailConfirmed === false && '; email not confirmed'}
								</span>
							</span>
							<span className={REST}>
								{fixed ? (
									ROLE_TEXT[m.role][0]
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
							</span>
							<span
								className={cn(
									REST,
									'flex flex-wrap items-center justify-end gap-1 @max-host-s:justify-start',
								)}
							>
								<StateBadge tone={m.totpEnabled ? 'ok' : 'warn'}>
									{m.totpEnabled ? 'Two-step on' : 'Two-step off'}
								</StateBadge>
								{admin && m.userId !== myId && !(m.role === 'owner' && !isOwner) && (
									<Button
										variant="ghost"
										size="sm"
										className="text-err-ink"
										aria-label={`Remove ${m.email} from ${w.name}`}
										onClick={() => setRemoving(m)}
									>
										Remove
									</Button>
								)}
							</span>
						</li>
					)
				})}
			</ul>
			{people.length + asked.length === 0 && (
				<p className="border-t border-line py-5 text-center text-ink-3">
					No one matches. Try another email or role.
				</p>
			)}
			<details className="border-t border-line pt-4 text-more leading-edit text-ink-2">
				<summary className="mb-2.25 w-fit cursor-pointer font-medium text-brand">Compare roles</summary>
				{ROLES.map((r) => (
					<p key={r}>
						<b className="font-name text-ink">{ROLE_TEXT[r][0]}</b> · {ROLE_TEXT[r][1]}
					</p>
				))}
			</details>
			{/* Instance admins, who run the whole installation, are made elsewhere (#1779). */}
			<p className="mt-3 mb-5.5 text-note text-ink-3">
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
			<LeavePanel w={w} />
			<Dialog open={resent != null} onOpenChange={(o) => !o && setResent(null)}>
				<DialogContent icon="users">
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
