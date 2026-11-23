// A part's Overview, v6: its recent deployments and latest output (developers
// and above) on the left; its addresses, how it runs, its storage and any
// published ports on the right.
import { useQuery } from '@tanstack/react-query'
import type { Service } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { ago } from '@/lib/format'
import {
	addressesQuery,
	DEP_STATUS,
	type Deployment,
	deploymentsQuery,
	dur,
	TRIGGER_WORD,
} from '@/routes/services/queries'
import { DnsStatus, healthWords } from '@/routes/services/settings/words'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Go } from '../link'
import { Pairs } from '../pairs'
import { MORE, Section } from '../section'
import { StateWord } from '../state'
import { type Col, Table } from '../table'
import { LogView, StreamStatus, useServiceLogs } from './Logs'
import { dot } from './tone'

const DEPLOY_COLS: Col<Deployment>[] = [
	{
		id: 'status',
		h: 'Status',
		cell: (d) => (
			<StateWord tone={dot(DEP_STATUS[d.status]?.[0])}>{DEP_STATUS[d.status]?.[1] ?? d.status}</StateWord>
		),
	},
	{ id: 'tag', h: 'Tag', cell: (d) => <span className="font-mono text-note">{d.tag}</span> },
	{ id: 'via', h: 'From', cell: (d) => TRIGGER_WORD[d.trigger] ?? d.trigger },
	{ id: 'by', h: 'By', className: 'max-sm:hidden', cell: (d) => d.startedBy },
	{ id: 'when', h: 'When', cell: (d) => <span className="whitespace-nowrap">{ago(d.createdAt)}</span> },
]

/** The Overview tab. */
export function OverviewTab({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const can = atLeast(w.role, 'developer')
	const deps = useQuery(deploymentsQuery(w.id, s.id))
	const addresses = useQuery(addressesQuery(w.id, s.id))
	const st = s.settings
	const base = `/w/${w.id}/services/${s.id}`

	return (
		<div className="grid grid-cols-1 items-start gap-10 xl:grid-cols-3">
			<div className="grid min-w-0 gap-10 xl:col-span-2">
				<Section
					title="Recent deployments"
					action={
						<Go href={`${base}/deployments`} className={MORE}>
							All
						</Go>
					}
				>
					{deps.isPending ? (
						<p role="status" className="text-ink-2">
							Looking at its deployments…
						</p>
					) : deps.isError ? (
						<FormError>{deps.error.message}</FormError>
					) : (
						<Table
							label="Recent deployments"
							rows={deps.data.slice(0, 4)}
							rowKey={(d) => d.id}
							cols={DEPLOY_COLS}
							empty={can ? 'No deployments yet. Press Deploy to start the first one.' : 'No deployments yet.'}
						/>
					)}
				</Section>
				{can && <LatestOutput s={s} />}
			</div>

			<div className="grid min-w-0 gap-10">
				<Section title="Addresses">
					{addresses.isPending ? (
						<p role="status" className="text-ink-2">
							Looking at its addresses…
						</p>
					) : addresses.isError ? (
						<FormError>{addresses.error.message}</FormError>
					) : addresses.data.length === 0 ? (
						<p className="text-ui text-ink-2">
							No web address.{' '}
							{st.port ? 'Add a domain in Settings.' : 'Set the port the app listens on to get one.'}
						</p>
					) : (
						<ul className="divide-y divide-line">
							{addresses.data.map((a) => (
								<li key={a.host} className="flex flex-wrap items-center justify-between gap-2 py-2 text-ui">
									<a
										href={`https://${a.host}`}
										target="_blank"
										rel="noreferrer"
										className="min-w-0 font-mono text-note break-all underline decoration-line-strong underline-offset-2"
									>
										{a.host}
									</a>
									{a.kind === 'own' ? (
										<DnsStatus dns={a.dns} />
									) : (
										<span className="text-note text-ink-3">Temporary, {a.note}</span>
									)}
								</li>
							))}
						</ul>
					)}
				</Section>

				<Section title="How it runs">
					<Pairs
						items={[
							['Health check', healthWords(st.health)],
							['Copies', st.oneCopyAtATime ? `${st.replicas}, one at a time` : String(st.replicas)],
							['Graceful stop', dur(st.stopGrace)],
							['CPU limit', st.cpu ? `${st.cpu} cores` : 'None'],
							['Memory limit', st.memoryBytes ? `${Math.round(st.memoryBytes / 1024 ** 2)} MB` : 'None'],
						]}
					/>
					{st.health.kind === 'stays-up' && (
						<p className="mt-2 text-note">
							<StateWord tone="warn">Weak</StateWord>{' '}
							<span className="text-ink-3">Only checks that it does not stop in its first 10 seconds.</span>
						</p>
					)}
				</Section>

				<Section title="Storage">
					{st.volumes?.length ? (
						<Table
							label="Storage"
							rows={st.volumes}
							rowKey={(v) => v.name}
							empty=""
							cols={[
								{ id: 'n', h: 'Volume', cell: (v) => <span className="font-mono text-note">{v.name}</span> },
								{
									id: 'p',
									h: 'Mounted at',
									cell: (v) => <span className="font-mono text-note break-all">{v.path}</span>,
								},
							]}
						/>
					) : (
						<p className="text-ui text-ink-2">
							No volumes. Files written inside the app are lost on each deploy, which is normal for apps that
							keep no state.
						</p>
					)}
				</Section>

				{st.ports && st.ports.length > 0 && (
					<Section title="Published ports">
						<ul className="grid gap-1.5 text-ui">
							{st.ports.map((p) => (
								<li key={`${p.host}/${p.proto ?? 'tcp'}`} className="flex flex-wrap items-center gap-2">
									<span className="font-mono text-note">
										{p.host} → {p.container}/{p.proto ?? 'tcp'}
									</span>
									<StateWord tone="warn">This port is open to the internet.</StateWord>
								</li>
							))}
						</ul>
					</Section>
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
		<Section
			title="Latest log lines"
			note="Secret values are replaced with •••• before they leave the control server."
			action={
				<div className="flex items-center gap-3">
					{ran && <StreamStatus state={state} />}
					<Go href={`/w/${w.id}/services/${s.id}/logs`} className={MORE}>
						Open logs
					</Go>
				</div>
			}
		>
			<LogView
				lines={lines.slice(-30)}
				height="h-60"
				empty={s.status === 'new' ? 'Nothing yet: it has not been deployed.' : 'No output yet.'}
			/>
		</Section>
	)
}
