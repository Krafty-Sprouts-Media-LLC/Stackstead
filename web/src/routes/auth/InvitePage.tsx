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
import type { InviteAccepted, InviteInfo } from '@/api/types'
import { AuthLayout, FormError, MIN_PASSWORD, Notice, PasswordHint } from '@/auth/layout'
import { meQuery } from '@/auth/session'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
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
			<AuthLayout title="This invite cannot be used">
				{used ? (
					<Notice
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
		<AuthLayout
			title="You’re invited"
			desc={
				<>
					You are invited to <span className="font-medium text-ink">{info.workspace}</span> on this control
					server.
				</>
			}
		>
			<dl className="mb-3.5 rounded-xl bg-surface px-3.5 py-0.5 text-ui ring-1 ring-line ring-inset">
				<div className="flex justify-between gap-4 border-b border-line py-2.5">
					<dt className="text-ink-3">You join as</dt>
					<dd className="font-medium">{roleLabel}</dd>
				</div>
				<div className="flex justify-between gap-4 py-2.5">
					<dt className="shrink-0 text-ink-3">You can</dt>
					<dd className="text-right">{roleText}</dd>
				</div>
			</dl>

			{!info.hasAccount && (
				<form
					onSubmit={(e) => {
						e.preventDefault()
						if (pw.length >= MIN_PASSWORD) accept.mutate(pw)
					}}
				>
					<FieldGroup className="gap-3.5">
						<Field>
							<FieldLabel htmlFor="invite-email">Your email</FieldLabel>
							<Input
								className="h-9 bg-surface"
								id="invite-email"
								type="email"
								value={info.email}
								disabled
								readOnly
							/>
						</Field>
						<Field>
							<FieldLabel htmlFor="pw">Choose a password</FieldLabel>
							<Input
								className="h-9 bg-surface"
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
						<Button
							type="submit"
							size="lg"
							disabled={pw.length < MIN_PASSWORD || accept.isPending}
							className="h-9.5 w-full"
						>
							{accept.isPending && <Spinner data-icon="inline-start" />}
							Join {info.workspace}
						</Button>
						<p className="text-note text-ink-3">This link works once and ends 7 days after it was sent.</p>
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
					<p className="text-ui">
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
					<p className="text-ui">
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
