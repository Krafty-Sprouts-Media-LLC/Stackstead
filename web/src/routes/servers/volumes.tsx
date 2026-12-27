// Volumes nothing uses on a server (#227, design 0018, part 3), under the
// bar of What fills the disk: one line, "12 volumes nothing uses, 4.3 GB.
// Review", and the Review panel that lists them largest first. Each can be
// kept (it leaves the list for good, undone from Kept) or ticked for Remove.
// Remove asks first, naming each volume, its size and, for another tool's
// app, that the app's data goes with it. The control server and then the
// helper check each again right before it goes, and Activity says what was
// removed. Nothing is ever removed on a schedule.

import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { api } from '@/api/client'
import type { Server } from '@/api/types'
import { Confirm } from '@/components/confirm'
import { Seg } from '@/components/seg'
import { SidePanel } from '@/components/side-panel'
import { say } from '@/components/toast7'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { day, gb, shortVolume, size } from '@/lib/format'

/** One volume on the list. size is -1 when it could not be measured. */
export type UnusedVolume = {
	name: string
	size: number
	guess: string
	createdAt: string
	changed?: string
	labels?: Record<string, string>
	/** The other tool's app its labels name; stopped only when Stackstead knows that app runs nothing here. */
	app?: string
	stopped?: boolean
	/** Whose data it may be: "may be shop-db's data, stopped since 2 Oct". */
	held?: string
	/** Which deleted or moved app left it: "left by Blog, deleted 20 Dec". */
	left?: string
	removable: boolean
}

/** A server's volumes as its Overview shows them. */
export type VolumesView = {
	at: string
	unused: UnusedVolume[]
	held: UnusedVolume[]
	kept: UnusedVolume[]
	/** Why nothing is offered here (a Swarm whose services cannot be read). */
	blocked?: string
	nothingMounts?: number
}

export const volumesQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['servers', ws, id, 'volumes'],
		queryFn: () => api<VolumesView>(`/api/v1/workspaces/${ws}/servers/${id}/volumes`),
		staleTime: 60_000,
		refetchInterval: 5 * 60_000,
		retry: false,
	})

const bytes = (v: UnusedVolume) => Math.max(0, v.size)
const total = (vs: UnusedVolume[]) => vs.reduce((t, v) => t + bytes(v), 0)
const count = (n: number) => `${n} ${n === 1 ? 'volume' : 'volumes'}`

/** The size of the volumes nothing uses: its own group in the bar, taken out of "Other". */
export function unusedBytes(v: VolumesView | undefined): number {
	if (!v) return 0
	// What a deleted or moved app left is counted under Apps' data (#2225).
	return v.blocked ? (v.nothingMounts ?? 0) : total(v.unused.filter((x) => !x.left))
}

/** The bar's name for that group. */
export function unusedName(v: VolumesView | undefined): string {
	return v?.blocked ? 'Volumes nothing mounts' : 'Volumes nothing uses'
}

/** Whose app a volume's labels name: "Compose project shop", "Swarm stack shop". */
function appWords(v: UnusedVolume): string {
	if (!v.app) return ''
	return v.labels?.['com.docker.compose.project'] ? `Compose project ${v.app}` : `Swarm stack ${v.app}`
}

/** One volume as the confirm names it, with what goes with it. */
export function removeWords(v: UnusedVolume): string {
	const what = [appWords(v), v.left, v.guess, size(bytes(v))].filter(Boolean).join(', ')
	const after = !v.app
		? ''
		: v.stopped
			? `: the app ${v.app} is stopped, and its data goes with this volume`
			: ': nothing on this server uses it now'
	return `${shortVolume(v.name)} (${what})${after}`
}

/** The line under the bar, and the Review panel it opens. */
export function UnusedVolumes({
	ws,
	s,
	v,
	error,
}: {
	ws: string
	s: Server
	v?: VolumesView
	error?: Error | null
}) {
	const [open, setOpen] = useState(false)
	if (error) return <p className="mt-1 text-note text-ink-3">{error.message}</p>
	if (!v) return null
	if (v.blocked) return <p className="mt-1 text-note text-ink-3">{v.blocked}</p>
	if (v.unused.length + v.held.length + v.kept.length === 0) return null
	return (
		<>
			<p className="mt-1 text-note text-ink-2">
				{v.unused.length > 0
					? `${count(v.unused.length)} nothing uses, ${gb(total(v.unused))}. `
					: 'No volumes that nothing uses. '}
				<button type="button" className="text-brand hover:underline" onClick={() => setOpen(true)}>
					Review
				</button>
			</p>
			<SidePanel
				open={open}
				onOpenChange={setOpen}
				icon="database"
				context={s.name}
				title={<>Volumes nothing uses on {s.name}</>}
				wide
			>
				<Review ws={ws} s={s} v={v} />
			</SidePanel>
		</>
	)
}

type Show = 'unused' | 'held' | 'kept'

