// Backups, Storage: where backups go. A storage is an S3-compatible bucket; it
// is used only after a test passes on a server. Its secret key is never shown
// again after saving. Removing a storage never deletes what is in the bucket.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { type Storage as Bucket, backupsPath, fullness, post, storagesQuery, usedOf } from '@/api/backups'
import { FormError } from '@/auth/layout'
import { Confirm, useLast } from '@/components/confirm'
import { Field } from '@/components/form'
import { Problem } from '@/components/problem'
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
import { atLeast, useCurrentWorkspace } from '@/workspace'

const GiB = 1024 ** 3

const BLANK = {
	name: '',
	endpoint: '',
	bucket: '',
	region: '',
	prefix: '',
	accessKeyId: '',
	secretKey: '',
	limitGb: '',
}

/** How full, as a state. */
/** What is wrong with a storage, worst first, and what to do (#600, #601, #777). */
function storageNote(s: Bucket): string {
	if (s.checkError) return s.checkError
	if (s.damage)
		return `${s.damage} Backups made since may depend on missing data. Look for a bucket rule that deletes or expires objects, or another tool cleaning the bucket, then remove it; the weekly check reads the data again.`
	if (s.expiryState === 'rules') return s.expiryNote ?? ''
	if (!s.cleanupError) return s.expiryNote ?? ''
	return `${s.cleanupError} Backups still work, but the bucket keeps growing until old points can be removed: check that it allows deleting (no object lock, and a key that may delete).`
}

function Fullness({ s }: { s: Bucket }) {
	const f = fullness(s)
	if (f >= 95) return <StateWord tone="err">Full</StateWord>
	if (f >= 80) return <StateWord tone="warn">Nearly full</StateWord>
	return null
}

