// Uptime (redesign/v3/uptime.html, uptime-states.html): every public address
// with its state now and its last 90 days, and the check-ins jobs call. Only
// what exists is shown: checks from other places, adding a check by hand and
// the lifeline join with their own work.
import { useQuery } from '@tanstack/react-query'
import { type CheckState, type UptimeCheck, type UptimeDay, uptimeQuery } from '@/api/uptime'
import { EmptyState, PageTitle, Panel, StatusPill, type Tone } from '@/components/kit'
import { cn } from '@/lib/utils'
import { HrefLink } from '@/shell/thing-nav'
import { useCurrentWorkspace } from '@/workspace'
import { Checkins } from './Checkins'

export const STATE: Record<CheckState, { tone: Tone; label: string }> = {
	up: { tone: 'ok', label: 'Up' },
	down: { tone: 'err', label: 'Down' },
	failing: { tone: 'warn', label: 'Checking again' },
	unknown: { tone: 'idle', label: 'Not checked' },
}

/** The last 90 days, oldest first, one bar a day; a day not checked is grey. */
export function Bars({ days }: { days: UptimeDay[] }) {
	const byDay = new Map(days.map((d) => [d.day, d]))
	const today = new Date()
	const cells = Array.from({ length: 90 }, (_, i) => {
		const d = new Date(today.getTime() - (90 - i) * 86_400_000).toISOString().slice(0, 10)
		return byDay.get(d) ?? { day: d, upShare: null, slowestMs: null }
	})
	return (
		<div className="flex h-6 items-stretch gap-px">
			{cells.map((c) => {
				const pct = c.upShare == null ? null : Math.round(c.upShare * 1000) / 10
				const tone = pct == null ? 'bg-border' : pct >= 99.9 ? 'bg-ok' : pct >= 99 ? 'bg-warn' : 'bg-err'
				return (
					<span
						key={c.day}
						role="img"
						aria-label={pct == null ? `${c.day}: not checked` : `${c.day}: up ${pct}%`}
						title={pct == null ? `${c.day}: not checked` : `${c.day}: up ${pct}%`}
						className={cn('w-[3px] min-w-[2px] flex-1 rounded-[1px]', tone)}
					/>
				)
			})}
		</div>
	)
}

/** The share of checked time an address was up, over its days. */
export function upShare(days: UptimeDay[]): string {
	const known = days.filter((d) => d.upShare != null)
	if (known.length === 0) return 'no data yet'
	const avg = known.reduce((s, d) => s + (d.upShare ?? 0), 0) / known.length
	return `${(Math.floor(avg * 1000) / 10).toFixed(1)}%`
}

function summary(list: UptimeCheck[]): { sentence: string; state?: { tone: Tone; label: string } } {
	if (list.length === 0) return { sentence: 'No app has a public address yet, so there is nothing to check.' }
	const down = list.filter((c) => c.state === 'down').length
	const up = list.filter((c) => c.state === 'up').length
	const parts = [`${up} of ${list.length} addresses answer.`]
	if (down) parts.push(`${down} ${down === 1 ? 'is' : 'are'} down.`)
	return {
		sentence: parts.join(' '),
		state: down ? { tone: 'err', label: `${down} down` } : undefined,
	}
}

/** The Uptime area. */
export function UptimePage() {
	const w = useCurrentWorkspace()
	const q = useQuery(uptimeQuery(w.id))
	const list = q.data ?? []
	const top = q.data
		? summary(list)
		: { sentence: q.isError ? 'The checks could not be read.' : 'Looking at the checks…' }
	return (
		<>
			<PageTitle kind="activity" title="Uptime" state={top.state} sentence={top.sentence} />
			<div className="grid gap-5">
				<Panel
					title="Your addresses"
					note="Each one is checked for you, every minute, from the control server"
					hint="An address is called down only after two failed checks in a row, 30 seconds apart. Grey days were not checked and count neither way."
					pad={false}
				>
					{q.data && list.length === 0 ? (
						<EmptyState
							icon="globe"
							title="Nothing to check yet"
							text="An app gets a check as soon as it has a port and an address."
						/>
					) : (
						<div className="overflow-x-auto">
							<table className="w-full text-[13.5px]">
								<thead className="text-left text-[12.5px] text-ink-3">
									<tr className="border-b">
										<th className="px-5 py-2 font-medium">Address</th>
										<th className="px-3 py-2 font-medium">Now</th>
										<th className="min-w-[280px] px-3 py-2 font-medium">The last 90 days</th>
										<th className="px-3 py-2 text-right font-medium">Up</th>
										<th className="px-5 py-2 text-right font-medium">Last answer</th>
									</tr>
								</thead>
								<tbody className="divide-y">
									{list.map((c) => (
										<tr key={c.id}>
											<td className="px-5 py-3">
												<HrefLink
													href={`/w/${w.id}/uptime/${c.id}`}
													className="font-semibold hover:underline"
												>
													{c.address}
												</HrefLink>
												<div className="text-[12.5px] text-ink-3">{c.serviceName}</div>
											</td>
											<td className="px-3 py-3">
												<StatusPill tone={STATE[c.state].tone}>{STATE[c.state].label}</StatusPill>
											</td>
											<td className="px-3 py-3">
												<Bars days={c.days} />
											</td>
											<td className="px-3 py-3 text-right tabular-nums">{upShare(c.days)}</td>
											<td className="px-5 py-3 text-right text-ink-2 tabular-nums">
												{c.lastMs != null ? `${c.lastMs} ms` : 'none yet'}
											</td>
										</tr>
									))}
								</tbody>
							</table>
						</div>
					)}
				</Panel>
				<Checkins />
			</div>
		</>
	)
}
