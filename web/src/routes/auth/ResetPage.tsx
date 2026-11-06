// Setting a new password from a password link (/reset/<token>), which an
// instance admin hands out from Settings, People. The link works once, for an
// hour, and signs the person out everywhere.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import { AuthLayout, FormError, MIN_PASSWORD, PasswordHint } from '@/auth/layout'
import { EmptyState } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'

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
			<AuthLayout title="This link cannot be used">
				<EmptyState
					icon="ph-warning-circle"
					title="This password link was already used or has expired"
					text="Password links work once, within one hour. Ask an instance admin for a new one."
				/>
			</AuthLayout>
		)

	const mismatch = again.length > 0 && again !== pw
	const ok = pw.length >= MIN_PASSWORD && pw === again
	return (
		<AuthLayout title="Set a new password" desc="This link works once, for one hour.">
			<form
				onSubmit={(e) => {
					e.preventDefault()
					if (ok) reset.mutate(pw)
				}}
			>
				<FieldGroup className="gap-4">
					<Field>
						<FieldLabel htmlFor="pw">New password</FieldLabel>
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
					<Field data-invalid={mismatch || undefined}>
						<FieldLabel htmlFor="again">Type it again</FieldLabel>
						<Input
							id="again"
							type="password"
							autoComplete="new-password"
							value={again}
							onChange={(e) => setAgain(e.target.value)}
							aria-invalid={mismatch || undefined}
						/>
						{mismatch && <FieldError>The two passwords are different.</FieldError>}
					</Field>
					<FormError>{reset.error?.message}</FormError>
					<Button type="submit" disabled={!ok || reset.isPending} className="w-full">
						{reset.isPending && <Spinner data-icon="inline-start" />}
						Set password
					</Button>
					<p className="text-[12px] text-muted-foreground">
						Every place you are signed in now is signed out, so only the new password works.
					</p>
				</FieldGroup>
			</form>
		</AuthLayout>
	)
}
