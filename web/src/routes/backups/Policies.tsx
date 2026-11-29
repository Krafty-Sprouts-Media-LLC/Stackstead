// Backups, Policies: when backups run, how many restore points are kept, and
// where. The default policy is what new services follow; it can be changed but
// not removed.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { backupsPath, type Policy, policiesQuery, post, storagesQuery } from '@/api/backups'
import { FormError } from '@/auth/layout'
import { Confirm, useLast } from '@/components/confirm'
import { Choice, Field } from '@/components/form'
import { Section } from '@/components/section'
import { type Col, Table } from '@/components/table'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { keepWords, scheduleWords } from '@/routes/backups/shared'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const EMPTY = {
	name: '',
	every: 'day',
	at: '03:00',
	keepHourly: '0',
	keepDaily: '7',
	keepWeekly: '4',
	keepMonthly: '6',
	storageIds: [] as string[],
}

function PolicyDialog({
	open,
	onOpenChange,
	editing,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	editing: Policy | null
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const storages = useQuery(storagesQuery(w.id))
	const [f, setF] = useState(EMPTY)
	const [seeded, setSeeded] = useState<string | null>(null)
	const [error, setError] = useState('')
	const key = editing?.id ?? 'new'
	if (open && seeded !== key) {
		setSeeded(key)
		setError('')
		setF(
			editing
				? {
						name: editing.name,
						every: editing.every,
						at: editing.at || '03:00',
						keepHourly: String(editing.keepHourly),
						keepDaily: String(editing.keepDaily),
						keepWeekly: String(editing.keepWeekly),
						keepMonthly: String(editing.keepMonthly),
						storageIds: editing.storageIds,
					}
				: {
						...EMPTY,
						storageIds: (storages.data ?? [])
							.filter((s) => s.ready)
							.map((s) => s.id)
							.slice(0, 1),
					},
		)
	}
	const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }))
	const save = useMutation({
		mutationFn: () => {
			const body = {
				name: f.name,
				every: f.every,
				at: f.at,
				keepHourly: Number(f.keepHourly) || 0,
				keepDaily: Number(f.keepDaily) || 0,
				keepWeekly: Number(f.keepWeekly) || 0,
				keepMonthly: Number(f.keepMonthly) || 0,
				storageIds: f.storageIds,
			}
			return editing
				? post(`${backupsPath(w.id)}/policies/${editing.id}`, body, 'PUT')
				: post(`${backupsPath(w.id)}/policies`, body)
		},
		onSuccess: () => {
			toast.success(`Saved the policy ${f.name}.`)
			qc.invalidateQueries({ queryKey: ['backups', w.id] })
			setSeeded(null)
			onOpenChange(false)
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
					<DialogTitle>{editing ? `Edit ${editing.name}` : 'New policy'}</DialogTitle>
					<DialogDescription>
						When backups run, how many restore points are kept, and which storages they go to.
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
					<Field label="Name" value={f.name} onChange={set('name')} required />
					<div className="grid gap-3 sm:grid-cols-2">
						<Choice
							label="Runs"
							value={f.every}
							onChange={set('every')}
							options={[
								['day', 'Every day'],
								['hour', 'Every hour'],
							]}
						/>
						{f.every === 'day' && (
							<Field label="At (UTC)" value={f.at} onChange={set('at')} placeholder="03:00" />
						)}
					</div>
					<div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
						<Field label="Hourly" type="number" value={f.keepHourly} onChange={set('keepHourly')} />
						<Field label="Daily" type="number" value={f.keepDaily} onChange={set('keepDaily')} />
						<Field label="Weekly" type="number" value={f.keepWeekly} onChange={set('keepWeekly')} />
						<Field label="Monthly" type="number" value={f.keepMonthly} onChange={set('keepMonthly')} />
					</div>
					<p className="text-note text-ink-3">
						How many restore points of each kind are kept. Points you keep for good are never removed.
					</p>
					<fieldset className="grid gap-1.5">
						<legend className="mb-1 text-ui font-medium">Storages</legend>
						{(storages.data ?? []).map((s) => (
							<label key={s.id} className="flex items-center gap-2 text-ui">
								<input
									type="checkbox"
									disabled={!s.ready}
									checked={f.storageIds.includes(s.id)}
									onChange={(e) =>
										setF((x) => ({
											...x,
											storageIds: e.target.checked
												? [...x.storageIds, s.id]
												: x.storageIds.filter((id) => id !== s.id),
										}))
									}
								/>
								{s.name}
								{!s.ready && <span className="text-ink-3">(not tested yet)</span>}
							</label>
						))}
						<p className="text-note text-ink-3">
							Each storage gets its own copy. With two, one failing leaves the backup in one place only, not
							lost.
						</p>
					</fieldset>
					{error && <FormError>{error}</FormError>}
					<DialogFooter>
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
						<Button type="submit" disabled={save.isPending}>
							Save policy
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	)
}

export function Policies() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const policies = useQuery(policiesQuery(w.id))
	const storages = useQuery(storagesQuery(w.id))
	const admin = atLeast(w.role, 'admin')
	const [dialog, setDialog] = useState<{ editing: Policy | null } | null>(null)
	const [removing, setRemoving] = useState<Policy | null>(null)
	const lastRemoving = useLast(removing)
	const names = new Map((storages.data ?? []).map((s) => [s.id, s.name]))
	const cols: Col<Policy>[] = [
		{
			id: 'name',
			h: 'Policy',
			cell: (p) => (
				<div className="flex items-center gap-2">
					<span className="font-medium">{p.name}</span>
					{p.isDefault && (
						<span className="rounded-sm bg-fill-2 px-1.5 text-tag font-medium text-ink-2">Default</span>
					)}
				</div>
			),
		},
		{ id: 'when', h: 'Runs', cell: (p) => scheduleWords(p) },
		{ id: 'keep', h: 'Keeps', cell: (p) => keepWords(p) },
		{
			id: 'where',
			h: 'Storages',
			cell: (p) => p.storageIds.map((id) => names.get(id) ?? 'a removed storage').join(', '),
		},
		{ id: 'services', h: 'Services', cell: (p) => p.services },
	]
	if (admin)
		cols.push({
			id: 'act',
			h: <span className="sr-only">Change</span>,
			className: 'text-right',
			cell: (p) => (
				<div className="flex justify-end gap-1.5">
					<Button size="sm" variant="ghost" onClick={() => setDialog({ editing: p })}>
						Edit
					</Button>
					{!p.isDefault && (
						<Button size="sm" variant="ghost" onClick={() => setRemoving(p)}>
							Remove
						</Button>
					)}
				</div>
			),
		})
	return (
		<>
			<Section
				title="Policies"
				count={policies.data?.length}
				hint="New services follow the default policy. Change a service's policy on its Backups section."
				action={
					admin && (storages.data ?? []).some((s) => s.ready) ? (
						<Button size="sm" onClick={() => setDialog({ editing: null })}>
							New policy
						</Button>
					) : undefined
				}
			>
				{policies.isError ? (
					<p className="text-ink-2">The policies could not be read. {policies.error.message}</p>
				) : !policies.data ? (
					<p className="text-ink-2">Looking at the policies…</p>
				) : (
					<Table
						label="Policies"
						rows={policies.data}
						rowKey={(p) => p.id}
						empty="No policy yet. The Daily policy is made when the first storage passes its test."
						cols={cols}
					/>
				)}
			</Section>
			<PolicyDialog
				open={!!dialog}
				onOpenChange={(o) => !o && setDialog(null)}
				editing={dialog?.editing ?? null}
			/>
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove the policy ${lastRemoving?.name ?? ''}?`}
				desc="Its services follow the default policy from now on. Restore points already made stay until the default policy's keep rules remove them."
				action="Remove"
				onConfirm={async () => {
					if (!removing) return
					await post(`${backupsPath(w.id)}/policies/${removing.id}`, {}, 'DELETE')
					qc.invalidateQueries({ queryKey: ['backups', w.id] })
					setRemoving(null)
				}}
			/>
		</>
	)
}
