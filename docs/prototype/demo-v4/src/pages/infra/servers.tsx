// Servers list and the server page (demo v2's infra.js, with the Phase 1
// server page: usage cards with a "?" each, CPU full width, then memory, disk,
// network and load, with a time range and gaps where the helper could not report).
import { PlusIcon, PowerIcon, TerminalSquareIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import {
	AlertDialog,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Icon } from '@/lib/icons'
import { A, EmptyState, Facts, Hint, MeterCell, PageHeader, Panel, RangePicker, SimpleTable, Status, Tag, type Tone } from '../../components/kit'
import { MetricChart } from '../../components/metric-chart'
import { RANGES, type Range, series, type SeriesOptions } from '../../data/series'
import type { Server } from '../../data/types'
import { useApp } from '../../state'
import { AddServerDialog } from './add-server'
import { BigIcon, ChartCard, conn, RouteTabs, ServerStatus, UsageCard } from './common'
import { DOCKER_VERSION, runsControl, useP2 } from './phase2'
import { ControlNote, helperFact, HelperUpdatesCard, SoftwareCell, WhatRunsHere } from './server-phase2'
import { DockerTab, MaintenanceTab, NotYet, ProxyTab, SecurityTab, ServicesTab, SettingsTab, TerminalTab } from './server-tabs'

/* ---------- Servers list ---------- */

export function ServersPage() {
	const { ws, go, route } = useApp()
	const c = ws.control
	const adding = route.q.add === '1'
	const setAdding = (o: boolean) => go(o ? '#/servers?add=1' : '#/servers')
	const online = ws.servers.filter((s) => conn(s) === 'online')
	const offline = ws.servers.filter((s) => conn(s) === 'offline')
	const waiting = ws.servers.filter((s) => conn(s) === 'waiting')
	const full = online.filter((s) => s.disk >= 80)
	const tone: Tone = offline.length ? 'err' : full.length ? 'warn' : waiting.length ? 'run' : 'ok'
	const word = offline.length ? `${offline.length} offline` : full.length ? `${full.length} need${full.length === 1 ? 's' : ''} attention` : waiting.length ? `${waiting.length} waiting` : 'All online'
	return (
		<>
			<PageHeader
				title="Servers"
				desc="The machines your services run on. Each has a small helper that connects out to the control server, so no ports or SSH passwords need to be shared."
				status={
					ws.servers.length
						? {
								tone,
								word,
								sentence: (
									<>
										{online.length} of {ws.servers.length} server{ws.servers.length === 1 ? '' : 's'} online.
										{offline.map((s) => (
											<span key={s.id}>
												{' '}
												<A to={`#/server/${s.id}`}>{s.name}</A> has not reported since {s.seen}.
											</span>
										))}
										{full.map((s) => (
											<span key={s.id}>
												{' '}
												<A to={`#/server/${s.id}`}>{s.name}</A> disk is {s.disk}% full.
											</span>
										))}
										{waiting.map((s) => (
											<span key={s.id}>
												{' '}
												<A to={`#/server/${s.id}`}>{s.name}</A> is waiting for its helper to call in.
											</span>
										))}
									</>
								),
							}
						: undefined
				}
				actions={
					<Button size="sm" onClick={() => setAdding(true)}>
						<PlusIcon data-icon="inline-start" />
						Add server
					</Button>
				}
			/>

			<Panel className="mb-5">
				<div className="flex flex-wrap items-center gap-4">
					<span className="grid size-10 place-items-center rounded-md bg-foreground text-background">
						<Icon name="ph-brain" className="size-5" />
					</span>
					<div className="min-w-0 flex-1">
						<div className="flex flex-wrap items-center gap-2">
							<p className="font-semibold">{c.name}</p>
							<Tag>Control server</Tag>
							<Status tone="ok">Healthy</Status>
						</div>
						<p className="text-[13px] text-muted-foreground">
							{c.provider} {c.region}, {c.spec}. Runs the dashboard, API, assistant and MCP server. Separate from your apps so it can warn you when an app server is down.
						</p>
					</div>
					<dl className="grid grid-cols-3 gap-4 text-[13px]">
						<div>
							<dt className="text-muted-foreground">CPU</dt>
							<dd className="font-medium">{c.cpu}%</dd>
						</div>
						<div>
							<dt className="text-muted-foreground">Memory</dt>
							<dd className="font-medium">{c.mem}%</dd>
						</div>
						<div>
							<dt className="text-muted-foreground">Backup</dt>
							<dd className="font-medium">12 min ago</dd>
						</div>
					</dl>
				</div>
			</Panel>

			<HelperUpdatesCard />

			<Panel pad={false}>
				{ws.servers.length ? (
					<div className="overflow-x-auto">
						<SimpleTable
							rows={ws.servers}
							onRow={(s) => go(`#/server/${s.id}`)}
							cols={[
								{
									h: 'Server',
									cell: (s) => (
										<>
											<A to={`#/server/${s.id}`}>{s.name}</A>
											<div className="text-[12px] text-muted-foreground">{s.label || 'No label yet'}</div>
												<ControlNote s={s} />
											</>
									),
								},
								{ h: 'Status', cell: (s) => <ServerStatus s={s} /> },
								{
									h: 'Provider',
									cell: (s) =>
										s.provider ? (
											<>
												{s.provider}
												{s.region && (
													<div className="text-[12px] whitespace-nowrap text-muted-foreground">
														{s.region}, {s.plan}
													</div>
												)}
											</>
										) : (
											<span className="text-muted-foreground">Not known yet</span>
										),
								},
								{ h: 'Size', cell: (s) => (s.vcpu ? <span className="whitespace-nowrap">{`${s.vcpu} vCPU, ${s.ram} GB, ${s.diskGb} GB`}</span> : <span className="text-muted-foreground">Not known yet</span>) },
								{ h: 'CPU', className: 'w-28', cell: (s) => <Usage s={s} pct={s.cpu} label="CPU" /> },
								{ h: 'Memory', className: 'w-28', cell: (s) => <Usage s={s} pct={s.mem} warnAt={85} label="memory" /> },
								{ h: 'Disk', className: 'w-28', cell: (s) => <Usage s={s} pct={s.disk} label="disk" /> },
								{ h: 'Role', cell: (s) => <Tag>{s.role}</Tag> },
								{ h: 'Software', cell: (s) => <SoftwareCell s={s} /> },
								{ h: 'IP', cell: (s) => (s.ip ? <span className="font-mono text-[12px]">{s.ip}</span> : <span className="text-muted-foreground">Not known yet</span>) },
							]}
						/>
					</div>
				) : (
					<EmptyState
						icon="ph-hard-drives"
						title="No servers yet"
						text={'Add a server to run your apps on. Any Ubuntu or Debian machine works: you run one command on it and it joins.'}
						action={
							<Button size="sm" onClick={() => setAdding(true)}>
								<PlusIcon data-icon="inline-start" />
								Add server
							</Button>
						}
					/>
				)}
			</Panel>
			<AddServerDialog open={adding} onOpenChange={setAdding} />
		</>
	)
}

/** A usage cell; no number at all when the helper is not reporting. */
function Usage({ s, pct, warnAt, label }: { s: Server; pct: number; warnAt?: number; label: string }) {
	const c = conn(s)
	if (c === 'waiting') return <span className="text-[12px] text-muted-foreground">No data yet</span>
	if (c === 'offline') return <span className="text-[12px] text-muted-foreground">No live data</span>
	return <MeterCell pct={pct} warnAt={warnAt} label={`${s.name} ${label}`} />
}

/* ---------- Server page ---------- */

const TABS: [string, string, string][] = [
	['overview', 'Overview', 'ph-gauge'],
	['services', 'Services', 'ph-stack'],
	['docker', 'Docker', 'ph-cube'],
	['proxy', 'Proxy & certificates', 'ph-globe-hemisphere-west'],
	['security', 'Security', 'ph-shield'],
	['maintenance', 'Maintenance', 'ph-wrench'],
	['terminal', 'Terminal', 'ph-terminal-window'],
	['settings', 'Settings', 'ph-gear'],
]

/** Windows (minutes ago) where a server's helper could not report. */
const GAPS: Record<string, { fromMin: number; toMin: number; why: string }> = {
	'edge-01': { fromMin: 615, toMin: 570, why: 'a network fault at DigitalOcean London' },
}
/** How long an offline server has been silent, in minutes (for its charts). */
const OFFLINE_MIN = 45

const hhmm = (minAgo: number) => new Date(Date.now() - minAgo * 60000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })

