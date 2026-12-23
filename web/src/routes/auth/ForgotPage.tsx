// "Forgot your password?": ask for a password link by email. Offered only
// when the installation has a mail service. The answer is the same for every
// address, so it never says whether one has an account.
import { useMutation } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { api } from '@/api/client'
import { AUTH_LINK, AuthField, AuthGo, AuthLayout, AuthNote, AuthText } from '@/auth/layout'

/** The "Forgot your password?" screen; email prefills the field. */
export function ForgotPage({ email: initialEmail = '' }: { email?: string }) {
	const [email, setEmail] = useState(initialEmail)
	const ask = useMutation({
		mutationFn: (address: string) =>
			api<{ message: string }>('/api/v1/auth/forgot', { method: 'POST', body: { email: address } }),
	})
	const back = (
		<Link to="/signin" className={AUTH_LINK}>
			Back to sign in
		</Link>
	)
	if (ask.isSuccess)
		return (
			<AuthLayout icon="okc" title="Check your email" footer={back}>
				<AuthNote tone="ok">{ask.data.message}</AuthNote>
				<AuthText>
					It works once, for 30 minutes. Nothing arrived? Check the address, or ask an instance admin to set a
					new password.
				</AuthText>
			</AuthLayout>
		)
	return (
		<AuthLayout
			icon="key"
			title="Forgot your password?"
			desc="We email you a link to set a new one."
			footer={back}
		>
			<form
				className="grid gap-4"
				onSubmit={(e) => {
					e.preventDefault()
					ask.mutate(email.trim())
				}}
			>
				{ask.error && <AuthNote tone="bad">{ask.error.message}</AuthNote>}
				<AuthField
					label="Email"
					id="email"
					type="email"
					autoComplete="username"
					value={email}
					onChange={(e) => setEmail(e.target.value)}
					autoFocus
					required
				/>
				<AuthGo type="submit" busy={ask.isPending}>
					Email me a link
				</AuthGo>
			</form>
		</AuthLayout>
	)
}
