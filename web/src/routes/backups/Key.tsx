// Backups, Recovery key: where the backup key lives, and, for owners, the
// recovery kit. The key never reaches the control server in plain form: this
// page makes a one-time key pair, a server wraps the backup key to it, and only
// this page opens it (lib/keywrap). The key is held in the dialog's state alone
// and dropped when it closes.
import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { backupsPath, keyChangeQuery, keyQuery, post } from '@/api/backups'
import { FormError } from '@/auth/layout'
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
import { fromB64, newPair, unwrap } from '@/lib/keywrap'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { KeyChangeDialog, keyChangeOpen } from './KeyChange'
import { giveTo, KeyGiveDialog } from './KeyGive'

const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')

function KitDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const w = useCurrentWorkspace()
	const [state, setState] = useState<{ key?: string; kit?: string; error?: string; busy?: boolean }>({})
	// Each opening is one attempt. An answer that arrives after its dialog
	// closed (or after a newer opening) is dropped, so the key never lands in
	// state once the dialog is shut.
	const attempt = useRef(0)
	const close = (o: boolean) => {
		if (!o) {
			attempt.current++
			setState({})
		}
		onOpenChange(o)
	}
	useEffect(() => {
		if (!open) return
		const mine = ++attempt.current
		const live = () => attempt.current === mine
		setState({ busy: true })
		;(async () => {
			try {
				const pair = await newPair()
				let s = ''
				for (const x of pair.publicRaw) s += String.fromCharCode(x)
				if (!live()) return
				const out = await post<{ wrapped: string; kit: string }>(`${backupsPath(w.id)}/key/show`, {
					publicKey: btoa(s),
				})
				if (!live()) return
				const key = hex(await unwrap(pair.privateKey, pair.publicRaw, fromB64(out.wrapped)))
				if (live()) setState({ key, kit: out.kit.replaceAll('<YOUR KEY>', key) })
			} catch (e) {
				if (live()) setState({ error: e instanceof Error ? e.message : 'The key could not be shown.' })
			}
		})()
		return () => {
			attempt.current++
			setState({})
		}
	}, [open, w.id])
	const download = () => {
		if (!state.kit) return
		const a = document.createElement('a')
		a.href = URL.createObjectURL(new Blob([state.kit], { type: 'text/plain' }))
		a.download = 'stackstead-recovery-kit.txt'
		a.click()
		URL.revokeObjectURL(a.href)
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-2xl">
				<DialogHeader>
					<DialogTitle>Recovery kit</DialogTitle>
					<DialogDescription>
						The key that opens every backup of this workspace, and how to restore without Stackstead. Keep it
						somewhere other than Stackstead and its servers. Showing it is kept in Activity.
					</DialogDescription>
				</DialogHeader>
				{state.busy && <p className="text-ink-2">Asking a server for the key…</p>}
				{state.error && <FormError>{state.error}</FormError>}
				{state.key && (
					<div className="grid gap-3">
						<div>
							<div className="text-note text-ink-3">Backup key</div>
							<code className="block rounded-lg bg-sunken px-3 py-2 font-mono text-ui break-all ring-1 ring-line">
								{state.key}
							</code>
						</div>
						<pre className="max-h-64 overflow-auto rounded-lg bg-sunken p-3 text-note whitespace-pre-wrap ring-1 ring-line">
							{state.kit}
						</pre>
					</div>
				)}
				<DialogFooter>
					{state.kit && <Button onClick={download}>Download kit</Button>}
					<Button variant="outline" onClick={() => close(false)}>
						Close
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

export function Key() {
	const w = useCurrentWorkspace()
	const key = useQuery(keyQuery(w.id))
	const owner = atLeast(w.role, 'owner')
	const [open, setOpen] = useState(false)
	const [changing, setChanging] = useState(false)
	const change = useQuery({ ...keyChangeQuery(w.id), enabled: owner })
	const going = keyChangeOpen(change.data)
	const [giving, setGiving] = useState(false)
	if (key.isError) return <p className="text-ink-2">The key's state could not be read. {key.error.message}</p>
	const k = key.data
	// No server that holds the key is online: the waiting ones can get it only
	// from the recovery kit (#1629).
	const stuck = !!k && k.waiting.length > 0 && !k.holding.some((s) => s.online)
	const target = k ? giveTo(k.waiting) : undefined
	const holders = k?.holding.map((s) => s.name).join(', ') ?? ''
	return (
		<>
			<Section
				title="Where the key lives"
				action={
					owner && k?.made ? (
						<span className="flex gap-2">
							<Button size="sm" variant="outline" onClick={() => setChanging(true)}>
								{going ? 'Key change going on' : 'Change the key'}
							</Button>
							<Button size="sm" onClick={() => setOpen(true)}>
								Show recovery key
							</Button>
						</span>
					) : undefined
				}
			>
				{!k ? (
					<p className="text-ink-2">Looking…</p>
				) : !k.made ? (
					<p className="max-w-155 text-ink-2">
						There is no backup key yet. It is made on one of your servers when the first storage passes its
						test.
					</p>
				) : (
					<div className="grid max-w-170 gap-3">
						<p className="text-ink-2">
							Every backup is locked with one key before it leaves a server. Your servers hold it, each
							wrapped to its own lock, so the control server never can read it. You hold it in the recovery
							kit.
						</p>
						<p className="flex flex-wrap items-center gap-2">
							<StateWord tone="ok">Held by</StateWord>
							{k.holding.map((s) => s.name).join(', ') || 'no server'}
						</p>
						{k.waiting.length > 0 && (
							<p className="flex flex-wrap items-center gap-2">
								<StateWord tone="warn">Waiting for it</StateWord>
								{k.waiting.map((s) => s.name).join(', ')}
								<span className="text-ink-3">
									{stuck
										? `(no server that holds it is online, so it can't be shared: ${holders || 'no server'} holds it)`
										: '(a server that holds it shares it within a minute, once both are online)'}
								</span>
								{owner && stuck && target && !going && (
									<Button size="sm" onClick={() => setGiving(true)}>
										Give it from your recovery kit
									</Button>
								)}
							</p>
						)}
						{k.holding.length === 1 && (
							<p className="text-ink-2">
								Only {k.holding[0].name} holds it. If {k.holding[0].name} is lost, only the recovery kit can
								give it to your other servers again.
							</p>
						)}
						{going && change.data && (
							<p className="flex flex-wrap items-center gap-2">
								<StateWord tone="run">Changing the key</StateWord>
								{change.data.message}
							</p>
						)}
						<p className="text-ink-2">
							If every server that holds the key were lost, only the recovery kit could open the backups.
							{owner ? '' : ' An owner can show the kit.'}
						</p>
					</div>
				)}
			</Section>
			<KitDialog open={open} onOpenChange={setOpen} />
			{owner && <KeyChangeDialog open={changing} onOpenChange={setChanging} />}
			{owner && target && (
				<KeyGiveDialog
					server={target}
					open={giving}
					onOpenChange={setGiving}
					onDone={() => void key.refetch()}
				/>
			)}
		</>
	)
}
