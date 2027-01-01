// A server's disk (redesign/v10-refresh refresh.js hostDisk10; #845): what fills it as a ring with the
// free room in the middle, each group's size, and Clear for the images nothing uses. Clear lists what it
// will remove and asks first (the drawing clears at once); the helper looks at each image again and
// never removes a volume. The control server draws its own disk with the same ring.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { api } from '@/api/client'
import type { Server } from '@/api/types'
import { Confirm } from '@/components/confirm'
import { Glyph } from '@/components/glyph'
import { Panel, StateBadge } from '@/components/panel'
import { say } from '@/components/toast7'
import { Button } from '@/components/ui/button'
import { ago, gb } from '@/lib/format'
import { cn } from '@/lib/utils'
import { DiskApps } from '@/routes/servers/disk-apps'
import { diskQuery, type ServerDisk } from '@/routes/servers/queries'
import {
	UnusedVolumes,
	unusedBytes,
	unusedName,
	type VolumesView,
	volumesQuery,
} from '@/routes/servers/volumes'

/** One group of the ring: its name, its size and its colour. */
export type Group = { name: string; bytes: number; colour: string }

/** The groups in the drawing's order; build cache and backups waiting come before System when there are any. */
export function diskGroups(d: ServerDisk, usedBytes: number, vols?: VolumesView): Group[] {
	// Volumes nothing uses are other software's or left behind: their own group, out of "Other" (#227).
	const loose = Math.min(unusedBytes(vols), d.other)
	const known: Group[] = [
		{ name: 'Apps’ data', bytes: d.appsData, colour: 'text-brand' },
		{ name: 'Images kept for rolling back', bytes: d.kept, colour: 'text-disk-kept' },
		{ name: 'Logs', bytes: d.logs, colour: 'text-ink-3' },
		{ name: 'Old images nothing uses', bytes: d.unused, colour: 'text-warn' },
		{ name: unusedName(vols), bytes: loose, colour: 'text-warn-line' },
		{
			name: d.otherName ? `What ${d.otherName} left` : 'What other software left',
			bytes: d.other - loose,
			colour: 'text-share-6',
		},
		{ name: 'Build cache', bytes: d.buildCache, colour: 'text-idle' },
		{ name: 'Backups waiting to upload', bytes: d.backups, colour: 'text-ok' },
	]
	const rest = Math.max(0, usedBytes - known.reduce((t, g) => t + g.bytes, 0))
	// An older helper does not measure the system, so what is left holds more than it (#2524).
	if (!d.system)
		return [
			...known,
			{ name: 'System, and what is not measured', bytes: rest, colour: 'text-disk-system' },
		].filter((g) => g.bytes > 0)
	// A little is left over on every server: only what is worth looking for is a line of its own.
	const lost = rest - d.system > UNKNOWN_LEAST ? rest - d.system : 0
	return [
		...known,
		{ name: 'System', bytes: rest - lost, colour: 'text-disk-system' },
		{ name: NOT_KNOWN, bytes: lost, colour: 'text-share-4' },
	].filter((g) => g.bytes > 0)
}

/** What fills the disk and no group explains, and how much of it is worth a line. */
const NOT_KNOWN = 'Not accounted for'
const UNKNOWN_LEAST = 1024 ** 3

/** The ring and its names: what fills a disk, and what is free in the middle. */
export function DiskRing({
	name,
	groups,
	used,
	total,
}: {
	name: string
	groups: Group[]
	used: number
	total: number
}) {
	const free = Math.max(0, total - used)
	let at = 0
	return (
		<div
			data-match="disk-in"
			className="flex flex-1 items-center justify-center flex-col gap-3.75 px-5 py-3.5 @max-host-l:flex-row @max-host-l:gap-3 @max-host-m:gap-7.5 @max-host-s:gap-4.5 @max-host-s:px-3.5 @max-host-xs:flex-col"
		>
			<div
				role="img"
				aria-label={`${name} disk: ${groups.map((g) => `${g.name} ${gb(g.bytes)}`).join(', ')}, ${gb(free)} free`}
				data-match="disk-ring"
				className="relative flex size-32 shrink-0 flex-col items-center justify-center @max-host-l:size-27"
			>
				<svg viewBox="0 0 120 120" aria-hidden className="absolute inset-0 -rotate-90 fill-none">
					<circle cx="60" cy="60" r="51" strokeWidth="11" className="stroke-fill-2" />
					{total > 0 &&
						groups.map((g) => {
							const share = (g.bytes / total) * 100
							const from = at
							at += share
							return (
								<circle
									key={g.name}
									cx="60"
									cy="60"
									r="51"
									pathLength="100"
									strokeWidth="11"
									stroke="currentColor"
									strokeDasharray={`${Math.max(0, share - 0.6)} 100`}
									strokeDashoffset={-from}
									className={g.colour}
								/>
							)
						})}
				</svg>
				<strong className="relative text-head font-switch tracking-tile tabular-nums">{gb(free)}</strong>
				<small className="relative text-mini text-ink-2">free of {gb(total)}</small>
			</div>
			<ul
				data-match="disk-legend"
				className="m-0 grid w-full min-w-0 list-none grid-cols-2 gap-x-4.5 gap-y-2.25 p-0 @max-host-l:grid-cols-1 @max-host-l:gap-y-1.5 @max-host-m:grid-cols-2 @max-host-m:gap-x-7 @max-host-m:gap-y-3 @max-host-s:grid-cols-1"
			>
				{groups.map((g) => (
					<li key={g.name} className="flex min-w-0 items-center justify-between gap-1.25 text-fine">
						<span className="flex min-w-0 items-center gap-1.5 leading-name text-ink-2">
							<i aria-hidden className={cn('size-2 shrink-0 rounded-3 bg-current', g.colour)} />
							{g.name}
						</span>
						<b className="font-jump whitespace-nowrap tabular-nums">{gb(g.bytes)}</b>
					</li>
				))}
			</ul>
		</div>
	)
}

