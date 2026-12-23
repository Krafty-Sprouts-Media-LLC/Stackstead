// Setting a new password from a password link (/reset/<token>): one an
// instance admin hands out from Settings, People (one hour), or one the
// person asked for by email from Sign in (30 minutes). The link works once
// and signs the person out everywhere.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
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

/** The password-link screen for one token. */
export function ResetPage({ token }: { token: string }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const [pw, setPw] = useState('')
	const [again, setAgain] = useState('')
	const reset = useMutation({
		mutationFn: (password: string) =>
			api('/api/v1/auth/reset', { method: 'POST', body: { token, password } }),
		onSuccess: () => {
			// Every session of this person was just ended, including this browser's.
			qc.clear()
			toast.success('Password changed. Sign in with your new password.')
			navigate({ to: '/signin' })
		},
	})

	// The form only sends a long-enough, confirmed password, so a 422 here is
	// about the link itself.
	if (reset.error instanceof ApiError && reset.error.status === 422)
		return (
			<AuthLayout
				icon="clock"
				title="This link cannot be used"
				footer={
					<Link to="/signin" className={AUTH_LINK}>
						Back to sign in
					</Link>
				}
			>
				<Notice
					title="This password link was already used or has expired"
					text="Password links work once: 30 minutes when you asked for one by email, one hour from an instance admin. Ask for a new one."
				/>
			</AuthLayout>
		)

	const mismatch = again.length > 0 && again !== pw
	const ok = pw.length >= MIN_PASSWORD && pw === again
	return (
		<AuthLayout icon="key" title="Set a new password" desc="Choose a new password for your account.">
			<form
				className="grid gap-4"
				onSubmit={(e) => {
					e.preventDefault()
					if (ok) reset.mutate(pw)
				}}
			>
				<AuthField
					label="New password"
					id="pw"
					type="password"
					autoComplete="new-password"
					value={pw}
					onChange={(e) => setPw(e.target.value)}
					autoFocus
					hint={<PasswordHint value={pw} />}
				/>
				<AuthField
					label="Type it again"
					id="again"
					type="password"
					autoComplete="new-password"
					value={again}
					onChange={(e) => setAgain(e.target.value)}
					aria-invalid={mismatch || undefined}
					error={mismatch && 'The two passwords are different.'}
				/>
				<FormError>{reset.error?.message}</FormError>
				<AuthGo type="submit" disabled={!ok} busy={reset.isPending}>
					Set password
				</AuthGo>
				<AuthText>Every other place you are signed in is signed out. This link works once.</AuthText>
			</form>
		</AuthLayout>
	)
}