export function ServerPage() {
	const { route, server, ws, go, update } = useApp()
	const p2 = useP2()
	const [reboot, setReboot] = useState(false)
	const [install, setInstall] = useState(false)
	const s = server(route.parts[1] ?? '')
	if (!s)
		return (
			<>
				<PageHeader title="Server" />
				<EmptyState
					icon="ph-hard-drives"
					title="Server not found"
					text="It may belong to another workspace, or it was removed."
					action={
						<Button size="sm" variant="outline" nativeButton={false} render={<a href="#/servers" />}>
							All servers
						</Button>
					}
				/>
			</>
		)
	const c = conn(s)
	const svcs = ws.services.filter((x) => x.server === s.id)
	const tab = TABS.some(([k]) => k === route.q.tab) ? route.q.tab : 'overview'
	const cleanup = ws.approvals.find((a) => a.id === 'apr-1')
	const status: { tone: Tone; word: string; sentence: ReactNode } =
		c === 'waiting'
			? { tone: 'run', word: 'Waiting for helper', sentence: 'The helper has not connected yet. Run the install command on the machine as root; the server turns Online within a minute.' }
			: c === 'offline'
				? { tone: 'err', word: 'Offline', sentence: `Not reporting since ${s.seen}. Its services may still be running, but the control server cannot see them. Check the machine at ${s.provider}, or ask the assistant.` }
				: s.disk >= 80
					? {
							tone: 'warn',
							word: 'Needs attention',
							sentence: `Online and running normally, but the disk is ${s.disk}% full and will be full in about 21 days at the current rate. Most of it is build cache.${cleanup ? ' A clean-up is waiting for approval.' : ''}`,
						}
					: { tone: 'ok', word: 'Online', sentence: `${s.cpu}% CPU, ${s.mem}% memory and ${s.disk}% disk used. The helper checked in ${s.seen}.` }
	const unknown = <span className="text-muted-foreground">Not known yet</span>
	const body: Record<string, ReactNode> =
		c === 'waiting'
			? { overview: <Overview s={s} />, settings: <SettingsTab s={s} svcs={svcs} onInstall={() => setInstall(true)} /> }
			: {
					overview: <Overview s={s} />,
					services: <ServicesTab s={s} svcs={svcs} />,
					docker: <DockerTab s={s} svcs={svcs} />,
					proxy: <ProxyTab s={s} />,
					security: <SecurityTab s={s} />,
					maintenance: <MaintenanceTab s={s} />,
					terminal: <TerminalTab s={s} />,
					settings: <SettingsTab s={s} svcs={svcs} onInstall={() => setInstall(true)} />,
				}
	return (
		<>
			<div className="flex items-start gap-3">
				<div className="hidden pt-5 sm:block">
					<BigIcon name="ph-hard-drives" />
				</div>
				<div className="min-w-0 flex-1">
					<PageHeader
						crumb={
							<>
								<A to="#/servers">Servers</A>
								{s.provider ? ` / ${s.label ? `${s.label}. ` : ''}${s.provider} ${s.plan} in ${s.region}` : ''}
							</>
						}
						title={
							<span className="inline-flex flex-wrap items-center gap-2">
								{s.name} <Tag>{s.role}</Tag>
								{runsControl(s) && <Tag>Runs the control server too</Tag>}
							</span>
						}
						status={status}
						actions={
							c === 'waiting' ? (
								<Button size="sm" onClick={() => setInstall(true)}>
									<TerminalSquareIcon data-icon="inline-start" />
									Show install command
								</Button>
							) : (
								<>
									{s.disk >= 80 && cleanup && (
										<Button size="sm" variant="outline" onClick={() => go('#/assistant?approval=apr-1')}>
											Review clean-up
										</Button>
									)}
									<Button size="sm" variant="outline" onClick={() => go(`#/server/${s.id}?tab=terminal`)}>
										<TerminalSquareIcon data-icon="inline-start" />
										Terminal
									</Button>
									<Button size="sm" variant="outline" disabled={c !== 'online'} onClick={() => setReboot(true)}>
										<PowerIcon data-icon="inline-start" />
										Reboot
									</Button>
								</>
							)
						}
					/>
				</div>
			</div>
			<Facts
				items={[
					['IP address', s.ip ? <span className="font-mono text-[12px]">{s.ip}</span> : unknown, s.ipv6 ? `IPv6 ${s.ipv6}` : undefined],
					['System', s.os ? `${s.os}, Docker ${c === 'waiting' ? s.docker : DOCKER_VERSION}` : unknown],
					['Size', s.vcpu ? `${s.vcpu} vCPU, ${s.ram} GB, ${s.diskGb} GB` : unknown],
					['Uptime', c === 'online' ? s.uptime : c === 'offline' ? 'Not reporting' : unknown],
					['Load (1, 5, 15 min)', c === 'online' ? s.load.join(', ') : c === 'offline' ? 'No live data' : unknown],
					['Helper', helperFact(p2, s)],
				]}
			/>
			<div className="mt-5">
				<RouteTabs base={`#/server/${s.id}`} active={tab} items={TABS.map(([k, l, i]) => (k === 'services' ? [k, l, i, svcs.length] : [k, l, i]))} />
			</div>
			{body[tab] ?? <NotYet s={s} />}
			<AddServerDialog open={install} onOpenChange={setInstall} server={s} />
			<AlertDialog open={reboot} onOpenChange={setReboot}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>Reboot {s.name}?</AlertDialogTitle>
						<AlertDialogDescription>
							Its {svcs.length} service{svcs.length === 1 ? '' : 's'} stop for about a minute and restart automatically. Reboots normally wait for the maintenance window (Sundays 04:00).
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel>Cancel</AlertDialogCancel>
						<Button
							variant="outline"
							onClick={() => {
								setReboot(false)
								toast('Reboot is scheduled for the next maintenance window (Sun 04:00). Services restart automatically.')
							}}
						>
							Schedule for Sun 04:00
						</Button>
						<Button
							variant="destructive"
							onClick={() => {
								setReboot(false)
								update((w) => {
									w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: 'rebooted the server', target: s.id })
								})
								toast(`Rebooting ${s.name}. Its services restart automatically; this page catches up in about a minute.`)
							}}
						>
							Reboot now
						</Button>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</>
	)
}

