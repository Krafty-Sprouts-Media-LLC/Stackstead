// Steps 3 and 4, v6: copied and checked, then switching one service at a
// time. Each copy is counted on both sides as it was when it ran, for
// information; the count that decides comes at the switch, with Dokploy
// stopped. Only sites run on temporary addresses before their switch. A
// switch the counts stop leaves the service stopped on both sides, with
// what differs and the way back: start it on Dokploy again. After a
// switch, the records to set at the DNS host, checked every minute.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { estimateMinutes, type Move, type MoveItem, startOnDokploy, step } from '@/api/imports'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import type { DotTone } from '@/components/dot'
import { Problem } from '@/components/problem'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Table } from '@/components/table'
import { Button } from '@/components/ui/button'

const STATE: Record<string, [DotTone, string]> = {
	planned: ['off', 'Waiting'],
	copying: ['run', 'Copying'],
	copied: ['ok', 'Copied'],
	switching: ['run', 'Switching'],
	switched: ['ok', 'Switched'],
	stays: ['off', 'Stays on Dokploy'],
	failed: ['err', 'Stopped'],
}

const stepOf = (n: number) => <span className="text-note text-ink-3">Step {n} of 5</span>

/** "a", "a and b", "a, b and c". */
export function names(list: string[]) {
	if (list.length < 2) return list.join('')
	return `${list.slice(0, -1).join(', ')} and ${list[list.length - 1]}`
}

