// One server: status, facts, usage with a time range (gaps where the helper
// could not report), and its settings (rename; remove for owners).

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { TerminalSquareIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import type { MetricsRange, Server, ServerMetrics } from '@/api/types'
import type { Subject } from '@/assistant/useAssistant'
import { FormError } from '@/auth/layout'
import {
	EmptyState,
	Facts,
	Hint,
	PageHeader,
	PageTitle,
	Panel,
	RangePicker,
	type Tone,
} from '@/components/kit'
import { MetricChart } from '@/components/metric-chart'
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
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { ago, chartTime, gb, pct, rate, when } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { AddServerDialog } from './AddServerDialog'
import { BuildsSection } from './Builds'
import { ChartCard, CONN, load, size, UsageCard, usage, version, WhatRunsHere } from './parts'
import { metricsQuery, serverQuery } from './queries'

/** The server page's tabs. */
export type ServerTab = 'overview' | 'builds' | 'settings'

/** The page for server id. */
export function ServerPage({ id, tab, range }: { id: string; tab: ServerTab; range: MetricsRange }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const server = useQuery(serverQuery(w.id, id))
	const [install, setInstall] = useState(false)

	if (server.isPending)
		return (
			<div className="space-y-3" role="status" aria-label="Loading server">
				<Skeleton className="h-8 w-60" />
				<Skeleton className="h-16 w-full" />
				<Skeleton className="h-40 w-full" />
			</div>
		)
	if (server.isError) {
		const gone = server.error instanceof ApiError && server.error.status === 404
		return (
			<>
				<PageHeader title="Server" />
				{gone ? (
					<EmptyState
						icon="ph-hard-drives"
						title="Server not found"
						text="It may belong to another workspace, or it was removed."
						action={
							<Button
								size="sm"
								variant="outline"
								onClick={() => navigate({ to: '/w/$ws/servers', params: { ws: w.id } })}
							>
								All servers
							</Button>
						}
					/>
				) : (
					<div className="space-y-3">
						<FormError>{server.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => server.refetch()}>
							Try again
						</Button>
					</div>
				)}
			</>
		)
	}

	const s = server.data
	const u = usage(s)
	const [tone, word] = CONN[s.status]
	const status: { tone: Tone; word: string; sentence: ReactNode } =
		u && u.disk >= 80
			? {
					tone: 'warn',
					word: 'Needs attention',
					sentence: `${s.statusSentence} The disk is ${u.disk}% full; you get an alert at 90%.`,
				}
			: { tone, word, sentence: s.statusSentence }
	const unknown = <span className="text-muted-foreground">Not known yet</span>
	return (
		<>
			<PageTitle
				kind="server"
				title={s.name}
				state={{ tone: status.tone, label: status.word }}
				sentence={status.sentence}
				actions={
					s.status === 'waiting' &&
					atLeast(w.role, 'admin') && (
						<Button size="sm" onClick={() => setInstall(true)}>
							<TerminalSquareIcon data-icon="inline-start" />
							Show install command
						</Button>
					)
				}
			/>
			<Facts
				items={[
					['Hostname', s.hostname || unknown],
					['System', s.os ? `${s.os} ${s.osVersion}, ${s.arch}` : unknown],
					['Size', size(s) ?? unknown],
					[
						'Load (1 min)',
						s.status === 'online' && s.latest
							? load(s.latest.load1)
							: s.status === 'offline'
								? 'No live data'
								: unknown,
					],
					[
						'Helper',
						s.status === 'waiting' ? 'Not connected yet' : `${version(s.agentVersion)}, ${ago(s.lastSeenAt)}`,
					],
					['Added', when(s.createdAt)],
				]}
			/>
			<div className="mt-5">
				{tab === 'builds' ? (
					<BuildsSection s={s} />
				) : tab === 'settings' ? (
					<ServerSettings s={s} />
				) : (
					<Overview s={s} range={range} />
				)}
			</div>
			<AddServerDialog ws={w.id} open={install} onOpenChange={setInstall} name={s.name} />
		</>
	)
}

/* ---------- Overview ---------- */

function Overview({ s, range }: { s: Server; range: MetricsRange }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const m = useQuery({ ...metricsQuery(w.id, s.id, range), enabled: s.status !== 'waiting' })
	const u = usage(s)
	const noData =
		s.status === 'waiting'
			? 'No data yet. Numbers appear as soon as the helper connects.'
			: s.status === 'offline'
				? 'No live data while offline.'
				: undefined
	const now = (v: string) => (u ? v : s.status === 'offline' ? 'Offline' : 'No data yet')
	const memUsed = s.latest?.memUsedBytes ?? 0
	const diskUsed = s.latest?.diskUsedBytes ?? 0

	return (
		<>
			<div className="grid gap-4 md:grid-cols-3">
				<UsageCard
					title="CPU"
					pct={u?.cpu ?? 0}
					amount={`${(((u?.cpu ?? 0) * s.cpuCount) / 100).toFixed(1)} of ${s.cpuCount} cores busy`}
					noData={noData}
					help={`How busy the processors are, averaged across all ${s.cpuCount || ''} cores. 100% means every core is fully busy. Short spikes are normal; it matters when it stays above 80% for an hour.`}
					foot={
						(u?.cpu ?? 0) < 70
							? 'Plenty of room for more services.'
							: 'Busy. Consider moving a service to another server or resizing.'
					}
				/>
				<UsageCard
					title="Memory"
					pct={u?.mem ?? 0}
					warnAt={85}
					amount={`${gb(memUsed)} of ${gb(s.memTotalBytes)}`}
					noData={noData}
					help="Memory taken by your services and the system. Cache that the system can free at any moment is not counted, so this is what is really in use."
					foot={
						(u?.mem ?? 0) < 85
							? `${gb(Math.max(0, s.memTotalBytes - memUsed))} free for new services.`
							: 'Nearly full. Services may be restarted to free memory.'
					}
				/>
				<UsageCard
					title="Disk"
					pct={u?.disk ?? 0}
					errAt={90}
					amount={`${gb(diskUsed)} of ${gb(s.diskTotalBytes)}`}
					noData={noData}
					help="Space used on the main disk: your volumes and databases, images, build cache and logs. You get an alert at 90%. A full disk stops deploys and can crash databases."
					foot={
						(u?.disk ?? 0) >= 80
							? 'Getting full. Old images and build cache are the usual cause.'
							: `${gb(Math.max(0, s.diskTotalBytes - diskUsed))} free.`
					}
				/>
			</div>

			<div className="mt-5 mb-3 flex flex-wrap items-center justify-between gap-2">
				<Hint>
					Hover any chart, or focus it and use the arrow keys, to see exact values. Data is kept for 30 days
					on the control server.
				</Hint>
				<RangePicker
					value={range}
					onChange={(r) =>
						navigate({
							to: '/w/$ws/servers/$id',
							params: { ws: w.id, id: s.id },
							search: { range: r === '24h' ? undefined : r },
						})
					}
				/>
			</div>
			{s.status === 'offline' && (
				<p className="mb-3 text-[13px] text-muted-foreground">
					The lines stop when the helper last reported ({ago(s.lastSeenAt)}). Nothing is drawn while it is
					offline.
				</p>
			)}
			<Charts
				s={s}
				range={range}
				m={m.data}
				loading={m.isPending && s.status !== 'waiting'}
				error={m.error}
				now={now}
			/>
			<WhatRunsHere s={s} />
		</>
	)
}

function Charts({
	s,
	range,
	m,
	loading,
	error,
	now,
}: {
	s: Server
	range: MetricsRange
	m?: ServerMetrics
	loading: boolean
	error: Error | null
	now: (v: string) => string
}) {
	if (error) return <FormError>{error.message}</FormError>
	if (loading) return <Skeleton className="h-48 w-full" role="status" aria-label="Loading charts" />
	const labels = m ? m.times.map((t) => chartTime(t, range === '7d' || range === '30d')) : []
	const asPct = (vals: (number | null)[] | undefined, total: number) =>
		(vals ?? []).map((v) => (v == null ? null : pct(v, total)))
	const toMbps = (vals: (number | null)[] | undefined) =>
		(vals ?? []).map((v) => (v == null ? null : +((v * 8) / 1e6).toFixed(2)))
	const u = usage(s)
	const explain = (metric: string): Subject | undefined =>
		m?.times.length
			? {
					label: s.name,
					context: {
						kind: 'explain',
						serverId: s.id,
						metric,
						from: m.times[0],
						to: m.times[m.times.length - 1],
					},
				}
			: undefined
	const lastNet = (vals: (number | null)[] | undefined) => {
		const v = [...(vals ?? [])].reverse().find((x) => x != null)
		return v == null ? '—' : rate(v)
	}
	return (
		<>
			<ChartCard
				title="CPU"
				explain={explain('cpu')}
				value={now(`${u?.cpu ?? 0}%`)}
				sub={s.cpuCount ? `${s.cpuCount} cores` : undefined}
			>
				<MetricChart
					labels={labels}
					height={180}
					unit="%"
					max={100}
					label={m?.peak?.cpuPct ? `${s.name} CPU: average and peak` : `${s.name} CPU`}
					area={!m?.peak?.cpuPct}
					series={[
						{ key: 'cpu', name: 'Average', values: m?.cpuPct ?? [] },
						...(m?.peak?.cpuPct
							? [{ key: 'cpuPeak', name: 'Peak', values: m.peak.cpuPct, color: 'var(--chart-3)' }]
							: []),
					]}
				/>
			</ChartCard>
			<div className="mt-4 grid gap-4 lg:grid-cols-2">
				<ChartCard title="Memory" explain={explain('memory')} value={now(`${u?.mem ?? 0}%`)}>
					<MetricChart
						labels={labels}
						height={140}
						unit="%"
						max={100}
						label={m?.peak?.memUsedBytes ? `${s.name} memory: average and peak` : `${s.name} memory`}
						area={!m?.peak?.memUsedBytes}
						series={[
							{ key: 'mem', name: 'Used', values: asPct(m?.memUsedBytes, s.memTotalBytes) },
							...(m?.peak?.memUsedBytes
								? [
										{
											key: 'memPeak',
											name: 'Peak',
											values: asPct(m.peak.memUsedBytes, s.memTotalBytes),
											color: 'var(--chart-3)',
										},
									]
								: []),
						]}
					/>
				</ChartCard>
				<ChartCard title="Disk" explain={explain('disk')} value={now(`${u?.disk ?? 0}%`)}>
					<MetricChart
						labels={labels}
						height={140}
						unit="%"
						max={100}
						label={`${s.name} disk`}
						threshold={{ value: 90, label: 'Alert at 90%' }}
						series={[{ key: 'disk', name: 'Used', values: asPct(m?.diskUsedBytes, s.diskTotalBytes) }]}
					/>
				</ChartCard>
				<ChartCard title="Network" value={now(`in ${lastNet(m?.netRxBps)}, out ${lastNet(m?.netTxBps)}`)}>
					<MetricChart
						labels={labels}
						height={140}
						unit=" Mb/s"
						label={`${s.name} network`}
						series={[
							{ key: 'in', name: 'In', values: toMbps(m?.netRxBps) },
							{ key: 'out', name: 'Out', values: toMbps(m?.netTxBps) },
						]}
					/>
				</ChartCard>
				<ChartCard
					title="Load average"
					value={now(load(s.latest?.load1 ?? 0))}
					sub={s.cpuCount ? `${s.cpuCount} cores. Below ${s.cpuCount} is comfortable.` : undefined}
				>
					<MetricChart
						labels={labels}
						height={140}
						label={`${s.name} load`}
						series={[{ key: 'load', name: 'Load', values: m?.load1 ?? [] }]}
					/>
				</ChartCard>
			</div>
		</>
	)
}

/* ---------- Settings ---------- */

const NAME = /^[a-z0-9][a-z0-9-]{0,30}$/

function ServerSettings({ s }: { s: Server }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const [name, setName] = useState(s.name)
	const [removing, setRemoving] = useState(false)
	const [confirm, setConfirm] = useState('')
	const canRename = atLeast(w.role, 'admin')
	const canRemove = w.role === 'owner'

	const rename = useMutation({
		mutationFn: (n: string) =>
			api(`/api/v1/workspaces/${w.id}/servers/${s.id}`, { method: 'PATCH', body: { name: n } }),
		onSuccess: async (_, n) => {
			await qc.invalidateQueries({ queryKey: ['servers', w.id] })
			toast.success(`Renamed ${s.name} to ${n}.`)
		},
	})
	const remove = useMutation({
		mutationFn: () => api(`/api/v1/workspaces/${w.id}/servers/${s.id}`, { method: 'DELETE' }),
		onSuccess: async () => {
			setRemoving(false)
			qc.removeQueries({ queryKey: ['servers', w.id, s.id] })
			await qc.invalidateQueries({ queryKey: ['servers', w.id] })
			toast.success(`Removed ${s.name}.`)
			navigate({ to: '/w/$ws/servers', params: { ws: w.id } })
		},
	})

	return (
		<div className="space-y-5">
			<Panel
				title="General"
				actions={
					canRename && (
						<Button
							size="sm"
							disabled={name === s.name || !NAME.test(name) || rename.isPending}
							onClick={() => rename.mutate(name)}
						>
							{rename.isPending && <Spinner data-icon="inline-start" />}
							Save
						</Button>
					)
				}
			>
				<div className="grid gap-1.5 sm:grid-cols-[200px_1fr] sm:items-center">
					<label htmlFor="srv-set-name" className="text-[13px] font-medium">
						Name
					</label>
					<div>
						<Input
							id="srv-set-name"
							value={name}
							onChange={(e) => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
							className="max-w-sm font-mono"
							disabled={!canRename}
						/>
						<Hint className="mt-1">
							{canRename
								? "Shown in the dashboard. The machine's own hostname is not changed."
								: 'Only owners and admins can rename servers.'}
						</Hint>
					</div>
				</div>
				<div className="mt-3">
					<FormError>{rename.error?.message}</FormError>
				</div>
			</Panel>

			<Panel title="Danger zone" className="ring-destructive/30">
				<div className="flex flex-wrap items-center justify-between gap-3">
					<div className="min-w-0 text-[13px]">
						<p className="font-medium">Remove {s.name}</p>
						<p className="text-muted-foreground">
							{canRemove
								? 'Its helper can no longer connect. The machine itself is not deleted at the provider.'
								: 'Only owners can remove servers.'}
						</p>
					</div>
					<Button
						size="sm"
						variant="destructive"
						disabled={!canRemove}
						onClick={() => {
							setConfirm('')
							setRemoving(true)
						}}
					>
						Remove server
					</Button>
				</div>
			</Panel>

			<AlertDialog open={removing} onOpenChange={setRemoving}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>Remove {s.name}?</AlertDialogTitle>
						<AlertDialogDescription>
							Its helper can no longer connect. The machine itself is not deleted at the provider. To add it
							back later, run a new install command on it.
						</AlertDialogDescription>
					</AlertDialogHeader>
					<div className="space-y-1.5">
						<label htmlFor="srv-remove-confirm" className="text-[13px]">
							Type <span className="font-mono font-medium">{s.name}</span> to confirm
						</label>
						<Input
							id="srv-remove-confirm"
							value={confirm}
							onChange={(e) => setConfirm(e.target.value)}
							className="font-mono"
							autoComplete="off"
						/>
						<FormError>{remove.error?.message}</FormError>
					</div>
					<AlertDialogFooter>
						<AlertDialogCancel>Cancel</AlertDialogCancel>
						<Button
							variant="destructive"
							disabled={confirm !== s.name || remove.isPending}
							onClick={() => remove.mutate()}
						>
							{remove.isPending && <Spinner data-icon="inline-start" />}
							Remove {s.name}
						</Button>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</div>
	)
}
