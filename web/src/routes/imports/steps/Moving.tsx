// Steps 3 and 4 (redesign/v10-refresh migrations.js): copied and compared,
// then switching one service at a time. Each copy is counted on both sides as
// it was when it ran, for information; the count that decides comes at the
// switch, with Dokploy stopped. Only sites run on temporary addresses before
// their switch. A switch the counts stop leaves the service stopped on both
// sides, with what differs and the way back: start it on Dokploy again. After a
// switch, the records to set at the DNS host, checked every minute.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { busy, estimateMinutes, type Move, type MoveItem, startOnDokploy, step, toCopy } from '@/api/imports'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import { Glyph, type GlyphName } from '@/components/glyph'
import { StateBadge } from '@/components/panel'
import { Button } from '@/components/ui/button'
import { Warning } from '@/components/warning'
import { cn } from '@/lib/utils'
import { Bar, Block, Small } from '../pieces'

const STATE: Record<string, ['ok' | 'warn' | 'err' | 'run' | 'off', string, GlyphName]> = {
	planned: ['off', 'Waiting', 'clock'],
	copying: ['run', 'Copying', 'copy'],
	copied: ['run', 'Ready', 'globe'],
	switching: ['run', 'Switching', 'route'],
	switched: ['ok', 'Switched', 'okc'],
	stays: ['off', 'On Dokploy', 'pause'],
	failed: ['err', 'Stopped', 'alert'],
}

/** "a", "a and b", "a, b and c". */
export function names(list: string[]) {
	if (list.length < 2) return list.join('')
	return `${list.slice(0, -1).join(', ')} and ${list[list.length - 1]}`
}