function Overview({ s }: { s: Server }) {
	const { range, go, ws } = useApp()
	const c = conn(s)
	const gap = c === 'offline' ? { fromMin: OFFLINE_MIN, toMin: 0, why: '' } : GAPS[s.id]
	const empty = (r: Range) => Array.from({ length: RANGES[r].n }, () => null)
	const g = (k: string, b: number, a: number, n: number, o: SeriesOptions = {}) => (c === 'waiting' ? empty(range) : series(k + s.id, range, b, a, n, { ...o, gap }))
	const gapVisible = gap && c === 'online' && gap.fromMin <= RANGES[range].n * RANGES[range].stepMin && (range === '24h' || range === '7d')
	const noData = c === 'waiting' ? 'No data yet. Numbers appear as soon as the helper connects.' : c === 'offline' ? 'No live data while offline.' : undefined
	const now = (v: string) => (c === 'online' ? v : c === 'offline' ? 'Offline' : 'No data yet')
	const usedMem = ((s.ram * s.mem) / 100).toFixed(1)
	const usedDisk = Math.round((s.diskGb * s.disk) / 100)
	const cleanup = ws.approvals.find((a) => a.id === 'apr-1')
	const svcs = ws.services.filter((x) => x.server === s.id)
	return (
		<>
			<div className="grid gap-4 md:grid-cols-3">
				<UsageCard
					title="CPU"
					pct={s.cpu}
					amount={`${((s.vcpu * s.cpu) / 100).toFixed(1)} of ${s.vcpu} cores busy`}
					noData={noData}
					help={`How busy the processors are, averaged over the last minute across all ${s.vcpu} cores. 100% means every core is fully busy. Short spikes are normal; it matters when it stays above 80% for an hour.`}
					foot={s.cpu < 70 ? 'Plenty of room for more services.' : 'Busy. Consider moving a service to another server or resizing.'}
				/>
				<UsageCard
					title="Memory"
					pct={s.mem}
					warnAt={85}
					amount={`${usedMem} of ${s.ram} GB`}
					noData={noData}
					help="Memory taken by your services and the system. Cache that the system can free at any moment is not counted, so this is what is really in use."
					foot={s.mem < 85 ? `${(s.ram - +usedMem).toFixed(1)} GB free for new services.` : 'Nearly full. Services may be restarted to free memory.'}
				/>
				<UsageCard
					title="Disk"
					pct={s.disk}
					errAt={90}
					amount={`${usedDisk} of ${s.diskGb} GB`}
					noData={noData}
					help="Space used on the main disk: your volumes and databases, images, build cache and logs. You get an alert at 90%. A full disk stops deploys and can crash databases."
					foot={s.disk >= 80 ? 'Full in about 21 days at the current rate. Most of it is build cache and unused images.' : 'Forecast: no concern this year.'}
					action={
						s.disk >= 80 && cleanup ? (
							<Button size="sm" variant="outline" onClick={() => go('#/assistant?approval=apr-1')}>
								Review clean-up
							</Button>
						) : undefined
					}
				/>
			</div>

			<WhatRunsHere s={s} svcs={svcs} />

			<div className="mt-5 mb-3 flex flex-wrap items-center justify-between gap-2">
				<Hint>Hover any chart to see exact values. Data is kept for 30 days on the control server.</Hint>
				<RangePicker />
			</div>
			{gapVisible && (
				<p className="mb-3 text-[13px] text-muted-foreground">
					No samples from {hhmm(gap.fromMin)} to {hhmm(gap.toMin)}: the helper could not reach the control server ({gap.why}). The charts leave a gap rather than guess.
				</p>
			)}
			{c === 'offline' && <p className="mb-3 text-[13px] text-muted-foreground">The lines stop at {hhmm(OFFLINE_MIN)}, when the helper last reported. Nothing is drawn while it is offline.</p>}
			<ChartCard title="CPU" value={now(`${s.cpu}%`)} sub={s.vcpu ? `${s.vcpu} cores` : undefined}>
				<MetricChart range={range} height={180} unit="%" max={100} label={`${s.name} CPU`} series={[{ key: 'cpu', name: 'CPU', values: g('scpu', s.cpu, s.cpu * 0.35, 10, { max: 100 }) }]} />
			</ChartCard>
			<div className="mt-4 grid gap-4 lg:grid-cols-2">
				<ChartCard title="Memory" value={now(`${usedMem} of ${s.ram} GB`)}>
					<MetricChart range={range} height={140} unit="%" max={100} label={`${s.name} memory`} series={[{ key: 'mem', name: 'Used', values: g('smem', s.mem, 4, 3, { max: 100 }) }]} />
				</ChartCard>
				<ChartCard
					title="Disk"
					value={now(`${usedDisk} of ${s.diskGb} GB`)}
					sub={c === 'online' ? (s.disk >= 80 ? 'Forecast: full in about 21 days' : 'Forecast: no concern this year') : undefined}
					explainQ={c === 'online' ? `Why is ${s.name}'s disk growing?` : undefined}
				>
					<MetricChart
						range={range}
						height={140}
						unit="%"
						max={100}
						label={`${s.name} disk`}
						threshold={{ value: 90, label: 'Alert at 90%' }}
						series={[{ key: 'disk', name: 'Used', values: g('sdisk', s.disk - 4, 0.3, 0.3, { trend: s.disk >= 80 ? 0.6 : 0.05, max: 100 }) }]}
					/>
				</ChartCard>
				<ChartCard title="Network" value={now(s.net)}>
					<MetricChart
						range={range}
						height={140}
						unit=" Mb/s"
						label={`${s.name} network`}
						series={[
							{ key: 'in', name: 'In', values: g('snin', 6, 3, 3) },
							{ key: 'out', name: 'Out', values: g('snout', 22, 12, 8) },
						]}
					/>
				</ChartCard>
				<ChartCard title="Load average" value={now(String(s.load[0]))} sub={s.vcpu ? `${s.vcpu} cores. Below ${s.vcpu} is comfortable.` : undefined}>
					<MetricChart range={range} height={140} label={`${s.name} load`} series={[{ key: 'load', name: 'Load', values: g('sload', s.load[0], 0.6, 0.5) }]} />
				</ChartCard>
			</div>
			<ChartCard className="mt-4" title="Disk I/O" value={now('read 2.1 / write 4.8 MB/s')}>
				<MetricChart
					range={range}
					height={140}
					unit=" MB/s"
					label={`${s.name} disk I/O`}
					series={[
						{ key: 'rd', name: 'Read', values: g('sdr', 2.1, 1, 1.5) },
						{ key: 'wr', name: 'Write', values: g('sdw', 4.8, 2, 2) },
					]}
				/>
			</ChartCard>
		</>
	)
}
