// Sign in with email and password. With two-step sign-in on, the next step
// is the code; otherwise the person goes where they were heading.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { ApiError, api } from '@/api/client'
import type { LoginResult } from '@/api/types'
import { AuthLayout, FormError } from '@/auth/layout'
import { meQuery, setupStatusQuery } from '@/auth/session'
import { Button } from '@/components/ui/button'
import { Field, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'

/** The sign-in screen. redirect is where to go afterwards; email prefills the field. */
export function SignInPage({ redirect, email: initialEmail = '' }: { redirect: string; email?: string }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const [email, setEmail] = useState(initialEmail)
	const [pw, setPw] = useState('')
	const login = useMutation({
		mutationFn: (body: { email: string; password: string }) =>
			api<LoginResult>('/api/v1/auth/login', { method: 'POST', body }),
		onSuccess: async (res) => {
			if (res.mfa_required) {
				navigate({ to: '/signin/code', search: { redirect } })
				return
			}
			await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			navigate({ href: redirect })
		},
	})
	// Local development only: the control server offers it when started by the
	// dev command (STACKSTEAD_DEV_SIGNIN), and refuses it anywhere else.
	const status = useQuery(setupStatusQuery)
	const dev = useMutation({
		mutationFn: () => api<{ email: string }>('/api/v1/auth/dev-signin', { method: 'POST' }),
		onSuccess: async () => {
			await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			navigate({ href: redirect })
		},
	})
	const err = login.error
	// A wrong email or password belongs to the password field; anything else
	// (too many attempts, the server failing) is about the whole form.
	const wrong = err instanceof ApiError && err.status === 401
	return (
		<AuthLayout
			title="Sign in"
			footer={
				status.data?.forgot ? (
					<Link
						to="/forgot"
						search={{ email: email.trim() || undefined }}
						className="font-medium text-ink underline"
					>
						Forgot your password?
					</Link>
				) : (
					'Forgot your password? Ask an instance admin to set a new password.'
				)
			}
		>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					login.mutate({ email: email.trim(), password: pw })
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
							autoFocus={!initialEmail}
							required
						/>
					</Field>
					<Field data-invalid={wrong || undefined}>
						<FieldLabel htmlFor="pw">Password</FieldLabel>
						<Input
							id="pw"
							type="password"
							autoComplete="current-password"
							value={pw}
							onChange={(e) => setPw(e.target.value)}
							aria-invalid={wrong || undefined}
							aria-describedby={wrong ? 'pw-error' : undefined}
							autoFocus={Boolean(initialEmail)}
							required
						/>
						{wrong && <FieldError id="pw-error">{err.message}</FieldError>}
					</Field>
					{!wrong && <FormError>{err?.message}</FormError>}
					<Button type="submit" disabled={login.isPending} className="w-full">
						{login.isPending && <Spinner data-icon="inline-start" />}
						Sign in
					</Button>
				</FieldGroup>
			</form>
			{status.data?.devSignIn && (
				<div className="mt-5 border-t border-line pt-5">
					<Button
						variant="outline"
						className="h-auto min-h-8 w-full py-1.5 whitespace-normal"
						disabled={dev.isPending}
						onClick={() => dev.mutate()}
					>
						{dev.isPending && <Spinner data-icon="inline-start" />}
						{`Sign in as ${status.data.devSignIn} (local development)`}
					</Button>
					<FormError>{dev.error?.message}</FormError>
				</div>
			)}
		</AuthLayout>
	)
}
