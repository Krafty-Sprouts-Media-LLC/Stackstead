// Settings, You, Two-step sign-in (v6): set up an authenticator app by
// scanning a QR code (or typing the key), then confirming one code. While it
// is on, Turn off asks for the password and a current code (#36).
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { encode } from 'uqr'
import { api } from '@/api/client'
import type { TwoFactorBegin } from '@/api/types'
import { FormError } from '@/auth/layout'
import { meQuery, useMe } from '@/auth/session'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { InputOTP, InputOTPGroup, InputOTPSlot } from '@/components/ui/input-otp'
import { Spinner } from '@/components/ui/spinner'

/**
 * A QR code drawn as SVG squares (dark on white, with a quiet border). Its two
 * colours are raw on purpose: a QR code must be dark on white to scan, in
 * either theme (allowed in v6/retired.ts COLOUR_OK).
 */
export function QRCode({ text, label }: { text: string; label: string }) {
	const { data, size } = encode(text, { border: 2 })
	let d = ''
	data.forEach((row, y) => {
		row.forEach((on, x) => {
			if (on) d += `M${x} ${y}h1v1h-1z`
		})
	})
	return (
		<svg
			viewBox={`0 0 ${size} ${size}`}
			className="size-44 rounded-md p-1"
			style={{ background: '#ffffff' }}
			role="img"
			aria-label={label}
		>
			<path d={d} fill="#09090b" />
		</svg>
	)
}

/** The secret from an otpauth:// address, grouped in fours for typing. */
export function keyFrom(otpauthUrl: string): string {
	const secret = new URL(otpauthUrl).searchParams.get('secret') ?? ''
	return secret.replace(/(.{4})/g, '$1 ').trim()
}