/** Adds or edits a storage, then tests it. */
function StorageDialog({
	open,
	onOpenChange,
	editing,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	editing: Bucket | null
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const [f, setF] = useState(BLANK)
	const [error, setError] = useState('')
	const [warning, setWarning] = useState('')
	const [seeded, setSeeded] = useState<string | null>(null)
	// The storage this dialog saved: a second Save updates it, never adds another (#1678).
	const [savedId, setSavedId] = useState<string | null>(null)
	const key = editing?.id ?? 'new'
	if (open && seeded !== key) {
		setSeeded(key)
		setError('')
		setSavedId(null)
		setWarning('')
		setF(
			editing
				? {
						name: editing.name,
						endpoint: editing.endpoint,
						bucket: editing.bucket,
						region: editing.region,
						prefix: editing.prefix,
						accessKeyId: editing.accessKeyId,
						secretKey: '',
						limitGb: editing.limitBytes ? String(Math.round(editing.limitBytes / GiB)) : '',
					}
				: BLANK,
		)
	}
	const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }))
	const save = useMutation({
		mutationFn: async () => {
			const body = { ...f, limitGb: f.limitGb ? Number(f.limitGb) : null }
			const id = editing?.id ?? savedId
			const saved = id
				? await post<{ id: string }>(`${backupsPath(w.id)}/storages/${id}`, body, 'PUT')
				: await post<{ id: string }>(`${backupsPath(w.id)}/storages`, body)
			setSavedId(saved.id)
			return post<{ ok: boolean; message?: string; warning?: string }>(
				`${backupsPath(w.id)}/storages/${saved.id}/test`,
			)
		},
		onSuccess: (r) => {
			qc.invalidateQueries({ queryKey: ['backups', w.id] })
			if (!r.ok) {
				setError(`Saved, but the test did not pass, so it is not used yet: ${r.message ?? ''}`)
				return
			}
			if (r.warning) {
				// It works, but a bucket rule or an unreadable rule list needs a
				// person's eyes: keep the dialog open on it (#777).
				setWarning(r.warning)
				return
			}
			toast.success(`${f.name} works. Backups go there from now on.`)
			onOpenChange(false)
			setSeeded(null)
		},
		onError: (e) => setError(e.message),
	})
	return (
		<Dialog
			open={open}
			onOpenChange={(o) => {
				if (!o) setSeeded(null)
				onOpenChange(o)
			}}
		>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>{editing ? `Edit ${editing.name}` : 'Add storage'}</DialogTitle>
					<DialogDescription>
						Any S3-compatible bucket: Backblaze B2, Cloudflare R2, Wasabi, AWS or MinIO. Make the bucket and a
						key for it with your provider first, then paste them here. Stackstead tests it from one of your
						servers before using it.
					</DialogDescription>
				</DialogHeader>
				<form
					className="grid gap-3"
					onSubmit={(e) => {
						e.preventDefault()
						setError('')
						save.mutate()
					}}
				>
					<Field label="Name" value={f.name} onChange={set('name')} placeholder="B2 main" required />
					<Field
						label="Address"
						value={f.endpoint}
						onChange={set('endpoint')}
						placeholder="s3.eu-central-003.backblazeb2.com"
						required
					/>
					<div className="grid gap-3 sm:grid-cols-2">
						<Field label="Bucket" value={f.bucket} onChange={set('bucket')} required />
						<Field
							label="Region"
							value={f.region}
							onChange={set('region')}
							hint="If your provider asks for one."
						/>
					</div>
					<Field
						label="Folder"
						value={f.prefix}
						onChange={set('prefix')}
						hint="Optional: a folder inside the bucket."
					/>
					<Field label="Access key ID" value={f.accessKeyId} onChange={set('accessKeyId')} required />
					<Field
						label="Secret key"
						secret
						value={f.secretKey}
						onChange={set('secretKey')}
						required={!editing}
						autoComplete="new-password"
						hint={
							editing ? 'Leave empty to keep the saved one.' : 'It is stored sealed and never shown again.'
						}
					/>
					<Field
						label="Size limit (GB)"
						type="number"
						value={f.limitGb}
						onChange={set('limitGb')}
						hint="Optional. The limit you set with your provider: you are warned at 80% and alerted at 95%."
					/>
					{error && <FormError>{error}</FormError>}
					{warning && (
						<Problem
							tone="warn"
							title={
								warning.startsWith('Could not check')
									? 'Expiry rules could not be checked'
									: 'A bucket rule may delete your backups'
							}
							cause={`${f.name} works and is saved. ${warning}`}
						/>
					)}
					<DialogFooter>
						{!warning && (
							<Button
								type="button"
								variant="ghost"
								onClick={() => {
									setSeeded(null)
									onOpenChange(false)
								}}
							>
								Cancel
							</Button>
						)}
						{warning ? (
							<Button
								type="button"
								onClick={() => {
									setSeeded(null)
									onOpenChange(false)
								}}
							>
								Done
							</Button>
						) : (
							<Button type="submit" disabled={save.isPending}>
								{save.isPending ? 'Testing…' : savedId ? 'Save again and test' : 'Save and test'}
							</Button>
						)}
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	)
}

/**
 * The storages as rows, not a table: they live in a side sheet, where a wide
 * table scrolled sideways and cut its first column off (#1036). Each row is
 * the name and state, the address under it (it may wrap), then the size (never
 * split from its unit), when it was last checked, and the buttons.
 */
export function StorageRows({
	rows,
	admin,
	testing,
	state,
	onTest,
	onEdit,
	onRemove,
}: {
	rows: Bucket[]
	admin: boolean
	testing: boolean
	state: (s: Bucket) => ReactNode
	onTest: (s: Bucket) => void
	onEdit: (s: Bucket) => void
	onRemove: (s: Bucket) => void
}) {
	if (rows.length === 0)
		return (
			<p className="py-9 text-center text-ink-3">
				No storage yet. Add an S3 bucket, and every service starts backing up daily.
			</p>
		)
	return (
		<ul aria-label="Storages" className="m-0 list-none divide-y divide-line border-y border-line p-0">
			{rows.map((s) => (
				<li key={s.id} className="grid gap-1.5 py-3">
					<div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
						<span className="min-w-0 break-words font-medium">{s.name}</span>
						{state(s)}
					</div>
					<div className="break-all text-note text-ink-3">
						{s.endpoint} / {s.bucket}
					</div>
					<div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-ui">
						<span className="whitespace-nowrap">{usedOf(s)}</span>
						<Fullness s={s} />
						<span className="whitespace-nowrap text-note text-ink-3">Checked {ago(s.checkedAt)}</span>
					</div>
					{admin && (
						<div className="flex flex-wrap gap-1.5 pt-1">
							<Button size="sm" variant="outline" disabled={testing} onClick={() => onTest(s)}>
								Test
							</Button>
							<Button size="sm" variant="ghost" onClick={() => onEdit(s)}>
								Edit
							</Button>
							<Button size="sm" variant="ghost" onClick={() => onRemove(s)}>
								Remove
							</Button>
						</div>
					)}
				</li>
			))}
		</ul>
	)
}

