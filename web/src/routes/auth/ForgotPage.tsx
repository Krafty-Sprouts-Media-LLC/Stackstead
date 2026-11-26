// "Forgot your password?": ask for a password link by email. Offered only
// when the installation has a mail service. The answer is the same for every
// address, so it never says whether one has an account.
import { useMutation } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { api } from '@/api/client'
import { AuthLayout, FormError, Notice } from '@/auth/layout'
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
		<Link to="/signin" className="font-medium text-ink underline">
			Back to sign in
		</Link>
	)
	if (ask.isSuccess)
		return (
			<AuthLayout title="Check your email" footer={back}>
				<Notice
					title={ask.data.message}
					text="It works once, for 30 minutes. If nothing arrives, check the address, or ask an instance admin to set a new password."
				/>
			</AuthLayout>
		)
	return (
		<AuthLayout title="Forgot your password?" desc="We email you a link to set a new one." footer={back}>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					ask.mutate(email.trim())
				}}
			>
				<FieldGroup className="gap-4">
					<Field>
						<FieldLabel htmlFor="email">Email</FieldLabel>
						<Input
							id="email"
							type="email"
							autoComplete="username"
							value={email}
							onChange={(e) => setEmail(e.target.value)}
							autoFocus
							required
						/>
					</Field>
					<FormError>{ask.error?.message}</FormError>
					<Button type="submit" disabled={ask.isPending} className="w-full">
						{ask.isPending && <Spinner data-icon="inline-start" />}
						Send me a link
					</Button>
				</FieldGroup>
			</form>
		</AuthLayout>
	)
}
