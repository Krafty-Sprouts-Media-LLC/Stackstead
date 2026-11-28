// Servers, v6 (redesign/v6/views/servers.js VIEWS.servers): the drawing's one
// sentence, the helper rollout when one runs, the control server's line, and a
// line per server with its state, its apps and size, and its CPU, memory and
// disk now. A server not reporting shows no numbers. Owners and admins add a
// server from here (the Add a server page).
import { useQuery } from '@tanstack/react-query'
import { ChevronRightIcon, PlusIcon, ServerIcon } from 'lucide-react'
import { overviewQuery } from '@/api/overview'
import type { Server } from '@/api/types'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { Dot, type DotTone } from '@/components/dot'
import { Go } from '@/components/link'
import { StacksteadTile } from '@/components/mark'
import { Meter } from '@/components/meter'
import { buttonVariants } from '@/components/ui/button'
import { gb } from '@/lib/format'
import { cn } from '@/lib/utils'
import { HelperUpdates } from '@/routes/servers/HelperUpdates'
import { serverState } from '@/routes/servers/head'
import { type Software, usage } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const STATE_TEXT: Record<DotTone, string> = {
	ok: 'text-ok-ink',
	warn: 'text-warn-ink',
	err: 'text-err-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}

/** A line of the list, as v6's a.line: a rounded hover that reaches past the text. */
const LINE = '-mx-3 flex min-h-13 items-center gap-3.5 rounded-xl px-3 py-2.5 transition-colors hover:bg-fill'

function Line({ ws, s, apps }: { ws: string; s: Server; apps?: number }) {
	const { tone: t, word } = serverState(s)
	const u = usage(s)
	// v6 servers.js: CPU as a figure, memory and disk as labelled bars; the exact
	// figure of a bar is its name to a screen reader and its tooltip.
	const bar = (label: string, v: number | undefined) => (
		<span
			className="hidden w-37.5 text-note text-ink-3 md:block"
			title={v != null ? `${label} ${v}%` : undefined}
		>
			{label}
			{v != null ? (
				<Meter pct={v} label={`${s.name} ${label.toLowerCase()}`} className="mt-1" />
			) : (
				<span className="block">No live data</span>
			)}
		</span>
	)
	return (
		<Go href={`/${ws}/servers/${s.name}`} className={LINE}>
			<span
				className="grid size-8.5 shrink-0 place-items-center rounded-lg bg-brand-soft text-ink-2"
				aria-hidden="true"
			>
				<ServerIcon className="size-4" />
			</span>
			<span className="min-w-0 flex-1">
				<span className="flex flex-wrap items-center gap-2.5">
					<b className="font-semibold">{s.name}</b>
					<span className={cn('inline-flex items-center gap-1.5 text-ui font-medium', STATE_TEXT[t])}>
						<Dot tone={t} />
						{word}
					</span>
				</span>
				<span className="mt-0.5 block text-note text-ink-3">
					{[
						apps != null ? `${apps} ${apps === 1 ? 'app' : 'apps'}` : null,
						s.cpuCount ? `${s.cpuCount} vCPU, ${gb(s.memTotalBytes)}` : 'Size not known yet',
					]
						.filter(Boolean)
						.join(', ')}
					{(s as Server & Software).dockerBehind && (
						<>
							. <span className="text-warn-ink">Docker Engine is behind</span>
						</>
					)}
					{s.status !== 'online' && `. ${s.statusSentence}`}
				</span>
			</span>
			<span className="hidden w-30 text-note text-ink-3 md:block">
				CPU{' '}
				{u?.cpu != null ? (
					<b className="font-semibold text-ink tabular-nums">{u.cpu}%</b>
				) : (
					<span className="block">No live data</span>
				)}
			</span>
			{bar('Memory', u?.mem)}
			{bar('Disk', u?.disk)}
			<ChevronRightIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
		</Go>
	)
}

/** The control server's line, as v6 draws it: its name, Stackstead's mark, and what runs it. */
function ControlLine({ ws, name, running }: { ws: string; name?: string; running?: string }) {
	return (
		<Go href={`/${ws}/control`} className={LINE}>
			<StacksteadTile className="size-8.5" />
			<span className="min-w-0 flex-1">
				<span className="flex flex-wrap items-center gap-2.5">
					<b className="font-semibold">{name ?? 'The control server'}</b>
					<span className={cn('inline-flex items-center gap-1.5 text-ui font-medium', STATE_TEXT.ok)}>
						<Dot tone="ok" />
						Healthy
					</span>
				</span>
				<span className="mt-0.5 block text-note text-ink-3">
					Control server, Stackstead{running ? ` ${running}` : ''}
				</span>
			</span>
			<ChevronRightIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
		</Go>
	)
}

/** The servers page. */
export function ServersPage() {
	const w = useCurrentWorkspace()
	const servers = useQuery(serversQuery(w.id))
	const canAdd = atLeast(w.role, 'admin')
	const list = servers.data ?? []
	const ov = useQuery(overviewQuery(w.id, '1h'))
	const updates = useQuery(updatesQuery)
	const control = useQuery(controlInfoQuery)
	const add = canAdd && (
		<Go href={`/${w.id}/new/server`} className={buttonVariants()}>
			<PlusIcon aria-hidden="true" />
			Add a server
		</Go>
	)
	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-end justify-between gap-4">
				<div>
					<h1 className="text-title font-semibold tracking-tight">Servers</h1>
					<p className="mt-1.5 max-w-180 text-ink-2">
						The control server runs Stackstead; your apps run on the others.
					</p>
				</div>
				{list.length > 0 && add}
			</header>
			<div className="mt-5">
				<HelperUpdates />
			</div>
			{servers.isError && (
				<div className="mt-6 flex items-center gap-3">
					<p className="text-ink-2">The servers could not be read. {servers.error.message}</p>
					<button
						type="button"
						className={buttonVariants({ variant: 'outline', size: 'sm' })}
						onClick={() => servers.refetch()}
					>
						Try again
					</button>
				</div>
			)}
			{servers.isSuccess && list.length === 0 && (
				<div className="mt-8 rounded-2xl px-6 py-10 text-center ring-1 ring-line">
					<p className="font-semibold">No servers yet</p>
					<p className="mx-auto mt-1 max-w-110 text-ink-2">
						{canAdd
							? 'Add a server to run your apps on. Any Ubuntu or Debian machine works: you run one command on it and it joins.'
							: 'An owner or admin of this workspace can add one.'}
					</p>
					{add && <div className="mt-4">{add}</div>}
				</div>
			)}
			<div className="mt-3 divide-y divide-line">
				<ControlLine ws={w.id} name={control.data?.name} running={updates.data?.running} />
				{list.map((s) => (
					<Line key={s.id} ws={w.id} s={s} apps={ov.data?.servers.find((x) => x.id === s.id)?.apps.length} />
				))}
			</div>
		</div>
	)
}
