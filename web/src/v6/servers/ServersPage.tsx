// Servers, v6 (redesign/v6/views/servers.js VIEWS.servers): one sentence on
// the fleet, the helper rollout when one runs, and a line per server with its
// state, its size, its CPU, memory and disk now, its helper's version and when
// it last reported. A server not reporting shows no numbers. Owners and admins
// add a server here (?add=1 opens the dialog).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ChevronRightIcon, PlusIcon, ServerIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import type { Server } from '@/api/types'
import { buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AddServerDialog } from '@/routes/servers/AddServerDialog'
import { HelperUpdates } from '@/routes/servers/HelperUpdates'
import { CONN, type Software, size, usage, version } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Dot, type DotTone } from '../dot'
import { Go } from '../link'
import { Meter } from '../meter'

const TONE: Record<string, DotTone> = { ok: 'ok', err: 'err', run: 'run', warn: 'warn', idle: 'off' }

/** The fleet in a word and a sentence. */
export function fleetStatus(
	servers: Server[],
	link: (s: Server) => ReactNode,
): { tone: DotTone; word: string; sentence: ReactNode } {
	const online = servers.filter((s) => s.status === 'online')
	const offline = servers.filter((s) => s.status === 'offline')
	const waiting = servers.filter((s) => s.status === 'waiting')
	const full = online.filter((s) => (usage(s)?.disk ?? 0) >= 80)
	const n = servers.length
	const tone: DotTone = offline.length ? 'err' : full.length ? 'warn' : waiting.length ? 'run' : 'ok'
	const word = offline.length
		? `${offline.length} offline`
		: full.length
			? `${full.length} need${full.length === 1 ? 's' : ''} attention`
			: waiting.length
				? `${waiting.length} waiting`
				: 'All online'
	return {
		tone,
		word,
		sentence: (
			<>
				{online.length === n
					? n === 1
						? 'The server is online.'
						: `All ${n} servers are online.`
					: `${online.length} of ${n} server${n === 1 ? '' : 's'} online.`}
				{offline.map((s) => (
					<span key={s.id}>
						{' '}
						{link(s)} has not reported since {ago(s.lastSeenAt)}.
					</span>
				))}
				{full.map((s) => (
					<span key={s.id}>
						{' '}
						{link(s)} disk is {usage(s)?.disk}% full.
					</span>
				))}
				{waiting.map((s) => (
					<span key={s.id}> {link(s)} is waiting for its helper to call in.</span>
				))}
			</>
		),
	}
}

const STATE_TEXT: Record<DotTone, string> = {
	ok: 'text-ok-ink',
	warn: 'text-warn-ink',
	err: 'text-err-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}

function Line({ ws, s }: { ws: string; s: Server }) {
	const [tone, word] = CONN[s.status]
	const t = TONE[tone] ?? 'off'
	const u = usage(s)
	const cell = (label: string, v: number | undefined) => (
		<span className="hidden w-30 text-note text-ink-3 md:block">
			<span className="flex justify-between">
				{label}
				{v != null && <b className="font-medium text-ink tabular-nums">{v}%</b>}
			</span>
			{v != null ? (
				<Meter pct={v} label={`${s.name} ${label.toLowerCase()}`} className="mt-1" />
			) : (
				<span>No live data</span>
			)}
		</span>
	)
	return (
		<Go href={`/w/${ws}/servers/${s.id}`} className="flex items-center gap-3.5 py-3.5 hover:bg-sunken/50">
			<span
				className="grid size-8.5 shrink-0 place-items-center rounded-lg bg-sunken text-ink-2"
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
				<span className="mt-0.5 flex flex-wrap gap-x-3 text-note text-ink-3">
					<span>{size(s) ?? 'Size not known yet'}</span>
					{s.agentVersion && <span className="font-mono">{version(s.agentVersion)}</span>}
					{(s as Server & Software).dockerBehind && (
						<span className="text-warn-ink">Docker Engine is behind</span>
					)}
					<span>{s.status === 'online' ? `Reported ${ago(s.lastSeenAt)}` : s.statusSentence}</span>
				</span>
			</span>
			{cell('CPU', u?.cpu)}
			{cell('Memory', u?.mem)}
			{cell('Disk', u?.disk)}
			<ChevronRightIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
		</Go>
	)
}

/** The servers page. adding opens Add server (?add=1). */
export function ServersPage({ adding }: { adding: boolean }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const servers = useQuery(serversQuery(w.id))
	const canAdd = atLeast(w.role, 'admin')
	const setAdding = (o: boolean) =>
		navigate({ to: '/w/$ws/servers', params: { ws: w.id }, search: o ? { add: true } : {} })
	const link = (s: Server) => (
		<Go
			href={`/w/${w.id}/servers/${s.id}`}
			className="font-medium text-ink underline decoration-line-strong underline-offset-2"
		>
			{s.name}
		</Go>
	)
	const list = servers.data ?? []
	const fleet = list.length ? fleetStatus(list, link) : undefined
	const add = canAdd && (
		<button type="button" className={buttonVariants({ size: 'sm' })} onClick={() => setAdding(true)}>
			<PlusIcon aria-hidden="true" />
			Add server
		</button>
	)
	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-end justify-between gap-4">
				<div>
					<h1 className="flex items-center gap-3 text-title font-semibold tracking-tight">
						Servers
						{fleet && (
							<span
								className={cn(
									'inline-flex items-center gap-1.5 text-ui font-medium tracking-normal',
									STATE_TEXT[fleet.tone],
								)}
							>
								<Dot tone={fleet.tone} />
								{fleet.word}
							</span>
						)}
					</h1>
					<p className="mt-1.5 max-w-180 text-ink-2">
						{fleet?.sentence ??
							'The machines your apps run on. Each has a small helper that connects out to the control server, so no ports or SSH passwords need to be shared.'}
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
				{list.map((s) => (
					<Line key={s.id} ws={w.id} s={s} />
				))}
			</div>
			{canAdd && <AddServerDialog ws={w.id} open={adding} onOpenChange={setAdding} />}
		</div>
	)
}
