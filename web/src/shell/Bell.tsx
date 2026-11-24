// The bell (redesign/v3/bell.html): at the top of every workspace page, the
// number of open alerts (red while one is an outage); it opens the newest
// five, worst first, and a link to all alerts. It asks again every 30 seconds.
// For instance admins it also says when a newer Stackstead is waiting (an
// update is news, not a problem, so it is not counted).
import { useQuery } from '@tanstack/react-query'
import { BellIcon } from 'lucide-react'
import { useState } from 'react'
import { alertCountQuery, alertsQuery, causeShort, pausedSentence, SEVERITY } from '@/api/alerts'
import { updatesQuery } from '@/api/updates'
import { useMe } from '@/auth/session'
import { Dot } from '@/components/dot'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from '@/lib/utils'
import { dot } from '@/routes/apps/part/tone'
import { HrefLink } from './thing-nav'

/** The bell for a workspace. */
export function Bell({ ws }: { ws: string }) {
	const [open, setOpen] = useState(false)
	const count = useQuery(alertCountQuery(ws))
	const list = useQuery({ ...alertsQuery(ws), enabled: open })
	const admin = !!useMe().data?.user.instanceAdmin
	const updates = useQuery({ ...updatesQuery, enabled: open && admin })
	const waiting = updates.data?.offer?.version
	const n = count.data?.open ?? 0
	const outage = (count.data?.outage ?? 0) > 0
	const rank = { outage: 0, action: 1, advisory: 2 }
	const newest = [...(list.data ?? [])]
		.sort((a, b) => rank[a.severity] - rank[b.severity] || Date.parse(b.openedAt) - Date.parse(a.openedAt))
		.slice(0, 5)
	return (
		<Popover open={open} onOpenChange={setOpen}>
			<PopoverTrigger
				render={
					<button
						type="button"
						aria-label={n === 0 ? 'No open alerts' : `${n} open alert${n === 1 ? '' : 's'}`}
						className="relative grid size-8 place-items-center rounded-lg text-ink-2 hover:bg-sunken"
					/>
				}
			>
				<BellIcon className="size-4" />
				{n > 0 && (
					<span
						aria-hidden
						className={cn(
							'absolute -top-0.5 -right-0.5 grid h-4 min-w-4 place-items-center rounded-full px-1 text-tag font-semibold',
							outage ? 'bg-err text-bg' : 'bg-warn-soft text-warn-ink',
						)}
					>
						{n}
					</span>
				)}
			</PopoverTrigger>
			<PopoverContent align="end" className="w-90 p-0">
				<div className="flex items-baseline gap-2 border-b border-line px-4 py-2.5">
					<b className="text-ui">{n === 0 ? 'Nothing is open' : `${n} open`}</b>
				</div>
				{count.data?.paused && (
					<p className="border-b border-line bg-sunken px-4 py-2.5 text-note text-ink-2">
						{pausedSentence(count.data)}
					</p>
				)}
				{n === 0 ? (
					<p className="px-4 py-4 text-ui text-ink-2">
						Sites, apps, servers, scheduled jobs and backups are fine.
					</p>
				) : (
					<ul className="divide-y divide-line">
						{newest.map((a) => (
							<li key={a.id}>
								<HrefLink
									href={a.link || `/${ws}/alerts`}
									className="flex items-baseline gap-2.5 px-4 py-2.5 hover:bg-sunken"
								>
									<Dot tone={dot(SEVERITY[a.severity].tone)} className="shrink-0" />
									<span className="grid min-w-0">
										<span className="truncate text-ui font-semibold">{a.title}</span>
										<span className="truncate text-note text-ink-3">{a.what}</span>
										{a.cause && <span className="truncate text-note text-ink-2">{causeShort(a.cause)}</span>}
									</span>
								</HrefLink>
							</li>
						))}
					</ul>
				)}
				{waiting && (
					<div className="border-t border-line px-4 py-2.5 text-ui">
						<HrefLink href={`/${ws}/control/settings?sec=updates`} className="text-ink hover:underline">
							Stackstead {waiting} is available
						</HrefLink>
					</div>
				)}
				<div className="border-t border-line px-4 py-2.5 text-ui font-medium">
					<HrefLink href={`/${ws}/alerts${n === 0 ? '/history' : ''}`} className="text-ink hover:underline">
						{n === 0 ? 'History' : 'All alerts'}
					</HrefLink>
				</div>
			</PopoverContent>
		</Popover>
	)
}
