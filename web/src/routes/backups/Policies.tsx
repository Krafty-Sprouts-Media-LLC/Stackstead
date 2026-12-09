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
import { PanelList, PanelListItem } from '@/components/panel-list'
import { GroupNames, Section } from '@/components/section'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import {
	askedToConfirm,
	KEEPS_THAT_FIT,
	keepsForSchedule,
	keepWords,
	nextWords,
	ordinal,
	removesIn,
	scheduleWords,
	WEEKDAYS,
} from '@/routes/backups/shared'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** How often an every-few-hours policy may run (#987). */
const EVERY_HOURS = [1, 2, 3, 4, 6, 12]

const EMPTY = {
	name: '',
	every: 'day' as Policy['every'],
	hours: '1',
	at: '03:00',
	at2: '',
	days: [] as number[],
	monthDay: '1',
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
						hours: String(editing.hours || 1),
						at: editing.at || '03:00',
						at2: editing.at2 ?? '',
						days: editing.days ?? [],
						monthDay: String(editing.monthDay || 1),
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
	// A new schedule keeps the person's numbers wherever they still fit
	// (#1271): it never lowers a keep by itself.
	const setEvery = (v: string) => {
		const every = v as Policy['every']
		setF((x) => ({
			...x,
			every,
			days: every === 'week' ? [x.days[0] ?? 0] : every === 'day' && x.every === 'day' ? x.days : [],
			...keepsForSchedule(every, x),
		}))
	}
	// A second time a day: daily keeps hold one point a day, so hourly keeps
	// are suggested for both (#1271).
	const setAt2 = (v: string) =>
		setF((x) => ({
			...x,
			at2: v,
			keepHourly:
				!x.at2.trim() && v.trim() && !(Number(x.keepHourly) > 0)
					? String(2 * (Number(x.keepDaily) || 7))
					: x.keepHourly,
		}))
	const keeps = KEEPS_THAT_FIT[f.every].map((k) => k[0].toUpperCase() + k.slice(1))
	const [lowering, setLowering] = useState<string | null>(null)
	const save = useMutation({
		mutationFn: async (confirmLower: boolean) => {
			const body = {
				name: f.name,
				every: f.every,
				hours: Number(f.hours) || 1,
				at: f.at,
				at2: f.every === 'day' ? f.at2.trim() : '',
				days: f.days,
				monthDay: Number(f.monthDay) || 1,
				keepHourly: keeps.includes('Hourly') ? Number(f.keepHourly) || 0 : 0,
				keepDaily: keeps.includes('Daily') ? Number(f.keepDaily) || 0 : 0,
				keepWeekly: keeps.includes('Weekly') ? Number(f.keepWeekly) || 0 : 0,
				keepMonthly: Number(f.keepMonthly) || 0,
				storageIds: f.storageIds,
				confirmLower,
				confirmedRemoves: confirmLower ? removesIn(lowering ?? '') : undefined,
			}
			// Fewer points kept removes points at the next backup: ask first,
			// saying how many (#1271).
			if (
				editing &&
				!confirmLower &&
				(body.keepHourly < editing.keepHourly ||
					body.keepDaily < editing.keepDaily ||
					body.keepWeekly < editing.keepWeekly ||
					body.keepMonthly < editing.keepMonthly)
			) {
				const r = (await post(`${backupsPath(w.id)}/policies/${editing.id}/lowering`, {
					keepHourly: body.keepHourly,
					keepDaily: body.keepDaily,
					keepWeekly: body.keepWeekly,
					keepMonthly: body.keepMonthly,
					storageIds: body.storageIds,
				})) as { lowers: boolean; words?: string }
				if (r.lowers) {
					setLowering(r.words ?? 'This keeps fewer restore points than before.')
					return 'asked'
				}
			}
			return editing
				? post(`${backupsPath(w.id)}/policies/${editing.id}`, body, 'PUT')
				: post(`${backupsPath(w.id)}/policies`, body)
		},
		onSuccess: (r) => {
			if (r === 'asked') return
			toast.success(`Saved the policy ${f.name}.`)
			qc.invalidateQueries({ queryKey: ['backups', w.id] })
			setSeeded(null)
			onOpenChange(false)
		},
		onError: (e, confirmLower) => {
			// The confirm box shows its own failure.
			if (confirmLower) return
			// The server found points to remove that this screen did not
			// (another storage, or keeps changed meanwhile): ask here too.
			const words = askedToConfirm(e)
			if (words) setLowering(words)
			else setError(e.message)
		},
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
						save.mutate(false)
					}}
				>
					<Field label="Name" value={f.name} onChange={set('name')} required />
					<div className="grid gap-3 sm:grid-cols-2">
						<Choice
							label="Runs"
							value={f.every}
							onChange={setEvery}
							options={[
								['day', 'Every day'],
								['hour', 'Every few hours'],
								['week', 'Every week'],
								['month', 'Every month'],
							]}
						/>
						{f.every === 'hour' && (
							<Choice
								label="Every"
								value={f.hours}
								onChange={set('hours')}
								options={EVERY_HOURS.map((n) => [String(n), n === 1 ? '1 hour' : `${n} hours`])}
							/>
						)}
						{f.every === 'week' && (
							<Choice
								label="On"
								value={String(f.days[0] ?? 0)}
								onChange={(v) => setF((x) => ({ ...x, days: [Number(v)] }))}
								options={WEEKDAYS.map((d, i) => [String(i), d])}
							/>
						)}
						{f.every === 'month' && (
							<Choice
								label="On the"
								value={f.monthDay}
								onChange={set('monthDay')}
								options={[
									...Array.from({ length: 28 }, (_, i): [string, string] => [String(i + 1), ordinal(i + 1)]),
									['-1', 'Last day'],
								]}
							/>
						)}
						{f.every !== 'hour' && (
							<Field label="At (UTC)" value={f.at} onChange={set('at')} placeholder="03:00" />
						)}
						{f.every === 'day' && (
							<Field label="And at (UTC), optional" value={f.at2} onChange={setAt2} placeholder="15:00" />
						)}
					</div>
					{f.every === 'day' && (
						<fieldset className="grid gap-1.5">
							<legend className="mb-1 text-ui font-medium">On</legend>
							<div className="flex flex-wrap gap-x-3 gap-y-1.5">
								{WEEKDAYS.map((d, i) => (
									<label key={d} className="flex items-center gap-1.5 text-ui">
										<input
											type="checkbox"
											checked={f.days.length === 0 || f.days.includes(i)}
											onChange={(e) =>
												setF((x) => {
													const all = x.days.length === 0 ? [0, 1, 2, 3, 4, 5, 6] : x.days
													const days = e.target.checked
														? [...all, i].sort((a, b) => a - b)
														: all.filter((n) => n !== i)
													return { ...x, days: days.length === 7 ? [] : days.length ? days : [i] }
												})
											}
										/>
										{d.slice(0, 3)}
									</label>
								))}
							</div>
						</fieldset>
					)}
					<div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
						{keeps.includes('Hourly') && (
							<Field label="Hourly" type="number" value={f.keepHourly} onChange={set('keepHourly')} />
						)}
						{keeps.includes('Daily') && (
							<Field label="Daily" type="number" value={f.keepDaily} onChange={set('keepDaily')} />
						)}
						{keeps.includes('Weekly') && (
							<Field label="Weekly" type="number" value={f.keepWeekly} onChange={set('keepWeekly')} />
						)}
						<Field label="Monthly" type="number" value={f.keepMonthly} onChange={set('keepMonthly')} />
					</div>
					<p className="text-note text-ink-3">
						How many restore points of each kind are kept. Points you keep for good are never removed.
					</p>
					{f.every === 'day' && f.at2.trim() !== '' && !(Number(f.keepHourly) > 0) && (
						<p className="text-note text-ink-2">
							One point a day is kept: daily keeps hold the later of the two times. Keep hourly points to keep
							both.
						</p>
					)}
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
			<Confirm
				open={lowering !== null}
				onOpenChange={(o) => !o && setLowering(null)}
				title="Keep fewer restore points?"
				desc={lowering ?? ''}
				action="Keep fewer"
				onConfirm={async () => {
					try {
						await save.mutateAsync(true)
					} catch (e) {
						// More points would go than when asked: say the new count, ask again (#1290).
						const words = askedToConfirm(e)
						if (!words) throw e
						setLowering(words)
						throw new Error('')
					}
					setLowering(null)
				}}
			/>
		</Dialog>
	)
}

