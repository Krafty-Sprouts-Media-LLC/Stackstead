// The second sign-in step for people with two-step sign-in on: the 6-digit
// code from their authenticator app. It submits by itself once complete.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { api } from '@/api/client'
import { AUTH_LINK, AuthField, AuthGo, AuthLayout, AuthNote, AuthText } from '@/auth/layout'
import { meQuery } from '@/auth/session'

/** The code screen. redirect is where to go afterwards. */
export function CodePage({ redirect }: { redirect: string }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const [code, setCode] = useState('')
	const verify = useMutation({
		mutationFn: (c: string) => api('/api/v1/auth/2fa', { method: 'POST', body: { code: c } }),
		onSuccess: async () => {
			await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			navigate({ href: redirect })
		},
		// A wrong code is cleared, so the next try starts from an empty box.
		onError: () => setCode(''),
	})
	return (
		<AuthLayout
			icon="shield"
			footer={
				<Link to="/signin" search={{ redirect }} className={AUTH_LINK}>
					Not you? Sign in as someone else
				</Link>
			}
			title="Two-step sign-in"
			desc="Enter the 6-digit code from your authenticator app. It goes on by itself once it is complete."
		>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					if (code.length === 6) verify.mutate(code)
				}}
				className="grid gap-4.5"
			>
				{verify.error && <AuthNote tone="bad">{verify.error.message}</AuthNote>}

				<AuthField
					id="code"
					label="Verification code"
					inputMode="numeric"
					autoComplete="one-time-code"
					maxLength={6}
					placeholder="000000"
					value={code}
					onChange={(e) => {
						const v = e.target.value.replace(/\D/g, '')
						setCode(v)
						if (v.length === 6 && !verify.isPending) verify.mutate(v)
					}}
					autoFocus
					aria-invalid={verify.isError || undefined}
					className="font-mono text-lg tracking-digit md:text-lg"
				/>
				<AuthText>You stay signed in on this device for 14 days, or until you sign out.</AuthText>
				<AuthText>
					Lost your phone? An instance admin can reset two-step sign-in for you from Settings, People.
				</AuthText>
				<AuthGo type="submit" disabled={code.length !== 6} busy={verify.isPending}>
					Verify and continue
				</AuthGo>
			</form>
		</AuthLayout>
	)
}
