// Servers, V7 (redesign/v7 views/servers7.js VIEWS.servers): the drawing's one
// sentence, a number line (servers, apps, memory set aside, who needs you), the
// helper rollout when one runs, then one lined-up table: the control server first,
// then a row per server with its state, its apps and its CPU, memory and disk now.
// A server not reporting shows no numbers. Owners and admins add a server from here.
import { useQuery } from '@tanstack/react-query'
import { PlusIcon, ServerIcon } from 'lucide-react'
import { alertsQuery } from '@/api/alerts'
import { overviewQuery } from '@/api/overview'
import type { Server } from '@/api/types'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { useMe } from '@/auth/session'
import { LinedTable } from '@/components/lined-table'
import { Go } from '@/components/link'
import { ListHead } from '@/components/list-head'
import { StacksteadTile } from '@/components/mark'
import { PageSum } from '@/components/page-sum'
import { StateWord } from '@/components/state'
import { BarCell, IconSlot, RowArrow } from '@/components/table-bits'
import { Tag } from '@/components/tag'
import { buttonVariants } from '@/components/ui/button'
import { mem } from '@/lib/format'
import { HelperUpdates } from '@/routes/servers/HelperUpdates'
import { diskForecast, serverState } from '@/routes/servers/head'
import { type Software, usage } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** One row: a server, or the control server (`control`, with what runs it). */
type Row = {
	id: string
	s?: Server
	control?: { name: string; running?: string; update: boolean; updating: boolean; admin: boolean }
}

/** The size a row says under the name. */
function sizeWords(s: Server) {
	return s.cpuCount ? `${s.cpuCount} vCPU, ${mem(s.memTotalBytes)}` : 'Size not known yet'
}

