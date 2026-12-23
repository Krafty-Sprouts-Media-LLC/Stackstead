// Accepting an invite (/invite/<token>). What the person sees depends on
// whether the invited email already has an account and who is signed in:
// - no account yet: choose a password, and the account is created;
// - account, signed in as that person: join with one click;
// - account, signed in as someone else: sign out first;
// - account, not signed in: sign in, then come back here.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import type { InviteAccepted, InviteInfo } from '@/api/types'
import {
	AUTH_LINK,
	AuthField,
	AuthGo,
	AuthLayout,
	AuthText,
	FormError,
	MIN_PASSWORD,
	Notice,
	PasswordHint,
} from '@/auth/layout'
import { meQuery } from '@/auth/session'
import { FactRows } from '@/components/fact-rows'
import { ROLE_TEXT } from '@/roles'
import { Loading } from '@/routes/auth/Loading'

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
			// The dashboard addresses a workspace by its short name, as meQuery does.
			navigate({ to: '/$ws', params: { ws: res.workspace.slug || res.workspace.id } })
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
			<AuthLayout
				icon="clock"
				title="This invite cannot be used"
				footer={
					<Link to="/signin" className={AUTH_LINK}>
						Back to sign in
					</Link>
				}
			>
				{used ? (
					<Notice
						title="This invite link was already used or has expired"
						text="Invite links work once and expire after 7 days. Ask whoever invited you for a new one."
					/>
				) : (
					<>
						<FormError>{invite.error.message}</FormError>
						<AuthGo variant="outline" onClick={() => invite.refetch()}>
							Try again
						</AuthGo>
					</>
				)}
			</AuthLayout>
		)
	}

	const info = invite.data
	const [roleLabel, roleText] = ROLE_TEXT[info.role] ?? [info.role, '']
	const signedInAs = me.data?.user.email
	const isInvitee = signedInAs?.toLowerCase() === info.email.toLowerCase()

	return (
		<AuthLayout
			icon="users"
			title={`Join ${info.workspace}`}
			say="One workspace for your team."
			desc={
				<>
					You are invited to <b className="font-name text-ink">{info.workspace}</b> on this control server.
				</>
			}
		>
			<FactRows
				rows={[['You join as', roleLabel], ...(roleText ? [['You can', roleText] as [string, string]] : [])]}
			/>

			{!info.hasAccount && (
				<form
					className="grid gap-4.5"
					onSubmit={(e) => {
						e.preventDefault()
						if (pw.length >= MIN_PASSWORD) accept.mutate(pw)
					}}
				>
					<AuthField label="Your email" id="invite-email" type="email" value={info.email} disabled readOnly />
					<AuthField
						label="Choose a password"
						id="pw"
						type="password"
						autoComplete="new-password"
						value={pw}
						onChange={(e) => setPw(e.target.value)}
						autoFocus
						hint={<PasswordHint value={pw} />}
					/>
					<FormError>{accept.error?.message}</FormError>
					<AuthGo type="submit" disabled={pw.length < MIN_PASSWORD} busy={accept.isPending}>
						Join {info.workspace}
					</AuthGo>
					<AuthText>This link works once and ends 7 days after it was sent.</AuthText>
				</form>
			)}

			{info.hasAccount && isInvitee && (
				<>
					<FormError>{accept.error?.message}</FormError>
					<AuthGo busy={accept.isPending} onClick={() => accept.mutate(undefined)}>
						Join {info.workspace}
					</AuthGo>
				</>
			)}

			{info.hasAccount && !signedInAs && (
				<>
					<AuthText>
						You already have an account with this email. Sign in, and you come straight back here to join.
					</AuthText>
					<AuthGo onClick={() => navigate({ to: '/signin', search: { redirect: here, email: info.email } })}>
						Sign in to accept
					</AuthGo>
				</>
			)}

			{info.hasAccount && signedInAs && !isInvitee && (
				<>
					<AuthText>
						You're signed in as <b className="font-name text-ink">{signedInAs}</b>. This invite is for{' '}
						<b className="font-name text-ink">{info.email}</b>, so it cannot be accepted from this account.
					</AuthText>
					<FormError>{signOut.error?.message}</FormError>
					<AuthGo variant="outline" busy={signOut.isPending} onClick={() => signOut.mutate()}>
						Sign out and continue as {info.email}
					</AuthGo>
				</>
			)}
		</AuthLayout>
	)
}
