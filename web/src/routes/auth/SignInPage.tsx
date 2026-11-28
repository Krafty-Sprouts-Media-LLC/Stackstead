// Sign in with email and password. With two-step sign-in on, the next step
// is the code; otherwise the person goes where they were heading.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { ApiError, api } from '@/api/client'
import type { LoginResult } from '@/api/types'
import { AuthLayout, AuthLinks, AuthNote, FormError } from '@/auth/layout'
import { meQuery, setupStatusQuery } from '@/auth/session'
import { Button } from '@/components/ui/button'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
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
	// A wrong email or password marks the password field too.
	const wrong = err instanceof ApiError && err.status === 401
	return (
		<AuthLayout title="Sign in" desc={err ? undefined : 'With your email and password.'}>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					login.mutate({ email: email.trim(), password: pw })
				}}
			>
				<FieldGroup className="gap-3.5">
					{err && <AuthNote tone="bad">{err.message}</AuthNote>}
					<Field>
						<FieldLabel htmlFor="email">Email</FieldLabel>
						<Input
							className="h-9 bg-surface"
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
							className="h-9 bg-surface"
							id="pw"
							type="password"
							autoComplete="current-password"
							value={pw}
							onChange={(e) => setPw(e.target.value)}
							aria-invalid={wrong || undefined}
							autoFocus={Boolean(initialEmail)}
							required
						/>
					</Field>
					<Button type="submit" size="lg" disabled={login.isPending} className="h-9.5 w-full">
						{login.isPending && <Spinner data-icon="inline-start" />}
						Sign in
					</Button>
					<AuthLinks>
						{status.data?.forgot ? (
							<Link
								to="/forgot"
								search={{ email: email.trim() || undefined }}
								className="font-medium text-brand underline-offset-2 hover:underline"
							>
								Forgot your password?
							</Link>
						) : (
							<span className="text-ink-3">
								Forgot your password? Ask an instance admin to set a new password.
							</span>
						)}
					</AuthLinks>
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
