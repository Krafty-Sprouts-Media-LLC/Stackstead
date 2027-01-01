// What an app keeps on its server's disk, on its Metrics page (#2524): the total and how it grew, a
// month of days as a line, and each volume and what a part wrote outside its volumes. The figures are
// the server's last measure, so they show at once; a newer one comes in behind them.
import { queryOptions, useQuery } from '@tanstack/react-query'
import { api } from '@/api/client'
import { Panel } from '@/components/panel'
import { TrendChart } from '@/components/trend-chart'
import { ago, gb } from '@/lib/format'
import { type Grew, grewWords } from '@/lib/grew'

/** What one copy of an app keeps on its server's disk; `at` is absent before the first measure. */
type AppStorage = {
	at?: string | null
	measuring: boolean
	bytes: number
	grew: Grew
	items: { part: string; what: string; name?: string; bytes: number; grew: Grew; outside?: boolean }[]
	/** Each day's total, for a month; a day not measured is absent. */
	days: { day: string; bytes: number }[]
}

/** GET /workspaces/{ws}/environments/{env}/storage. Read again soon while the server measures. */
const storageQuery = (ws: string, env: string) =>
	queryOptions({
		queryKey: ['apps', ws, env, 'storage'],
		queryFn: () => api<AppStorage>(`/api/v1/workspaces/${ws}/environments/${env}/storage`),
		staleTime: 60_000,
		refetchInterval: (q) => (q.state.data?.measuring ? 3_000 : 5 * 60_000),
		retry: false,
	})

const GB = 1024 ** 3
const DAYS = 30
const DAY_MS = 86_400_000

/** A day without its year: the chart never goes back further than a month. */
const dayWords = (day: string) =>
	new Date(`${day}T12:00:00`).toLocaleDateString([], { day: 'numeric', month: 'short' })

/** The last 30 days, oldest first, each with its total or null. */
function month(days: AppStorage['days'], now = Date.now()) {
	const by = new Map(days.map((d) => [d.day, d.bytes / GB]))
	return Array.from({ length: DAYS }, (_, i) => {
		const day = new Date(now - (DAYS - 1 - i) * DAY_MS).toISOString().slice(0, 10)
		return { day, v: by.get(day) ?? null }
	})
}

/** The panel, for the copy of the app shown. */
export function AppDisk({ ws, env }: { ws: string; env: string }) {
	const q = useQuery(storageQuery(ws, env))
	const d = q.data
	const line = month(d?.days ?? [])
	const grew = grewWords(d?.grew)
	return (
		<Panel
			title="Disk"
			match="app-disk"
			action={
				d?.at && (
					<span className="text-note text-ink-3">
						{d.measuring ? 'Measuring again…' : `Measured ${ago(d.at)}`}
					</span>
				)
			}
		>
			<div className="px-5.5 pb-5 @max-dash-m/page:px-4">
				{q.isError && !d ? (
					<p className="text-ink-2">{q.error.message}</p>
				) : !d?.at ? (
					<p role="status" className="text-ink-2">
						{d && !d.measuring ? 'Not measured yet.' : 'Measuring the disk…'}
					</p>
				) : (
					<>
						<p className="flex flex-wrap items-baseline gap-x-2.5">
							<b className="text-figure font-semibold tracking-figure tabular-nums">{gb(d.bytes)}</b>
							{grew && <span className="text-note text-ink-2">{grew}</span>}
						</p>
						{d.days.length > 1 ? (
							<div className="mt-3">
								<TrendChart
									name="Disk over the last 30 days"
									values={line.map((x) => x.v)}
									fmt={(v) => gb(v * GB)}
									timeOf={(i) => dayWords(line[i].day)}
									times={[0, 5, 10, 15, 20, 25].map((i) => dayWords(line[i].day)).concat('Today')}
								/>
							</div>
						) : (
							<p className="mt-1 text-note text-ink-3">Its chart starts once it is measured on two days.</p>
						)}
						<ul aria-label="What takes the room" className="m-0 mt-4 list-none p-0">
							{d.items.map((x) => (
								<li
									key={`${x.part}-${x.name ?? x.what}`}
									className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 border-t border-line py-2.25 text-more"
								>
									<span className="min-w-0 wrap-anywhere">
										{[x.part, x.what].filter(Boolean).join(' · ')}
										{x.outside && (
											<small className="block text-note text-ink-3">Gone at the next deploy.</small>
										)}
									</span>
									<span className="ml-auto tabular-nums">
										{grewWords(x.grew) && (
											<span className="mr-2.5 text-note text-ink-3">{grewWords(x.grew)}</span>
										)}
										{gb(x.bytes)}
									</span>
								</li>
							))}
							{d.items.length === 0 && (
								<li className="text-more text-ink-2">It keeps nothing on the server.</li>
							)}
						</ul>
					</>
				)}
			</div>
		</Panel>
	)
}
