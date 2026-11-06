// Accepting an invite (/invite/<token>). What the person sees depends on
// whether the invited email already has an account and who is signed in:
// - no account yet: choose a password, and the account is created;
// - account, signed in as that person: join with one click;
// - account, signed in as someone else: sign out first;
// - account, not signed in: sign in, then come back here.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import type { InviteAccepted, InviteInfo, Role } from '@/api/types'
import { AuthLayout, FormError, MIN_PASSWORD, PasswordHint } from '@/auth/layout'
import { meQuery } from '@/auth/session'
import { EmptyState, Tag } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Loading } from './Loading'

/** What each role can do, in the words of the design (spec 9, roles). */
export const ROLE_TEXT: Record<Role, [label: string, text: string]> = {
	owner: ['Owner', 'Everything, including removing servers and deleting the workspace.'],
	admin: ['Admin', 'Everything except removing owners, removing servers and deleting the workspace.'],
	developer: [
		'Developer',
		'Deploy and change apps, read logs, use app terminals. No access to people, servers or integrations.',
	],
	viewer: [
		'Viewer',
		'See status, charts, uptime and backups. Cannot change anything, and cannot read logs or secret values.',
	],
}

/** The invite screen for one invite token. */
export function InvitePage({ token }: { token: string }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const here = `/invite/${encodeURIComponent(token)}`
	const invite = useQuery({
		queryKey: ['invite', token],
		queryFn: () => api<InviteInfo>(`/api/v1/invites/${encodeURIComponent(token)}`),
	})
	const me = useQuery({ ...meQuery, retry: false })
	const [pw, setPw] = useState('')

	const accept = useMutation({
		mutationFn: (password?: string) =>
			api<InviteAccepted>('/api/v1/invites/accept', { method: 'POST', body: { token, password } }),
		onSuccess: async (res) => {
			await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			toast.success(`You joined ${res.workspace.name}.`)
			navigate({ to: '/w/$ws', params: { ws: res.workspace.id } })
		},
	})
	const signOut = useMutation({
		mutationFn: () => api('/api/v1/auth/logout', { method: 'POST' }),
		onSuccess: () => {
			qc.clear()
			navigate({ to: '/signin', search: { redirect: here, email: invite.data?.email } })
		},
	})

	if (invite.isPending || me.isPending) return <Loading />
	if (invite.isError) {
		const used = invite.error instanceof ApiError && invite.error.status < 500 && invite.error.status !== 0
		return (
			<AuthLayout title="This invite cannot be used">
				{used ? (
					<EmptyState
						icon="ph-warning-circle"
						title="This invite link was already used or has expired"
						text="Invite links work once and expire after 7 days. Ask whoever invited you for a new one."
					/>
				) : (
					<div className="space-y-3">
						<FormError>{invite.error.message}</FormError>
						<Button variant="outline" onClick={() => invite.refetch()}>
							Try again
						</Button>
					</div>
				)}
			</AuthLayout>
		)
	}

	const info = invite.data
	const [roleLabel, roleText] = ROLE_TEXT[info.role] ?? [info.role, '']
	const signedInAs = me.data?.user.email
	const isInvitee = signedInAs?.toLowerCase() === info.email.toLowerCase()

	return (
		<AuthLayout title="You're invited" desc="You have been invited to a workspace on this control server.">
			<div className="mb-5 rounded-lg border bg-muted/40 p-3 text-[13px]">
				<p>
					<span className="font-medium">{info.email}</span> is invited to{' '}
					<span className="font-medium">{info.workspace}</span> as
				</p>
				<p className="mt-2 flex items-start gap-2">
					<Tag>{roleLabel}</Tag>
					<span className="text-muted-foreground">{roleText}</span>
				</p>
			</div>

			{!info.hasAccount && (
				<form
					onSubmit={(e) => {
						e.preventDefault()
						if (pw.length >= MIN_PASSWORD) accept.mutate(pw)
					}}
				>
					<FieldGroup className="gap-4">
						<Field>
							<FieldLabel htmlFor="pw">Choose a password</FieldLabel>
							<Input
								id="pw"
								type="password"
								autoComplete="new-password"
								value={pw}
								onChange={(e) => setPw(e.target.value)}
								autoFocus
							/>
							<FieldDescription>
								<PasswordHint value={pw} />
							</FieldDescription>
						</Field>
						<FormError>{accept.error?.message}</FormError>
						<Button type="submit" disabled={pw.length < MIN_PASSWORD || accept.isPending} className="w-full">
							{accept.isPending && <Spinner data-icon="inline-start" />}
							Create account and join
						</Button>
					</FieldGroup>
				</form>
			)}

			{info.hasAccount && isInvitee && (
				<div className="space-y-3">
					<FormError>{accept.error?.message}</FormError>
					<Button className="w-full" disabled={accept.isPending} onClick={() => accept.mutate(undefined)}>
						{accept.isPending && <Spinner data-icon="inline-start" />}
						Join {info.workspace}
					</Button>
				</div>
			)}

			{info.hasAccount && !signedInAs && (
				<div className="space-y-3">
					<p className="text-[13px]">
						You already have an account with this email. Sign in, and you come straight back here to join.
					</p>
					<Button
						className="w-full"
						onClick={() => navigate({ to: '/signin', search: { redirect: here, email: info.email } })}
					>
						Sign in to accept
					</Button>
				</div>
			)}

			{info.hasAccount && signedInAs && !isInvitee && (
				<div className="space-y-3">
					<p className="text-[13px]">
						You're signed in as <span className="font-medium">{signedInAs}</span>. This invite is for{' '}
						<span className="font-medium">{info.email}</span>, so it cannot be accepted from this account.
					</p>
					<FormError>{signOut.error?.message}</FormError>
					<Button
						className="w-full"
						variant="outline"
						disabled={signOut.isPending}
						onClick={() => signOut.mutate()}
					>
						{signOut.isPending && <Spinner data-icon="inline-start" />}
						Sign out and continue as {info.email}
					</Button>
				</div>
			)}
		</AuthLayout>
	)
}
