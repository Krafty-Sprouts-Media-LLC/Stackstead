// Servers, in v10's layout (redesign/v10 views.js VIEWS.servers, opened with ?now=1): a card for the
// control server and for each server, with its state, its size and its CPU, memory and disk now, the
// helper rollout when one runs, then the map of which app runs where. A server that does not report
// shows what it says instead of numbers. Owners and admins add a server from here.
import { useQuery } from '@tanstack/react-query'
import { alertsQuery } from '@/api/alerts'
import { controlMachineQuery } from '@/api/control'
import { overviewQuery } from '@/api/overview'
import type { Server } from '@/api/types'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { useMe } from '@/auth/session'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Jump, Panel } from '@/components/panel'
import { buttonVariants } from '@/components/ui/button'
import { mem, pct } from '@/lib/format'
import { AppTile } from '@/routes/apps/app-header'
import { type MapHost, type ServerCard, ServerCards, ServerMap } from '@/routes/servers/fleet'
import { HelperUpdates } from '@/routes/servers/HelperUpdates'
import { diskForecast, serverState } from '@/routes/servers/head'
import { type Software, usage } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { useSideApps } from '@/shell/side-lists'
import { atLeast, useCurrentWorkspace } from '@/workspace'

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
	const machine = useQuery({ ...controlMachineQuery, enabled: admin })
	const side = useSideApps(w.id)
	const byId = new Map(side.list.map((a) => [a.p.id, a]))
	// A server with nothing on it is not in the overview's list; undefined only while it is not read.
	const appsOn = (id: string) => ov.data && (ov.data.servers.find((x) => x.id === id)?.apps ?? [])
	const appHref = (id: string) => `/${w.id}/apps/${byId.get(id)?.p.slug ?? id}`
	const stateOf = (s: Server) => serverState(s, 'row', diskForecast(alerts.data, s.id))
	const add = canAdd && (
		<Go href={`/${w.id}/new/server`} data-match="add" className={buttonVariants()}>
			<Glyph name="plus" />
			Add a server
		</Go>
	)
	// What the servers really use now, of all the memory they have (#2050).
	const inUse = list.reduce((n, s) => n + (s.latest?.memUsedBytes ?? 0), 0)
	const memory = list.reduce((n, s) => n + s.memTotalBytes, 0)
	const needYou = list.filter((s) => stateOf(s).tone !== 'ok').length
	const apps = ov.data?.servers.reduce((n, x) => n + x.apps.length, 0)

	const cards: ServerCard[] = [controlCard()]
	for (const s of list) {
		const here = appsOn(s.id)
		const st = stateOf(s)
		const behind = (s as Server & Software).dockerBehind
		cards.push({
			key: s.id,
			name: s.name,
			href: `/${w.id}/servers/${s.name}`,
			tone: st.tone,
			word: st.word,
			say: st.word !== 'Healthy',
			line: [
				here ? `${here.length} ${here.length === 1 ? 'app' : 'apps'}` : '',
				s.cpuCount ? `${s.cpuCount} vCPU` : 'Size not known yet',
				s.memTotalBytes ? mem(s.memTotalBytes) : '',
			]
				.filter(Boolean)
				.join(' · '),
			load: usage(s) ?? undefined,
			instead: s.statusSentence,
			extra: (
				<>
					{behind && <p className="mb-2 text-warn-ink">Docker Engine is behind</p>}
					{here && here.length > 0 && (
						<span className="flex flex-wrap gap-1.25">
							{here.map((a) => (
								<Go
									key={a.projectId}
									href={appHref(a.projectId)}
									aria-label={a.name}
									data-tip={a.name}
									data-match="card-app"
								>
									<AppTile name={a.name} row />
								</Go>
							))}
						</span>
					)}
					{here?.length === 0 && canAdd && s.status === 'online' && (
						<Jump href={`/${w.id}/new/app?server=${s.id}`}>Add first app</Jump>
					)}
				</>
			),
		})
	}

	/** The control server's card: its page is for instance admins (#1742), and so is its health (#1778). */
	function controlCard(): ServerCard {
		const m = admin ? machine.data : undefined
		const updating = admin ? !!updates.data?.progress?.step : !!control.data?.updating
		const running = updates.data?.running ?? control.data?.running
		const name = control.data?.name ?? 'The control server'
		return {
			key: 'control',
			name,
			href: admin ? `/${w.id}/control` : undefined,
			tone: updating ? 'run' : 'ok',
			word: updating ? 'Updating' : admin ? 'Healthy' : 'Running',
			say: updating || !admin,
			line: m ? `Control server · ${mem(m.memTotalBytes)}` : 'Control server',
			load: m?.latest
				? {
						cpu: m.latest.cpuPct,
						mem: pct(m.latest.memUsedBytes, m.memTotalBytes),
						disk: pct(m.latest.diskUsedBytes, m.diskTotalBytes),
					}
				: undefined,
			instead: 'It runs Stackstead; your apps run on the others.',
			extra: running && (
				<span className="flex flex-wrap items-center gap-x-3 gap-y-1">
					{admin ? <Jump href={`/${w.id}/control`}>Stackstead {running}</Jump> : `Stackstead ${running}`}
					{admin && control.data?.newerReady && !updating && (
						<Go href={`/${w.id}/control/settings?sec=updates`} className="text-brand hover:underline">
							Update
						</Go>
					)}
				</span>
			),
		}
	}

	const hosts: MapHost[] = list.map((s) => ({
		id: s.id,
		name: s.name,
		href: `/${w.id}/servers/${s.name}`,
		line: s.status !== 'online' || s.roomBytes == null ? stateOf(s).word : `${mem(s.roomBytes)} room`,
		apps: (appsOn(s.id) ?? []).map((a) => ({
			key: a.projectId,
			name: a.name,
			href: appHref(a.projectId),
			tone: byId.get(a.projectId)?.tone ?? 'off',
			word: byId.get(a.projectId)?.word ?? '',
			parts: a.parts.length,
		})),
	}))

	return (
		<div className="@container/page tracking-body">
			<header
				data-match="title"
				className="mb-5.5 flex flex-wrap items-center justify-between gap-3 max-page:mb-4"
			>
				<h1 className="text-page font-title8 tracking-title8 max-page:text-page-s">Servers</h1>
				{list.length > 0 && add}
			</header>
			<div className="grid min-w-0 grid-cols-1 gap-5 max-page:gap-3.75">
				<HelperUpdates />
				<Panel
					title="Servers"
					count={servers.isSuccess ? cards.length : undefined}
					match="fleet"
					className="overflow-hidden"
					action={
						list.length > 0 && (
							<p data-match="sum" className="text-note text-ink-3">
								{apps != null && `${apps} ${apps === 1 ? 'app' : 'apps'} · `}
								{mem(inUse)} of {mem(memory)} memory in use
								{needYou > 0 && (
									<span className="text-warn-ink">
										{' '}
										· {needYou} {needYou === 1 ? 'needs' : 'need'} you
									</span>
								)}
							</p>
						)
					}
				>
					{servers.isPending && <p className="px-5.5 pb-5 text-ink-3 @max-dash-m/page:px-4">Looking…</p>}
					{servers.isError && (
						<div className="flex flex-wrap items-center gap-3 px-5.5 pb-5 @max-dash-m/page:px-4">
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
					<ServerCards cards={cards} />
				</Panel>
				{servers.isSuccess && list.length === 0 && (
					<Panel label="No servers yet" className="px-6 py-10 text-center">
						<p className="font-name">No servers yet</p>
						<p className="mx-auto mt-1 max-w-110 text-ink-2">
							{canAdd
								? 'Add a server to run your apps on. Any Ubuntu or Debian machine works: you run one command on it and it joins.'
								: 'An owner or admin of this workspace can add one.'}
						</p>
						{add && <div className="mt-4">{add}</div>}
					</Panel>
				)}
				{list.length > 0 && (
					<Panel title="Apps by server" match="where" action={<Jump href={`/${w.id}/apps`}>All apps</Jump>}>
						{ov.isError ? (
							<p className="px-5.5 pb-5 text-ink-2 @max-dash-m/page:px-4">
								What runs here could not be read. {ov.error.message}
							</p>
						) : ov.isPending ? (
							<p className="px-5.5 pb-5 text-ink-3 @max-dash-m/page:px-4">Looking at what runs here…</p>
						) : (
							<ServerMap hosts={hosts} addHref={canAdd ? `/${w.id}/new/app` : undefined} />
						)}
					</Panel>
				)}
			</div>
		</div>
	)
}