/** The servers page. */
export function ServersPage() {
	const w = useCurrentWorkspace()
	const servers = useQuery(serversQuery(w.id))
	const canAdd = atLeast(w.role, 'admin')
	const list = servers.data ?? []
	const ov = useQuery(overviewQuery(w.id, '1h'))
	const alerts = useQuery(alertsQuery(w.id))
	const updates = useQuery(updatesQuery)
	const control = useQuery(controlInfoQuery)
	const admin = !!useMe().data?.user.instanceAdmin
	const appsOn = (id: string) => ov.data?.servers.find((x) => x.id === id)?.apps
	const add = canAdd && (
		<Go href={`/${w.id}/new/server`} className={buttonVariants()}>
			<PlusIcon aria-hidden="true" />
			Add a server
		</Go>
	)
	// What the servers' parts book (#1619), of all the memory they have; an older control server
	// sends no booking, and then a part's limit counts.
	const setAside = list.reduce(
		(n, s) =>
			n +
			// The server's own total, every part (#1731); else the parts shown.
			(s.bookedBytes ??
				(appsOn(s.id) ?? []).reduce(
					(m, a) => m + a.parts.reduce((k, p) => k + (p.bookedBytes ?? p.limitBytes), 0),
					0,
				)),
		0,
	)
	const memory = list.reduce((n, s) => n + s.memTotalBytes, 0)
	const needYou = list.filter(
		(s) => serverState(s, 'row', diskForecast(alerts.data, s.id)).tone !== 'ok',
	).length
	const apps = ov.data ? ov.data.servers.reduce((n, x) => n + x.apps.length, 0) : undefined
	const rows: Row[] = [
		{
			id: 'control',
			control: {
				name: control.data?.name ?? 'The control server',
				running: updates.data?.running ?? control.data?.running,
				update: admin && !!control.data?.newerReady,
				// Its health is for instance admins: anyone else learns only whether it updates (#1778).
				updating: admin ? !!updates.data?.progress?.step : !!control.data?.updating,
				admin,
			},
		},
		...list.map((s) => ({ id: s.id, s })),
	]
	return (
		<div>
			<ListHead
				title="Servers"
				lead="The control server runs Stackstead; your apps run on the others."
				action={list.length > 0 && add}
			/>
			<PageSum
				label="The servers in numbers"
				className="mt-5.5"
				items={[
					{ label: 'Servers', value: list.length + 1 },
					{ label: 'Apps', value: apps ?? '—' },
					{
						label: 'Memory set aside',
						value: (
							<>
								{mem(setAside)}{' '}
								<small className="text-smaller font-semibold text-ink-3">of {mem(memory)}</small>
							</>
						),
					},
					{
						label: 'Needs you',
						value: needYou,
						tone: needYou > 0 ? 'text-warn-ink' : undefined,
					},
				]}
			/>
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
			<LinedTable
				label="Servers"
				className="mt-5.5"
				rows={rows}
				rowKey={(r) => r.id}
				empty=""
				cols={[
					{
						id: 'server',
						role: 'name',
						h: 'Server',
						w: 'minmax(200px, 1.4fr)',
						cell: ({ s, control: c }) => {
							const body = (
								<>
									{c ? (
										<StacksteadTile className="size-5.5 rounded-chip" iconClassName="size-4.5" />
									) : (
										<IconSlot>
											<ServerIcon />
										</IconSlot>
									)}
									<span className="flex min-w-0 flex-wrap items-baseline gap-x-1.5">
										<b className="font-semibold group-hover:text-brand">{c ? c.name : s?.name}</b>
										<small className="block w-full text-xs leading-normal text-ink-3">
											{c ? `Control, Stackstead${c.running ? ` ${c.running}` : ''}` : s && sizeWords(s)}
											{s && (s as Server & Software).dockerBehind && (
												<>
													. <span className="text-warn-ink">Docker Engine is behind</span>
												</>
											)}
											{s && s.status !== 'online' && `. ${s.statusSentence}`}
										</small>
									</span>
								</>
							)
							const look = 'group flex min-w-0 items-center gap-2.5 text-ink'
							// The control server's page is for instance admins (#1742): to anyone else, its name alone.
							if (c && !admin) return <div className={look}>{body}</div>
							return (
								<Go href={c ? `/${w.id}/control` : `/${w.id}/servers/${s?.name}`} className={look}>
									{body}
								</Go>
							)
						},
					},
					{
						id: 'state',
						h: 'State',
						w: 'minmax(170px, 1.2fr)',
						cell: ({ s, control: c }) => {
							if (c)
								return (
									<span>
										<StateWord tone={c.updating ? 'run' : 'ok'}>
											{c.updating ? 'Updating' : c.admin ? 'Healthy' : 'Running'}
										</StateWord>
										{c.update && !c.updating && (
											<>
												{' '}
												<Tag className="bg-brand-soft text-brand">Update</Tag>
											</>
										)}
									</span>
								)
							const st = serverState(s as Server, 'row', diskForecast(alerts.data, (s as Server).id))
							return <StateWord tone={st.tone}>{st.word}</StateWord>
						},
					},
					{
						id: 'apps',
						h: 'Apps',
						w: '70px',
						cell: ({ s, control: c }) =>
							c ? (
								<span className="text-ink-3">None</span>
							) : (
								<span className="tabular-nums">{s && appsOn(s.id) ? appsOn(s.id)?.length : '—'}</span>
							),
					},
					...(['cpu', 'mem', 'disk'] as const).map((k) => ({
						id: k,
						h: k === 'cpu' ? 'CPU' : k === 'mem' ? 'Memory set aside' : 'Disk',
						w: 'minmax(110px, 1fr)',
						cell: ({ s }: Row) => {
							const u = s ? usage(s) : null
							if (!s || !u) return <span className="text-ink-3">No live data</span>
							const label = k === 'cpu' ? 'cpu' : k === 'mem' ? 'memory' : 'disk'
							return (
								<BarCell
									pct={u[k]}
									label={`${s.name} ${label}`}
									className={k === 'disk' && u.disk >= 80 ? 'text-warn-ink' : undefined}
								>
									{u[k]}%
								</BarCell>
							)
						},
					})),
					{
						id: 'open',
						role: 'end',
						h: '',
						hLabel: 'Open',
						w: '40px',
						cell: ({ s, control: c }) =>
							c && !admin ? null : (
								<RowArrow
									href={c ? `/${w.id}/control` : `/${w.id}/servers/${s?.name}`}
									label={`Open ${c ? c.name : s?.name}`}
								/>
							),
					},
				]}
			/>
		</div>
	)
}
