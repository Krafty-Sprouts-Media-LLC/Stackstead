// A server's memory, as v10 draws it (redesign/v10 operations.js allocation81 and planner81, opened
// with ?now=1): what uses it now as one bar with its names, and how many copies of a given size would
// still fit. Everything is measured (#2050): a limit is a ceiling and is never counted as used.
import { useId, useState } from 'react'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'
import { Input } from '@/components/ui/input'
import { mem } from '@/lib/format'
import { cn } from '@/lib/utils'

const GiB = 1024 ** 3
const MiB = 1024 ** 2

/** What stays free for the system and builds: a tenth of the memory, 1 GB at the least. */
export const keptFree = (total: number) => Math.max(GiB, total / 10)

/** One slice of the bar. */
export interface Slice {
	name: string
	bytes: number
	colour: string
	href?: string
	/** What it is, when its name alone does not say. */
	tip?: string
}

const COLOURS = [
	'bg-share-1',
	'bg-share-2',
	'bg-share-3',
	'bg-share-4',
	'bg-share-5',
	'bg-share-6',
	'bg-share-7',
	'bg-share-8',
]

/** The bar's slices, biggest app first; together they are the server's whole memory. */
export function slicesOf({
	apps,
	own,
	used,
	total,
	room,
}: {
	apps: { name: string; bytes: number; href: string }[]
	/** What Stackstead itself uses here; null when its helper does not say. */
	own: number | null
	used: number
	total: number
	room: number
}): Slice[] {
	const inApps = apps.reduce((t, a) => t + a.bytes, 0)
	const free = Math.max(0, total - used)
	const spare = Math.min(room, free)
	const kept = Math.min(keptFree(total), free - spare)
	return [
		...[...apps]
			.sort((a, b) => b.bytes - a.bytes)
			.map((a, i) => ({ ...a, colour: COLOURS[i % COLOURS.length] })),
		{ name: 'Stackstead', bytes: own ?? 0, colour: 'bg-ink-2', tip: 'Its helper and web proxy' },
		{
			name: 'System and other',
			bytes: Math.max(0, used - inApps - (own ?? 0)),
			colour: 'bg-ink-3',
			tip: 'The system, builds, and anything here you cannot see',
		},
		{ name: 'Kept free', bytes: kept, colour: 'bg-line-strong', tip: 'For the system and builds' },
		{
			name: 'Busy times',
			bytes: free - spare - kept,
			colour: 'bg-line',
			tip: 'Free now, and used at the busiest moment of the last 7 days',
		},
		{ name: 'Room', bytes: spare, colour: 'bg-fill-2', tip: 'For new apps' },
	].filter((s) => s.bytes > 0)
}

/** What uses the memory now. */
export function MemoryPanel({
	name,
	used,
	total,
	slices,
	none,
}: {
	name: string
	used: number
	total: number
	slices: Slice[]
	/** What it says instead while the server does not report. */
	none?: string
}) {
	return (
		<Panel
			title="Memory allocation"
			match="allocation"
			action={
				!none && (
					<span className="text-more text-ink-2 tabular-nums">
						{mem(used)} of {mem(total)}
					</span>
				)
			}
		>
			{none ? (
				<p className="px-5.5 pb-5 text-ink-2 @max-dash-m/page:px-4">{none}</p>
			) : (
				<>
					<div
						role="img"
						aria-label={`${name} memory: ${slices.map((s) => `${s.name} ${mem(s.bytes)}`).join(', ')}`}
						data-match="memory-bar"
						className="mx-5.5 mt-2 mb-4 flex h-9 gap-0.5 overflow-hidden rounded-8 @max-dash-m/page:mx-4"
					>
						{slices.map((s) => (
							<span
								key={s.name}
								data-tip={`${s.name} · ${mem(s.bytes)}`}
								className={s.colour}
								style={{ flex: s.bytes }}
							/>
						))}
					</div>
					<ul
						data-match="memory-legend"
						className="m-0 grid list-none grid-cols-memory gap-x-5.5 gap-y-2.5 px-5.5 pt-1.5 pb-5 @max-dash-m/page:px-4"
					>
						{slices.map((s) => {
							const row = (
								<>
									<i aria-hidden="true" className={cn('size-2.75 shrink-0 rounded-3', s.colour)} />
									<span className="min-w-0 truncate" title={s.name}>
										{s.name}
									</span>
									<b className="ml-auto text-fine font-jump whitespace-nowrap tabular-nums">{mem(s.bytes)}</b>
								</>
							)
							return (
								<li key={s.name} data-tip={s.tip} className="min-w-0 text-more">
									{s.href ? (
										<Go href={s.href} className="flex items-center gap-2.25 hover:text-brand">
											{row}
										</Go>
									) : (
										<span className="flex items-center gap-2.25">{row}</span>
									)}
								</li>
							)
						})}
					</ul>
				</>
			)}
		</Panel>
	)
}

