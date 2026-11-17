// Servers: every machine in the workspace with its live state, and Add server
// for admins and owners.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { PlusIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import type { Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { A, EmptyState, PageTitle, Panel, SimpleTable, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ago } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { AddServerDialog } from './AddServerDialog'
import { HelperUpdates } from './HelperUpdates'
import { ServerStatus, type Software, size, UsageCell, usage, version } from './parts'
import { serversQuery } from './queries'

/** The header status for a set of servers: tone, word and one sentence. */
export function fleetStatus(
	servers: Server[],
	link: (s: Server) => ReactNode,
): { tone: Tone; word: string; sentence: ReactNode } {
	const online = servers.filter((s) => s.status === 'online')
	const offline = servers.filter((s) => s.status === 'offline')
	const waiting = servers.filter((s) => s.status === 'waiting')
	const full = online.filter((s) => (usage(s)?.disk ?? 0) >= 80)
	const n = servers.length
	const tone: Tone = offline.length ? 'err' : full.length ? 'warn' : waiting.length ? 'run' : 'ok'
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

/** The servers page. adding opens Add server (?add=1). */
export function ServersPage({ adding }: { adding: boolean }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const servers = useQuery(serversQuery(w.id))
	const canAdd = atLeast(w.role, 'admin')
	const setAdding = (o: boolean) =>
		navigate({ to: '/w/$ws/servers', params: { ws: w.id }, search: o ? { add: true } : {} })
	const link = (s: Server) => (
		<A to="/w/$ws/servers/$id" params={{ ws: w.id, id: s.id }}>
			{s.name}
		</A>
	)
	const addButton = canAdd && (
		<Button size="sm" onClick={() => setAdding(true)}>
			<PlusIcon data-icon="inline-start" />
			Add server
		</Button>
	)

	let body: ReactNode
	if (servers.isPending)
		body = (
			<div className="space-y-2 p-4" role="status" aria-label="Loading servers">
				{[0, 1, 2].map((i) => (
					<Skeleton key={i} className="h-9 w-full" />
				))}
			</div>
		)
	else if (servers.isError)
		body = (
			<div className="space-y-3 p-4">
				<FormError>{servers.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => servers.refetch()}>
					Try again
				</Button>
			</div>
		)
	else if (servers.data.length === 0)
		body = (
			<EmptyState
				icon="ph-hard-drives"
				title="No servers yet"
				text={
					canAdd
						? 'Add a server to run your apps on. Any Ubuntu or Debian machine works: you run one command on it and it joins.'
						: 'An owner or admin of this workspace can add one.'
				}
				action={addButton}
			/>
		)
	else
		body = (
			<div className="overflow-x-auto">
				<SimpleTable
					rows={servers.data}
					rowKey={(s) => s.id}
					onRow={(s) => navigate({ to: '/w/$ws/servers/$id', params: { ws: w.id, id: s.id } })}
					cols={[
						{
							id: 'name',
							h: 'Server',
							cell: (s) => (
								<>
									{link(s)}
									<div className="text-[12px] text-muted-foreground">
										{s.hostname || 'Hostname not known yet'}
									</div>
								</>
							),
						},
						{
							id: 'status',
							h: 'Status',
							cell: (s) => (
								<>
									<ServerStatus s={s} />
									{(s as Server & Software).dockerBehind && (
										<span className="mt-0.5 block text-[12px] text-amber-700 dark:text-amber-400">
											Docker Engine is behind
										</span>
									)}
								</>
							),
						},
						{
							id: 'size',
							h: 'Size',
							cell: (s) => <span className="whitespace-nowrap">{size(s) ?? 'Not known yet'}</span>,
						},
						{
							id: 'cpu',
							h: 'CPU',
							className: 'w-28',
							cell: (s) => <UsageCell s={s} pick="cpu" label="CPU" />,
						},
						{
							id: 'mem',
							h: 'Memory',
							className: 'w-28',
							cell: (s) => <UsageCell s={s} pick="mem" warnAt={85} label="memory" />,
						},
						{
							id: 'disk',
							h: 'Disk',
							className: 'w-28',
							cell: (s) => <UsageCell s={s} pick="disk" label="disk" />,
						},
						{
							id: 'helper',
							h: 'Helper',
							cell: (s) =>
								s.agentVersion ? (
									<span className="font-mono text-[12px]">{version(s.agentVersion)}</span>
								) : (
									'—'
								),
						},
						{
							id: 'seen',
							h: 'Last seen',
							cell: (s) => <span className="whitespace-nowrap">{ago(s.lastSeenAt)}</span>,
						},
					]}
				/>
			</div>
		)

	const fleet = servers.data?.length ? fleetStatus(servers.data, link) : undefined
	return (
		<>
			<PageTitle
				kind="server"
				title="Servers"
				state={fleet ? { tone: fleet.tone, label: fleet.word } : undefined}
				sentence={
					fleet?.sentence ??
					'The machines your services run on. Each has a small helper that connects out to the control server, so no ports or SSH passwords need to be shared.'
				}
				actions={servers.data?.length ? addButton : undefined}
			/>
			<HelperUpdates />
			<Panel pad={false}>{body}</Panel>
			{canAdd && <AddServerDialog ws={w.id} open={adding} onOpenChange={setAdding} />}
		</>
	)
}
