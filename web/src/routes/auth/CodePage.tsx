// The second sign-in step for people with two-step sign-in on: the 6-digit
// code from their authenticator app. It submits by itself once complete.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { Fragment, useState } from 'react'
import { api } from '@/api/client'
import { AUTH_LINK, AuthLayout, AuthNote, AuthText } from '@/auth/layout'
import { meQuery } from '@/auth/session'
import { InputOTP, InputOTPSlot } from '@/components/ui/input-otp'
import { Spinner } from '@/components/ui/spinner'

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
				className="grid gap-4"
			>
				{verify.error && <AuthNote tone="bad">{verify.error.message}</AuthNote>}

				<InputOTP
					maxLength={6}
					pattern="^[0-9]*$"
					inputMode="numeric"
					autoComplete="one-time-code"
					value={code}
					onChange={(v: string) => {
						setCode(v)
						if (v.length === 6 && !verify.isPending) verify.mutate(v)
					}}
					autoFocus
					aria-label="Six-digit code"
					containerClassName="gap-1.75"
					aria-invalid={verify.isError || undefined}
				>
					{[0, 1, 2, 3, 4, 5].map((i) => (
						<Fragment key={i}>
							{i === 3 && <i aria-hidden className="h-0.5 w-2.25 shrink-0 bg-line-strong" />}
							<InputOTPSlot
								index={i}
								data-v7="digit"
								aria-invalid={verify.isError || undefined}
								className="h-13.5 w-auto min-w-0 flex-1 rounded-10 border border-line-strong bg-surface font-mono text-digit font-medium first:rounded-10 last:rounded-10"
							/>
						</Fragment>
					))}
				</InputOTP>
				{verify.isPending && (
					<p className="flex items-center justify-center gap-2 text-more text-ink-3">
						<Spinner /> Checking the code
					</p>
				)}
				<AuthText>You stay signed in on this device for 14 days, or until you sign out.</AuthText>
				<AuthText>
					Lost your phone? An instance admin can reset two-step sign-in for you from Settings, People.
				</AuthText>
			</form>
		</AuthLayout>
	)
}