/** The sizes a copy can be planned at, in MB. */
const SIZES = [128, 256, 512, 1024, 2048, 4096, 8192]

/** How many copies of a size still fit in the room there is. */
export function CapacityPlanner({ room }: { room: number | null }) {
	const [copies, setCopies] = useState('2')
	const [size, setSize] = useState(512)
	const id = useId()
	const n = Number(copies)
	const ok = /^\d+$/.test(copies.trim()) && n >= 1 && n <= 1000
	const needed = n * size * MiB
	const left = (room ?? 0) - needed
	const fit = Math.max(0, Math.floor((room ?? 0) / (size * MiB)))
	return (
		<Panel
			title="Capacity planner"
			match="planner"
			action={<Glyph name="cpu" className="text-brand" aria-hidden="true" />}
		>
			<div className="px-5.5 pb-5 @max-dash-m/page:px-4">
				{room == null ? (
					<p className="text-ink-2">Its room is known once it reports.</p>
				) : (
					<>
						<p className="mb-4 text-more leading-normal text-ink-2">{mem(room)} room for new apps.</p>
						<div className="grid grid-cols-planner gap-3">
							<label htmlFor={`${id}-n`} className="grid min-w-0 gap-1.5 text-fine font-medium">
								Copies
								<Input
									id={`${id}-n`}
									type="number"
									inputMode="numeric"
									min={1}
									max={1000}
									value={copies}
									onChange={(e) => setCopies(e.target.value)}
								/>
							</label>
							<label htmlFor={`${id}-m`} className="grid min-w-0 gap-1.5 text-fine font-medium">
								Memory per copy
								<select
									id={`${id}-m`}
									value={size}
									onChange={(e) => setSize(Number(e.target.value))}
									className="h-9.5 w-full rounded-9 bg-surface px-2.75 text-ink shadow-edge transition-input outline-none focus:shadow-focus"
								>
									{SIZES.map((m) => (
										<option key={m} value={m}>
											{mem(m * MiB)}
										</option>
									))}
								</select>
							</label>
						</div>
						<output
							aria-live="polite"
							htmlFor={`${id}-n ${id}-m`}
							data-match="estimate"
							className="my-4 grid gap-0.75 rounded-10 bg-fill px-3.5 py-2.75 text-more"
						>
							{ok ? (
								<>
									<b
										className={cn(
											'text-head font-panel tracking-h2',
											left < 0 ? 'text-err-ink' : 'text-ok-ink',
										)}
									>
										{left < 0 ? `${mem(-left)} short` : `${mem(left)} left`}
									</b>
									<span>
										{mem(needed)} needed · {fit === 1 ? '1 copy fits' : `Up to ${fit} copies fit`}
									</span>
								</>
							) : (
								'Enter 1 to 1,000 copies.'
							)}
						</output>
						<p className="text-fine leading-normal text-ink-3">
							Memory estimate only. CPU and disk needs vary. Nothing is reserved.
						</p>
					</>
				)}
			</div>
		</Panel>
	)
}