export function Moving({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const refresh = () => qc.invalidateQueries({ queryKey: ['imports', ws, m.id] })
	const services = m.items.filter((i) => i.serviceId)
	const failed = services.filter((i) => i.state === 'failed')
	const switched = services.filter((i) => i.state === 'switched' && i.dns?.length)
	const counted = m.items.filter((i) => i.counts?.length)
	return (
		<>
			{failed.length > 0 && (
				<div>
					{failed.map((i) => (
						<Failed key={i.id} ws={ws} m={m} i={i} onDone={refresh} />
					))}
				</div>
			)}
			<Section title="Copied, and checked before anything switches" action={stepOf(3)}>
				<div className="grid gap-6">
					<Table
						rows={services}
						rowKey={(i) => i.id}
						empty="Nothing here yet."
						cols={[
							{ id: 'name', h: 'Service', cell: (i) => <span className="font-medium">{i.name}</span> },
							{
								id: 'state',
								h: 'State',
								cell: (i) => {
									const s = STATE[i.state]
									return s ? <StateWord tone={s[0]}>{s[1]}</StateWord> : i.state
								},
							},
							{
								id: 'last',
								h: 'Last line',
								cell: (i) => (
									<span className="font-mono text-note break-all text-ink-3">{i.logs?.at(-1) ?? ''}</span>
								),
							},
						]}
					/>
					{counted.length > 0 && (
						<Table
							rows={counted.flatMap((i) =>
								(i.counts ?? []).map((c, n) => ({ ...c, key: `${i.id}-${n}`, name: i.name })),
							)}
							rowKey={(c) => c.key}
							empty="Nothing here yet."
							cols={[
								{ id: 'what', h: 'Data', cell: (c) => `${c.name}, ${c.what}` },
								{
									id: 'there',
									h: 'On Dokploy',
									className: 'tabular-nums',
									cell: (c) => c.there.toLocaleString(),
								},
								{
									id: 'here',
									h: 'In Stackstead',
									className: 'tabular-nums',
									cell: (c) => c.here.toLocaleString(),
								},
								{
									id: 'same',
									h: '',
									cell: (c) =>
										c.there === c.here && c.newestThere === c.newestHere ? (
											<StateWord tone="ok">Same</StateWord>
										) : (
											<StateWord tone="warn">Differs</StateWord>
										),
								},
							]}
						/>
					)}
				</div>
			</Section>
			<Switch ws={ws} m={m} onDone={refresh} />
			{switched.length > 0 && <Records m={m} items={switched} />}
		</>
	)
}

function Failed({ ws, m, i, onDone }: { ws: string; m: Move; i: MoveItem; onDone: () => void }) {
	const start = useMutation({ mutationFn: () => startOnDokploy(ws, m.id, i.id), onSuccess: onDone })
	return (
		<Problem
			tone="err"
			title={`${i.name} was not switched`}
			cause={
				<>
					<span className="block break-words text-ink">{i.detail}</span>
					<span className="mt-1 block text-ink-3">
						It is stopped here. Start it on Dokploy again to bring the old one back, or switch it again.
					</span>
				</>
			}
		>
			<Button variant="outline" disabled={start.isPending} onClick={() => start.mutate()}>
				Start it on Dokploy again
			</Button>
			<FormError>{start.error?.message}</FormError>
		</Problem>
	)
}

function Switch({ ws, m, onDone }: { ws: string; m: Move; onDone: () => void }) {
	const [open, setOpen] = useState(false)
	const [asking, setAsking] = useState(false)
	const [chosen, setChosen] = useState<string[]>([])
	const can = m.items.filter((i) => i.serviceId && (i.state === 'copied' || i.state === 'failed'))
	if (can.length === 0) return null
	const picked = can.filter((i) => chosen.includes(i.id))
	return (
		<Section title="Switching, one service at a time" action={stepOf(4)}>
			{!open ? (
				<Button onClick={() => setOpen(true)}>Choose what to switch</Button>
			) : (
				<div className="grid justify-items-start gap-2">
					<p className="max-w-170 text-ink-3">
						Switch an app together with its databases. They stop on Dokploy, what changed is copied, the
						counts must match, then they start here. There is no switch back.
					</p>
					{can.map((i) => (
						<label key={i.id} className="flex min-w-0 items-center gap-2 break-all">
							<input
								type="checkbox"
								className="accent-brand"
								checked={chosen.includes(i.id)}
								onChange={(e) =>
									setChosen((c) => (e.target.checked ? [...c, i.id] : c.filter((x) => x !== i.id)))
								}
							/>
							{i.name}
						</label>
					))}
					<Button className="mt-1" disabled={picked.length === 0} onClick={() => setAsking(true)}>
						Switch {picked.length}
					</Button>
				</div>
			)}
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				destructive={false}
				title={`Switch ${names(picked.map((i) => i.name))}?`}
				desc={`${names(picked.map((i) => i.name))} stop on Dokploy, what changed is copied, the counts must match, then they start here${m.targetAddress ? ` (${m.targetAddress})` : ''}. About ${estimateMinutes(picked)} minutes without them, from the first copy's speed.`}
				action="Switch them"
				onConfirm={async () => {
					await step(ws, m.id, 'switch', { itemIds: picked.map((i) => i.id) })
					setChosen([])
					setOpen(false)
					onDone()
				}}
			/>
		</Section>
	)
}

function Records({ m, items }: { m: Move; items: MoveItem[] }) {
	const rows = items.flatMap((i) => i.dns ?? [])
	const text = rows.map((r) => `${r.host} ${r.type} ${r.value}`).join('\n')
	return (
		<Section
			title="Set these at your DNS host"
			hint="Checked every minute. Stackstead changes only the records it made itself."
			action={
				<Button variant="outline" size="sm" onClick={() => copy(text)}>
					Copy the records
				</Button>
			}
		>
			<Table
				rows={rows}
				rowKey={(r) => r.host}
				empty="Nothing here yet."
				cols={[
					{ id: 'host', h: 'Name', className: 'break-all', cell: (r) => r.host },
					{
						id: 'rec',
						h: 'Record',
						cell: (r) => <span className="font-mono text-note break-all">{`${r.type} ${r.value}`}</span>,
					},
					{
						id: 'state',
						h: 'Now',
						cell: (r) =>
							r.done ? (
								<StateWord tone="ok">Points here</StateWord>
							) : (
								<span className="text-warn-ink">{`${r.host} still points to ${(r.seen ?? []).join(', ') || 'nothing'}`}</span>
							),
					},
				]}
			/>
			<p className="mt-3 text-note text-ink-3">
				HTTPS starts for each name once it points to {m.targetAddress || 'your server'}.
			</p>
		</Section>
	)
}
