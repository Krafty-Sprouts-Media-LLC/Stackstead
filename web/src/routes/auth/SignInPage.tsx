// Sign in with email and password. With two-step sign-in on, the next step
// is the code; otherwise the person goes where they were heading.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { ApiError, api } from '@/api/client'
import type { LoginResult } from '@/api/types'
import { AUTH_LINK, AuthField, AuthGo, AuthLayout, AuthNote, AuthText, FormError } from '@/auth/layout'
import { meQuery, setupStatusQuery } from '@/auth/session'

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
			if (res.mfaRequired) {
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
		<AuthLayout
			icon="lock"
			title="Sign in"
			desc={err ? undefined : 'Continue to your workspace.'}
			footer={
				status.data?.forgot ? (
					<Link to="/forgot" search={{ email: email.trim() || undefined }} className={AUTH_LINK}>
						Forgot your password?
					</Link>
				) : (
					<AuthText>Forgot your password? Ask an instance admin to set a new password.</AuthText>
				)
			}
		>
			<form
				className="grid gap-4.5"
				onSubmit={(e) => {
					e.preventDefault()
					login.mutate({ email: email.trim(), password: pw })
				}}
			>
				{err && <AuthNote tone="bad">{err.message}</AuthNote>}
				<AuthField
					label="Email"
					id="email"
					type="email"
					autoComplete="username"
					value={email}
					onChange={(e) => setEmail(e.target.value)}
					autoFocus={!initialEmail}
					required
				/>
				<AuthField
					label="Password"
					id="pw"
					type="password"
					autoComplete="current-password"
					value={pw}
					onChange={(e) => setPw(e.target.value)}
					aria-invalid={wrong || undefined}
					autoFocus={Boolean(initialEmail)}
					required
				/>
				<AuthGo type="submit" busy={login.isPending}>
					Sign in
				</AuthGo>
			</form>
			{status.data?.devSignIn && (
				<div className="grid gap-2 border-t border-line pt-4">
					<AuthGo variant="outline" busy={dev.isPending} onClick={() => dev.mutate()}>
						{`Sign in as ${status.data.devSignIn} (local development)`}
					</AuthGo>
					<FormError>{dev.error?.message}</FormError>
				</div>
			)}
		</AuthLayout>
	)
}