/** The badge at the panel's right: how full, amber from 80%. */
export function DiskBadge({ used, total }: { used: number; total: number }) {
	if (total <= 0) return null
	const p = Math.round((used / total) * 100)
	return <StateBadge tone={p >= 80 ? 'warn' : 'ok'}>{p}% used</StateBadge>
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
		...diskQuery(ws, s.id, !!clearing),
		enabled: online,
		refetchInterval: (q) =>
			(clearing && q.state.status !== 'error') || q.state.data?.measuring ? 3_000 : 5 * 60_000,
	})
	const [asking, setAsking] = useState(false)
	// What the dialog lists is fixed when it opens: Clear sends exactly that.
	const [asked, setAsked] = useState<{ items: NonNullable<ServerDisk['clearable']>; from: string } | null>(
		null,
	)
	// Nothing to show while the first measure of a server goes on.
	const d = disk.data?.at ? disk.data : undefined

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
	const items = (d?.clearable ?? []).filter((x) => !x.unsure)
	const older = (d?.clearable ?? []).filter((x) => x.unsure)
	const olderBytes = older.reduce((t, x) => t + x.bytes, 0)
	const unused = items.reduce((t, x) => t + x.bytes, 0)
	const askedBytes = (asked?.items ?? []).reduce((t, x) => t + x.bytes, 0)

	return (
		<Panel
			title="Disk space"
			match="disk"
			className="flex flex-col"
			action={online && s.latest && <DiskBadge used={used} total={total} />}
		>
			{!online && (
				<p className="px-5.5 pb-5 text-ink-2">
					{s.name} is not connected, so its disk cannot be looked at now.
				</p>
			)}
			{online && !d && !disk.isError && (
				<p role="status" className="px-5.5 pb-5 text-ink-2">
					Measuring the disk…
					{disk.data?.measuring && ' With much on it, the first time can take some minutes.'}
				</p>
			)}
			{online && disk.isError && <p className="px-5.5 pb-5 text-ink-2">{disk.error.message}</p>}
			{d && (
				<>
					<DiskRing name={s.name} groups={groups} used={used} total={total} />
					<div className="px-5 pb-3.5 text-note text-ink-3">
						<p>
							Measured {ago(d.at)}. {d.measuring ? 'Measuring again…' : d.failed}
						</p>
						{d.apps && <DiskApps ws={ws} server={s.name} apps={d.apps} />}
						{d.canClear && older.length > 0 && !clearing && (
							<p>
								{older.length === 1 ? 'An older image' : `${older.length} older images`} of your apps,{' '}
								{gb(olderBytes)}, that Stackstead has no record of downloading.{' '}
								<button
									type="button"
									className="font-medium text-brand hover:underline"
									onClick={() => {
										setAsked({ items: older, from: d.at ?? '' })
										setAsking(true)
									}}
								>
									See them
								</button>
							</p>
						)}
						{d.canClear && <UnusedVolumes ws={ws} s={s} v={vols.data} error={vols.error} />}
						<p>
							The clean-up never touches data, volumes or the images kept for rolling back.
							{d.kept > 0 && ' Those images include the ones running now.'}
							{unusedBytes(vols.data) > 0 && ' Volumes nothing uses are removed only from Review.'}
							{d.other > 0 &&
								` What ${d.otherName ?? 'other software'} left is not Stackstead’s, so the clean-up leaves it.`}
							{!!d.nameless &&
								` ${gb(d.nameless)} of it is images with neither a name nor a digest: nothing says whose they are, so Stackstead never removes them.`}
							{groups.some((g) => g.name === NOT_KNOWN) &&
								' Not accounted for is room that no file explains, most often a deleted file a program still holds open. Restarting that program gives it back.'}
							{d.partial && ` ${d.partial}`}
						</p>
					</div>
					<footer className="mt-auto flex items-center justify-center gap-2.75 border-t border-line px-4.5 py-2.75 text-more text-ink-2">
						{unused > 0 && d.canClear ? (
							<Button
								size="sm"
								variant="outline"
								disabled={!!clearing}
								onClick={() => {
									setAsked({ items, from: d.at ?? '' })
									setAsking(true)
								}}
							>
								<Glyph name="broom" size="sm" />
								{clearing ? 'Clearing…' : `Clear ${gb(unused)} of unused images`}
							</Button>
						) : (
							<>
								<Glyph name="shield" size="sm" />
								{unused > 0 ? `${gb(unused)} of unused images` : 'No unused images to clear'}
							</>
						)}
					</footer>
				</>
			)}
			<Confirm
				destructive={false}
				open={asking}
				onOpenChange={setAsking}
				title={`Clear ${gb(askedBytes)} on ${s.name}?`}
				desc={
					asked?.items.some((x) => x.unsure)
						? 'These are older versions of images your apps run, most likely left by deploys that failed. Nothing uses them now, but Stackstead has no record of downloading them: if other software on this server brought one, it would have to download it again. Data and volumes are not touched.'
						: 'These images nothing uses are removed. Each is checked again first, and one a deploy started using since is kept. Data, volumes and the images kept for rolling back are not touched.'
				}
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
			</Confirm>
		</Panel>
	)
}