export function Storage() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const storages = useQuery(storagesQuery(w.id))
	const admin = atLeast(w.role, 'admin')
	const [dialog, setDialog] = useState<{ editing: Bucket | null } | null>(null)
	const [removing, setRemoving] = useState<Bucket | null>(null)
	const lastRemoving = useLast(removing)
	const test = useMutation({
		mutationFn: (s: Bucket) =>
			post<{ ok: boolean; message?: string; warning?: string }>(`${backupsPath(w.id)}/storages/${s.id}/test`),
		onSuccess: (r, s) => {
			qc.invalidateQueries({ queryKey: ['backups', w.id] })
			// One line: the full words stay on the storage (#1677).
			if (r.ok && r.warning)
				toast.warning(
					r.warning.startsWith('Could not check')
						? `${s.name} works. Its expiry rules could not be checked.`
						: `${s.name} works, but a bucket rule may delete backups.`,
				)
			else if (r.ok) toast.success(`${s.name} works.`)
			else toast.error(`${s.name} did not pass: ${r.message ?? ''}`)
		},
		onError: (e) => toast.error(e.message),
	})
	const list = storages.data ?? []
	/** What a storage's state word says. */
	const state = (s: Bucket) =>
		s.ready && s.damage ? (
			<StateWord tone="err">Data damaged</StateWord>
		) : s.ready && s.expiryState === 'rules' ? (
			<StateWord tone="warn">A rule may delete backups</StateWord>
		) : s.ready && s.cleanupError ? (
			<StateWord tone="warn">Old points not removed</StateWord>
		) : s.ready ? (
			<StateWord tone="ok">Working</StateWord>
		) : s.checkError ? (
			<StateWord tone="err">Did not pass</StateWord>
		) : (
			<StateWord tone="off">Not tested</StateWord>
		)

	return (
		<>
			<Section
				title="Where backups are kept"
				count={storages.data?.length}
				hint="Each storage is written by itself, so one that fails never stops the others."
				action={
					admin ? (
						<Button size="sm" onClick={() => setDialog({ editing: null })}>
							Add storage
						</Button>
					) : undefined
				}
			>
				{storages.isError ? (
					<p className="text-ink-2">Storages could not be read. {storages.error.message}</p>
				) : !storages.data ? (
					<p className="text-ink-2">Looking at the storages…</p>
				) : (
					<StorageRows
						rows={list}
						admin={admin}
						testing={test.isPending}
						state={state}
						onTest={(s) => test.mutate(s)}
						onEdit={(s) => setDialog({ editing: s })}
						onRemove={setRemoving}
					/>
				)}
				{list.some((s) => s.checkError || s.damage || s.cleanupError || s.expiryNote) && (
					<div className="mt-3 grid gap-1 text-ui text-ink-2">
						{list
							.filter((s) => s.checkError || s.damage || s.cleanupError || s.expiryNote)
							.map((s) => (
								<p key={s.id}>
									<b className="font-medium">{s.name}:</b> {storageNote(s)}
								</p>
							))}
					</div>
				)}
			</Section>
			<StorageDialog
				open={!!dialog}
				onOpenChange={(o) => !o && setDialog(null)}
				editing={dialog?.editing ?? null}
			/>
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${lastRemoving?.name ?? ''}?`}
				desc="Stackstead stops using it. The backups already in the bucket stay there, and the recovery kit still opens them."
				action="Remove"
				onConfirm={async () => {
					if (!removing) return
					await post(`${backupsPath(w.id)}/storages/${removing.id}`, {}, 'DELETE')
					qc.invalidateQueries({ queryKey: ['backups', w.id] })
					setRemoving(null)
				}}
			/>
		</>
	)
}