export function Moving({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const refresh = () => qc.invalidateQueries({ queryKey: ['imports', ws, m.id] })
	return (
		<>
			{m.items
				.filter((i) => i.serviceId && i.state === 'failed')
				.map((i) => (
					<Failed key={i.id} ws={ws} m={m} i={i} onDone={refresh} />
				))}
			<Switch ws={ws} m={m} onDone={refresh} />
			<Counts m={m} />
		</>
	)
}

function Failed({ ws, m, i, onDone }: { ws: string; m: Move; i: MoveItem; onDone: () => void }) {
	const start = useMutation({ mutationFn: () => startOnDokploy(ws, m.id, i.id), onSuccess: onDone })
	const again = useMutation({
		mutationFn: () => step(ws, m.id, 'copy', { itemIds: [i.id] }),
		onSuccess: onDone,
	})
	// One that never came across is copied again first: a switch copies only what changed since (#2299).
	const never = !i.copiedAt
	return (
		<Warning
			tone="err"
			title={`${i.name} was not ${never ? 'copied' : 'switched'}`}
			cause={
				<>
					<span className="block break-words">{i.detail}</span>
					<span className="mt-1 block">
						{never
							? 'It still runs on Dokploy. Copy it again, or leave it there.'
							: 'Switch it again, or start it on Dokploy again to bring the old one back.'}
					</span>
					<FormError>{(start.error ?? again.error)?.message}</FormError>
				</>
			}
		>
			{never && (
				<Button size="sm" disabled={again.isPending || busy(m)} onClick={() => again.mutate()}>
					Copy it again
				</Button>
			)}
			<Button variant="outline" size="sm" disabled={start.isPending} onClick={() => start.mutate()}>
				{never ? 'Leave it on Dokploy' : 'Start it on Dokploy again'}
			</Button>
		</Warning>
	)
}

/** What was counted on both sides when each copy ran (redesign/v10-refresh .trial10). */
function Counts({ m }: { m: Move }) {
	const rows = m.items.flatMap((i) =>
		(i.counts ?? []).map((c, n) => ({ ...c, key: `${i.id}-${n}`, name: i.name })),
	)
	if (rows.length === 0) return null
	const row = 'grid grid-cols-trial gap-2.25 px-3.75 py-3.25 text-left'
	return (
		<Block
			title="Verify the copy"
			lead="Counted on both sides when each copy ran. They are counted again at the switch, with Dokploy stopped."
			match="counts"
		>
			<table className="mt-4 block overflow-hidden rounded-12 border border-line text-more">
				<thead className="block bg-bg">
					<tr className={row}>
						<th className="font-normal text-ink-2">Data</th>
						<th className="font-move">Dokploy</th>
						<th className="font-move">Stackstead</th>
					</tr>
				</thead>
				<tbody className="block">
					{rows.map((c) => {
						const same = c.there === c.here && c.newestThere === c.newestHere
						return (
							<tr key={c.key} className={cn(row, 'border-t border-line')}>
								<td className="min-w-0 break-words">
									<b className="font-move">{c.name}</b> {c.what}
								</td>
								<td className="text-ink-2 tabular-nums">{c.there.toLocaleString()}</td>
								<td className="flex flex-wrap items-center gap-x-2 text-ink-2 tabular-nums">
									{c.here.toLocaleString()}
									<StateBadge tone={same ? 'ok' : 'warn'}>{same ? 'Same' : 'Differs'}</StateBadge>
								</td>
							</tr>
						)
					})}
				</tbody>
			</table>
		</Block>
	)
}

/** Each service, whether it has switched, and its DNS records; and choosing which to switch next. */
function Switch({ ws, m, onDone }: { ws: string; m: Move; onDone: () => void }) {
	const [open, setOpen] = useState(false)
	const [asking, setAsking] = useState(false)
	const [chosen, setChosen] = useState<string[]>([])
	const services = m.items.filter((i) => i.serviceId)
	const can = services.filter((i) => i.state === 'copied' || (i.state === 'failed' && i.copiedAt))
	const picked = can.filter((i) => chosen.includes(i.id))
	const n = (s: string) => services.filter((i) => i.state === s).length
	const undecided = services.length - n('switched') - n('stays')
	const records = services.flatMap((i) => (i.state === 'switched' ? (i.dns ?? []) : []))
	const copying = services.some(toCopy)
	return (
		<Block
			title={copying ? 'Copy the data' : 'Switch services'}
			badge={
				<StateBadge tone={undecided ? 'run' : 'ok'}>
					{undecided ? (copying ? 'Copying' : 'Switch services') : 'All decided'}
				</StateBadge>
			}
			lead={`${n('switched')} switched · ${n('stays')} left on Dokploy · ${undecided} undecided`}
			match="stage"
		>
			<div data-match="move-progress" aria-hidden className="mt-4.25 mb-2 flex gap-1.25">
				{services.map((i) => (
					<i
						key={i.id}
						className={cn(
							'h-1.25 flex-1 rounded-4',
							i.state === 'switched' ? 'bg-ok' : i.state === 'stays' ? 'bg-warn' : 'bg-fill-2',
						)}
					/>
				))}
			</div>
			<ul>
				{services.map((i) => (
					<Service
						key={i.id}
						i={i}
						pick={
							open && can.includes(i)
								? {
										on: chosen.includes(i.id),
										set: (on) => setChosen((c) => (on ? [...c, i.id] : c.filter((x) => x !== i.id))),
									}
								: undefined
						}
					/>
				))}
			</ul>
			{records.length > 0 && (
				<div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-line pt-4">
					<p className="min-w-0 flex-1 basis-60 text-note text-ink-3">
						Set these records at your DNS host. They are checked every minute, and HTTPS starts for each name
						once it points to {m.targetAddress || 'your server'}.
					</p>
					<Button
						variant="outline"
						size="sm"
						onClick={() => copy(records.map((r) => `${r.host} ${r.type} ${r.value}`).join('\n'))}
					>
						<Glyph name="copy" size="sm" />
						Copy the records
					</Button>
				</div>
			)}
			{can.length > 0 &&
				(open ? (
					<>
						<p className="mt-4 text-more text-ink-2">
							Switch an app together with its databases. They stop on Dokploy, what changed is copied, the
							counts must match, then they start here. There is no switch back.
						</p>
						<Bar>
							<Button
								variant="outline"
								size="sm"
								onClick={() => {
									setOpen(false)
									setChosen([])
								}}
							>
								Not now
							</Button>
							<Button size="sm" disabled={picked.length === 0} onClick={() => setAsking(true)}>
								<Glyph name="route" size="sm" />
								Switch {picked.length}
							</Button>
						</Bar>
					</>
				) : (
					<Bar>
						<Button size="sm" onClick={() => setOpen(true)}>
							<Glyph name="route" size="sm" />
							Choose what to switch
						</Button>
					</Bar>
				))}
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
		</Block>
	)
}

function Service({ i, pick }: { i: MoveItem; pick?: { on: boolean; set: (on: boolean) => void } }) {
	const [tone, word, icon] = STATE[i.state] ?? ['off', i.state, 'info']
	const last = i.logs?.at(-1)
	const Row = pick ? 'label' : 'div'
	return (
		<li data-match="service" className="border-b border-line py-5 last:border-0 last:pb-0">
			<Row className="flex items-center gap-3.25 @max-fold/page:flex-wrap @max-move-xs/page:gap-2.25">
				{pick ? (
					<input
						type="checkbox"
						aria-label={i.name}
						className="size-4.5 shrink-0 accent-brand"
						checked={pick.on}
						onChange={(e) => pick.set(e.target.checked)}
					/>
				) : (
					<Glyph name={icon} className="shrink-0 text-brand" />
				)}
				<span className="min-w-27.5 flex-1">
					<b className="font-move break-words">{i.name}</b>
					<Small className="mt-0.75">{i.domains?.length ? i.domains.join(', ') : i.kind}</Small>
				</span>
				<StateBadge tone={tone}>{word}</StateBadge>
			</Row>
			{i.state === 'switched' &&
				i.dns?.map((r) => (
					<div
						key={`${r.host} ${r.type}`}
						data-match="dns"
						className="my-3.5 flex flex-wrap items-center gap-2.5 rounded-8 bg-bg p-3 text-note"
					>
						<span className="font-tile text-brand">{r.type}</span>
						<code className="rounded-5 bg-fill px-1.25 py-px font-mono text-more break-all">{r.host}</code>
						<Glyph name="arrow" size="sm" />
						<code className="rounded-5 bg-fill px-1.25 py-px font-mono text-more break-all">{r.value}</code>
						<span className={cn('ml-auto', r.done ? 'text-ok-ink' : 'text-warn-ink')}>
							{r.done ? 'Points here' : `Still points to ${(r.seen ?? []).join(', ') || 'nothing'}`}
						</span>
					</div>
				))}
			{last && (i.state === 'copying' || i.state === 'switching') && (
				<p className="mt-3 font-mono text-note break-all text-ink-3">{last}</p>
			)}
			{i.state === 'stays' && <Small className="mt-3">Stays on Dokploy with its data.</Small>}
		</li>
	)
}
