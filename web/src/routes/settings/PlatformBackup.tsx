// This installation: Stackstead's own backup, for instance admins. Every
// hour the control server backs up its database and its data folder to a
// storage set here, locked with a platform key. The platform recovery kit
// holds that key and the master key, without which a rebuilt control server
// can't open its own secrets. Problems reach the installation's channels.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { type ServiceCoverage, STATE_LABEL, type Storage, usedOf } from '@/api/backups'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Field } from '@/components/form'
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
import { ago } from '@/lib/format'
import { STATE_DOT } from '@/routes/backups/shared'
import { LineRow } from '@/routes/settings/engine'
import { Channels } from '@/routes/settings/NotificationsSettings'

const BASE = '/api/v1/instance/backup'

function StorageForm({ storage, onDone }: { storage: Storage | null; onDone: () => void }) {
	const qc = useQueryClient()
	const [f, setF] = useState({
		name: storage?.name ?? '',
		endpoint: storage?.endpoint ?? '',
		bucket: storage?.bucket ?? '',
		region: storage?.region ?? '',
		prefix: storage?.prefix ?? '',
		accessKeyId: storage?.accessKeyId ?? '',
		secretKey: '',
	})
	const [error, setError] = useState('')
	const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }))
	const save = useMutation({
		mutationFn: async () => {
			const saved = storage
				? await api<{ id: string }>(`${BASE}/storage/${storage.id}`, { method: 'PUT', body: f })
				: await api<{ id: string }>(`${BASE}/storage`, { method: 'POST', body: f })
			return api<{ ok: boolean; message?: string; warning?: string }>(`${BASE}/storage/${saved.id}/test`, {
				method: 'POST',
			})
		},
		onSuccess: (r) => {
			qc.invalidateQueries({ queryKey: ['platform-backup'] })
			if (!r.ok) {
				setError(`Saved, but the test did not pass: ${r.message ?? ''}`)
				return
			}
			toast.success('Stackstead now backs itself up every hour.')
			// A bucket rule that deletes under stackstead/ breaks backups (#777).
			// One line: the full words stay on the Bucket rules row (#1677).
			if (r.warning)
				toast.warning(
					r.warning.startsWith('Could not check')
						? 'Expiry rules could not be checked: see Bucket rules.'
						: 'A bucket rule may delete backups: see Bucket rules.',
				)
			onDone()
		},
		onError: (e) => setError(e.message),
	})
	return (
		<form
			className="grid gap-3"
			onSubmit={(e) => {
				e.preventDefault()
				setError('')
				save.mutate()
			}}
		>
			<Field label="Name" value={f.name} onChange={set('name')} required />
			<Field label="Address" value={f.endpoint} onChange={set('endpoint')} required />
			<div className="grid gap-3 sm:grid-cols-2">
				<Field label="Bucket" value={f.bucket} onChange={set('bucket')} required />
				<Field label="Region" value={f.region} onChange={set('region')} />
			</div>
			<Field label="Access key ID" value={f.accessKeyId} onChange={set('accessKeyId')} required />
			<Field label="Secret key" secret value={f.secretKey} onChange={set('secretKey')} required={!storage} />
			{error && <FormError>{error}</FormError>}
			<DialogFooter>
				<Button type="button" variant="ghost" onClick={onDone}>
					Cancel
				</Button>
				<Button type="submit" disabled={save.isPending}>
					{save.isPending ? 'Testing…' : 'Save and test'}
				</Button>
			</DialogFooter>
		</form>
	)
}

function KitDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const kit = useMutation({
		mutationFn: () => api<{ key: string; kit: string }>(`${BASE}/kit`, { method: 'POST' }),
	})
	const [started, setStarted] = useState(false)
	if (open && !started) {
		setStarted(true)
		kit.mutate()
	}
	const close = (o: boolean) => {
		if (!o) {
			setStarted(false)
			kit.reset()
		}
		onOpenChange(o)
	}
	const download = () => {
		if (!kit.data) return
		const a = document.createElement('a')
		a.href = URL.createObjectURL(new Blob([kit.data.kit], { type: 'text/plain' }))
		a.download = 'stackstead-platform-recovery-kit.txt'
		a.click()
		URL.revokeObjectURL(a.href)
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-2xl">
				<DialogHeader>
					<DialogTitle>Platform recovery kit</DialogTitle>
					<DialogDescription>
						The platform backup key and the master key. With them, a new server can be made into this
						Stackstead again. Keep them away from this server. Showing them is kept in Activity.
					</DialogDescription>
				</DialogHeader>
				{kit.isPending && <p className="text-ink-2">Opening the keys…</p>}
				{kit.isError && <FormError>{kit.error.message}</FormError>}
				{kit.data && (
					<pre className="max-h-72 overflow-auto rounded-lg border border-line bg-sunken p-3 text-note break-words whitespace-pre-wrap">
						{kit.data.kit}
					</pre>
				)}
				<DialogFooter>
					{kit.data && <Button onClick={download}>Download kit</Button>}
					<Button variant="outline" onClick={() => close(false)}>
						Close
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/** Stackstead's own backup and the installation's channels. */
export function PlatformBackup() {
	const state = useQuery({
		queryKey: ['platform-backup'],
		queryFn: () => api<{ coverage: ServiceCoverage; storage: Storage | null }>(BASE),
	})
	const [editing, setEditing] = useState(false)
	const [kit, setKit] = useState(false)
	const c = state.data?.coverage
	const st = state.data?.storage
	// The kit can open a prior complete backup even if the latest one is late or failing.
	const hasBackup = c?.state === 'covered' || (c?.parts?.length === 2 && c.parts.every((part) => part.lastAt))
	const reason =
		c?.state === 'none' && !st
			? 'Choose a storage below, then get the recovery kit once State says Covered.'
			: c?.reason
	return (
		<>
			<Section title="Stackstead's own backup">
				{state.isError ? (
					<p className="py-3 text-ink-2">It could not be read. {state.error.message}</p>
				) : !c ? (
					<p className="py-3 text-ink-2">Looking…</p>
				) : (
					<>
						<LineRow
							label="State"
							wrapValue
							tip="Every hour: its database and its data folder, kept 48 hours hourly and 30 days daily."
						>
							<div className="grid min-w-0 gap-1">
								<StateWord tone={STATE_DOT[c.state]}>{STATE_LABEL[c.state]}</StateWord>
								{reason && <p className="text-note break-words text-ink-3">{reason}</p>}
							</div>
						</LineRow>
						<LineRow label="Last good backup">{c.lastOk ? ago(c.lastOk) : 'none yet'}</LineRow>
					</>
				)}
				<LineRow label="Storage">
					{st && <span className="min-w-0 break-words">{`${st.name}, ${usedOf(st)}`}</span>}
					{c && !st && <span>none</span>}
					<Button size="sm" variant="outline" onClick={() => setEditing(true)}>
						{st ? 'Change storage' : 'Choose a storage'}
					</Button>
				</LineRow>
				{st?.expiryNote && (
					// A short state first, the full words below it, as State does:
					// the long reason never runs over the label (#1677).
					<LineRow label="Bucket rules" wrapValue>
						<div className="grid min-w-0 gap-1">
							<StateWord tone={st.expiryState === 'rules' ? 'err' : 'warn'}>
								{st.expiryState === 'rules' ? 'A rule may delete backups' : 'Not checked'}
							</StateWord>
							<p className="text-note break-words text-ink-3">{st.expiryNote}</p>
						</div>
					</LineRow>
				)}
				<LineRow
					label="Recovery kit"
					tip="What a new control server needs to take over, if this one is lost."
				>
					<Button size="sm" variant="outline" disabled={!hasBackup} onClick={() => setKit(true)}>
						Get the platform recovery kit
					</Button>
				</LineRow>
			</Section>
			<div className="-mx-5.5 border-t border-line px-5.5 pt-4.5 pb-2 max-page:-mx-4 max-page:px-4">
				<Channels
					base="/api/v1/instance/notifications/channels"
					title="Channels for this installation"
					note="Where Stackstead tells the instance admins its own backup failed."
				/>
			</div>
			<Dialog open={editing} onOpenChange={setEditing}>
				<DialogContent className="sm:max-w-lg">
					<DialogHeader>
						<DialogTitle>Storage for Stackstead's own backup</DialogTitle>
						<DialogDescription>
							Best in another provider or region than the workspaces' backups.
						</DialogDescription>
					</DialogHeader>
					{editing && <StorageForm storage={st ?? null} onDone={() => setEditing(false)} />}
				</DialogContent>
			</Dialog>
			<KitDialog open={kit} onOpenChange={setKit} />
		</>
	)
}
