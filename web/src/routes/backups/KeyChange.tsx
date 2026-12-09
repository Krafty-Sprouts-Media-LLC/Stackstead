// Backups, Recovery key, Change the key (#251,
// docs/superpowers/specs/2026-12-04-change-backup-key-design.md). The steps
// run in one dialog: the owner gives their password (and a code) again, the
// new key comes back wrapped to this page alone and fills the new kit, the
// kit is uploaded again and checked by the server that made the key (wrapped
// to it, so the control server never reads it), and then each storage and
// database shows its step until the old key is gone. The key is held in the
// dialog's state alone and dropped when it closes.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import {
	backupsPath,
	type KeyChange,
	type KeyChangeStart,
	keyChangeQuery,
	post,
	storagesQuery,
} from '@/api/backups'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { noAutofill, SecretInput } from '@/components/secret-input'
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
import { fromB64, newPair, unwrap, wrap } from '@/lib/keywrap'
import { useCurrentWorkspace } from '@/workspace'

const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
const b64 = (b: Uint8Array) => {
	let s = ''
	for (const x of b) s += String.fromCharCode(x)
	return btoa(s)
}

/** The backup key a kit file holds, or null. */
export function keyFromKit(text: string): Uint8Array<ArrayBuffer> | null {
	const m = /Backup key \(restic's password\):\s*([0-9a-f]{64})\b/i.exec(text)
	if (!m) return null
	return Uint8Array.from(m[1].match(/../g) ?? [], (x) => Number.parseInt(x, 16))
}

export const keyChangeOpen = (c: KeyChange | null | undefined) =>
	!!c && !['done', 'cancelled', 'failed'].includes(c.state)

const steps: { state: KeyChange['state']; label: string }[] = [
	{ state: 'making', label: 'Save the new kit' },
	{ state: 'adding', label: 'Add the new key to every storage' },
	{ state: 'proving', label: 'Prove it opens each storage alone' },
	{ state: 'switching', label: 'Switch backups to the new key' },
	{ state: 'platform', label: 'Back up the control server with it' },
	{ state: 'removing', label: 'Remove the old key' },
]

const storageWord: Record<KeyChange['storages'][number]['status'], string> = {
	waiting: 'Waiting',
	added: 'New key added',
	proven: 'Proven',
	removed: 'Old key removed',
}

function Progress({ c }: { c: KeyChange }) {
	const at = steps.findIndex((s) => s.state === c.state)
	const ended = !keyChangeOpen(c)
	return (
		<div className="grid gap-3">
			{c.state !== 'cancelling' && !ended && (
				<ol className="grid gap-1">
					{steps.map((s, i) => (
						<li key={s.state} className="flex items-center gap-2">
							<StateWord tone={i < at ? 'ok' : i === at ? 'run' : 'off'}>
								{i < at ? 'Done' : i === at ? 'Now' : 'Next'}
							</StateWord>
							{s.label}
						</li>
					))}
				</ol>
			)}
			<p className={ended && c.state !== 'done' ? 'text-err-ink' : 'text-ink-2'}>{c.message}</p>
			{c.storages.length > 0 && (
				<div>
					<div className="text-note text-ink-3">Storages</div>
					<ul className="grid gap-1">
						{c.storages.map((s) => (
							<li key={s.id} className="grid gap-0.5">
								<span className="flex flex-wrap items-center gap-2">
									<StateWord tone={s.waiting ? 'warn' : s.status === 'waiting' ? 'off' : 'ok'}>
										{c.state === 'cancelling' || c.state === 'cancelled'
											? s.newRemoved
												? 'New key taken out'
												: 'Taking the new key out'
											: storageWord[s.status]}
									</StateWord>
									{s.name}
								</span>
								{s.waiting && <span className="text-note text-ink-3">{s.waiting}</span>}
								{s.proof && <span className="text-note text-ink-3">{s.proof}</span>}
							</li>
						))}
					</ul>
				</div>
			)}
			{c.databases.length > 0 && (
				<div>
					<div className="text-note text-ink-3">Databases</div>
					<ul className="grid gap-1">
						{c.databases.map((d) => (
							<li key={d.serviceId} className="flex flex-wrap items-center gap-2">
								<StateWord tone={d.baseAt ? 'ok' : 'warn'}>
									{d.baseAt ? 'First base backup taken' : 'Waiting for its first base backup'}
								</StateWord>
								{d.name}
							</li>
						))}
					</ul>
				</div>
			)}
		</div>
	)
}

export function KeyChangeDialog({
	open,
	onOpenChange,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const me = useMe()
	const change = useQuery(keyChangeQuery(w.id))
	const storages = useQuery({ ...storagesQuery(w.id), enabled: open })
	const twoStep = !!me.data?.user.totpEnabled
	const [password, setPassword] = useState('')
	const [code, setCode] = useState('')
	const [rotate, setRotate] = useState(false)
	const [access, setAccess] = useState<Record<string, { accessKeyId: string; secretKey: string }>>({})
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	// What only this opening knows: the new key and its kit, and the server
	// that checks the uploaded kit. Dropped when the dialog closes.
	const [made, setMade] = useState<{ kit: string; start: KeyChangeStart } | null>(null)
	const [downloaded, setDownloaded] = useState(false)
	const attempt = useRef(0)
	const close = (o: boolean) => {
		if (!o) {
			attempt.current++
			setPassword('')
			setCode('')
			setAccess({})
			setMade(null)
			setDownloaded(false)
			setError('')
			setBusy(false)
		}
		onOpenChange(o)
	}
	const refresh = () => qc.invalidateQueries({ queryKey: ['backups', w.id, 'key'] })
	const c = change.data
	const going = keyChangeOpen(c)

	const start = async () => {
		const mine = ++attempt.current
		setBusy(true)
		setError('')
		try {
			const pair = await newPair()
			const out = await post<KeyChangeStart>(`${backupsPath(w.id)}/key/change`, {
				publicKey: b64(pair.publicRaw),
				password,
				code: twoStep ? code : undefined,
				rotateAccess: rotate,
				rotate: rotate ? Object.entries(access).map(([id, a]) => ({ id, ...a })) : undefined,
			})
			setPassword('')
			setCode('')
			setAccess({})
			if (attempt.current !== mine) return
			const key = hex(await unwrap(pair.privateKey, pair.publicRaw, fromB64(out.wrapped)))
			if (attempt.current === mine) setMade({ kit: out.kit.replaceAll('<YOUR KEY>', key), start: out })
		} catch (e) {
			if (attempt.current === mine) setError(e instanceof Error ? e.message : 'The change could not start.')
		} finally {
			if (attempt.current === mine) setBusy(false)
			refresh()
		}
	}
	const download = () => {
		if (!made) return
		const a = document.createElement('a')
		a.href = URL.createObjectURL(new Blob([made.kit], { type: 'text/plain' }))
		a.download = `stackstead-recovery-kit-generation-${made.start.generation}.txt`
		a.click()
		URL.revokeObjectURL(a.href)
		setDownloaded(true)
	}
	const upload = async (file: File) => {
		if (!made) return
		setBusy(true)
		setError('')
		try {
			const key = keyFromKit(await file.text())
			if (!key)
				throw new Error('This file is not a recovery kit. Upload the kit you downloaded in this change.')
			const candidate = await wrap(fromB64(made.start.checkPublicKey), key)
			await post(`${backupsPath(w.id)}/key/change/confirm`, {
				server: made.start.checkServer,
				candidate: b64(candidate),
			})
			setMade(null)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The kit could not be checked.')
		} finally {
			setBusy(false)
			refresh()
		}
	}
	const cancel = async () => {
		setBusy(true)
		setError('')
		try {
			await post(`${backupsPath(w.id)}/key/change/cancel`)
			setMade(null)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The change could not be cancelled.')
		} finally {
			setBusy(false)
			refresh()
		}
	}

	const list = storages.data ?? []
	const canStart =
		!!password &&
		(!twoStep || code.length === 6) &&
		(!rotate || list.every((s) => access[s.id]?.accessKeyId && access[s.id]?.secretKey))
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-2xl">
				<DialogHeader>
					<DialogTitle>Change the key</DialogTitle>
					<DialogDescription>
						A new key is added to every storage beside the current one, proven on its own, and only then is
						the old one removed. Backups go on meanwhile, pausing only for the switch. Every owner is told.
					</DialogDescription>
				</DialogHeader>
				{change.isError && <FormError>{change.error.message}</FormError>}
				{!going && !made && (
					<form
						onSubmit={(e) => {
							e.preventDefault()
							if (canStart && !busy) void start()
						}}
					>
						<FieldGroup>
							<Field>
								<FieldLabel htmlFor="key-change-pw">Your password</FieldLabel>
								<Input
									className="h-9 bg-surface"
									id="key-change-pw"
									type="password"
									autoComplete="current-password"
									value={password}
									onChange={(e) => setPassword(e.target.value)}
									autoFocus
								/>
							</Field>
							{twoStep && (
								<Field>
									<FieldLabel htmlFor="key-change-code">Code from your app</FieldLabel>
									<Input
										className="h-9 bg-surface"
										id="key-change-code"
										inputMode="numeric"
										autoComplete="one-time-code"
										maxLength={6}
										value={code}
										onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
									/>
								</Field>
							)}
							<label className="flex items-start gap-2 text-ink-2">
								<input type="checkbox" checked={rotate} onChange={(e) => setRotate(e.target.checked)} />
								Also give every storage new access keys (when the old ones may have leaked with the key)
							</label>
							{rotate &&
								list.map((s) => (
									<div key={s.id} className="grid gap-2 sm:grid-cols-2">
										<Field>
											<FieldLabel htmlFor={`key-change-ak-${s.id}`}>{s.name}: new access key ID</FieldLabel>
											<Input
												className="h-9 bg-surface"
												id={`key-change-ak-${s.id}`}
												{...noAutofill}
												value={access[s.id]?.accessKeyId ?? ''}
												onChange={(e) =>
													setAccess((a) => ({
														...a,
														[s.id]: { secretKey: a[s.id]?.secretKey ?? '', accessKeyId: e.target.value },
													}))
												}
											/>
										</Field>
										<Field>
											<FieldLabel htmlFor={`key-change-sk-${s.id}`}>New secret key</FieldLabel>
											<SecretInput
												className="h-9 bg-surface"
												id={`key-change-sk-${s.id}`}
												value={access[s.id]?.secretKey ?? ''}
												onChange={(e) =>
													setAccess((a) => ({
														...a,
														[s.id]: { accessKeyId: a[s.id]?.accessKeyId ?? '', secretKey: e.target.value },
													}))
												}
											/>
										</Field>
									</div>
								))}
						</FieldGroup>
					</form>
				)}
				{made && (
					<div className="grid gap-3">
						<p className="text-ink-2">
							1. Download the new kit and keep it somewhere other than Stackstead. 2. Upload it again, so the
							server that made the key checks it is the one you saved. Nothing reaches a storage before that.
						</p>
						<pre className="max-h-48 overflow-auto rounded-lg bg-sunken p-3 text-note whitespace-pre-wrap ring-1 ring-line">
							{made.kit}
						</pre>
						{downloaded && (
							<Field>
								<FieldLabel htmlFor="key-change-kit">Upload the kit you saved</FieldLabel>
								<Input
									className="h-9 bg-surface"
									id="key-change-kit"
									type="file"
									accept=".txt,text/plain"
									disabled={busy}
									onChange={(e) => {
										const f = e.target.files?.[0]
										if (f) void upload(f)
									}}
								/>
							</Field>
						)}
					</div>
				)}
				{going && c && !made && (
					<>
						{c.state === 'making' && (
							<p className="text-ink-2">
								The new kit is shown only once, in the dialog that started the change. If it was closed before
								the kit was uploaded again, cancel this change and start a new one.
							</p>
						)}
						<Progress c={c} />
					</>
				)}
				{!going && !made && c && (
					<div className="border-t border-line pt-3">
						<div className="text-note text-ink-3">The last change</div>
						<Progress c={c} />
					</div>
				)}
				{error && <FormError>{error}</FormError>}
				<DialogFooter>
					{!going && !made && (
						<Button disabled={!canStart || busy} onClick={() => void start()}>
							{busy ? 'Making the new key…' : 'Make a new key'}
						</Button>
					)}
					{made && (
						<Button variant={downloaded ? 'outline' : 'default'} onClick={download}>
							Download the new kit
						</Button>
					)}
					{(made || (going && c?.cancellable)) && (
						<Button variant="outline" disabled={busy} onClick={() => void cancel()}>
							Cancel the change
						</Button>
					)}
					<Button variant="outline" onClick={() => close(false)}>
						Close
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}
