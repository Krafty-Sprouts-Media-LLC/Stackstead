// V7's What fills the disk (redesign/v7 servers7.js srv7Overview, .sv7-disk
// and .sv7-legend in app.css; #845): one stacked bar of the disk, a legend with
// each group's size and Free, and Clear N GB for the images nothing uses. Clear
// lists what it will remove and asks first (the drawing clears at once); the
// helper looks at each image again and never removes a volume.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { api } from '@/api/client'
import type { Server } from '@/api/types'
import { Confirm7 } from '@/components/confirm7'
import { Glyph } from '@/components/glyph'
import { say } from '@/components/toast7'
import { Button } from '@/components/ui/button'
import { gb } from '@/lib/format'
import { cn } from '@/lib/utils'
import { diskQuery, type ServerDisk } from '@/routes/servers/queries'
import {
	UnusedVolumes,
	unusedBytes,
	unusedName,
	type VolumesView,
	volumesQuery,
} from '@/routes/servers/volumes'

/** One group of the bar: its name, its size and its colour. */
type Group = { name: string; bytes: number; colour: string }

/** The groups in the drawing's order; build cache and backups waiting come before System when there are any. */
export function diskGroups(d: ServerDisk, usedBytes: number, vols?: VolumesView): Group[] {
	// Volumes nothing uses are other software's or left behind: their own group, out of "Other" (#227).
	const loose = Math.min(unusedBytes(vols), d.other)
	const known: Group[] = [
		{ name: 'Apps’ data', bytes: d.appsData, colour: 'bg-brand' },
		{ name: 'Images kept for rolling back', bytes: d.kept, colour: 'bg-disk-kept' },
		{ name: 'Logs', bytes: d.logs, colour: 'bg-ink-3' },
		{ name: 'Old images nothing uses', bytes: d.unused, colour: 'bg-warn' },
		{ name: unusedName(vols), bytes: loose, colour: 'bg-warn-line' },
		{
			name: d.otherName ? `What ${d.otherName} left` : 'What other software left',
			bytes: d.other - loose,
			colour: 'bg-line-strong',
		},
		{ name: 'Build cache', bytes: d.buildCache, colour: 'bg-idle' },
		{ name: 'Backups waiting to upload', bytes: d.backups, colour: 'bg-ok' },
	]
	const counted = known.reduce((t, g) => t + g.bytes, 0)
	return [...known, { name: 'System', bytes: Math.max(0, usedBytes - counted), colour: 'bg-fill-2' }].filter(
		(g) => g.bytes > 0,
	)
}

/** How long the page waits for a clear before it stops looking. */
const CLEAR_WAIT_MS = 5 * 60_000

