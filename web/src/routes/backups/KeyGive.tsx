// Give a waiting server the backup key from the recovery kit (#1629). When no
// server that holds the key is online, the owner picks the kit file here: this
// page reads the key from it and wraps it to the waiting server's own public
// key (lib/keywrap), so only that wrap leaves the browser. The server proves it
// by opening every tested storage, and only then keeps it.
import { useState } from 'react'
import { backupsPath, type KeyServer, post } from '@/api/backups'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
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
import { fromB64, wrap } from '@/lib/keywrap'
import { useCurrentWorkspace } from '@/workspace'
import { keyFromKit } from './KeyChange'

const b64 = (b: Uint8Array) => {
	let s = ''
	for (const x of b) s += String.fromCharCode(x)
	return btoa(s)
}

/** The waiting server the kit goes to: the first one online. */
export function giveTo(waiting: KeyServer[]): KeyServer | undefined {
	return waiting.find((s) => s.online && s.publicKey)
}

export function KeyGiveDialog({
	server,
	open,
	onOpenChange,
	onDone,
}: {
	server: KeyServer
	open: boolean
	onOpenChange: (o: boolean) => void
	onDone: () => void
}) {
	const w = useCurrentWorkspace()
	const me = useMe()
	const twoStep = !!me.data?.user.totpEnabled
	const [password, setPassword] = useState('')
	const [code, setCode] = useState('')
	const [file, setFile] = useState<File | null>(null)
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const close = (o: boolean) => {
		if (!o) {
			setPassword('')
			setCode('')
			setFile(null)
			setError('')
		}
		onOpenChange(o)
	}
	const can = !!file && !!password && (!twoStep || code.length === 6) && !busy
	const give = async () => {
		if (!file || !server.publicKey) return
		setBusy(true)
		setError('')
		try {
			const key = keyFromKit(await file.text())
			if (!key) throw new Error('This file is not a recovery kit. Pick the kit file you saved.')
			// Only the wrap leaves this page: the key is wrapped to the server's
			// own public key and dropped.
			let wrapped: Uint8Array
			try {
				wrapped = await wrap(fromB64(server.publicKey), key)
			} finally {
				key.fill(0)
			}
			await post(`${backupsPath(w.id)}/key/give`, {
				password,
				code,
				server: server.id,
				wrapped: b64(wrapped),
			})
			close(false)
			onDone()
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The kit could not be checked.')
		} finally {
			setBusy(false)
		}
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>Give {server.name} the key from your recovery kit</DialogTitle>
					<DialogDescription>
						No server that holds the key is online. Your browser reads the key from the kit and locks it to{' '}
						{server.name} alone; the control server never sees it. {server.name} opens your backups with it
						first, and keeps it only if they open.
					</DialogDescription>
				</DialogHeader>
				<form
					onSubmit={(e) => {
						e.preventDefault()
						if (can) void give()
					}}
				>
					<FieldGroup>
						<Field>
							<FieldLabel htmlFor="key-give-kit">Your recovery kit</FieldLabel>
							<Input
								className="h-9 bg-surface"
								id="key-give-kit"
								type="file"
								accept=".txt,text/plain"
								onChange={(e) => setFile(e.target.files?.[0] ?? null)}
							/>
						</Field>
						<Field>
							<FieldLabel htmlFor="key-give-pw">Your password</FieldLabel>
							<Input
								className="h-9 bg-surface"
								id="key-give-pw"
								type="password"
								autoComplete="current-password"
								value={password}
								onChange={(e) => setPassword(e.target.value)}
							/>
						</Field>
						{twoStep && (
							<Field>
								<FieldLabel htmlFor="key-give-code">Code from your app</FieldLabel>
								<Input
									className="h-9 bg-surface"
									id="key-give-code"
									inputMode="numeric"
									autoComplete="one-time-code"
									maxLength={6}
									value={code}
									onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
								/>
							</Field>
						)}
					</FieldGroup>
					{error && (
						<div className="mt-3">
							<FormError>{error}</FormError>
						</div>
					)}
					<DialogFooter className="mt-4">
						<Button type="button" variant="ghost" onClick={() => close(false)}>
							Cancel
						</Button>
						<Button type="submit" disabled={!can}>
							{busy ? `Checking with ${server.name}…` : `Give ${server.name} the key`}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	)
}
