// Backups, Recovery key (redesign/v3/backup-key.html): where the backup key
// lives, and, for owners, the recovery kit. The key never reaches the control
// server in plain form: this page makes a one-time key pair, a server wraps
// the backup key to it, and only this page opens it (lib/keywrap). The key
// is held in the dialog's state alone and dropped when it closes.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { backupsPath, keyQuery, post } from '@/api/backups'
import { FormError } from '@/auth/layout'
import { Panel, Status } from '@/components/kit'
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

const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')

function KitDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const w = useCurrentWorkspace()
	const [state, setState] = useState<{ key?: string; kit?: string; error?: string; busy?: boolean }>({})
	const [started, setStarted] = useState(false)
	const close = (o: boolean) => {
		if (!o) {
			setState({})
			setStarted(false)
		}
		onOpenChange(o)
	}
	if (open && !started) {
		setStarted(true)
		setState({ busy: true })
		;(async () => {
			try {
				const pair = await newPair()
				let s = ''
				for (const x of pair.publicRaw) s += String.fromCharCode(x)
				const out = await post<{ wrapped: string; kit: string }>(`${backupsPath(w.id)}/key/show`, {
					publicKey: btoa(s),
				})
				const key = hex(await unwrap(pair.privateKey, pair.publicRaw, fromB64(out.wrapped)))
				setState({ key, kit: out.kit.replaceAll('<YOUR KEY>', key) })
			} catch (e) {
				setState({ error: e instanceof Error ? e.message : 'The key could not be shown.' })
			}
		})()
	}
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
							<div className="text-[12.5px] text-ink-3">Backup key</div>
							<code className="block break-all rounded-lg border bg-sunken px-3 py-2 font-mono text-[13px]">
								{state.key}
							</code>
						</div>
						<pre className="max-h-64 overflow-auto rounded-lg border bg-sunken p-3 text-[12px] whitespace-pre-wrap">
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

export function KeySection() {
	const w = useCurrentWorkspace()
	const key = useQuery(keyQuery(w.id))
	const owner = atLeast(w.role, 'owner')
	const [open, setOpen] = useState(false)
	if (key.isError) return <p className="text-ink-2">The key's state could not be read. {key.error.message}</p>
	const k = key.data
	return (
		<div className="grid gap-5">
			<Panel
				title="Where the key lives"
				actions={
					owner && k?.made ? (
						<Button size="sm" onClick={() => setOpen(true)}>
							Show recovery key
						</Button>
					) : undefined
				}
			>
				{!k ? (
					<p className="text-ink-2">Looking…</p>
				) : !k.made ? (
					<p className="text-ink-2">
						There is no backup key yet. It is made on one of your servers when the first storage passes its
						test.
					</p>
				) : (
					<div className="grid gap-3 text-[13.5px]">
						<p className="text-ink-2">
							Every backup is locked with one key before it leaves a server. Your servers hold it, each
							wrapped to its own lock, so the control server never can read it. You hold it in the recovery
							kit.
						</p>
						<div className="flex flex-wrap items-center gap-2">
							<Status tone="ok">Held by</Status>
							{k.holding.map((s) => s.name).join(', ') || 'no server'}
						</div>
						{k.waiting.length > 0 && (
							<div className="flex flex-wrap items-center gap-2">
								<Status tone="warn">Waiting for it</Status>
								{k.waiting.map((s) => s.name).join(', ')}
								<span className="text-ink-3">
									(a server that holds it shares it within a minute, once both are online)
								</span>
							</div>
						)}
						<p className="text-ink-2">
							If every server that holds the key were lost, only the recovery kit could open the backups.
							{owner ? '' : ' An owner can show the kit.'}
						</p>
					</div>
				)}
			</Panel>
			<KitDialog open={open} onOpenChange={setOpen} />
		</div>
	)
}