/** The policy list and its actions in Settings, Backups. */
export function Policies() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const policies = useQuery(policiesQuery(w.id))
	const storages = useQuery(storagesQuery(w.id))
	const admin = atLeast(w.role, 'admin')
	const [dialog, setDialog] = useState<{ editing: Policy | null } | null>(null)
	const [removing, setRemoving] = useState<Policy | null>(null)
	const lastRemoving = useLast(removing)
	const [removeFewer, setRemoveFewer] = useState('')
	const names = new Map((storages.data ?? []).map((s) => [s.id, s.name]))
	return (
		<>
			<GroupNames.Provider value={['Policies']}>
				<Section
					title="Policies"
					note="New services follow the default policy. Change a service's policy on its Backups section."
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
					) : policies.data.length === 0 ? (
						<p className="py-3 text-note text-ink-3">
							No policy yet. The Daily policy is made when the first storage passes its test.
						</p>
					) : (
						<PanelList label="Policies">
							{policies.data.map((p) => {
								const next = nextWords(p.next)
								const destinations = p.storageIds.map((id) => names.get(id) ?? 'a removed storage').join(', ')
								const keeps = keepWords(p)
								return (
									<PanelListItem
										key={p.id}
										label={p.name}
										state={p.isDefault && <Tag>Default</Tag>}
										facts={
											<>
												<span>
													{scheduleWords(p)}
													{next && ` · ${next.replace('Next: ', 'next ')}`}
												</span>
												{keeps && (
													<>
														{' · '}
														<span>Keeps {keeps}</span>
													</>
												)}
												{' · '}
												<span>
													{destinations || 'No storage'} · {p.services}{' '}
													{p.services === 1 ? 'service' : 'services'}
												</span>
											</>
										}
										actions={
											admin && (
												<>
													<Button size="sm" variant="ghost" onClick={() => setDialog({ editing: p })}>
														Edit
													</Button>
													{!p.isDefault && (
														<Button size="sm" variant="ghost" onClick={() => setRemoving(p)}>
															Remove
														</Button>
													)}
												</>
											)
										}
									/>
								)
							})}
						</PanelList>
					)}
				</Section>
			</GroupNames.Provider>
			<PolicyDialog
				open={!!dialog}
				onOpenChange={(o) => !o && setDialog(null)}
				editing={dialog?.editing ?? null}
			/>
			<Confirm
				open={!!removing}
				onOpenChange={(o) => {
					if (!o) {
						setRemoving(null)
						setRemoveFewer('')
					}
				}}
				title={`Remove the policy ${lastRemoving?.name ?? ''}?`}
				desc={
					removeFewer ||
					"Its services follow the default policy from now on. Restore points already made stay until the default policy's keep rules remove them."
				}
				action={removeFewer ? 'Remove and keep fewer' : 'Remove'}
				onConfirm={async () => {
					if (!removing) return
					try {
						await post(
							`${backupsPath(w.id)}/policies/${removing.id}`,
							removeFewer ? { confirmLower: true, confirmedRemoves: removesIn(removeFewer) } : {},
							'DELETE',
						)
					} catch (e) {
						// The default keeps fewer points: say how many go, ask again (#1271).
						// Asked again when more would go than said (#1290).
						const words = askedToConfirm(e)
						if (!words) throw e
						setRemoveFewer(words)
						throw new Error('')
					}
					qc.invalidateQueries({ queryKey: ['backups', w.id] })
					setRemoving(null)
					setRemoveFewer('')
				}}
			/>
		</>
	)
}
