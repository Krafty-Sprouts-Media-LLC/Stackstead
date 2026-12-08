// Your account's "Email" line while the address is not confirmed (#11): the
// account was made from an invitation link someone passed on, so nothing
// proved the address is yours. Send code emails a 6-digit code through the
// installation's mail; typing it confirms the address. The code field is
// always there (#1455 item 9): after a reload the person can type the code
// already in their inbox, without sending another (each send replaces the
// earlier code and counts against the five an hour).
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { meQuery } from '@/auth/session'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

export function ConfirmEmail({ email, canSend }: { email: string; canSend: boolean }) {
	const qc = useQueryClient()
	const [code, setCode] = useState('')
	const send = useMutation({
		mutationFn: () => api('/api/v1/me/email/code', { method: 'POST' }),
		onSuccess: () => {
			toast.success(`A code is on its way to ${email}.`)
		},
		onError: (err) => toast.error(err.message),
	})
	const confirm = useMutation({
		mutationFn: () => api('/api/v1/me/email/confirm', { method: 'POST', body: { code } }),
		onSuccess: async () => {
			await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			toast.success('Your email address is confirmed.')
		},
		onError: (err) => toast.error(err.message),
	})
	// Nothing to send a code with, so nothing to type either.
	if (!canSend) return <StateWord tone="warn">Not confirmed</StateWord>
	return (
		<form
			className="flex items-center gap-2"
			onSubmit={(e) => {
				e.preventDefault()
				if (/^\d{6}$/.test(code)) confirm.mutate()
			}}
		>
			<StateWord tone="warn">Not confirmed</StateWord>
			<Input
				aria-label="Code from the email"
				inputMode="numeric"
				autoComplete="one-time-code"
				maxLength={6}
				placeholder="6-digit code"
				className="w-32"
				value={code}
				onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
			/>
			<Button size="sm" type="submit" disabled={!/^\d{6}$/.test(code) || confirm.isPending}>
				Confirm
			</Button>
			<Button size="sm" type="button" variant="ghost" disabled={send.isPending} onClick={() => send.mutate()}>
				Send code
			</Button>
		</form>
	)
}
