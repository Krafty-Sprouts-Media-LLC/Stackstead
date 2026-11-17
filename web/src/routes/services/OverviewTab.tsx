// Service overview tab (demo v4 service-overview.tsx): its addresses, recent
// deployments, the latest output (developers and above), and how it runs:
// health check, copies, storage and published ports.
import { useQuery } from '@tanstack/react-query'
import type { Service } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { A, Hint, Panel, SimpleTable, Status } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ago } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { LogView, StreamStatus, useServiceLogs } from './LogsTab'
import { addressesQuery, DEP_STATUS, deploymentsQuery, dur, TRIGGER_WORD } from './queries'
import { DnsStatus, healthWords } from './settings/words'

/** The Overview tab. */
export function OverviewTab({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const can = atLeast(w.role, 'developer')
	const deps = useQuery(deploymentsQuery(w.id, s.id))
	const addresses = useQuery(addressesQuery(w.id, s.id))
	const st = s.settings

	return (
		<div className="grid gap-5 xl:grid-cols-3">
			<div className="min-w-0 space-y-5 xl:col-span-2">
				<Panel
					title="Recent deployments"
					pad={false}
					actions={
						<Button
							variant="ghost"
							size="sm"
							nativeButton={false}
							render={
								<A
									to="/w/$ws/services/$id/$section"
									params={{ ws: w.id, id: s.id, section: 'deployments' }}
								/>
							}
						>
							All
						</Button>
					}
				>
					{deps.isPending ? (
						<Skeleton className="m-4 h-16" role="status" aria-label="Loading deployments" />
					) : deps.isError ? (
						<div className="p-4">
							<FormError>{deps.error.message}</FormError>
						</div>
					) : (
						<div className="overflow-x-auto">
							<SimpleTable
								rows={deps.data.slice(0, 4)}
								rowKey={(d) => d.id}
								empty={
									can ? 'No deployments yet. Press Deploy to start the first one.' : 'No deployments yet.'
								}
								cols={[
									{
										id: 'status',
										h: 'Status',
										cell: (d) => (
											<Status tone={DEP_STATUS[d.status]?.[0] ?? 'idle'}>
												{DEP_STATUS[d.status]?.[1] ?? d.status}
											</Status>
										),
									},
									{
										id: 'tag',
										h: 'Tag',
										cell: (d) => <span className="font-mono text-[12px]">{d.tag}</span>,
									},
									{ id: 'via', h: 'From', cell: (d) => TRIGGER_WORD[d.trigger] ?? d.trigger },
									{ id: 'by', h: 'By', className: 'hidden sm:table-cell', cell: (d) => d.startedBy },
									{
										id: 'when',
										h: 'When',
										cell: (d) => <span className="whitespace-nowrap">{ago(d.createdAt)}</span>,
									},
								]}
							/>
						</div>
					)}
				</Panel>
				{can && <LatestOutput s={s} />}
			</div>

			<div className="min-w-0 space-y-5">
				<Panel title="Addresses" pad={false}>
					{addresses.isPending ? (
						<Skeleton className="m-4 h-10" role="status" aria-label="Loading addresses" />
					) : addresses.isError ? (
						<div className="p-4">
							<FormError>{addresses.error.message}</FormError>
						</div>
					) : addresses.data.length === 0 ? (
						<p className="px-4 py-4 text-[13px] text-muted-foreground">
							No web address.{' '}
							{st.port ? 'Add a domain in Settings.' : 'Set the port the app listens on to get one.'}
						</p>
					) : (
						<ul className="divide-y">
							{addresses.data.map((a) => (
								<li
									key={a.host}
									className="flex flex-wrap items-center justify-between gap-2 px-4 py-2 text-[13px]"
								>
									<a
										href={`https://${a.host}`}
										target="_blank"
										rel="noreferrer"
										className="font-mono text-[12px] underline decoration-border underline-offset-2"
									>
										{a.host}
									</a>
									{a.kind === 'own' ? (
										<DnsStatus dns={a.dns} />
									) : (
										<span className="text-[12px] text-muted-foreground">Temporary, {a.note}</span>
									)}
								</li>
							))}
						</ul>
					)}
				</Panel>

				<Panel title="How it runs">
					<dl className="space-y-1.5 text-[13px]">
						{(
							[
								['Health check', healthWords(st.health)],
								['Copies', st.oneCopyAtATime ? `${st.replicas}, one at a time` : String(st.replicas)],
								['Graceful stop', dur(st.stopGrace)],
								['CPU limit', st.cpu ? `${st.cpu} cores` : 'None'],
								['Memory limit', st.memoryBytes ? `${Math.round(st.memoryBytes / 1024 ** 2)} MB` : 'None'],
							] as const
						).map(([k, v]) => (
							<div key={k} className="flex justify-between gap-2">
								<dt className="text-muted-foreground">{k}</dt>
								<dd className="truncate text-right">{v}</dd>
							</div>
						))}
					</dl>
					{st.health.kind === 'stays-up' && (
						<p className="mt-2 text-[12px]">
							<Status tone="warn">Weak</Status>{' '}
							<span className="text-muted-foreground">
								Only checks that it does not stop in its first 10 seconds.
							</span>
						</p>
					)}
				</Panel>

				<Panel title="Storage" pad={false}>
					{st.volumes?.length ? (
						<SimpleTable
							rows={st.volumes}
							rowKey={(v) => v.name}
							cols={[
								{
									id: 'n',
									h: 'Volume',
									cell: (v) => <span className="font-mono text-[12px]">{v.name}</span>,
								},
								{
									id: 'p',
									h: 'Mounted at',
									cell: (v) => <span className="font-mono text-[12px]">{v.path}</span>,
								},
							]}
						/>
					) : (
						<p className="px-4 py-4 text-[13px] text-muted-foreground">
							No volumes. Files written inside the app are lost on each deploy, which is normal for apps that
							keep no state.
						</p>
					)}
				</Panel>

				{st.ports && st.ports.length > 0 && (
					<Panel title="Published ports">
						<ul className="space-y-1.5 text-[13px]">
							{st.ports.map((p) => (
								<li key={`${p.host}/${p.proto ?? 'tcp'}`} className="flex flex-wrap items-center gap-2">
									<span className="font-mono text-[12px]">
										{p.host} → {p.container}/{p.proto ?? 'tcp'}
									</span>
									<Status tone="warn">This port is open to the internet.</Status>
								</li>
							))}
						</ul>
					</Panel>
				)}
			</div>
		</div>
	)
}

function LatestOutput({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const ran = s.status !== 'new'
	const { lines, state } = useServiceLogs(w.id, s.id, ran)
	return (
		<Panel
			title="Latest log lines"
			actions={
				<>
					{ran && <StreamStatus state={state} />}
					<Button
						variant="ghost"
						size="sm"
						nativeButton={false}
						render={<A to="/w/$ws/services/$id/$section" params={{ ws: w.id, id: s.id, section: 'logs' }} />}
					>
						Open logs
					</Button>
				</>
			}
		>
			<LogView
				lines={lines.slice(-30)}
				height="h-[240px]"
				empty={s.status === 'new' ? 'Nothing yet: it has not been deployed.' : 'No output yet.'}
			/>
			<Hint className="mt-2">Secret values are replaced with •••• before they leave the control server.</Hint>
		</Panel>
	)
}