/** The section. */
export function TwoStepSettings() {
	const me = useMe()
	const qc = useQueryClient()
	const [code, setCode] = useState('')
	const on = me.data?.user.totpEnabled
	const begin = useMutation({
		mutationFn: () => api<TwoFactorBegin>('/api/v1/me/2fa/begin', { method: 'POST' }),
	})
	const confirm = useMutation({
		mutationFn: (c: string) => api('/api/v1/me/2fa/confirm', { method: 'POST', body: { code: c } }),
		onSuccess: async () => {
			begin.reset()
			setCode('')
			await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			toast.success('Two-step sign-in is on. You will be asked for a code each time you sign in.')
		},
		onError: () => setCode(''),
	})
	const close = () => {
		begin.reset()
		confirm.reset()
		setCode('')
	}
	const [offOpen, setOffOpen] = useState(false)
	const [password, setPassword] = useState('')
	const [offCode, setOffCode] = useState('')
	const off = useMutation({
		mutationFn: () => api('/api/v1/me/2fa/disable', { method: 'POST', body: { password, code: offCode } }),
		onSuccess: async () => {
			closeOff()
			await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			toast.success('Two-step sign-in is off. Your other sessions were signed out.')
		},
		onError: () => setOffCode(''),
	})
	const closeOff = () => {
		setOffOpen(false)
		setPassword('')
		setOffCode('')
		off.reset()
	}

	return (
		<>
			<Section
				title="Two-step sign-in"
				hint="After your password, you confirm it is you with a 6-digit code from an app on your phone."
				note="This is for your account, in every workspace."
			>
				<div className="grid gap-1.5 border-y border-line py-2.5 sm:flex sm:items-center sm:gap-4">
					<span className="font-medium sm:w-50 sm:shrink-0">Authenticator app</span>
					{on ? (
						<div className="min-w-0">
							<span className="flex flex-wrap items-center gap-2">
								<StateWord tone="ok">On</StateWord>
								<Button size="sm" variant="outline" onClick={() => setOffOpen(true)}>
									Turn off
								</Button>
							</span>
							<p className="mt-1 text-note text-ink-3">
								Lost your phone? An instance admin can reset it for you from Settings, People.
							</p>
						</div>
					) : (
						<span className="flex flex-wrap items-center gap-2">
							<StateWord tone="warn">Off</StateWord>
							<Button size="sm" disabled={begin.isPending} onClick={() => begin.mutate()}>
								{begin.isPending && <Spinner data-icon="inline-start" />}
								Set up
							</Button>
						</span>
					)}
				</div>
				<div className="mt-2">
					<FormError>{begin.error?.message}</FormError>
				</div>
			</Section>

			<Dialog open={offOpen} onOpenChange={(o) => !o && closeOff()}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>Turn off two-step sign-in?</DialogTitle>
						<DialogDescription>
							Signing in will need only your password. Your other sessions are signed out, and your personal
							and AI keys stop working.
						</DialogDescription>
					</DialogHeader>
					<form
						id="twostep-off"
						onSubmit={(e) => {
							e.preventDefault()
							if (password && offCode.length === 6 && !off.isPending) off.mutate()
						}}
					>
						<FieldGroup>
							<Field>
								<FieldLabel htmlFor="twostep-off-pw">Password</FieldLabel>
								<Input
									className="h-9 bg-surface"
									id="twostep-off-pw"
									type="password"
									autoComplete="current-password"
									value={password}
									onChange={(e) => setPassword(e.target.value)}
									autoFocus
								/>
							</Field>
							<Field>
								<FieldLabel htmlFor="twostep-off-code">Code from your app</FieldLabel>
								<InputOTP
									id="twostep-off-code"
									maxLength={6}
									pattern="^[0-9]*$"
									inputMode="numeric"
									autoComplete="one-time-code"
									value={offCode}
									onChange={(v: string) => setOffCode(v)}
									aria-label="Code from your app"
								>
									<InputOTPGroup>
										{[0, 1, 2, 3, 4, 5].map((i) => (
											<InputOTPSlot key={i} index={i} />
										))}
									</InputOTPGroup>
								</InputOTP>
							</Field>
						</FieldGroup>
						<FormError>{off.error?.message}</FormError>
					</form>
					<DialogFooter>
						<Button variant="outline" onClick={closeOff}>
							Cancel
						</Button>
						<Button
							type="submit"
							form="twostep-off"
							variant="destructive"
							disabled={!password || offCode.length !== 6 || off.isPending}
						>
							{off.isPending && <Spinner data-icon="inline-start" />}
							Turn off
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			<Dialog open={Boolean(begin.data)} onOpenChange={(o) => !o && close()}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>Set up an authenticator app</DialogTitle>
						<DialogDescription>
							Scan this code with an app like 1Password, Google Authenticator or Aegis, then type the 6-digit
							code it shows.
						</DialogDescription>
					</DialogHeader>
					{begin.data && (
						<div className="grid justify-items-center gap-3">
							<QRCode
								text={begin.data.otpauthUrl}
								label="QR code to add Stackstead to your authenticator app"
							/>
							<p className="text-center text-note text-ink-3">
								Can't scan? Type this key instead:
								<br />
								<span className="font-mono text-ui break-all text-ink select-all">
									{keyFrom(begin.data.otpauthUrl)}
								</span>
							</p>
							<InputOTP
								maxLength={6}
								pattern="^[0-9]*$"
								inputMode="numeric"
								autoComplete="one-time-code"
								value={code}
								onChange={(v: string) => {
									setCode(v)
									if (v.length === 6 && !confirm.isPending) confirm.mutate(v)
								}}
								aria-label="Six-digit code"
							>
								<InputOTPGroup>
									{[0, 1, 2, 3, 4, 5].map((i) => (
										<InputOTPSlot key={i} index={i} />
									))}
								</InputOTPGroup>
							</InputOTP>
							<FormError>{confirm.error?.message}</FormError>
						</div>
					)}
					<DialogFooter>
						<Button variant="outline" onClick={close}>
							Cancel
						</Button>
						<Button disabled={code.length !== 6 || confirm.isPending} onClick={() => confirm.mutate(code)}>
							{confirm.isPending && <Spinner data-icon="inline-start" />}
							Turn on
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</>
	)
}