/** What fills one server's disk, with Clear for admins and owners. */
export function DiskFill({ ws, s }: { ws: string; s: Server }) {
	const qc = useQueryClient()
	const online = s.status === 'online'
	// A clear under way: its images, the measure before it, the first measure
	// after it (which may come before the helper starts it) and when the page
	// stops waiting.
	const [clearing, setClearing] = useState<{
		ids: string[]
		from: string
		first?: string
		until: number
	} | null>(null)
	const disk = useQuery({
		...diskQuery(ws, s.id),
		enabled: online,
		refetchInterval: (q) => (clearing && q.state.status !== 'error' ? 3_000 : 5 * 60_000),
	})
	const [asking, setAsking] = useState(false)
	// What the dialog lists is fixed when it opens: Clear sends exactly that.
	const [asked, setAsked] = useState<{ items: NonNullable<ServerDisk['clearable']>; from: string } | null>(
		null,
	)
	const d = disk.data

	// A clear is done once none of its images is on the list, or once the disk
	// was measured again after it (the helper kept some, and Activity says
	// why). It stops waiting when the disk cannot be looked at, or after a while.
	useEffect(() => {
		if (!clearing) return
		const stop = (title: string, body: string, tone: 'ok' | 'warn') => {
			setClearing(null)
			say(title, body, tone)
		}
		if (disk.isError) {
			stop(
				`Still clearing on ${s.name}`,
				`${disk.error.message} Activity says what was removed once it is done.`,
				'warn',
			)
			return
		}
		if (d) {
			const left = (d.clearable ?? []).some((x) => clearing.ids.includes(x.id))
			if (!left) {
				stop(
					`Cleared old images on ${s.name}`,
					'Data and the images kept for rolling back were not touched. Activity lists what was removed.',
					'ok',
				)
				return
			}
			if (d.at !== clearing.from && clearing.first === undefined) {
				// Possibly measured before the helper began: wait for the next.
				setClearing({ ...clearing, first: d.at })
				return
			}
			if (d.at !== clearing.from && d.at !== clearing.first) {
				stop(
					`Some images were kept on ${s.name}`,
					'A deploy or other software started using them, or they could not be removed. Activity says why each was kept.',
					'warn',
				)
				return
			}
		}
		const t = setTimeout(
			() =>
				stop(
					`Still clearing on ${s.name}`,
					'It takes longer than usual. Activity says what was removed once it is done.',
					'warn',
				),
			Math.max(0, clearing.until - Date.now()),
		)
		return () => clearTimeout(t)
	}, [d, disk.isError, disk.error, clearing, s.name])

	// Admins and owners see the volumes nothing uses (the list names other software's data).
	const vols = useQuery({ ...volumesQuery(ws, s.id), enabled: online && !!d?.canClear })
	const used = s.latest?.diskUsedBytes ?? 0
	const total = s.diskTotalBytes
	const groups = d ? diskGroups(d, used, vols.data) : []
	const items = d?.clearable ?? []
	const unused = items.reduce((t, x) => t + x.bytes, 0)
	const askedBytes = (asked?.items ?? []).reduce((t, x) => t + x.bytes, 0)
	const pct = (b: number) => (total > 0 ? (b / total) * 100 : 0)

	return (
		<section aria-label="What fills the disk" className="min-w-0">
			<div data-v7="sec-h" className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
				<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">What fills the disk</h2>
				{d?.canClear && unused > 0 && (
					<Button
						size="sm"
						variant="outline"
						className="border-line-strong"
						disabled={!!clearing}
						onClick={() => {
							setAsked({ items, from: d?.at ?? '' })
							setAsking(true)
						}}
					>
						<Glyph name="broom" size="sm" />
						{clearing ? 'Clearing…' : `Clear ${gb(unused)}`}
					</Button>
				)}
			</div>
			{!online && (
				<p className="text-ink-2">{s.name} is not connected, so its disk cannot be looked at now.</p>
			)}
			{online && disk.isPending && <p className="text-ink-2">Measuring the disk…</p>}
			{online && disk.isError && <p className="text-ink-2">{disk.error.message}</p>}
			{d && (
				<>
					<div
						data-v7="sv7-disk"
						role="img"
						aria-label={`${s.name} disk: ${groups.map((g) => `${g.name} ${gb(g.bytes)}`).join(', ')}, ${gb(Math.max(0, total - used))} free`}
						className="flex h-3.5 gap-0.5 overflow-hidden rounded-7 bg-fill"
					>
						{groups.map((g) => (
							<i
								key={g.name}
								title={`${g.name}: ${gb(g.bytes)}`}
								className={cn('block shrink-0 grow-0', g.colour)}
								style={{ flexBasis: `${pct(g.bytes)}%` }}
							/>
						))}
					</div>
					<ul data-v7="sv7-legend" className="mt-3 grid gap-1.5 text-more">
						{groups.map((g) => (
							<li key={g.name} className="grid grid-cols-legend items-center gap-2.5">
								<i aria-hidden="true" className={cn('size-2.5 rounded-3', g.colour)} />
								<span>{g.name}</span>
								<span className="text-ink-3 tabular-nums">{gb(g.bytes)}</span>
							</li>
						))}
						<li className="grid grid-cols-legend items-center gap-2.5">
							<i
								aria-hidden="true"
								className="size-2.5 rounded-3 bg-fill ring-1 ring-line-strong ring-inset"
							/>
							<span>Free</span>
							<span className="text-ink-3 tabular-nums">{gb(Math.max(0, total - used))}</span>
						</li>
					</ul>
					{d.canClear && <UnusedVolumes ws={ws} s={s} v={vols.data} error={vols.error} />}
					<p className="mt-2 text-note text-ink-3">
						The clean-up never touches data, volumes or the images kept for rolling back.
						{d.other > 0 &&
							` What ${d.otherName ?? 'other software'} left is removed only when an admin or owner picks it under Review and confirms.`}
						{!!d.nameless &&
							` ${gb(d.nameless)} of it is images with neither a name nor a digest: nothing says whose they are, so Stackstead never removes them.`}
						{d.partial && ` ${d.partial}`}
					</p>
				</>
			)}
			<Confirm7
				open={asking}
				onOpenChange={setAsking}
				title={`Clear ${gb(askedBytes)} on ${s.name}?`}
				desc="These images nothing uses are removed. Each is checked again first, and one a deploy started using since is kept. Data, volumes and the images kept for rolling back are not touched."
				action={`Clear ${gb(askedBytes)}`}
				onConfirm={async () => {
					const ids = (asked?.items ?? []).map((x) => x.id)
					await api(`/api/v1/workspaces/${ws}/servers/${s.id}/disk/clear`, {
						method: 'POST',
						body: { images: ids },
					})
					setClearing({ ids, from: asked?.from ?? '', until: Date.now() + CLEAR_WAIT_MS })
					await qc.invalidateQueries({ queryKey: diskQuery(ws, s.id).queryKey })
				}}
			>
				<ul aria-label="What is removed" className="mt-3 grid max-h-60 gap-1 overflow-y-auto text-note">
					{(asked?.items ?? []).map((x) => (
						<li key={x.id} className="flex justify-between gap-3">
							<span className="min-w-0 truncate font-mono">{x.name}</span>
							<span className="shrink-0 text-ink-3 tabular-nums">{gb(x.bytes)}</span>
						</li>
					))}
				</ul>
			</Confirm7>
		</section>
	)
}
