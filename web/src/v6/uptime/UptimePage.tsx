// Uptime, v6 (redesign/v6, the addresses drawing; first drawn in
// redesign/v3/uptime.html): every public address with its state now and its
// last 90 days, and the jobs that check in. An address is down only after two
// failed checks, 30 seconds apart; grey days were not checked.
import { useQuery } from '@tanstack/react-query'
import { ChevronRightIcon } from 'lucide-react'
import { type CheckState, type UptimeCheck, type UptimeDay, uptimeQuery } from '@/api/uptime'
import { cn } from '@/lib/utils'
import { useCurrentWorkspace } from '@/workspace'
import { Dot, type DotTone } from '../dot'
import { Go } from '../link'
import { Section } from '../section'
import { Checkins } from './Checkins'

export const STATE: Record<CheckState, { tone: DotTone; label: string; text: string }> = {
	up: { tone: 'ok', label: 'Up', text: 'text-ok-ink' },
	down: { tone: 'err', label: 'Down', text: 'text-err-ink' },
	failing: { tone: 'warn', label: 'Checking again', text: 'text-warn-ink' },
	unknown: { tone: 'off', label: 'Not checked', text: 'text-ink-3' },
}

/**
 * The last 90 days up to today, oldest first, one bar a day; a day not checked is grey.
 * One image for screen readers; each bar names its own day on hover.
 */
export function Bars({ days }: { days: UptimeDay[] }) {
	const byDay = new Map(days.map((d) => [d.day, d]))
	const today = new Date()
	const cells = Array.from({ length: 90 }, (_, i) => {
		const d = new Date(today.getTime() - (89 - i) * 86_400_000).toISOString().slice(0, 10)
		return byDay.get(d) ?? { day: d, upShare: null, slowestMs: null }
	})
	return (
		<div
			role="img"
			aria-label={
				days.some((d) => d.upShare != null) ? `90 days, ${upShare(days)} up` : '90 days, not checked yet'
			}
			className="flex h-5.5 items-stretch gap-px"
		>
			{cells.map((c) => {
				const pct = c.upShare == null ? null : Math.round(c.upShare * 1000) / 10
				const tone = pct == null ? 'bg-fill-2' : pct >= 99.9 ? 'bg-ok' : pct >= 99 ? 'bg-warn' : 'bg-err'
				const text = pct == null ? `${c.day}: not checked` : `${c.day}: up ${pct}%`
				return <span key={c.day} title={text} className={cn('min-w-0.5 flex-1 rounded-xs', tone)} />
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

function summary(list: UptimeCheck[]): { sentence: string; down: number } {
	if (list.length === 0)
		return { sentence: 'No app has a public address yet, so there is nothing to check.', down: 0 }
	const down = list.filter((c) => c.state === 'down').length
	const up = list.filter((c) => c.state === 'up').length
	const parts = [`${up} of ${list.length} addresses answer.`]
	if (down) parts.push(`${down} ${down === 1 ? 'is' : 'are'} down.`)
	return { sentence: parts.join(' '), down }
}

/** The Uptime area. */
export function UptimePage() {
	const w = useCurrentWorkspace()
	const q = useQuery(uptimeQuery(w.id))
	const list = q.data ?? []
	const top = q.data
		? summary(list)
		: { sentence: q.isError ? 'The checks could not be read.' : 'Looking at the checks…', down: 0 }
	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<div className="flex items-center gap-3">
					<h1 className="text-title font-semibold tracking-tight">Uptime</h1>
					{top.down > 0 && (
						<span className="inline-flex items-center gap-1.5 text-ui font-medium text-err-ink">
							<Dot tone="err" />
							{top.down} down
						</span>
					)}
				</div>
				<p className="mt-1.5 text-ink-2">{top.sentence}</p>
			</header>
			<Section
				title="Your addresses"
				className="mt-7"
				hint="Each one is checked for you, every minute, from the control server. An address is called down only after two failed checks in a row, 30 seconds apart. Grey days were not checked and count neither way."
				action={
					list.length > 0 && (
						<span className="text-note text-ink-3">90 days in UTC, newest on the right.</span>
					)
				}
			>
				{q.data && list.length === 0 && (
					<div className="rounded-2xl px-6 py-8 text-center ring-1 ring-line">
						<p className="font-semibold">Nothing to check yet</p>
						<p className="mx-auto mt-1 max-w-110 text-ink-2">
							An app gets a check as soon as it has a port and an address.
						</p>
					</div>
				)}
				{list.length > 0 && (
					<ul className="divide-y divide-line">
						{list.map((c) => {
							const st = STATE[c.state]
							return (
								<li
									key={c.id}
									className="relative flex flex-wrap items-center gap-x-4 gap-y-2 py-3 hover:bg-sunken/50 md:flex-nowrap"
								>
									<span className="min-w-0 md:w-64 md:shrink-0">
										{/* The address is the link; its overlay makes the whole row clickable. */}
										<Go
											href={`/w/${w.id}/uptime/${c.id}`}
											title={c.address}
											className="block truncate font-mono text-ui font-medium after:absolute after:inset-0"
										>
											{c.address}
										</Go>
										<span className="flex flex-wrap items-center gap-x-2.5 text-note text-ink-3">
											<span className={cn('inline-flex items-center gap-1.5 font-medium', st.text)}>
												<Dot tone={st.tone} />
												{st.label}
											</span>
											{c.serviceName}
										</span>
									</span>
									{/* Above the row's click layer, so each bar keeps its own day on hover. */}
									<span className="relative z-10 w-full min-w-0 md:w-auto md:flex-1">
										<Bars days={c.days} />
									</span>
									<span className="w-16 text-right text-ui tabular-nums">
										<span className="sr-only">Up over 90 days: </span>
										{upShare(c.days)}
									</span>
									<span className="w-20 text-right text-note text-ink-3 tabular-nums">
										<span className="sr-only">Last answer: </span>
										{c.lastMs != null ? `${c.lastMs} ms` : 'none yet'}
									</span>
									<ChevronRightIcon className="hidden size-4 text-ink-3 md:block" aria-hidden="true" />
								</li>
							)
						})}
					</ul>
				)}
			</Section>
			<div className="mt-11">
				<Checkins />
			</div>
		</div>
	)
}