function Review({ ws, s, v }: { ws: string; s: Server; v: VolumesView }) {
	const qc = useQueryClient()
	const [show, setShow] = useState<Show>('unused')
	const [ticked, setTicked] = useState<string[]>([])
	const [asking, setAsking] = useState(false)
	// What the confirm names is fixed when it opens: Remove sends exactly that.
	const [asked, setAsked] = useState<UnusedVolume[]>([])
	const base = `/api/v1/workspaces/${ws}/servers/${s.id}/volumes`
	const keep = useMutation({
		mutationFn: (x: { name: string; keep: boolean }) => api(`${base}/keep`, { method: 'POST', body: x }),
		onSuccess: async (_, x) => {
			setTicked((t) => t.filter((n) => n !== x.name))
			say(
				x.keep ? `Kept ${shortVolume(x.name)}` : `${shortVolume(x.name)} is back on the list`,
				x.keep ? 'It leaves the list for good. Undo it from Kept.' : undefined,
			)
			await qc.invalidateQueries({ queryKey: volumesQuery(ws, s.id).queryKey })
		},
		onError: (e) => say('Could not change it', e.message, 'bad'),
	})
	const list = v[show]
	const chosen = v.unused.filter((x) => ticked.includes(x.name) && x.removable)
	const online = s.status === 'online'

	return (
		<>
			<p className="mb-3 text-note text-ink-3">
				No container mounts these, no Swarm service names them, and nothing Stackstead keeps names them.
				Largest first. Measured {day(v.at)}.
			</p>
			<Seg<Show>
				label="Which volumes"
				value={show}
				onChange={setShow}
				small
				options={[
					['unused', `Nothing uses (${v.unused.length})`],
					['held', `Held back (${v.held.length})`],
					['kept', `Kept (${v.kept.length})`],
				]}
			/>
			{show === 'held' && list.length > 0 && (
				<p className="mt-3 text-note text-ink-3">
					These cannot be removed yet; each says why. One that may be a stopped part’s data leaves this group
					once that part is deployed again or deleted for good.
				</p>
			)}
			{list.length === 0 ? (
				<p className="mt-4 text-ink-2">None.</p>
			) : (
				<ul aria-label="Volumes" className="mt-3 grid">
					{list.map((x) => (
						<li key={x.name} className="flex items-start gap-3 border-line py-2.5 not-first:border-t">
							{show === 'unused' && (
								<Checkbox
									className="mt-1"
									aria-label={`Remove ${shortVolume(x.name)}`}
									checked={ticked.includes(x.name)}
									disabled={!x.removable}
									onCheckedChange={(c) =>
										setTicked((t) => (c ? [...t, x.name] : t.filter((n) => n !== x.name)))
									}
								/>
							)}
							<div className="min-w-0 flex-1">
								<div className="flex justify-between gap-3">
									<span className="min-w-0 truncate font-mono" title={x.name}>
										{shortVolume(x.name)}
									</span>
									<span className="shrink-0 text-ink-2 tabular-nums">
										{x.size < 0 ? 'Size unknown' : size(x.size)}
									</span>
								</div>
								<div className="text-note text-ink-3">
									{[
										x.guess,
										`made ${day(x.createdAt)}`,
										x.changed ? `last changed ${day(x.changed)}` : '',
										appWords(x) ? `${appWords(x)}${x.stopped ? ', stopped' : ''}` : '',
									]
										.filter(Boolean)
										.join(' · ')}
								</div>
								{(x.held || x.left) && (
									<div className="text-note text-ink-2">{[x.left, x.held].filter(Boolean).join('; ')}</div>
								)}
								{!x.removable && show === 'unused' && (
									<div className="text-note text-ink-3">
										Its folder could not be read, so it cannot be checked again before it goes.
									</div>
								)}
								{x.labels && Object.keys(x.labels).length > 0 && (
									<div className="truncate font-mono text-note text-ink-3">
										{Object.entries(x.labels)
											.map(([k, l]) => `${k}=${l}`)
											.join(' ')}
									</div>
								)}
							</div>
							{show !== 'held' && (
								<Button
									size="sm"
									variant="outline"
									disabled={keep.isPending}
									onClick={() => keep.mutate({ name: x.name, keep: show === 'unused' })}
								>
									{show === 'unused' ? 'Keep' : 'Undo keep'}
								</Button>
							)}
						</li>
					))}
				</ul>
			)}
			{show === 'unused' && (
				<div className="mt-4 flex flex-wrap items-center gap-3">
					<Button
						variant="destructive"
						disabled={chosen.length === 0 || !online}
						onClick={() => {
							setAsked(chosen)
							setAsking(true)
						}}
					>
						{chosen.length === 0 ? 'Remove' : `Remove ${count(chosen.length)}, ${gb(total(chosen))}`}
					</Button>
					{!online && (
						<span className="text-note text-ink-3">
							{s.name}’s helper is offline; volumes can be removed when it is back.
						</span>
					)}
				</div>
			)}
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				title="Remove these volumes for good?"
				desc={`Their data cannot be brought back. Each is checked again on ${s.name} right before it goes, and one something started using since is kept. Activity says what was removed.`}
				action={`Remove ${count(asked.length)}, ${gb(total(asked))}`}
				onConfirm={async () => {
					await api(`${base}/remove`, {
						method: 'POST',
						body: { volumes: asked.map((x) => ({ name: x.name, size: x.size })) },
					})
					setTicked([])
					say(`Removing ${count(asked.length)} on ${s.name}`, 'Activity says what was removed.')
					await qc.invalidateQueries({ queryKey: volumesQuery(ws, s.id).queryKey })
				}}
			>
				<ul aria-label="What is removed" className="mt-3 grid max-h-60 gap-1 overflow-y-auto text-note">
					{asked.map((x) => (
						<li key={x.name} className="font-mono">
							{removeWords(x)}
						</li>
					))}
				</ul>
			</Confirm>
		</>
	)
}
