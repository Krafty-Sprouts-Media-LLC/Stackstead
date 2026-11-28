// "Forgot your password?": ask for a password link by email. Offered only
// when the installation has a mail service. The answer is the same for every
// address, so it never says whether one has an account.
import { useMutation } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { api } from '@/api/client'
import { AuthLayout, AuthLinks, AuthNote } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'

/** The "Forgot your password?" screen; email prefills the field. */
export function ForgotPage({ email: initialEmail = '' }: { email?: string }) {
	const [email, setEmail] = useState(initialEmail)
	const ask = useMutation({
		mutationFn: (address: string) =>
			api<{ message: string }>('/api/v1/auth/forgot', { method: 'POST', body: { email: address } }),
	})
	const back = (
		<AuthLinks>
			<Link to="/signin" className="font-medium text-brand underline-offset-2 hover:underline">
				Back to sign in
			</Link>
		</AuthLinks>
	)
	if (ask.isSuccess)
		return (
			<AuthLayout title="Check your email">
				<div className="grid gap-3.5">
					<AuthNote tone="ok">{ask.data.message}</AuthNote>
					<p className="text-note text-ink-3">
						It works once, for 30 minutes. Nothing arrived? Check the address, or ask an instance admin to set
						a new password.
					</p>
					{back}
				</div>
			</AuthLayout>
		)
	return (
		<AuthLayout title="Forgot your password?" desc="We email you a link to set a new one.">
			<form
				onSubmit={(e) => {
					e.preventDefault()
					ask.mutate(email.trim())
				}}
			>
				<FieldGroup className="gap-3.5">
					{ask.error && <AuthNote tone="bad">{ask.error.message}</AuthNote>}
					<Field>
						<FieldLabel htmlFor="email">Email</FieldLabel>
						<Input
							className="h-9 bg-surface"
							id="email"
							type="email"
							autoComplete="username"
							value={email}
							onChange={(e) => setEmail(e.target.value)}
							autoFocus
							required
						/>
					</Field>
					<Button type="submit" size="lg" disabled={ask.isPending} className="h-9.5 w-full">
						{ask.isPending && <Spinner data-icon="inline-start" />}
						Email me a link
					</Button>
					{back}
				</FieldGroup>
			</form>
		</AuthLayout>
	)
}
