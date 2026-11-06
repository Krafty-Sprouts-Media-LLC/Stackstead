// The second sign-in step for people with two-step sign-in on: the 6-digit
// code from their authenticator app. It submits by itself once complete.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { api } from '@/api/client'
import { AuthLayout, FormError } from '@/auth/layout'
import { meQuery } from '@/auth/session'
import { Button } from '@/components/ui/button'
import { InputOTP, InputOTPGroup, InputOTPSeparator, InputOTPSlot } from '@/components/ui/input-otp'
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
			title="Two-step sign-in"
			desc="Enter the 6-digit code from your authenticator app."
			footer="Lost your phone? An instance admin can reset two-step sign-in for you from Settings, People."
		>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					if (code.length === 6) verify.mutate(code)
				}}
				className="space-y-4"
			>
				<div className="flex justify-center">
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
						aria-invalid={verify.isError || undefined}
					>
						<InputOTPGroup>
							<InputOTPSlot index={0} />
							<InputOTPSlot index={1} />
							<InputOTPSlot index={2} />
						</InputOTPGroup>
						<InputOTPSeparator />
						<InputOTPGroup>
							<InputOTPSlot index={3} />
							<InputOTPSlot index={4} />
							<InputOTPSlot index={5} />
						</InputOTPGroup>
					</InputOTP>
				</div>
				<div className="text-center">
					<FormError>{verify.error?.message}</FormError>
				</div>
				<Button type="submit" disabled={code.length < 6 || verify.isPending} className="w-full">
					{verify.isPending && <Spinner data-icon="inline-start" />}
					Continue
				</Button>
				<p className="text-center text-[12px] text-muted-foreground">
					<Link to="/signin" search={{ redirect }} className="underline underline-offset-2">
						Use a different account
					</Link>
				</p>
			</form>
		</AuthLayout>
	)
}
