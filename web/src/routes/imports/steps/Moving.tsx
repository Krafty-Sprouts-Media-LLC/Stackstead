// Steps 3 and 4: copied and checked, then switching one service at a time.
// Each copy is counted on both sides as it was when it ran, for
// information; the count that decides comes at the switch, with Dokploy
// stopped. Only sites run on temporary addresses before their switch. A
// switch the counts stop leaves the service stopped on both sides, with
// what differs and the way back: start it on Dokploy again. After a
// switch, the records to set at the DNS host, checked every minute.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { estimateMinutes, type Move, type MoveItem, startOnDokploy, step } from '@/api/imports'
import { Confirm } from '@/components/confirm'
import { Panel, SimpleTable } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { copy } from '@/routes/servers/AddServerDialog'

const STATE: Record<string, string> = {
	planned: 'Waiting',
	copying: 'Copying',
	copied: 'Copied',
	switching: 'Switching',
	switched: 'Switched',
	stays: 'Stays on Dokploy',
	failed: 'Stopped',
}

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
			{failed.map((i) => (
				<Failed key={i.id} ws={ws} m={m} i={i} onDone={refresh} />
			))}
			<Panel title="Copied, and checked before anything switches" note="Step 3 of 5" pad={false}>
				<SimpleTable
					rows={services}
					rowKey={(i) => i.id}
					cols={[
						{ id: 'name', h: 'Service', cell: (i) => i.name },
						{ id: 'state', h: 'State', cell: (i) => STATE[i.state] ?? i.state },
						{
							id: 'last',
							h: 'Last line',
							cell: (i) => <span className="text-ink-3">{i.logs?.at(-1) ?? ''}</span>,
						},
					]}
				/>
				{counted.length > 0 && (
					<SimpleTable
						rows={counted.flatMap((i) =>
							(i.counts ?? []).map((c, n) => ({ ...c, key: `${i.id}-${n}`, name: i.name })),
						)}
						rowKey={(c) => c.key}
						cols={[
							{ id: 'what', h: 'Data', cell: (c) => `${c.name}, ${c.what}` },
							{ id: 'there', h: 'On Dokploy', cell: (c) => c.there.toLocaleString() },
							{ id: 'here', h: 'In Stackstead', cell: (c) => c.here.toLocaleString() },
							{
								id: 'same',
								h: '',
								cell: (c) => (c.there === c.here && c.newestThere === c.newestHere ? 'Same' : 'Differs'),
							},
						]}
					/>
				)}
			</Panel>
			<Switch ws={ws} m={m} onDone={refresh} />
			{switched.length > 0 && <Records m={m} items={switched} />}
		</>
	)
}

function Failed({ ws, m, i, onDone }: { ws: string; m: Move; i: MoveItem; onDone: () => void }) {
	const start = useMutation({ mutationFn: () => startOnDokploy(ws, m.id, i.id), onSuccess: onDone })
	return (
		<Panel title={`${i.name} was not switched`}>
			<div className="space-y-2 text-[13px]">
				<p>{i.detail}</p>
				<p className="text-ink-3">
					It is stopped here. Start it on Dokploy again to bring the old one back, or switch it again.
				</p>
				<Button variant="outline" disabled={start.isPending} onClick={() => start.mutate()}>
					Start it on Dokploy again
				</Button>
				{start.error && <p className="text-destructive">{start.error.message}</p>}
			</div>
		</Panel>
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
		<Panel title="Switching, one service at a time" note="Step 4 of 5">
			{!open ? (
				<Button onClick={() => setOpen(true)}>Choose what to switch</Button>
			) : (
				<div className="space-y-2 text-[13px]">
					<p className="text-ink-3">
						Switch an app together with its databases. They stop on Dokploy, what changed is copied, the
						counts must match, then they start here. There is no switch back.
					</p>
					{can.map((i) => (
						<label key={i.id} className="flex items-center gap-2">
							<input
								type="checkbox"
								checked={chosen.includes(i.id)}
								onChange={(e) =>
									setChosen((c) => (e.target.checked ? [...c, i.id] : c.filter((x) => x !== i.id)))
								}
							/>
							{i.name}
						</label>
					))}
					<Button disabled={picked.length === 0} onClick={() => setAsking(true)}>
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
		</Panel>
	)
}

function Records({ m, items }: { m: Move; items: MoveItem[] }) {
	const rows = items.flatMap((i) => i.dns ?? [])
	const text = rows.map((r) => `${r.host} ${r.type} ${r.value}`).join('\n')
	return (
		<Panel
			title="Set these at your DNS host"
			hint="Checked every minute. Stackstead changes only the records it made itself."
			actions={
				<Button variant="outline" size="sm" onClick={() => copy(text)}>
					Copy the records
				</Button>
			}
			pad={false}
		>
			<SimpleTable
				rows={rows}
				rowKey={(r) => r.host}
				cols={[
					{ id: 'host', h: 'Name', cell: (r) => r.host },
					{ id: 'rec', h: 'Record', cell: (r) => `${r.type} ${r.value}` },
					{
						id: 'state',
						h: 'Now',
						cell: (r) =>
							r.done ? 'Points here' : `${r.host} still points to ${(r.seen ?? []).join(', ') || 'nothing'}`,
					},
				]}
			/>
			<p className="px-4 py-2 text-[13px] text-ink-3">
				HTTPS starts for each name once it points to {m.targetAddress || 'your server'}.
			</p>
		</Panel>
	)
}
